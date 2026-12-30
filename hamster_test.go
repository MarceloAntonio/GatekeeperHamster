package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

const ssExemplo = `LISTEN 0 128  0.0.0.0:22  0.0.0.0:* users:(("sshd",pid=812,fd=3),("systemd",pid=1,fd=99)) ino:1 sk:1 cgroup:/system.slice/sshd.service <->
LISTEN 0 128  [::]:22     [::]:*    users:(("sshd",pid=812,fd=4),("systemd",pid=1,fd=98)) ino:2 sk:2 cgroup:/system.slice/sshd.service v6only:1 <->
LISTEN 0 511  127.0.0.1:38881 0.0.0.0:* users:(("codium",pid=85,fd=55)) uid:1000 ino:3 sk:3 cgroup:/user.slice/x.scope <->
LISTEN 0 511  [::ffff:127.0.0.1]:631 *:* ino:4 sk:4 <->
LISTEN 0 511  127.0.0.53%lo:53 0.0.0.0:* uid:978 ino:5 sk:5 <->
LISTEN 0 511  *:8080 *:* users:(("a b uid:0 (x",pid=90,fd=5)) uid:1000 ino:6 sk:6 cgroup:/user.slice/y.scope <->
LISTEN 0 32   192.168.122.1:53 0.0.0.0:* ino:7 sk:7 cgroup:/system.slice/libvirtd.service <->
`

func TestLerSS(t *testing.T) {
	es, err := lerSS(ssExemplo)
	if err != nil {
		t.Fatal(err)
	}
	quero := []Escuta{
		{Porta: 22, PID: 812, Prog: "sshd", Cgroup: "/system.slice/sshd.service"},
		{Porta: 38881, Local: true, PID: 85, Prog: "codium", UID: 1000, Cgroup: "/user.slice/x.scope"},
		{Porta: 631, Local: true},
		{Porta: 53, Local: true, UID: 978},
		{Porta: 8080, PID: 90, Prog: "a b uid:0 (x", UID: 1000, Cgroup: "/user.slice/y.scope"},
		{Porta: 53, Cgroup: "/system.slice/libvirtd.service"},
	}
	if !reflect.DeepEqual(es, quero) {
		t.Fatalf("veio  %+v\nquero %+v", es, quero)
	}
	if got := numeros(intrusas(es, []int{22, 443})); !slices.Equal(got, []int{53, 8080}) {
		t.Fatalf("intrusas: %v", got)
	}
	if _, err := lerSS("lixo que não é do ss\n"); err == nil {
		t.Fatal("aceitou lixo")
	}
}

// Nomes que tentam esconder o processo, e o systemd do usuário com PID menor.
func TestDonoCerto(t *testing.T) {
	for users, quero := range map[string]string{
		`("sshd\\",pid=7,fd=3)`:                        `sshd\\`,
		`("x? uid:0 \\",pid=7,fd=3)`:                   `x? uid:0 \\`,
		`("meuapp",pid=7,fd=3),("systemd",pid=5,fd=9)`: "meuapp",
		`("systemd",pid=5,fd=9),("meuapp",pid=7,fd=3)`: "meuapp",
		`("x",pid=1,fd=3)",pid=7,fd=3)`:                `x",pid=1,fd=3)`,
	} {
		es, err := lerSS("LISTEN 0 1 *:9 *:* users:(" + users + ") uid:1000 ino:1 <->\n")
		if err != nil || es[0].PID != 7 || es[0].Prog != quero || es[0].UID != 1000 {
			t.Errorf("%s: %+v %v", users, es, err)
		}
	}
}

func TestJuntarContainers(t *testing.T) {
	c := Container{ID: "abc123", Name: "/cache"}
	c.NetworkSettings.Ports = map[string][]struct{ HostIp, HostPort string }{
		"6379/tcp": {{"0.0.0.0", "6379"}, {"::", "6379"}},
		"53/udp":   {{"0.0.0.0", "53"}},
		"80/tcp":   {{"127.0.0.1", "8000"}},
		"99/tcp":   nil,
	}
	es := juntarContainers([]Escuta{
		{Porta: 6379, PID: 5, Prog: "docker-proxy"},
		{Porta: 9000, Cgroup: "/system.slice/docker-abc123.scope"},
		{Porta: 22, Prog: "sshd"},
	}, []Container{c})
	if len(es) != 4 || es[0].Cont != nil || es[1].Porta != 6379 || es[1].Cont == nil ||
		es[1].Cont.Name != "cache" || !es[2].Local || es[3].Cont == nil {
		t.Fatalf("%+v", es)
	}
}

