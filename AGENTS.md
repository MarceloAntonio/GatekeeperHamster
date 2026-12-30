# AGENTS.md

Instruções para agentes de IA neste repositório. A explicação do código está no [CONTRIBUTING.md](CONTRIBUTING.md); leia antes de mudar a lógica.

## O projeto

CLI em Go, só para Linux, que mostra portas TCP abertas fora de uma lista e diz quem abriu, quando e como. Um pacote `main`, com `golang.org/x/term` como única dependência direta.

## Comandos

```sh
gofmt -l .            # não deve listar nada
go vet ./...
go test -race ./...
go build -trimpath -ldflags="-s -w" -o gatekeeper-hamster .
./gatekeeper-hamster -p 22 -r | cat    # rodada rápida, sem animação nem sudo
```

Rode os quatro primeiros antes de dizer que terminou. Se mexer na tela, confira também num terminal de verdade em 80x24 e em 100x45.

## Regras

- **Idioma:** código, comentários, textos e commits em português, com acentos. Identificadores sem acento.
- **Simplicidade:** biblioteca padrão primeiro. Não crie pacotes, interfaces nem dependências sem necessidade clara.
- **Só leitura:** o programa não fecha portas, não mata processos e não muda o sistema.
- **Nunca adivinhe:** o que não foi encontrado aparece como `não encontrado`, `sem permissão` ou `sem processo (kernel?)`.
- **O branch `python` é histórico:** não mude nem junte com o `main`.
- Não faça commit, push ou release sem a pessoa pedir.

## Segurança

Considere que outro usuário da máquina controla o nome do processo, o cmdline, o cgroup em `/user.slice` e parte do journal.

- Todo texto externo passa por `limpo()` antes de ser impresso.
- Texto livre que vai ao lado de texto nosso, como o cmdline, também passa por `strconv.Quote`.
- Comandos externos rodam por `rodar()`: sem shell e com prazo. A única exceção é o `sudo -v`, que precisa do terminal.
- Só o `ss` roda com sudo, pelo caminho absoluto e depois de perguntar.
- Leitura de `/proc/PID` passa por `lerProc()`, que limita o tamanho e percebe PID reusado.
- Não use sudo de verdade em testes automáticos.

## Regressões já corrigidas

Cada linha foi uma falha real. Não desfaça a correção.

| Falha | Proteção | Teste |
| --- | --- | --- |
| `v6only` grudava no cgroup e duplicava a porta | `reCgroup` | `TestLerSS` |
| Nome do processo com `\` ou `",pid=1` escondia ou forjava o dono | `reProc` | `TestDonoCerto` |
| O systemd do usuário aparecia no lugar do programa | escolha do PID em `lerSS` | `TestDonoCerto` |
| Programa comum se passava por container | checagens em `juntarContainers` | `TestContainerForjado` |
| Cmdline gigante consumia 1,6 GB | limite em `lerProc` | `TestComandoHostil` |
| Cmdline imitava a linha de liberação | aspas em `como` | `TestComandoHostil` |
| PID reusado mostrava outro programa | `visto` e `inicio` | `TestComandoHostil` |
| Journal forjado culpava outra pessoa | `_UID` em `lerRegras` | `TestRegrasDoJournal` |
| Comando recusado pelo sudo contava como liberação | `reSudo` | `TestRegrasDoJournal` |
| Centenas de portas levavam minutos na animação | etapa única acima de 40 em `investigar` | nenhum: confira num terminal |
| Essa etapa única chamava a si mesma sem parar | variável `todas` em `investigar` | `TestPontaAPonta` |
| Caracteres invisíveis e largos desalinhavam a tabela | `limpo` | `TestLimpo` |
| Letreiro cortado no meio do "H" em 80 colunas | `meio` em `logo` | nenhum: confira num terminal |

Ao corrigir um bug, crie primeiro um teste que falhe por causa dele e acrescente uma linha aqui.

## Armadilhas

- Logo depois do `exec`, `/proc/PID/cmdline` fica vazio por um instante. Um teste que cria um processo precisa esperar.
- `visto` e `comRoot` são globais, gravadas em `verificar()`. Um teste que muda `visto` deve devolver o valor antigo.
- As variáveis de cor e de terminal só são preenchidas em `iniciarTela()`. Nos testes, a saída é texto puro.
- O letreiro e os hamsters vêm de `arte/*.txt` por `go:embed`: mudou um arquivo, recompile.
