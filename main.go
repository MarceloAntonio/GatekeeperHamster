// Gatekeeper Hamster é um porteiro: mostra quais portas estão abertas nesta máquina e não
// deveriam, quem abriu, quando e como.
package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"time"
)

const ajuda = `gatekeeper-hamster: o porteiro das portas da sua máquina

  gatekeeper-hamster                     pergunta quais portas deveriam estar abertas
  gatekeeper-hamster -p 22 80 443        diz quais portas deveriam estar abertas
  gatekeeper-hamster -p 22 -r            só lista as portas fora da lista, sem investigar
  gatekeeper-hamster -w 22 5432          olha só essas portas e diz quem abriu, quando e como

  -p, --ports PORTAS    portas que deveriam estar abertas
  -r, --resume          resumo, sem investigar
  -w, --who PORTAS      investiga apenas estas portas
  -h, --help            esta ajuda

Saída: 0 tudo certo, 1 há porta fora da lista, 2 erro.
Vê portas TCP. Portas que só a própria máquina acessa são ignoradas, menos com -w.`

// Opcoes é o que veio na linha de comando.
type Opcoes struct {
	Permitidas, Quem []int // nil quando a opção não foi usada
	Resumo, Ajudar   bool
}

func lerArgs(args []string) (Opcoes, error) {
	var o Opcoes
	for i := 0; i < len(args); {
		a := args[i]
		i++
		switch a {
		case "-h", "--help":
			return Opcoes{Ajudar: true}, nil
		case "-r", "--resume":
			o.Resumo = true
		case "-p", "--ports", "-w", "--who":
			ini := i
			for i < len(args) && !strings.HasPrefix(args[i], "-") {
				i++
			}
			ps, err := lerPortas(args[ini:i])
			if err != nil {
				return o, err
			}
			if len(ps) == 0 {
				return o, fmt.Errorf("faltou dizer as portas depois de %s", a)
			}
			if a == "-p" || a == "--ports" {
				o.Permitidas = append(o.Permitidas, ps...)
			} else {
				o.Quem = append(o.Quem, ps...)
			}
		default:
			return o, fmt.Errorf("não conheço %q", a)
		}
	}
	if o.Quem != nil && (o.Permitidas != nil || o.Resumo) {
		return o, errors.New("use -w sozinho, sem -p nem -r")
	}
	return o, nil
}

func lerPortas(args []string) ([]int, error) {
	var ps []int
	for _, a := range args {
		for _, s := range strings.FieldsFunc(a, func(r rune) bool { return r == ',' || r == ' ' }) {
			n, err := strconv.Atoi(s)
			if err != nil || n < 1 || n > 65535 {
				return nil, fmt.Errorf("%q não é uma porta: use números de 1 a 65535", s)
			}
			if !slices.Contains(ps, n) {
				ps = append(ps, n)
			}
		}
	}
	return ps, nil
}

func main() {
	iniciarTela()
	codigo := rodarHamster(os.Args[1:])
	fecharTela()
	os.Exit(codigo)
}

func rodarHamster(args []string) int {
	o, err := lerArgs(args)
	if err != nil {
		fmt.Fprintf(os.Stderr, "%v\n\n%s\n", err, ajuda)
		return 2
	}
	if o.Ajudar {
		fmt.Println(ajuda)
		return 0
	}
	if interage && o.Permitidas == nil && o.Quem == nil {
		ps, ok := perguntar()
		if !ok {
			return 2
		}
		o.Permitidas = ps
	}

	// alvo é o que esta consulta precisa mostrar.
	alvo := func(es []Escuta) []Escuta {
		if o.Quem != nil {
			return slices.DeleteFunc(slices.Clone(es), func(e Escuta) bool { return !slices.Contains(o.Quem, e.Porta) })
		}
		return intrusas(es, o.Permitidas)
	}

	if interage {
		abrirTela()
	}
	var todas []Escuta
	var aviso string
	animar("lupa", []Etapa{{"Farejando as portas abertas", "Procurando", 1400 * time.Millisecond, func() string {
		todas, aviso, err = verificar(false)
		return contar(len(numeros(alvo(todas))), o.Quem != nil)
	}}})
	if err != nil {
		return falhou(err)
	}
	if !o.Resumo && interage && slices.ContainsFunc(alvo(todas), func(e Escuta) bool { return e.PID == 0 && e.Cont == nil }) {
		fecharTela()
		if pedirSenha() {
			// Se o sudo falhar aqui, vale o que já foi visto sem ele.
			if es, av, err := verificar(true); err == nil {
				todas, aviso = es, av
			}
		}
		abrirTela()
	}

	defer func() {
		if aviso != "" {
			fmt.Fprintln(os.Stderr, margem()+aviso)
		}
	}()
	achadas := alvo(todas)
	if o.Resumo {
		fecharTela()
		return resumo(todas, achadas, o)
	}
	relatorio := investigar(achadas)
	fecharTela()
	if o.Quem != nil {
		return mostrarQuem(relatorio, achadas, o.Quem)
	}
	nome, frase := reacao(len(abertasNaRede(todas)), len(numeros(achadas)))
	mostrarHamster(nome, frase, len(relatorio)*2)
	if len(relatorio) > 0 {
		tabela(relatorio)
	}
	avisarFechadas(todas, o.Permitidas)
	return min(len(relatorio), 1)
}