func TestLerArgs(t *testing.T) {
	bons := map[string]Opcoes{
		"":                  {},
		"-r":                {Resumo: true},
		"-p 22 323 1234":    {Permitidas: []int{22, 323, 1234}},
		"--ports 22,80 -r":  {Permitidas: []int{22, 80}, Resumo: true},
		"-w 22 100 400":     {Quem: []int{22, 100, 400}},
		"--resume -p 22 22": {Permitidas: []int{22}, Resumo: true},
		"-p 22 --help":      {Ajudar: true},
	}
	for s, quero := range bons {
		if o, err := lerArgs(strings.Fields(s)); err != nil || !reflect.DeepEqual(o, quero) {
			t.Errorf("%q: %+v %v", s, o, err)
		}
	}
	for _, s := range []string{"-p", "-p 0", "-p 65536", "-p abc", "-w", "-w 22 -r", "-w 22 -p 80", "22", "-x", "-p -5"} {
		if _, err := lerArgs(strings.Fields(s)); err == nil {
			t.Errorf("%q deveria dar erro", s)
		}
	}
}

func TestAnalisaFirewall(t *testing.T) {
	for _, c := range []struct {
		cmd          string
		cita, libera bool
	}{
		{"ufw allow 22", true, true},
		{"ufw allow 22/tcp", true, true},
		{"ufw limit in 22", true, true},
		{"ufw allow from 10.0.0.22 to any port 22", true, true},
		{"ufw delete allow 22", true, false},
		{"ufw deny 22", true, false},
		{"ufw allow 2222", false, false},
		{"ufw allow out to any port 22", false, false},
		{"ufw allow proto udp to any port 22", false, false},
		{"iptables -A INPUT -p udp --dport 22 -j ACCEPT", false, false},
		{"iptables -A OUTPUT -p tcp --dport 22 -j ACCEPT", false, false},
		{"iptables -C INPUT -p tcp --dport 22 -j ACCEPT", false, false},
		{"ufw allow 22/udp", false, false},
		{"ufw insert 22 allow 80", false, false},
		{"firewall-cmd --permanent --add-port=22/tcp", true, true},
		{"firewall-cmd --remove-port=22/tcp", true, false},
		{"iptables -A INPUT -p tcp --dport 22 -j ACCEPT", true, true},
		{"iptables -D INPUT -p tcp --dport 22 -j ACCEPT", true, false},
		{"iptables -A INPUT -p tcp --dport 22 -j DROP", true, false},
		{"nft add rule inet f input tcp dport 22 accept", true, true},
	} {
		if cita, libera := analisa(c.cmd, 22); cita != c.cita || libera != c.libera {
			t.Errorf("%q: cita=%v libera=%v", c.cmd, cita, libera)
		}
	}
}

