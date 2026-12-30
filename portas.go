package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
)

// Escuta é um programa esperando conexões numa porta TCP.
type Escuta struct {
	Porta  int
	Local  bool // só aceita conexões da própria máquina
	PID    int  // 0 quando falta permissão para ver o processo
	Prog   string
	UID    int
	Cgroup string
	Cont   *Container
}

// Container guarda o que interessa da saída do docker inspect.
type Container struct {
	ID     string
	Name   string
	State  struct{ StartedAt time.Time }
	Config struct {
		Image  string
		Labels map[string]string
	}
	NetworkSettings struct {
		Ports map[string][]struct{ HostIp, HostPort string }
	}
}

// rodar executa um comando sem shell, com prazo e saída em inglês.
func rodar(nome string, args ...string) ([]byte, error) {
	ctx, cancela := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancela()
	c := exec.CommandContext(ctx, nome, args...)
	c.Env = append(c.Environ(), "LC_ALL=C")
	c.WaitDelay = time.Second
	out, err := c.Output()
	var saida *exec.ExitError
	if errors.As(err, &saida) && len(saida.Stderr) > 0 {
		err = errors.New(limpo(strings.TrimSpace(string(saida.Stderr))))
	}
	return out, err
}

// comRoot diz que o ss já rodou como root: o que faltar não é por permissão.
var comRoot = os.Geteuid() == 0

// visto é a hora da última consulta ao ss que deu certo.
var visto time.Time

// verificar lista as portas TCP em escuta. Só o ss roda com sudo, quando pedido.
// O aviso diz se as portas de containers podem estar faltando.
func verificar(sudo bool) (es []Escuta, aviso string, err error) {
	cmd := []string{"ss", "-tlnpeH"}
	if sudo {
		// Caminho fixo: um ss falso no PATH do usuário rodaria como root.
		for _, cmd[0] = range []string{"/usr/bin/ss", "/usr/sbin/ss", "/sbin/ss"} {
			if _, err := os.Stat(cmd[0]); err == nil {
				break
			}
		}
		cmd = append([]string{"sudo", "-n"}, cmd...)
	}
	antes := time.Now()
	var cs []Container
	var erroDocker error
	var wg sync.WaitGroup
	wg.Go(func() { cs, erroDocker = containers() })
	out, err := rodar(cmd[0], cmd[1:]...)
	wg.Wait()
	if err != nil {
		return nil, "", fmt.Errorf("não consegui listar as portas com o ss: %w", err)
	}
	if es, err = lerSS(string(out)); err != nil {
		return nil, "", err
	}
	comRoot, visto = comRoot || sudo, antes
	if erroDocker != nil {
		aviso = "Não consegui consultar o Docker, então portas de containers podem faltar: " + limpo(erroDocker.Error())
	}
	return juntarContainers(es, cs), aviso, nil
}

var (
	// O fim da expressão impede um nome como x",pid=1,fd=3) de forjar o PID.
	reProc   = regexp.MustCompile(`"(.*?)",pid=(\d+),fd=\d+\)(?:,\(|\)\s)`)
	reUID    = regexp.MustCompile(` uid:(\d+)`)
	reCgroup = regexp.MustCompile(` cgroup:(/.*?)(?: v6only:\d| <->|\s*$)`)
)

func lerSS(saida string) ([]Escuta, error) {
	var es []Escuta
	for linha := range strings.Lines(saida) {
		campos := strings.Fields(linha)
		if len(campos) == 0 {
			continue
		}
		if len(campos) < 5 {
			return nil, fmt.Errorf("não entendi esta linha do ss: %q", linha)
		}
		i := strings.LastIndexByte(campos[3], ':')
		porta, err := strconv.Atoi(campos[3][i+1:])
		if i < 0 || err != nil {
			return nil, fmt.Errorf("não entendi este endereço do ss: %q", campos[3])
		}
		e := Escuta{Porta: porta, Local: ehLocal(campos[3][:i])}
		// O systemd pode segurar o socket junto com o serviço: prefira o serviço.
		// Entre os outros, o menor PID costuma ser o processo principal.
		for _, m := range reProc.FindAllStringSubmatch(linha, -1) {
			pid, _ := strconv.Atoi(m[2])
			if e.PID == 0 || e.Prog == "systemd" || (m[1] != "systemd" && pid < e.PID) {
				e.PID, e.Prog = pid, limpo(m[1])
			}
		}
		// O nome do processo é texto livre: apague-o antes de ler os outros campos.
		resto := reProc.ReplaceAllString(linha, " ")
		if m := reUID.FindStringSubmatch(resto); m != nil {
			e.UID, _ = strconv.Atoi(m[1]) // o ss omite o uid quando é root
		}
		if m := reCgroup.FindStringSubmatch(resto); m != nil {
			e.Cgroup = limpo(m[1])
		}
		if !slices.Contains(es, e) { // IPv4 e IPv6 do mesmo programa
			es = append(es, e)
		}
	}
	return es, nil
}

