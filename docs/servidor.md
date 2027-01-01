# Servidor para várias máquinas

Com o Batuta em um servidor, todas as suas máquinas e o [aplicativo](aplicativo.md) veem as mesmas tarefas, decisões,
conversas e pendências. Cada máquina roda um runner, que se conecta ao servidor. Nenhuma delas precisa aceitar conexões
de fora.

O código continua em cada máquina e viaja pelo git.

Já usa o Docker Swarm? Veja [Servidor no Docker Swarm](swarm.md).

## Requisitos

- Um servidor Linux com Docker e o Compose, com uns 2 GB de memória
- Um domínio apontando para ele, com as portas 80 e 443 abertas. O certificado HTTPS é obtido sozinho.

## Instalar

No servidor:

```sh
git clone https://github.com/ricardobocchi/batuta.git && cd batuta
deploy/server/setup.sh batuta.exemplo.com   # cria deploy/server/.env com senhas aleatórias
```

Para ligar o Forgejo ou o GitHub, preencha os tokens em `deploy/server/.env`. Aqui o login do comando `gh` não é usado.

Se você já usa o Batuta em uma máquina, [traga os dados](#trazer-os-dados) agora, antes de ligar o servidor. Se não:

```sh
make server-up
make server-password    # a senha do root, mostrada só na primeira execução
```

Abra `https://batuta.exemplo.com` e entre logo. O servidor só libera o painel depois que você ativa a
[verificação em duas etapas](uso.md#verificação-em-duas-etapas).

## Trazer os dados

Interrompa os agentes. Na máquina atual:

```sh
systemctl --user stop batuta-runner batuta-server
make export    # cria batuta-mudanca-….tar
```

Esse arquivo contém as conversas e a chave que abre as **Variáveis** secretas. Copie-o por um meio seguro, como `scp`, e
apague-o depois.

No servidor:

```sh
deploy/server/import.sh batuta-mudanca-….tar
```

A importação só aceita um servidor que nunca foi ligado. Usuários, senhas e runners são os mesmos de antes.

## Conectar as máquinas

Na máquina que já tinha o runner, mude `runner/.env` e reinicie. O token continua valendo:

```sh
BATUTA_URL=https://batuta.exemplo.com
```

```sh
systemctl --user disable --now batuta-server batuta-backup.timer
systemctl --user restart batuta-runner
```

O `make install` liga o servidor local de novo. Nessas máquinas, para atualizar, use `git pull`, `npm ci` em `runner/` e
reinicie o runner.

Para outra máquina, crie um runner em **Ajustes** e siga [Runner em outra máquina](instalacao.md#runner-em-outra-máquina).

Hoje cada projeto trabalha em uma máquina só, a do runner escolhido em **Projetos**.

## Atualizar e fazer backup

```sh
git pull && make server-up
BATUTA_COMPOSE=deploy/server/compose.yml deploy/backup.sh
```

O backup do banco não inclui a chave das variáveis, que fica no volume `batuta-server_data`. Guarde uma cópia dela em
outro lugar:

```sh
docker run --rm -v batuta-server_data:/data:ro alpine cat /data/secret.key > secret.key
```

## Perdi o celular e os códigos de recuperação

No servidor:

```sh
docker compose -f deploy/server/compose.yml run --rm batuta reset-2fa root
```
