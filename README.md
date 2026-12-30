# Gatekeeper Hamster

O porteiro das portas da sua máquina. Você diz quais portas deveriam estar abertas, e ele mostra as que não deveriam: **quem** abriu, **quando** e **como**.

É a nova versão, em Go. A primeira, em Python, está no branch [`python`](https://github.com/MarceloAntonio/GatekeeperHamster/tree/python).

## Instalar

Precisa de Linux, Go 1.26 ou mais novo e do comando `ss` (pacote `iproute2`).

```sh
go build -trimpath -ldflags="-s -w" -o gatekeeper-hamster .
sudo install -m755 gatekeeper-hamster /usr/local/bin/
```

## Usar

| Comando | O que faz |
| --- | --- |
| `gatekeeper-hamster` | pergunta quais portas deveriam estar abertas e investiga o resto |
| `gatekeeper-hamster -p 22 80 443` | o mesmo, sem perguntar |
| `gatekeeper-hamster -p 22 -r` | só lista as portas fora da lista |
| `gatekeeper-hamster -w 22 5432` | olha só essas portas e diz quem abriu, quando e como |

As formas longas são `--ports`, `--resume` e `--who`.

Rode sem sudo. Se houver portas de outros usuários ou do sistema, ele pergunta se pode usar o sudo, e só o comando `ss` roda como root. Se você recusar, o que faltar aparece como "sem permissão".

Em scripts e no cron ele não pergunta, não anima e não usa cor. O código de saída é `0` quando está tudo certo, `1` quando há porta fora da lista e `2` quando deu erro.

## O que cada coluna quer dizer

- **Quem:** o usuário e o programa que seguram a porta, ou o container do Docker. "celo (como root)" é um programa de root iniciado na sessão do celo.
- **Quando:** a hora em que o programa ou o container começou. O Linux não guarda a hora exata em que a porta abriu; ela abriu nesse momento ou depois.
- **Como:** o container, o serviço do systemd ou o comando. Se alguém liberou a porta com `sudo ufw`, `firewall-cmd`, `iptables` ou `nft`, e isso ainda estiver no journal, aparece quem foi e o comando.

## Limites

- Só vê portas TCP, não UDP.
- Portas que só a própria máquina acessa (127.0.0.1) são ignoradas, menos com `-w`.
- "Aberta" quer dizer que há um programa esperando conexões. Um firewall ainda pode bloquear quem vem de fora.
- O nome do programa e o comando são escolhidos por quem abriu a porta. Eles aparecem entre aspas, mas podem mentir. Emojis, ideogramas e caracteres invisíveis viram `?`, para não desalinhar a tabela.
- A linha "segundo o journal, liberada no firewall" é uma pista, não uma prova: um usuário local pode forjar uma em nome dele mesmo.
- Com Docker sem root (rootless), a porta aparece também com o programa que a segura, não só com o container.
- No histórico do firewall, só reconhece portas soltas: intervalos (`20:25`) e nomes (`ufw allow ssh`) ficam de fora.

## Desenvolver

```sh
go test ./...
python ferramentas/arte.py PASTA_DAS_IMAGENS arte previa.png   # refaz os hamsters das reações
```

O hamster da abertura (`arte/abertura-*.txt`) e o letreiro (`arte/logo.txt`) vieram do `LogoAscii.py` da versão em Python.
