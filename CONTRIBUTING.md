# Como contribuir

Este guia explica a lógica do código, como mudar cada parte e o que falta fazer. Para saber usar o programa, veja o [README](README.md).

## Começar

```sh
git clone https://github.com/MarceloAntonio/GatekeeperHamster
cd GatekeeperHamster
go test -race ./...
go build -o gatekeeper-hamster .
```

Para testar sem depender do que está aberto na sua máquina, abra uma porta em outro terminal:

```sh
python3 -m http.server 18080     # aberta para a rede
./gatekeeper-hamster -w 18080    # deve mostrar você, a hora e o comando
```

## O caminho de uma consulta

Tudo passa por `rodarHamster`, em `main.go`:

```
argumentos ──> lerArgs ──> Opcoes
                             │  sem -p nem -w, num terminal: perguntar()
                             v
   ss + docker ──> verificar ──> []Escuta      todas as portas abertas
                             │  falta algum PID: pedirSenha() e verificar(true)
                             v
                   intrusas ──> []Escuta       só as que não deveriam
                             │  -r: resumo() e acaba aqui
                             v
                 investigar ──> []Achado       quem, quando, como
                             v
         reacao + mostrarHamster + tabela      relatório e código de saída
```

Dois tipos carregam quase tudo:

- **`Escuta`** (`portas.go`) é o fato: porta, PID, usuário, cgroup e container.
- **`Achado`** (`investiga.go`) é o texto pronto para a tabela.

| Arquivo | O que tem |
| --- | --- |
| `main.go` | argumentos, sudo, ordem dos passos e códigos de saída |
| `portas.go` | leitura do `ss` e do Docker, comparação com a lista, `limpo` |
| `investiga.go` | quem, quando, como e o histórico do firewall |
| `tela.go` | cores, letreiro, barra, animação, pergunta e tabela |
| `arte.go`, `arte/` | os hamsters e a escolha da reação |
| `ferramentas/arte.py` | transforma imagens em braille; só para desenvolvimento |
| `hamster_test.go` | todos os testes |

## A lógica de cada parte

### Achar as portas (`portas.go`)

`verificar` roda `ss -tlnpeH` e o Docker ao mesmo tempo. `lerSS` transforma cada linha numa `Escuta`:

- IPv4 e IPv6 do mesmo programa viram uma só.
- Se o systemd e o serviço seguram a mesma porta, vale o serviço.
- `PID` igual a 0 quer dizer que o `ss` não pôde ver o processo.

`juntarContainers` troca o `docker-proxy` pelo container e inclui portas que o `ss` não mostra.

### Investigar (`investiga.go`)

- **`quem`:** para um programa de root, lê o `loginuid`, que guarda a pessoa que entrou na sessão mesmo depois do `sudo`.
- **`quando`:** soma a hora em que a máquina ligou com o início do processo, os dois lidos em `/proc`.
- **`como`:** para na primeira resposta: container, serviço do systemd, comando.
- **`liberacao`:** procura no journal, do mais novo ao mais antigo, um comando de firewall sobre a porta. `analisa` decide se ele fala daquela porta e se libera ou fecha.

### Desenhar (`tela.go`)

`animar` recebe uma lista de `Etapa`. Cada uma tem uma função `Faz`, que trabalha enquanto a tela é redesenhada, e uma duração mínima para dar tempo de ler. Sem terminal, `animar` só chama as funções, sem esperar.

`quadro` monta a tela inteira de uma vez e escolhe o que cabe. O desenho grande precisa de 24 linhas e o pequeno, de 14.

## Receitas

### Uma opção nova na linha de comando

1. Acrescente o campo em `Opcoes`.
2. Acrescente o `case` em `lerArgs` e recuse combinações sem sentido.
3. Use o campo em `rodarHamster`.
4. Atualize a constante `ajuda`, o README e o `TestLerArgs`.

### Uma reação nova

1. Crie `arte/NOME-g.txt` (até 57x24) e `arte/NOME-p.txt` (até 36x14). Cada arquivo tem o desenho, uma linha `---` e um mapa do mesmo tamanho com a cor de cada letra. As cores estão em `coresArte`, e `.` é a cor do texto.
2. Acrescente o caso em `reacao`.
3. Acrescente o nome e a regra em `TestReacaoEArtes`.

Para partir de uma imagem, ponha o arquivo e o recorte em `ARTES`, no `ferramentas/arte.py`, e rode o comando abaixo. Ele precisa de `numpy` e `pillow`, e refaz todos os desenhos da lista, então a pasta precisa ter todas as imagens. Elas não estão no repositório.

```sh
python ferramentas/arte.py PASTA_DAS_IMAGENS arte previa.png
```

O hamster da abertura e o letreiro (`arte/logo.txt`) vieram do `LogoAscii.py` do branch `python`.

### Uma origem nova para "como"

Acrescente um caso em `como`, na ordem de prioridade. Se faltar informação, devolva `faltou(e)` em vez de um palpite. Texto escolhido por outro usuário passa por `limpo` e, se for livre, por `strconv.Quote`.

## O que falta fazer

Em ordem de importância. O código abaixo compila e foi testado, mas **ainda não está no projeto**.

### 1. Lista salva de portas permitidas

**Por quê:** hoje é preciso repetir `-p 22 80 443` toda vez.

**Lógica:** ler `~/.config/gatekeeper-hamster/portas`, com números separados por espaço ou linha. O `-p` continua valendo mais que o arquivo. Sem arquivo, tudo segue como hoje.