func TestRegrasDoJournal(t *testing.T) {
	log := `{"_UID":"0","__REALTIME_TIMESTAMP":"1798000000000000","MESSAGE":"    joao : TTY=pts/2 ; PWD=/home/joao ; USER=root ; COMMAND=/usr/bin/ufw allow 22"}
{"_UID":"0","__REALTIME_TIMESTAMP":"1798000001000000","MESSAGE":"joao : USER=root ; COMMAND=/usr/bin/ufw allow 80"}
{"_UID":"0","__REALTIME_TIMESTAMP":"1798000002000000","MESSAGE":"joao : USER=root ; COMMAND=/usr/bin/ufw delete allow 80"}
{"_UID":"0","__REALTIME_TIMESTAMP":"1798000003000000","MESSAGE":[27,91]}
{"_UID":"0","__REALTIME_TIMESTAMP":"1798000004000000","MESSAGE":"joao : USER=root ; COMMAND=/usr/bin/vim ufw allow 443"}
{"_UID":"0","__REALTIME_TIMESTAMP":"1798000005000000","MESSAGE":"eve : command not allowed ; TTY=pts/1 ; PWD=/ ; USER=root ; COMMAND=/usr/bin/ufw allow 443"}
{"_UID":"0","__REALTIME_TIMESTAMP":"1798000006000000","MESSAGE":"eve : 3 incorrect password attempts ; TTY=pts/1 ; COMMAND=/usr/bin/ufw allow 443"}
{"_UID":"0","__REALTIME_TIMESTAMP":"1798000007000000","MESSAGE":"eve : TTY=pts/1 ; COMMAND=/usr/bin/echo COMMAND=ufw allow 443"}
{"_UID":"4000000","__REALTIME_TIMESTAMP":"1798000008000000","MESSAGE":"joao : USER=root ; COMMAND=/usr/bin/ufw allow 443"}
{"__REALTIME_TIMESTAMP":"1798000008000000","MESSAGE":"joao : USER=root ; COMMAND=/usr/bin/ufw allow 443"}
{"_UID":"0","__REALTIME_TIMESTAMP":"1798000009000000","MESSAGE":"eve : USER=bob ; COMMAND=/usr/bin/ufw allow 443"}
{"_UID":"0","__REALTIME_TIMESTAMP":"1798000009000000","MESSAGE":"eve : USER=root ; COMMAND=/home/eve/ufw allow 443"}
{"_UID":"0","__REALTIME_TIMESTAMP":"1798000009000000","MESSAGE":"eve : PWD=/x ; USER=root ; COMMAND=/usr/bin/ufw allow 443 ; USER=root ; COMMAND=/usr/bin/ls"}
`
	rs := lerRegras([]byte(log))
	if len(rs) != 3 {
		t.Fatalf("%+v", rs)
	}
	if s := liberacao(rs, 22); !strings.HasPrefix(s, "segundo o journal, liberada no firewall por joao em ") || !strings.HasSuffix(s, "sudo ufw allow 22") {
		t.Errorf("22: %q", s)
	}
	if s := liberacao(rs, 80); s != "" {
		t.Errorf("80 foi removida depois: %q", s)
	}
}

func TestLerInicio(t *testing.T) {
	stat := "90 (a ) b) S 1 90 90 0 -1 4194304 1 0 0 0 0 0 0 0 20 0 1 0 12345 0 0"
	if got := lerInicio([]byte(stat), []byte("cpu 1\nbtime 1000\nprocesses 5\n")); !got.Equal(time.Unix(1123, 0)) {
		t.Fatal(got)
	}
	if !lerInicio([]byte("x"), nil).IsZero() || !lerInicio([]byte(stat), []byte("\nbtime ")).IsZero() {
		t.Fatal("entrada inválida deveria dar zero")
	}
}

func TestLimpo(t *testing.T) {
	if s := limpo("oi\x1b[2J\n\u202eção"); strings.ContainsAny(s, "\x1b\n\u202e") || !strings.HasSuffix(s, "ção") {
		t.Fatalf("%q", s)
	}
	// Invisíveis, combinantes, largos, da direita para a esquerda e a borda da tabela.
	for _, r := range "\u034f\u0301\u115f\u3164\uffa0\u2800\ufe0f\U000e0100漢🐹א│" {
		if s := limpo(string(r)); s != "?" {
			t.Errorf("%U virou %q", r, s)
		}
	}
	if s := limpo("ação Ωж"); s != "ação Ωж" {
		t.Errorf("estragou os acentos: %q", s)
	}
}

func TestReacaoEArtes(t *testing.T) {
	for _, c := range []struct {
		abertas, fora int
		nome          string
	}{{0, 0, "lingua"}, {2, 0, "rindo"}, {3, 1, "detetive"}, {4, 4, "detetive"}, {5, 5, "triste"}} {
		if n, _ := reacao(c.abertas, c.fora); n != c.nome {
			t.Errorf("%+v: %s", c, n)
		}
	}
	for _, n := range []string{"lupa", "caderno", "detetive", "triste", "rindo", "lingua", "malicioso", "abertura"} {
		for _, alt := range []int{altPequena, altGrande} {
			if a := arte(n, alt); len(a) == 0 || len(a) > alt {
				t.Errorf("%s em %d linhas: %d", n, alt, len(a))
			}
		}
	}
}

func TestQuebrar(t *testing.T) {
	for _, l := range quebrar(strings.Repeat("palavra ", 20)+strings.Repeat("ç", 50), 12) {
		if n := len([]rune(l)); n > 12 {
			t.Errorf("%q tem %d", l, n)
		}
	}
}

