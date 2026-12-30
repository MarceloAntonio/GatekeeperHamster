package main

import (
	"bufio"
	"fmt"
	"math"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf8"

	"golang.org/x/term"
)

type rgb [3]float64

var (
	texto  = rgb{222, 205, 200}
	fraco  = rgb{150, 128, 126}
	bom    = rgb{110, 220, 150}
	alerta = rgb{255, 190, 80}
	trilho = rgb{74, 58, 62}
	// Do rosa do nariz ao caramelo do casaco do detetive.
	degrade = []rgb{{255, 120, 165}, {255, 160, 170}, {240, 175, 130}, {205, 150, 108}}
)

var (
	nivel     int  // cores: 0 nenhuma, 1 paleta de 256, 2 truecolor
	interage  bool // há um terminal nas duas pontas
	telaMu    sync.Mutex
	telaCheia bool
	entrada   = bufio.NewReader(os.Stdin)
	girador   = []rune("⠋⠙⠹⠸⠼⠴⠦⠇")
)

func iniciarTela() {
	saida := term.IsTerminal(int(os.Stdout.Fd())) && os.Getenv("TERM") != "dumb"
	interage = saida && term.IsTerminal(int(os.Stdin.Fd()))
	if saida && os.Getenv("NO_COLOR") == "" {
		nivel = 1
		ct, t := os.Getenv("COLORTERM"), os.Getenv("TERM")
		if ct == "truecolor" || ct == "24bit" || strings.Contains(t, "kitty") || strings.Contains(t, "direct") {
			nivel = 2
		}
	}
	if !interage {
		return
	}
	c := make(chan os.Signal, 1)
	signal.Notify(c, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP, syscall.SIGQUIT)
	go func() {
		<-c
		telaMu.Lock() // fica preso: ninguém desenha depois de restaurar
		if telaCheia {
			fmt.Print("\x1b[?25h\x1b[?1049l")
		}
		os.Exit(130)
	}()
}

func abrirTela() {
	telaMu.Lock()
	defer telaMu.Unlock()
	telaCheia = true
	fmt.Print("\x1b[?1049h\x1b[?25l\x1b[2J")
}

func fecharTela() {
	telaMu.Lock()
	defer telaMu.Unlock()
	if telaCheia {
		telaCheia = false
		fmt.Print("\x1b[?25h\x1b[?1049l")
	}
}

func tamanho() (larg, alt int) {
	larg, alt, err := term.GetSize(int(os.Stdout.Fd()))
	if err != nil || larg < 1 || alt < 1 {
		return 80, 24
	}
	return larg, alt
}

// ---------------------------------------------------------------- cores

func (c rgb) fg() string {
	if nivel == 0 || c == (rgb{}) {
		return ""
	}
	if nivel == 2 {
		return fmt.Sprintf("\x1b[38;2;%.0f;%.0f;%.0fm", c[0], c[1], c[2])
	}
	q := func(x float64) int {
		if x < 48 {
			return 0
		}
		if x < 115 {
			return 1
		}
		return int((x - 35) / 40)
	}
	return fmt.Sprintf("\x1b[38;5;%dm", 16+36*q(c[0])+6*q(c[1])+q(c[2]))
}

func reset() string {
	if nivel == 0 {
		return ""
	}
	return "\x1b[0m"
}

func pinta(c rgb, s string) string { return c.fg() + s + reset() }

func forte(s string) string {
	if nivel == 0 {
		return s
	}
	return "\x1b[1m" + s + reset()
}

// mistura vai de a até b conforme f, de 0 a 1.
func mistura(a, b rgb, f float64) rgb {
	for i := range a {
		a[i] += (b[i] - a[i]) * f
	}
	return a
}

func tom(u float64) rgb {
	x := min(max(u, 0), 1) * float64(len(degrade)-1)
	i := min(int(x), len(degrade)-2)
	return mistura(degrade[i], degrade[i+1], x-float64(i))
}

// ---------------------------------------------------------------- peças