```go
// lerLista lê as portas permitidas de ~/.config/gatekeeper-hamster/portas.
func lerLista() ([]int, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return nil, err
	}
	b, err := os.ReadFile(filepath.Join(dir, "gatekeeper-hamster", "portas"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil // sem lista: segue como hoje
	}
	if err != nil {
		return nil, err
	}
	return lerPortas(strings.Fields(string(b)))
}
```

Em `rodarHamster`, antes do `if interage` que chama `perguntar`:

```go
	if o.Permitidas == nil && o.Quem == nil {
		if o.Permitidas, err = lerLista(); err != nil {
			fmt.Fprintln(os.Stderr, limpo(err.Error()))
			return 2
		}
	}
```

### 2. Lembrar da última vez

**Por quê:** "a 6379 abriu desde ontem" diz mais do que uma lista completa. Também melhora o "quando", já que o hamster passa a saber em que consulta a porta apareceu.

**Lógica:** guardar em `~/.local/state/gatekeeper-hamster/` a data em que cada porta foi vista pela primeira vez, e comparar a cada consulta.

```go
// Historico diz desde quando o hamster vê cada porta aberta.
type Historico map[int]time.Time

// comparar atualiza o histórico e devolve as portas que abriram e as que fecharam.
func comparar(antes Historico, abertas []int, agora time.Time) (depois Historico, novas, fechadas []int) {
	depois = Historico{}
	for _, p := range abertas {
		desde, conhecida := antes[p]
		if !conhecida {
			desde = agora
			novas = append(novas, p)
		}
		depois[p] = desde
	}
	for p := range antes {
		if _, aberta := depois[p]; !aberta {
			fechadas = append(fechadas, p)
		}
	}
	return depois, novas, fechadas
}
```

```go
func TestComparar(t *testing.T) {
	ontem, hoje := time.Unix(1000, 0), time.Unix(2000, 0)
	depois, novas, fechadas := comparar(Historico{22: ontem, 80: ontem}, []int{22, 6379}, hoje)
	if !slices.Equal(novas, []int{6379}) || !slices.Equal(fechadas, []int{80}) {
		t.Fatalf("novas %v, fechadas %v", novas, fechadas)
	}
	if !depois[22].Equal(ontem) || !depois[6379].Equal(hoje) {
		t.Fatalf("%v", depois)
	}
}
```

**Falta decidir ou fazer:**

- Ler e gravar o `Historico` com `encoding/json`. Grave num arquivo temporário e use `os.Rename`, para uma queda no meio não estragar o histórico.
- Na primeira vez não há com o que comparar: grave e avise, em vez de dizer que tudo é novo.
- Não grave se `verificar` devolver erro ou aviso. Com o Docker fora do ar, as portas dos containers pareceriam fechadas.
- Ordene `fechadas` antes de mostrar: a ordem de um `map` muda a cada vez.
- Criar a opção `-d`/`--diff` e definir o código de saída.

### 3. Vigia com aviso

**Por quê:** ninguém lembra de rodar o programa todo dia.

**Lógica:** um timer do systemd do usuário chama `--diff`, e `notify-send` avisa quando o código de saída indicar porta nova. Depende do item 2, senão repete o mesmo aviso.

### 4. Testes no GitHub

**Lógica:** a cada push, rodar `gofmt`, `go vet` e `go test -race`. Um exemplo para `.github/workflows/testes.yml`, que ainda não foi executado:

```yaml
name: testes
on: [push, pull_request]
permissions:
  contents: read
jobs:
  go:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
      - uses: actions/setup-go@v5
        with:
          go-version-file: go.mod
      - run: test -z "$(gofmt -l .)"
      - run: go vet ./...
      - run: go test -race ./...
```

### 5. UDP

**Por quê:** é a maior lacuna: DNS, WireGuard e mDNS não aparecem.

**Lógica:** `ss -ulnpeH` tem as mesmas colunas, então `lerSS` serve. Será preciso:

- acrescentar o protocolo em `Escuta`, porque 53/tcp e 53/udp são portas diferentes, e levar isso para `numeros`, `-p` e a tabela;
- aceitar `/udp` em `juntarContainers` e em `analisa`, que hoje o ignoram de propósito.

**Cuidado:** UDP não tem estado "em escuta". Um programa que só está enviando dados também aparece, quase sempre numa porta alta e sorteada. Comece descartando a faixa de `/proc/sys/net/ipv4/ip_local_port_range`, e deixe claro no relatório que isso pode esconder um serviço nessa faixa.

### Fora do plano

- Fechar portas ou matar processos: um engano derrubaria algo importante.
- Escanear outras máquinas: o nmap já faz isso bem.

## O que ainda não foi testado

Se você tiver um destes ambientes, um teste já ajuda muito:

- Docker sem root (rootless) ou com `userland-proxy: false`
- Podman
- NFS e outros serviços que escutam de dentro do kernel
- uma máquina com comandos de `ufw` ou `firewall-cmd` no journal

## Antes de enviar

- [ ] `gofmt -l .` não lista nada
- [ ] `go vet ./...` e `go test -race ./...` passam
- [ ] a lógica nova tem um teste que falha sem ela
- [ ] texto que vem de fora passa por `limpo`
- [ ] se mexeu na tela, conferiu em 80x24 e em 100x45
- [ ] README e `ajuda` contam o que mudou

As regras de segurança e a lista de falhas já corrigidas estão no [AGENTS.md](AGENTS.md).

Abra uma issue antes de uma mudança grande. Ao relatar um problema, envie o comando, a saída e a versão do Linux, e esconda nomes, endereços e comandos que não queira tornar públicos. Os commits são em português e dizem o que mudou, como "Troca caracteres invisíveis por ? no relatório".