func ehLocal(end string) bool {
	end, _, _ = strings.Cut(strings.Trim(end, "[]"), "%")
	ip, err := netip.ParseAddr(end)
	return err == nil && ip.Unmap().IsLoopback()
}

// containers devolve os containers ativos nesta máquina, se houver Docker.
func containers() ([]Container, error) {
	if _, err := exec.LookPath("docker"); err != nil {
		return nil, nil
	}
	// DOCKER_HOST ou um contexto podem apontar para o Docker de outra máquina.
	host, err := rodar("docker", "context", "inspect", "-f", "{{.Endpoints.docker.Host}}")
	if err != nil {
		return nil, err
	}
	if !strings.HasPrefix(string(host), "unix://") {
		return nil, errors.New("ele está configurado para outra máquina")
	}
	ids, err := rodar("docker", "ps", "-q", "--no-trunc")
	if err != nil || len(strings.Fields(string(ids))) == 0 {
		return nil, err
	}
	// Um container que sumiu no meio dá erro, mas os outros ainda saem.
	out, erro := rodar("docker", append([]string{"inspect", "--type", "container"}, strings.Fields(string(ids))...)...)
	var cs []Container
	if err := json.Unmarshal(out, &cs); err != nil {
		return nil, err
	}
	return cs, erro
}

// juntarContainers troca o docker-proxy pelo container que publicou a porta e
// inclui as portas publicadas só por regra de firewall, que o ss não mostra.
func juntarContainers(es []Escuta, cs []Container) []Escuta {
	for i := range cs {
		c := &cs[i]
		c.Name = strings.TrimPrefix(c.Name, "/")
		for j := range es {
			if c.ID != "" && strings.Contains(es[j].Cgroup, c.ID) && // network_mode: host
				!strings.HasPrefix(es[j].Cgroup, "/user.slice/") { // o usuário escolhe os nomes ali
				es[j].Cont = c
			}
		}
		for interna, bs := range c.NetworkSettings.Ports {
			if !strings.HasSuffix(interna, "/tcp") {
				continue
			}
			for _, b := range bs {
				porta, err := strconv.Atoi(b.HostPort)
				if err != nil {
					continue
				}
				nova := Escuta{Porta: porta, Local: ehLocal(b.HostIp), Cont: c}
				es = slices.DeleteFunc(es, func(e Escuta) bool {
					return e.Porta == porta && e.Local == nova.Local && (e.Cont == c ||
						(e.UID == 0 && e.Prog == "docker-proxy") || e.Cgroup == "/system.slice/docker.service")
				})
				es = append(es, nova)
			}
		}
	}
	slices.SortStableFunc(es, func(a, b Escuta) int { return a.Porta - b.Porta })
	return es
}

// intrusas devolve o que está aberto para a rede e não foi permitido.
func intrusas(es []Escuta, permitidas []int) []Escuta {
	var fora []Escuta
	for _, e := range es {
		if !e.Local && !slices.Contains(permitidas, e.Porta) {
			fora = append(fora, e)
		}
	}
	return fora
}

// numeros devolve as portas sem repetição, em ordem.
func numeros(es []Escuta) []int {
	var ns []int
	for _, e := range es {
		ns = append(ns, e.Porta)
	}
	slices.Sort(ns)
	return slices.Compact(ns)
}

// limpo tira caracteres de controle: nome de processo é texto que qualquer
// programa escolhe, e poderia mandar comandos para o seu terminal. Também troca
// por "?" o que é invisível, largo ou escrito da direita para a esquerda, que
// desalinharia a tabela: depois do cirílico (U+052F), nada passa.
func limpo(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case !unicode.IsPrint(r):
			return ' '
		case r > 0x52F || unicode.IsMark(r):
			return '?'
		}
		return r
	}, s)
}