// logo devolve o maior letreiro que cabe: inteiro, em duas partes ou só o nome.
func logo(larg, alt int) []string {
	b, err := arquivos.ReadFile("arte/logo.txt")
	if err != nil {
		panic(err)
	}
	const total, meio = 95, 53 // meio: coluna onde começa "Hamster"
	ls := strings.Split(strings.TrimRight(string(b), "\n"), "\n")
	switch {
	case larg >= total+4 && alt >= len(ls):
	case larg >= meio+4 && alt >= len(ls)+6:
		for i, l := range ls[:6] {
			ls[i] = l[:meio]
			ls = append(ls, l[meio:])
		}
	default:
		return []string{pinta(tom(0), forte("GATEKEEPER HAMSTER"))}
	}
	maior := 0
	for _, l := range ls {
		maior = max(maior, len(l))
	}
	for i, l := range ls {
		var s strings.Builder
		for x, r := range l {
			s.WriteString(tom(float64(x)/float64(maior)).fg() + string(r))
		}
		ls[i] = s.String() + reset()
	}
	return ls
}

// barra tem meio caractere de precisão e um brilho que corre pela parte cheia.
func barra(larg int, f, t float64) string {
	cheio := min(max(f, 0), 1) * float64(larg)
	brilho := math.Mod(t*38, float64(larg)+24) - 12
	var s strings.Builder
	for i := range larg {
		x := float64(i)
		c, b := mistura(tom(x/float64(larg)), rgb{255, 255, 255}, 0.6*max(0, 1-math.Abs(x-brilho)/6)), "━"
		switch {
		case x+0.5 <= cheio:
		case x < cheio:
			b = "╸"
		case nivel == 0:
			b = "─"
		default:
			c = trilho
		}
		s.WriteString(c.fg() + b)
	}
	return s.String() + reset()
}

func cortar(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:max(n-1, 0)]) + "…"
	}
	return s
}

// quebrar divide em linhas de até n letras, de preferência nos espaços.
func quebrar(s string, n int) []string {
	r := []rune(s)
	if n < 1 {
		return []string{s}
	}
	var out []string
	for len(r) > n {
		corte := n
		for i := n; i > n/2; i-- {
			if r[i] == ' ' {
				corte = i
				break
			}
		}
		out = append(out, string(r[:corte]))
		r = r[corte:]
		if r[0] == ' ' {
			r = r[1:]
		}
	}
	return append(out, string(r))
}

// ---------------------------------------------------------------- animação

// Etapa é um passo do trabalho: a tela anima enquanto faz roda.
type Etapa struct {
	Titulo, Verbo string
	Min           time.Duration
	Faz           func() string // devolve o que achou
}

// animar roda as etapas em ordem. Sem terminal, só trabalha.
func animar(hamster string, etapas []Etapa) {
	if !interage {
		for _, e := range etapas {
			e.Faz()
		}
		return
	}
	var feitas []string
	t0 := time.Now()
	for i, e := range etapas {
		pronto := make(chan string, 1)
		go func() { pronto <- e.Faz() }()
		ini, achado, acabou := time.Now(), "", false
		for {
			if !acabou {
				select {
				case achado = <-pronto:
					acabou = true
				default:
				}
			}
			f := min(time.Since(ini).Seconds()/e.Min.Seconds(), 1)
			if !acabou {
				f = min(f, 0.9)
			}
			// O "achado" fica um instante na tela antes da próxima etapa.
			mostra := acabou && f > 0.7
			status := pinta(tom(0.2), string(girador[int(time.Since(t0).Milliseconds()/90)%len(girador)])) + " " + pinta(fraco, e.Verbo+"…")
			larg, alt := tamanho()
			if mostra {
				status = pinta(bom, "✓ ") + pinta(texto, cortar("achado: "+achado, larg-6))
			}
			quadro(hamster, larg, alt, []string{
				forte(cortar(e.Titulo, larg-4)),
				barra(min(larg-4, 56), (float64(i)+f)/float64(len(etapas)), time.Since(t0).Seconds()),
				status,
			}, feitas)
			if acabou && f >= 1 {
				break
			}
			time.Sleep(33 * time.Millisecond)
		}
		feitas = append(feitas, e.Titulo+": "+achado)
	}
}

// quadro redesenha a tela inteira: logo, hamster, etapa atual e as anteriores.
func quadro(hamster string, larg, alt int, etapa, feitas []string) {
	var ls []string
	desenho := []string(nil)
	if larg >= 60 {
		desenho = arte(hamster, alt-6)
	}
	if l := logo(larg, alt-len(desenho)-7); alt-len(desenho)-7 >= len(l) {
		ls = append(append(ls, l...), "")
	}
	ls = append(ls, desenho...)
	ls = append(append(ls, ""), etapa...)
	ls = append(ls, "")
	if cabem := alt - len(ls) - 2; cabem > 0 {
		for _, f := range feitas[max(len(feitas)-cabem, 0):] {
			ls = append(ls, pinta(bom, "✓ ")+pinta(fraco, cortar(f, larg-6)))
		}
	}
	var s strings.Builder
	s.WriteString("\x1b[H\x1b[K")
	for _, l := range ls[:min(len(ls), alt-1)] {
		s.WriteString("\r\n  " + l + "\x1b[K")
	}
	s.WriteString("\x1b[J")
	telaMu.Lock()
	defer telaMu.Unlock()
	if telaCheia {
		fmt.Print(s.String())
	}
}

