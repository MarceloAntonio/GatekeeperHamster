package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/user"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	naoAchei     = "não encontrado"
	semPermissao = "sem permissão"
	semProcesso  = "sem processo (kernel?)"
	formatoData  = "02/01/06 15:04"
)

// Achado é uma linha do relatório.
type Achado struct {
	Porta, Quem, Quando, Como, Liberacao string
}

func quem(e Escuta) string {
	if e.Cont != nil {
		return "docker · " + limpo(e.Cont.Name)
	}
	dono := usuario(e.UID)
	if e.UID == 0 && e.PID > 1 {
		// loginuid sobrevive ao sudo: diz qual pessoa entrou na sessão.
		if id, err := strconv.ParseUint(lerProc(e.PID, "loginuid"), 10, 32); err == nil && id != 0 && id != 1<<32-1 {
			dono = usuario(int(id)) + " (como root)"
		}
	}
	if e.PID == 0 {
		return dono + " · " + faltou(e)
	}
	return dono + " · " + e.Prog
}

func usuario(uid int) string {
	u, err := user.LookupId(strconv.Itoa(uid))
	if err != nil {
		return "uid " + strconv.Itoa(uid)
	}
	return limpo(u.Username)
}

// quando devolve o início do processo ou do container. A porta abriu nesse
// momento ou depois: o Linux não guarda a hora exata.
func quando(e Escuta) string {
	var t time.Time
	switch unidade := path.Base(e.Cgroup); {
	case e.Cont != nil:
		t = e.Cont.State.StartedAt
	case e.PID > 1:
		t = inicio(e.PID)
	case strings.HasPrefix(e.Cgroup, "/system.slice/"):
		out, _ := rodar("systemctl", "show", "-p", "ActiveEnterTimestamp", "--timestamp=unix", "--", unidade)
		_, seg, _ := strings.Cut(strings.TrimSpace(string(out)), "=@")
		if n, err := strconv.ParseInt(seg, 10, 64); err == nil {
			t = time.Unix(n, 0)
		}
	}
	if t.IsZero() {
		return faltou(e)
	}
	return t.Local().Format(formatoData)
}

func faltou(e Escuta) string {
	switch {
	case e.PID == 0 && comRoot:
		return semProcesso // o NFS, por exemplo, escuta de dentro do kernel
	case e.PID == 0:
		return semPermissao
	}
	return naoAchei
}

// lerProc lê um arquivo do processo, até 4 KB: o dono dele pode inflar o cmdline
// até faltar memória. Devolve vazio se o PID já passou para outro processo.
func lerProc(pid int, nome string) string {
	f, err := os.Open(fmt.Sprintf("/proc/%d/%s", pid, nome))
	if err != nil {
		return ""
	}
	defer f.Close()
	b, _ := io.ReadAll(io.LimitReader(f, 4096))
	if inicio(pid).IsZero() {
		return ""
	}
	// Juntar os espaços impede um comando de imitar as colunas da tabela.
	return strings.Join(strings.Fields(limpo(string(b))), " ")
}

// inicio devolve zero se o processo nasceu depois da consulta: o PID foi reusado.
func inicio(pid int) time.Time {
	stat, err1 := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	sis, err2 := os.ReadFile("/proc/stat")
	if err1 != nil || err2 != nil {
		return time.Time{}
	}
	if t := lerInicio(stat, sis); !t.After(visto) {
		return t
	}
	return time.Time{}
}

func lerInicio(stat, sis []byte) time.Time {
	// O nome fica entre parênteses e pode conter espaços: conte depois do último.
	campos := bytes.Fields(stat[bytes.LastIndexByte(stat, ')')+1:])
	_, resto, ok := bytes.Cut(sis, []byte("\nbtime "))
	btime := bytes.Fields(resto)
	if !ok || len(campos) < 20 || len(btime) == 0 {
		return time.Time{}
	}
	boot, err1 := strconv.ParseInt(string(btime[0]), 10, 64)
	tiques, err2 := strconv.ParseInt(string(campos[19]), 10, 64)
	if err1 != nil || err2 != nil {
		return time.Time{}
	}
	return time.Unix(boot+tiques/100, 0) // o /proc usa sempre 100 tiques por segundo
}