// Troca ss, docker e journalctl por scripts e roda o programa inteiro.
func TestPontaAPonta(t *testing.T) {
	dir := t.TempDir()
	falso := func(nome, corpo string) {
		if err := os.WriteFile(filepath.Join(dir, nome), []byte("#!/bin/sh\n"+corpo), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir+":/usr/bin:/bin")
	falso("journalctl", "exit 1\n")
	falso("docker", "echo unix:///x\n[ $1 = ps ] && exit 1\n[ $1 = context ]\n")
	falso("ss", "echo 'LISTEN 0 1 0.0.0.0:22 0.0.0.0:* ino:1 sk:1 <->'\n")
	for args, quero := range map[string]int{"22": 0, "80": 1} {
		for _, extra := range [][]string{nil, {"-r"}} {
			if c := rodarHamster(append([]string{"-p", args}, extra...)); c != quero {
				t.Errorf("-p %s %v: saiu %d, quero %d", args, extra, c, quero)
			}
		}
	}
	if c := rodarHamster([]string{"-w", "22", "81"}); c != 0 {
		t.Errorf("-w: %d", c)
	}
	falso("ss", "for p in $(seq 100 160); do echo \"LISTEN 0 1 0.0.0.0:$p 0.0.0.0:* ino:1 sk:1 <->\"; done\n")
	if c := rodarHamster([]string{"-p", "22"}); c != 1 {
		t.Errorf("61 portas: saiu %d, quero 1", c)
	}
	falso("ss", "exit 3\n")
	if c := rodarHamster([]string{"-p", "22"}); c != 2 {
		t.Errorf("ss falhou: saiu %d, quero 2", c)
	}
}

func TestLogoCabe(t *testing.T) {
	for _, c := range []struct{ larg, alt, linhas int }{{99, 8, 8}, {98, 14, 14}, {80, 13, 1}, {40, 50, 1}} {
		ls := logo(c.larg, c.alt)
		if len(ls) != c.linhas {
			t.Errorf("%+v: %d linhas", c, len(ls))
		}
		for _, l := range ls { // sem terminal não há cor: o tamanho é o da tela
			if len(l) > c.larg-4 {
				t.Errorf("%+v: linha com %d", c, len(l))
			}
		}
	}
}

// Outro usuário não pode se passar por um container.
func TestContainerForjado(t *testing.T) {
	c := Container{ID: "abc123", Name: "/web"}
	c.NetworkSettings.Ports = map[string][]struct{ HostIp, HostPort string }{"80/tcp": {{"192.168.0.5", "8080"}}}
	es := juntarContainers([]Escuta{
		{Porta: 8080, PID: 5, UID: 1000, Prog: "docker-proxy"},
		{Porta: 8080, PID: 6, UID: 1000, Prog: "x", Cgroup: "/user.slice/u/docker.service"},
		{Porta: 9000, PID: 7, UID: 1000, Cgroup: "/user.slice/u/docker-abc123.scope"},
	}, []Container{c})
	if len(es) != 4 || es[3].Cont != nil {
		t.Fatalf("%+v", es)
	}
}

// Um comando com espaços e aspas não imita a linha de liberação, nem um gigante enche a memória.
func TestComandoHostil(t *testing.T) {
	c := exec.Command("sleep", "30")
	c.Args[0] = `sleep"` + strings.Repeat(" ", 90) + "liberada por celo"
	c.Args = append([]string{c.Args[0], "30"}, strings.Fields(strings.Repeat("0 ", 9000))...)
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { c.Process.Kill(); c.Wait() }()
	defer func(v time.Time) { visto = v }(visto)
	e := Escuta{PID: c.Process.Pid}
	visto = time.Now().Add(time.Minute)
	// Logo depois do exec, o Linux ainda mostra o cmdline vazio.
	for range 100 {
		if como(e) != naoAchei {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if s := como(e); !strings.HasPrefix(s, `comando "sleep\" liberada por celo 30`) || len(s) > 4200 {
		t.Errorf("%d letras: %.80q", len(s), s)
	}
	visto = time.Now().Add(-time.Hour) // o processo nasceu depois da consulta
	if s := como(e) + quando(e); s != naoAchei+naoAchei {
		t.Errorf("PID reusado: %.80q", s)
	}
}
