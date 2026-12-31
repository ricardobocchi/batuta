# Instalação

O sistema tem três partes:

| Parte | O que faz | Onde roda |
|---|---|---|
| Servidor | Painel, regras e integração com o git | Uma máquina, em Go |
| MySQL | Guarda tudo | Docker, na mesma máquina |
| Runner | Executa os agentes de IA | Na máquina em que está o código |

O caso comum é tudo na mesma máquina, e é o que este guia mostra primeiro.

- [Requisitos](#requisitos)
- [Instalar](#instalar)
- [Primeiro acesso](#primeiro-acesso)
- [Conectar o runner](#conectar-o-runner)
- [Ligar o Forgejo e o GitHub](#ligar-o-forgejo-e-o-github)
- [Usar a API do Claude em vez da conta](#usar-a-api-do-claude-em-vez-da-conta)
- [Serviços, atualização e remoção](#serviços-atualização-e-remoção)
- [Backup e restauração](#backup-e-restauração)
- [Todas as configurações](#todas-as-configurações)
- [Problemas comuns](#problemas-comuns)

## Requisitos

- Linux com systemd. Sem systemd, dá para [rodar pelo terminal](#rodar-pelo-terminal).
- Docker com o plugin Compose
- Go 1.26 e Node 20.19 ou mais novo
- Git 2.30 ou mais novo
- Claude Code com login feito: rode `claude` e depois `/login`

Para usar o Forgejo ou o GitHub, o git desta máquina precisa conseguir fazer `git push` nos seus repositórios.

## Instalar

1. Crie o arquivo de configuração:

   ```sh
   cp .env.example .env
   chmod 600 .env
   ```

2. No `.env`, troque as duas senhas do MySQL. A de `MYSQL_PASSWORD` se repete dentro de `IAPM_DSN`. Use só letras e
   números, porque símbolos podem quebrar o `IAPM_DSN`. Para gerar uma: `openssl rand -hex 24`.

3. Suba o banco, compile e instale os serviços:

   ```sh
   docker compose up -d
   (cd web && npm ci) && (cd runner && npm ci)
   make install
   ```

   O `make install` não pede `sudo`. Ele cria serviços do seu usuário que começam junto com a sua sessão.

4. Confira se o painel responde em http://127.0.0.1:8090.

## Primeiro acesso

Na primeira execução, o servidor cria o usuário `root` e registra a senha uma única vez:

```sh
journalctl --user -u iapm-server | grep Senha
```

Entre no painel e troque a senha em **Ajustes**, já que ela fica no registro do sistema.

Guarde a senha nova: não há recuperação de senha pela tela.

## Conectar o runner

1. No painel, em **Ajustes**, crie um runner com o nome da máquina. O token aparece uma única vez.
2. Crie a configuração dele:

   ```sh
   cp runner/.env.example runner/.env
   chmod 600 runner/.env
   ```

3. Em `runner/.env`, preencha:

   ```ini
   IAPM_RUNNER_TOKEN=o-token-copiado
   IAPM_ROOTS=/home/voce/projetos:/home/voce/clientes
   ```

   `IAPM_ROOTS` são os únicos diretórios em que um agente pode começar. Use caminhos completos, separados por `:`.
   O caminho não aceita `~`.

4. Inicie:

   ```sh
   systemctl --user start iapm-runner
   ```

Em **Ajustes**, o runner deve aparecer como **Conectado**. Siga para o [guia de uso](uso.md).

### Runner em outra máquina

Copie a pasta `runner/` para lá, rode `npm ci` e aponte `IAPM_URL` para o servidor. Por padrão, o servidor só atende na
própria máquina. Alcance-o por uma VPN ou por um túnel SSH, por exemplo:

```sh
ssh -N -L 8090:127.0.0.1:8090 voce@servidor
```

Não exponha a porta na internet sem HTTPS. Veja [Segurança](uso.md#segurança).

## Ligar o Forgejo e o GitHub

Configure um ou os dois no `.env` e reinicie com `systemctl --user restart iapm-server`.

### Forgejo

```ini
IAPM_FORGEJO_URL=https://git.exemplo.com.br
IAPM_FORGEJO_TOKEN_FILE=~/.config/iapm/forgejo-token
```

Crie o token no Forgejo, em **Configurações > Aplicativos**. As permissões dependem do que você vai usar:

| Uso | Permissão |
|---|---|
| Issues, PRs e envio de alterações | `write:repository` e `write:issue` |
| Criar repositórios em uma organização, pelo assistente | mais `write:organization` |
| Criar repositórios na sua conta, pelo assistente | mais `write:user` |

`IAPM_FORGEJO_TOKEN` aceita o token direto, no lugar do arquivo.

### GitHub

O mais simples é usar o login do comando `gh`:

```sh
gh auth login
```

```ini
IAPM_GITHUB_CLI=1
```

Se preferir um token próprio, defina `IAPM_GITHUB_TOKEN` ou `IAPM_GITHUB_TOKEN_FILE`.

### Como cada parte acessa o git

- O **servidor** usa os tokens acima para ler issues, abrir PRs e criar repositórios.
- O **runner** usa o git da máquina, com as suas chaves SSH ou credenciais, para clonar e fazer push.

Os tokens nunca vão para o runner nem para os agentes.

## Usar a API do Claude em vez da conta

O perfil **Claude (minha conta)** usa o login do Claude Code e consome os limites do seu plano. Para ter também o perfil
**Claude (API)**, cobrado por uso, preencha em `runner/.env` e reinicie o runner:

```ini
IAPM_ANTHROPIC_API_KEY=sua-chave
```

Os dois ficam disponíveis e você escolhe em cada conversa. O sistema nunca troca de um para o outro sozinho. O perfil da
conta é só para o seu uso: as regras da Anthropic não permitem atender outras pessoas com ele.

## Serviços, atualização e remoção

| Serviço | O que faz |
|---|---|
| `iapm-server` | Servidor. Volta sozinho se cair. |
| `iapm-runner` | Runner. Só começa quando `runner/.env` existe. |
| `iapm-backup.timer` | Backup diário do banco. |

```sh
systemctl --user status iapm-server iapm-runner   # situação
journalctl --user -u iapm-runner -f               # acompanhar os registros
systemctl --user restart iapm-server              # reiniciar
```

**Manter ligado sem sessão aberta:** os serviços param quando você sai do sistema. Para evitar isso, rode
`loginctl enable-linger`.

**Atualizar:** o banco é migrado sozinho quando o servidor inicia. O último comando reinicia o runner e interrompe
agentes que estejam trabalhando.

```sh
make backup
git pull
(cd web && npm ci) && (cd runner && npm ci)
make install
```

Rode `make install` também depois de trocar a versão do Node ou de mover a pasta do projeto.

**Remover:** `make uninstall` apaga os serviços e mantém o banco, os backups e as configurações.

### Rodar pelo terminal

Sem systemd, use dois terminais. A senha do `root` aparece no primeiro.

```sh
make build && ./bin/iapm
make runner
```

## Backup e restauração

O backup roda todo dia e guarda as 14 cópias mais recentes em `~/.local/share/iapm/backups`. `make backup` faz uma na
hora. As cópias ficam no mesmo disco do banco, então copie-as para outro lugar de vez em quando.

O backup contém o banco. Guarde à parte o `.env` e o `runner/.env`.

Para restaurar, com a mesma versão do sistema que gerou a cópia. **Isso substitui os dados atuais:**

```sh
systemctl --user stop iapm-server
gunzip -c ~/.local/share/iapm/backups/ARQUIVO.sql.gz |
  docker compose exec -T mysql sh -c 'MYSQL_PWD=$MYSQL_ROOT_PASSWORD mysql -uroot iapm'
systemctl --user start iapm-server
```

## Todas as configurações

### Servidor (`.env`)

| Variável | Para que serve |
|---|---|
| `MYSQL_ROOT_PASSWORD`, `MYSQL_PASSWORD` | Senhas do MySQL no Docker. Só valem na criação do banco. |
| `IAPM_DSN` | Conexão com o MySQL. Obrigatória. |
| `IAPM_ADDR` | Endereço do painel. Padrão: `127.0.0.1:8090`. |
| `IAPM_ROOT_PASSWORD` | Senha do `root` na primeira execução. Sem ela, uma é gerada. |
| `IAPM_SECURE_COOKIE` | `1` quando o painel é acessado por HTTPS. |
| `IAPM_FORGEJO_URL` | Endereço do Forgejo. Precisa ser HTTPS, exceto na própria máquina. |
| `IAPM_FORGEJO_TOKEN` ou `IAPM_FORGEJO_TOKEN_FILE` | Token do Forgejo ou o arquivo que o contém. |
| `IAPM_GITHUB_CLI` | `1` usa o login do `gh`. |
| `IAPM_GITHUB_TOKEN` ou `IAPM_GITHUB_TOKEN_FILE` | Token do GitHub. Tem prioridade sobre o `gh`. |

### Runner (`runner/.env`)

| Variável | Para que serve |
|---|---|
| `IAPM_URL` | Endereço do servidor. Padrão: `http://127.0.0.1:8090`. |
| `IAPM_RUNNER_TOKEN` | Token criado em **Ajustes**. Obrigatória. |
| `IAPM_ROOTS` | Diretórios permitidos, separados por `:`. Obrigatória. |
| `IAPM_WORKTREES` | Onde ficam os diretórios das tarefas. Padrão: `~/.local/share/iapm/worktrees`. |
| `IAPM_ANTHROPIC_API_KEY` | Habilita o perfil **Claude (API)**. |
| `IAPM_CLAUDE_OAUTH_TOKEN` | Opcional: token de `claude setup-token`, para uma máquina sem login interativo. |

`IAPM_BACKUPS`, definida ao rodar `make backup`, muda a pasta das cópias.

## Problemas comuns

**O painel não abre.** Veja `journalctl --user -u iapm-server -n 50`. Se o registro diz que o MySQL está indisponível,
rode `docker compose up -d`. Se a senha foi recusada, o `IAPM_DSN` está diferente de `MYSQL_PASSWORD`.

**O runner aparece desconectado.** Veja `journalctl --user -u iapm-runner -n 50`:

- `401`: o token está errado ou o runner foi revogado. Crie outro em **Ajustes**.
- `defina IAPM_...`: falta preencher o `runner/.env`.
- Nada no registro: `runner/.env` não existia quando o serviço tentou começar. Rode `systemctl --user start iapm-runner`.

**O push ou o clone falha por permissão.** O runner não consegue digitar senhas. Se a sua chave SSH tem senha, ele
também não enxerga o agente SSH da sua sessão gráfica. Após o login, rode:

```sh
systemctl --user import-environment SSH_AUTH_SOCK
systemctl --user restart iapm-runner
```

**"O perfil de conta encontrou uma chave de API".** O Claude Code desta máquina está configurado com uma chave. O runner
para nesse caso, para não gerar cobrança sem você saber. Remova a chave da configuração do Claude Code ou use o perfil
**Claude (API)**.

**"Diretório fora de IAPM_ROOTS".** Inclua a pasta em `IAPM_ROOTS` e reinicie o runner.

**Um projeto mostra "Falha ao sincronizar".** A mensagem diz o motivo, em geral um token sem permissão ou o nome do
repositório errado. O sistema tenta de novo a cada minuto.