func contar(n int, consulta bool) string {
	s := " fora da lista"
	if consulta {
		s = " em uso"
	}
	switch n {
	case 0:
		return "nenhuma porta" + s
	case 1:
		return "1 porta" + s
	}
	return strconv.Itoa(n) + " portas" + s
}

func falhou(err error) int {
	fecharTela()
	if interage {
		mostrarHamster("triste", "O hamster não conseguiu verificar as portas.", 4)
	}
	fmt.Fprintln(os.Stderr, margem()+limpo(err.Error()))
	return 2
}

func pedirSenha() bool {
	if _, err := exec.LookPath("sudo"); err != nil || os.Geteuid() == 0 {
		return false
	}
	fmt.Println("\n  " + forte("Há portas abertas por outros usuários ou pelo sistema."))
	fmt.Println("  " + pinta(fraco, "Para ver qual programa abriu, o hamster roda só o comando ss com sudo."))
	// Perguntar antes: recusar errando a senha pode bloquear a conta (faillock).
	fmt.Print("  Usar o sudo? [S/n] " + pinta(tom(0), "› "))
	r, err := entrada.ReadString('\n')
	if r = strings.ToLower(strings.TrimSpace(r)); err != nil || (r != "" && r != "s" && r != "sim") {
		return false
	}
	c := exec.Command("sudo", "-v")
	c.Stdin, c.Stdout, c.Stderr = os.Stdin, os.Stdout, os.Stderr
	// Com a trava, um Ctrl+C espera o sudo sair e devolver o terminal ao normal.
	telaMu.Lock()
	defer telaMu.Unlock()
	return c.Run() == nil
}

func investigar(es []Escuta) []Achado {
	as := make([]Achado, len(es))
	if len(es) == 0 {
		return as
	}
	// Cada passo dura o bastante para ser lido, até uns 5 segundos no total.
	passo := min(700*time.Millisecond, 5*time.Second/time.Duration(3*len(es)))
	var rs []Regra
	var etapas []Etapa
	for i, e := range es {
		a := &as[i]
		a.Porta = strconv.Itoa(e.Porta)
		if e.Local {
			a.Porta += " (só local)"
		}
		etapas = append(etapas,
			Etapa{fmt.Sprintf("Seguindo o rastro de quem abriu a %d", e.Porta), "Procurando", passo, func() string {
				a.Quem = quem(e)
				return a.Quem
			}},
			Etapa{fmt.Sprintf("Conferindo desde quando a %d está aberta", e.Porta), "Investigando", passo, func() string {
				a.Quando = quando(e)
				return a.Quando
			}},
			Etapa{fmt.Sprintf("Descobrindo como a %d foi aberta", e.Porta), "Buscando", passo, func() string {
				if i == 0 {
					rs = regras()
				}
				a.Como, a.Liberacao = como(e), liberacao(rs, e.Porta)
				return a.Como
			}})
	}
	if len(es) > 40 { // uma animação por porta levaria minutos
		todas := etapas
		etapas = []Etapa{{fmt.Sprintf("Investigando %d portas", len(es)), "Investigando", 2 * time.Second, func() string {
			for _, e := range todas {
				e.Faz()
			}
			return "relatório pronto"
		}}}
	}
	animar("caderno", etapas)
	return as
}

func abertasNaRede(es []Escuta) []int { return numeros(intrusas(es, nil)) }

func resumo(todas, fora []Escuta, o Opcoes) int {
	ns := numeros(fora)
	nome, frase := reacao(len(abertasNaRede(todas)), len(ns))
	if nome == "detetive" {
		frase = "Portas abertas fora da lista:"
	}
	mostrarHamster(nome, frase, len(ns))
	for _, n := range ns {
		fmt.Println(margem() + pinta(tom(0), strconv.Itoa(n)))
	}
	avisarFechadas(todas, o.Permitidas)
	return min(len(ns), 1)
}

// mostrarQuem responde ao -w, inclusive sobre as portas que estão fechadas.
func mostrarQuem(as []Achado, es []Escuta, pedidas []int) int {
	nome, frase := "lupa", "Nenhuma dessas portas está aberta."
	if len(as) > 0 {
		nome, frase = "malicioso", "O hamster já sabe quem foi."
	}
	for _, p := range pedidas {
		if !slices.Contains(numeros(es), p) {
			as = append(as, Achado{Porta: strconv.Itoa(p), Quem: "fechada", Quando: "-", Como: "-"})
		}
	}
	mostrarHamster(nome, frase, len(as)*2)
	tabela(as)
	return 0
}

func avisarFechadas(todas []Escuta, permitidas []int) {
	abertas := abertasNaRede(todas)
	var fechadas []string
	for _, p := range permitidas {
		if !slices.Contains(abertas, p) {
			fechadas = append(fechadas, strconv.Itoa(p))
		}
	}
	if len(fechadas) > 0 {
		fmt.Println(margem() + pinta(alerta, "Estão na sua lista, mas não estão abertas para a rede: "+strings.Join(fechadas, ", ")))
	}
}
