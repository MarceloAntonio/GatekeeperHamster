# Gatekeeper Hamster

O porteiro das portas da sua máquina. Você diz quais portas deveriam estar abertas, e ele mostra as que não deveriam: **quem** abriu, **quando** e **como**.

![Tela de abertura com o hamster e o letreiro](docs/abertura.png)

O nmap olha a máquina de fora e diz o que está aberto. O hamster roda dentro dela e responde ao que vem depois: de quem é essa porta, desde quando e de onde ela saiu. Ele não escaneia outras máquinas.

Esta é a versão em Go. A primeira, em Python, está no branch [`python`](https://github.com/MarceloAntonio/GatekeeperHamster/tree/python).

## Instalar

Precisa de Linux, Go 1.26 ou mais novo e do comando `ss` (pacote `iproute2`).

```sh
git clone https://github.com/MarceloAntonio/GatekeeperHamster
cd GatekeeperHamster
go build -trimpath -ldflags="-s -w" -o gatekeeper-hamster .
sudo install -m755 gatekeeper-hamster /usr/local/bin/
```

Docker, systemd e `journalctl` são opcionais: se existirem, o relatório fica mais completo.

## Usar

| Comando | O que faz |
| --- | --- |
| `gatekeeper-hamster` | pergunta quais portas deveriam estar abertas e investiga o resto |
| `gatekeeper-hamster -p 22 80 443` | o mesmo, sem perguntar |
| `gatekeeper-hamster -p 22 -r` | só lista as portas fora da lista |
| `gatekeeper-hamster -w 22 5432` | olha só essas portas e diz quem abriu, quando e como |
| `gatekeeper-hamster -h` | mostra a ajuda |

As formas longas são `--ports`, `--resume`, `--who` e `--help`. As portas podem ser separadas por espaço ou vírgula. O `-w` é usado sozinho, sem `-p` nem `-r`.

Exemplo de relatório:

```
Este é o relatório da investigação do hamster.

Porta │ Quem           │ Quando         │ Como
5432  │ docker · banco │ 28/12/26 09:10 │ container da imagem postgres:17-alpine
8000  │ ana · python3  │ 30/12/26 14:02 │ comando "python3 -m http.server"

Estão na sua lista, mas não estão abertas para a rede: 443
```

### O sudo

Rode sem sudo. Sem ele, o Linux não mostra qual programa abriu a porta de outro usuário. Quando falta essa informação, o hamster pergunta se pode usar o sudo, e só o comando `ss` roda como root. Se você recusar, o que faltar aparece como "sem permissão".

### Em scripts e no cron

Sem um terminal, ele não pergunta, não anima, não usa cor e não pede sudo. Sem `-p`, toda porta aberta para a rede conta como fora da lista.

| Código de saída | Significado |
| --- | --- |
| `0` | tudo certo, ou a consulta do `-w` funcionou |
| `1` | há porta aberta fora da lista |
| `2` | erro: opção inválida ou falha ao ler as portas |

```sh
gatekeeper-hamster -p 22 443 -r > /tmp/portas.txt
[ $? -eq 1 ] && echo "Tem porta aberta que não deveria"
```

A variável `NO_COLOR` desliga as cores no terminal.

## As reações

![Os sete hamsters e quando cada um aparece](docs/reacoes.png)

## O que cada coluna quer dizer

- **Quem:** o usuário e o programa que seguram a porta, ou o container do Docker. "ana (como root)" é um programa de root iniciado na sessão da ana.
- **Quando:** a hora em que o programa ou o container começou. O Linux não guarda a hora exata em que a porta abriu; ela abriu nesse momento ou depois.
- **Como:** o container, o serviço do systemd ou o comando. Se alguém liberou a porta com `sudo ufw`, `firewall-cmd`, `iptables` ou `nft`, e isso ainda estiver no journal que o seu usuário pode ler, aparece quem foi e o comando.

| Texto | Significado |
| --- | --- |
| sem permissão | a porta é de outro usuário e o `ss` rodou sem sudo |
| sem processo (kernel?) | nem como root há um processo: o NFS, por exemplo, escuta de dentro do kernel |
| não encontrado | o processo existe, mas a informação não pôde ser lida, ou ele já terminou |
| só local | só a própria máquina consegue acessar (aparece no `-w`) |

## Como funciona

1. **Lista as portas** com `ss -tlnpe`, que pergunta direto ao kernel. Não é preciso testar 65 mil portas.
2. **Consulta o Docker** ao mesmo tempo, porque algumas portas de containers existem só como regra de firewall e o `ss` não as mostra.
3. **Compara** com a sua lista e descarta as que só a própria máquina acessa.
4. **Investiga** cada porta que sobrou:

| Pergunta | De onde vem a resposta |
| --- | --- |
| Quem | `ss`, `/proc/PID/loginuid` e Docker |
| Quando | `/proc/PID/stat`, `systemctl show` e Docker |
| Como | Docker, cgroup do systemd ou `/proc/PID/cmdline`, nesta ordem |
| Quem liberou no firewall | comandos de sudo no `journalctl` |

5. **Escolhe o hamster** e mostra o relatório.

Nada é enviado para fora, e nenhuma porta é fechada: ele só lê. Os detalhes do código estão no [CONTRIBUTING.md](CONTRIBUTING.md).

## Limites

- Só vê portas TCP, não UDP.
- Portas que só a própria máquina acessa (127.0.0.1) são ignoradas, menos com `-w`.
- "Aberta" quer dizer que há um programa esperando conexões. Um firewall ainda pode bloquear quem vem de fora.
- O nome do programa e o comando são escolhidos por quem abriu a porta. O comando aparece entre aspas, mas os dois podem mentir. Emojis, ideogramas e caracteres invisíveis viram `?`, para não desalinhar a tabela.
- A linha "segundo o journal, liberada no firewall" é uma pista, não uma prova: um usuário local pode forjar uma em nome dele mesmo.
- Com Docker sem root (rootless), a porta aparece também com o programa que a segura, não só com o container.
- No histórico do firewall, só reconhece portas soltas: intervalos (`20:25`) e nomes (`ufw allow ssh`) ficam de fora.

## Contribuir

- [CONTRIBUTING.md](CONTRIBUTING.md): como o código funciona, como mudar cada parte e o que falta fazer.
- [AGENTS.md](AGENTS.md): regras para agentes de IA que mexem no projeto.

Licença [MIT](LICENSE).