func como(e Escuta) string {
	if c := e.Cont; c != nil {
		s := "container da imagem " + c.Config.Image
		if d := c.Config.Labels["com.docker.compose.project.working_dir"]; d != "" {
			s += ", pelo compose em " + strconv.Quote(d)
		}
		return limpo(s)
	}
	unidade := path.Base(e.Cgroup)
	if strings.HasSuffix(unidade, ".service") || strings.HasSuffix(unidade, ".socket") {
		if strings.HasPrefix(e.Cgroup, "/user.slice/") {
			return "serviço do usuário " + unidade
		}
		return "serviço " + unidade
	}
	if e.PID > 0 {
		if s := lerProc(e.PID, "cmdline"); s != "" {
			return "comando " + strconv.Quote(s) // as aspas mostram onde acaba o texto do programa
		}
	}
	return faltou(e)
}

// Regra é um comando de firewall que alguém rodou com sudo.
type Regra struct {
	Quem, Comando string
	Quando        time.Time
}

// Só campos NOME=valor antes do COMMAND: comando recusado traz um texto no meio.
// Só vale o firewall do sistema, rodado como root.
var reSudo = regexp.MustCompile(`^\s*(\S+) : (?:[A-Z]+=[^;]* ; )*USER=root ; (?:[A-Z]+=[^;]* ; )*COMMAND=/(?:usr/)?(?:local/)?s?bin/((?:ufw|firewall-cmd|ip6?tables|nft) .*)$`)

// regras lê do journal os comandos de firewall, do mais antigo ao mais novo.
func regras() []Regra {
	// _EXE barra o "logger", mas não um namespace com outro binário no lugar do sudo.
	// Por isso lerRegras confere o _UID, e o relatório diz que a fonte é o journal.
	out, err := rodar("journalctl", "-q", "--no-pager", "-o", "json", "--output-fields=MESSAGE,_UID",
		"-g", `COMMAND=\S*(ufw|firewall-cmd|ip6?tables|nft) `, "_EXE=/usr/bin/sudo", "_EXE=/usr/lib/cargo/bin/sudo")
	if err != nil {
		return nil // pela metade, poderia faltar justo o comando que fechou a porta
	}
	return lerRegras(out)
}

func lerRegras(out []byte) []Regra {
	var rs []Regra
	for linha := range bytes.Lines(out) {
		var j struct {
			MESSAGE string
			UID     string `json:"_UID"`
			Micros  string `json:"__REALTIME_TIMESTAMP"`
		}
		if json.Unmarshal(linha, &j) != nil {
			continue
		}
		m := reSudo.FindStringSubmatch(j.MESSAGE)
		us, err := strconv.ParseInt(j.Micros, 10, 64)
		uid, erroUID := strconv.Atoi(j.UID)
		// Um usuário comum só pode falar por si. Dois COMMAND= indicam texto plantado.
		if m != nil && err == nil && erroUID == nil && (uid == 0 || usuario(uid) == m[1]) && strings.Count(j.MESSAGE, "COMMAND=") == 1 {
			rs = append(rs, Regra{limpo(m[1]), limpo(m[2]), time.UnixMicro(us)})
		}
	}
	return rs
}

// liberacao diz quem liberou a porta no firewall. Vale o último comando sobre ela.
func liberacao(rs []Regra, porta int) string {
	for _, r := range slices.Backward(rs) {
		if cita, libera := analisa(r.Comando, porta); cita {
			if !libera {
				return ""
			}
			return fmt.Sprintf("segundo o journal, liberada no firewall por %s em %s: sudo %s", r.Quem, r.Quando.Format(formatoData), r.Comando)
		}
	}
	return ""
}

// analisa diz se o comando fala da porta e se a libera.
// ponytail: só portas soltas; intervalos, listas e nomes de serviço ficam de fora.
func analisa(cmd string, porta int) (cita, libera bool) {
	ts := strings.Fields(cmd)
	n := strconv.Itoa(porta)
	tem := func(ops ...string) bool {
		return slices.ContainsFunc(ts, func(t string) bool { return slices.Contains(ops, t) })
	}
	if tem("udp", "out", "OUTPUT", "-C", "--check") {
		return false, false // não é liberação de entrada TCP
	}
	for i, t := range ts {
		switch ts[0] {
		case "ufw":
			ant := ts[max(i-1, 0)]
			if (t == n || t == n+"/tcp") && slices.Contains([]string{"allow", "limit", "deny", "reject", "in", "port"}, ant) {
				return true, tem("allow", "limit") && !tem("delete")
			}
		case "firewall-cmd":
			if t == "--add-port="+n+"/tcp" || t == "--remove-port="+n+"/tcp" {
				return true, strings.HasPrefix(t, "--add")
			}
		default: // iptables e nft
			if i > 0 && t == n && (ts[i-1] == "--dport" || ts[i-1] == "dport") {
				return true, tem("ACCEPT", "accept") && !tem("-D", "--delete")
			}
		}
	}
	return false, false
}