// perguntar pede as portas permitidas até a resposta ser válida.
func perguntar() ([]int, bool) {
	larg, alt := tamanho()
	var desenho []string
	if larg >= 60 {
		desenho = arte("abertura", alt-8)
	}
	for _, l := range append(desenho, logo(larg, alt-len(desenho)-6)...) {
		fmt.Println("  " + l)
	}
	fmt.Println("\n  " + forte("Quais portas deveriam estar abertas?"))
	fmt.Println("  " + pinta(fraco, "Separe por espaço, por exemplo: 22 80 443. Se for nenhuma, aperte Enter."))
	for {
		fmt.Print("  " + pinta(tom(0), "› "))
		s, err := entrada.ReadString('\n')
		if err != nil {
			fmt.Println()
			return nil, false
		}
		ps, err := lerPortas(strings.Fields(s))
		if err == nil {
			return ps, true
		}
		fmt.Println("  " + pinta(alerta, limpo(err.Error())))
	}
}

// ---------------------------------------------------------------- relatório

// mostrarHamster imprime a reação na tela normal, deixando espaço para o resto.
func mostrarHamster(nome, frase string, resto int) {
	if interage {
		if larg, alt := tamanho(); larg >= 60 {
			fmt.Println()
			for _, l := range arte(nome, max(alt-resto-6, altPequena)) {
				fmt.Println("  " + l)
			}
		}
		fmt.Println()
	}
	fmt.Println(margem() + forte(frase))
}

func margem() string {
	if interage {
		return "  "
	}
	return ""
}

func tabela(as []Achado) {
	larg := 1 << 20 // em arquivo ou pipe, uma linha por porta
	if interage {
		larg, _ = tamanho()
	}
	titulo := Achado{Porta: "Porta", Quem: "Quem", Quando: "Quando", Como: "Como"}
	wp, wq, wd := 0, 0, 0
	for _, a := range append([]Achado{titulo}, as...) {
		wp = max(wp, utf8.RuneCountInString(a.Porta))
		wq = max(wq, utf8.RuneCountInString(a.Quem))
		wd = max(wd, utf8.RuneCountInString(a.Quando))
	}
	if interage {
		wq = min(wq, 26)
	}
	sep := pinta(trilho, " │ ")
	wc := larg - wp - wq - wd - 4 - 3*3
	if wc < 20 { // estreito demais para colunas
		for _, a := range as {
			fmt.Println("\n  " + pinta(tom(0), "Porta "+a.Porta))
			for _, s := range []string{a.Quem, a.Quando, a.Como, a.Liberacao} {
				if s == "" {
					continue
				}
				for _, l := range quebrar(s, larg-4) {
					fmt.Println("  " + pinta(texto, l))
				}
			}
		}
		fmt.Println()
		return
	}
	linha := func(a Achado, cp, c rgb) {
		q, m := quebrar(a.Quem, wq), quebrar(a.Como, wc)
		if a.Liberacao != "" && interage {
			m = append(m, quebrar(a.Liberacao, wc)...)
		} else if a.Liberacao != "" {
			m[0] += "; " + a.Liberacao
		}
		for i := range max(len(q), len(m)) {
			cel := func(ls []string, larg int) string {
				if i < len(ls) {
					return fmt.Sprintf("%-*s", larg, ls[i])
				}
				return strings.Repeat(" ", larg)
			}
			fmt.Println(margem() + pinta(cp, cel([]string{a.Porta}, wp)) + sep + pinta(c, cel(q, wq)) +
				sep + pinta(c, cel([]string{a.Quando}, wd)) + sep + pinta(c, cel(m, 0)))
		}
	}
	fmt.Println()
	linha(titulo, fraco, fraco)
	if interage {
		fmt.Println("  " + pinta(trilho, strings.Repeat("─", wp+1)+"┼"+strings.Repeat("─", wq+2)+"┼"+strings.Repeat("─", wd+2)+"┼"+strings.Repeat("─", wc+1)))
	}
	for _, a := range as {
		linha(a, tom(0), texto)
	}
	fmt.Println()
}
