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

### UDP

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
