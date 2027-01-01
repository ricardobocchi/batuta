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
- [Usar mais de uma conta do Claude](#usar-mais-de-uma-conta-do-claude)
- [Isolar os agentes em Docker](#isolar-os-agentes-em-docker)
- [Usar outras IAs pelo LiteLLM](#usar-outras-ias-pelo-litellm)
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

2. No `.env`, troque as duas senhas do MySQL. A de `MYSQL_PASSWORD` se repete dentro de `BATUTA_DSN`. Use só letras e
   números, porque símbolos podem quebrar o `BATUTA_DSN`. Para gerar uma: `openssl rand -hex 24`.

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
journalctl --user -u batuta-server | grep Senha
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
   BATUTA_RUNNER_TOKEN=o-token-copiado
   BATUTA_ROOTS=/home/voce/projetos:/home/voce/clientes
   ```

   `BATUTA_ROOTS` são os únicos diretórios em que um agente pode começar. Use caminhos completos, separados por `:`.
   O caminho não aceita `~`.

4. Inicie:

   ```sh
   systemctl --user start batuta-runner
   ```

Em **Ajustes**, o runner deve aparecer como **Conectado**. Siga para o [guia de uso](uso.md).

### Runner em outra máquina

Copie a pasta `runner/` para lá, rode `npm ci` e aponte `BATUTA_URL` para o servidor. Para usar várias
máquinas no dia a dia, veja [Servidor para várias máquinas](servidor.md). Por padrão, o servidor só atende na
própria máquina. Alcance-o por uma VPN ou por um túnel SSH, por exemplo:

```sh
ssh -N -L 8090:127.0.0.1:8090 voce@servidor
```

Não exponha a porta na internet sem HTTPS. Veja [Segurança](uso.md#segurança).

## Ligar o Forgejo e o GitHub

Configure um ou os dois no `.env` e reinicie com `systemctl --user restart batuta-server`.

### Forgejo

```ini
BATUTA_FORGEJO_URL=https://git.exemplo.com.br
BATUTA_FORGEJO_TOKEN_FILE=~/.config/batuta/forgejo-token
```

Crie o token no Forgejo, em **Configurações > Aplicativos**. As permissões dependem do que você vai usar:

| Uso | Permissão |
|---|---|
| Issues, PRs e envio de alterações | `write:repository` e `write:issue` |
| Criar repositórios em uma organização, pelo assistente | mais `write:organization` |
| Criar repositórios na sua conta, pelo assistente | mais `write:user` |

`BATUTA_FORGEJO_TOKEN` aceita o token direto, no lugar do arquivo.

### GitHub

O mais simples é usar o login do comando `gh`:

```sh
gh auth login
```

```ini
BATUTA_GITHUB_CLI=1
```

Se preferir um token próprio, defina `BATUTA_GITHUB_TOKEN` ou `BATUTA_GITHUB_TOKEN_FILE`.

### Como cada parte acessa o git

- O **servidor** usa os tokens acima para ler issues, abrir PRs e criar repositórios.
- O **runner** usa o git da máquina, com as suas chaves SSH ou credenciais, para clonar e fazer push.

Os tokens nunca vão para o runner nem para os agentes.

## Usar a API do Claude em vez da conta

O perfil **Claude (minha conta)** usa o login do Claude Code e consome os limites do seu plano. Para ter também o perfil
**Claude (API)**, cobrado por uso, preencha em `runner/.env` e reinicie o runner:

```ini
BATUTA_ANTHROPIC_API_KEY=sua-chave
```

Os dois ficam disponíveis e você escolhe em cada conversa. O sistema nunca troca de um para o outro sozinho. O perfil da
conta é só para o seu uso: as regras da Anthropic não permitem atender outras pessoas com ele.

## Usar mais de uma conta do Claude

Cada conta entra com um token próprio e vira uma opção no painel. Para cada uma:

1. Rode `claude setup-token`. No navegador, entre com a conta desejada e copie o token.
2. Em `runner/.env`, crie uma linha que comece com `BATUTA_CLAUDE_TOKEN_`. O final é o nome que aparece no painel, só com
   letras sem acento, números e `_`:

   ```ini
   BATUTA_CLAUDE_TOKEN_PESSOAL=token-da-conta-pessoal
   BATUTA_CLAUDE_TOKEN_EMPRESA=token-da-conta-da-empresa
   ```

3. Reinicie o runner. Aparecem **Claude (pessoal)** e **Claude (empresa)**.

**Claude (minha conta)** continua sendo o login desta máquina ou, se definido, o `BATUTA_CLAUDE_OAUTH_TOKEN`. Você escolhe
a conta em cada conversa e em cada etapa do fluxo. O sistema não troca de conta sozinho, nem quando o limite de uma acaba.
Use isso para separar contas suas, como pessoal e empresa, e confira as regras da Anthropic: contornar os limites do
plano com várias contas pode violá-las.

## Isolar os agentes em Docker

Com o isolamento, cada tarefa roda em um container que só enxerga o diretório dela. Veja no guia de uso
[o que ele protege](uso.md#isolamento-em-docker).

1. Crie a imagem dos agentes, com Node, Go e Python. Ocupa cerca de 2 GB:

   ```sh
   make sandbox
   ```

2. Para usar a sua conta do Claude, gere um token com `claude setup-token` e coloque em `runner/.env`. O login da máquina
   não entra no container:

   ```ini
   BATUTA_CLAUDE_OAUTH_TOKEN=token-gerado
   ```

3. Reinicie o runner e marque **Isolar os agentes em um container Docker** no projeto.

O usuário do runner precisa conseguir rodar `docker` sem `sudo`.

**Outras ferramentas:** crie uma imagem a partir da padrão e informe o nome dela no projeto. Exemplo para Java:

```dockerfile
FROM batuta-agent
RUN apt-get update && apt-get install -y --no-install-recommends default-jdk maven
```

```sh
docker build -t batuta-java .
```

Uma imagem que não existe na máquina é baixada na primeira tarefa. Ela precisa ter `sh`, `git` e ser baseada em Debian,
Ubuntu ou outra distribuição com glibc. Alpine não funciona.

## Usar outras IAs pelo LiteLLM

O LiteLLM recebe as chamadas dos agentes e repassa ao provedor que você escolher, como OpenAI, Gemini ou OpenRouter. Cada
modelo vira uma opção no painel. O uso é cobrado pelo provedor.

1. Crie a configuração:

   ```sh
   cd deploy/litellm
   cp .env.example .env && chmod 600 .env
   cp config.example.yaml config.yaml
   ```

2. No `.env`, defina `LITELLM_MASTER_KEY` e as chaves dos provedores. No `config.yaml`, deixe só os modelos que vai usar.
3. Volte à pasta do sistema e rode `make litellm`.
4. Em `runner/.env`, repita a chave e liste os nomes (`model_name`) dos modelos. Reinicie o runner:

   ```ini
   BATUTA_LITELLM_URL=http://127.0.0.1:4000
   BATUTA_LITELLM_KEY=a-mesma-LITELLM_MASTER_KEY
   BATUTA_LITELLM_MODELS=gpt,gemini
   ```

Os agentes continuam sendo o Claude Code, só que com outro modelo. A qualidade varia: escolha modelos bons em usar
ferramentas e teste em uma tarefa pequena. O valor em dólares mostrado na conversa não vale para esses modelos; confira no
provedor.

**Atualizar o LiteLLM:** a versão fica fixada em `deploy/litellm/compose.yml`, com o digest da imagem. Não troque por
`latest`: em outubro de 2026, a versão 1.107.0 e as tags móveis foram substituídas por imagens maliciosas durante algumas
horas. Prefira uma versão publicada há alguns dias.

## Serviços, atualização e remoção

| Serviço | O que faz |
|---|---|
| `batuta-server` | Servidor. Volta sozinho se cair. |
| `batuta-runner` | Runner. Só começa quando `runner/.env` existe. |
| `batuta-backup.timer` | Backup diário do banco. |

```sh
systemctl --user status batuta-server batuta-runner   # situação
journalctl --user -u batuta-runner -f               # acompanhar os registros
systemctl --user restart batuta-server              # reiniciar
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
make build && ./bin/batuta
make runner
```

## Backup e restauração

O backup roda todo dia e guarda as 14 cópias mais recentes em `~/.local/share/batuta/backups`. `make backup` faz uma na
hora. As cópias ficam no mesmo disco do banco, então copie-as para outro lugar de vez em quando.

O backup contém o banco. Guarde à parte o `.env`, o `runner/.env` e a chave `~/.local/share/batuta/secret.key`. Sem essa
chave, as **Variáveis** cadastradas no painel não podem ser lidas e precisam ser gravadas de novo. Não a guarde junto com
os backups: quem tiver os dois lê os segredos.

Para restaurar, com a mesma versão do sistema que gerou a cópia. **Isso substitui os dados atuais:**

```sh
systemctl --user stop batuta-server
gunzip -c ~/.local/share/batuta/backups/ARQUIVO.sql.gz |
  docker compose exec -T mysql sh -c 'MYSQL_PWD=$MYSQL_ROOT_PASSWORD mysql -uroot batuta'
systemctl --user start batuta-server
```

## Todas as configurações

### Servidor (`.env`)

| Variável | Para que serve |
|---|---|
| `MYSQL_ROOT_PASSWORD`, `MYSQL_PASSWORD` | Senhas do MySQL no Docker. Só valem na criação do banco. |
| `BATUTA_DSN` | Conexão com o MySQL. Obrigatória. |
| `BATUTA_ADDR` | Endereço do painel. Padrão: `127.0.0.1:8090`. |
| `BATUTA_ROOT_PASSWORD` | Senha do `root` na primeira execução. Sem ela, uma é gerada. |
| `BATUTA_KEY_FILE` | Chave que cifra as **Variáveis**. Padrão: `~/.local/share/batuta/secret.key`, criada na primeira execução. |
| `BATUTA_SECURE_COOKIE` | `1` quando o painel é acessado por HTTPS. |
| `BATUTA_REQUIRE_2FA` | `1` exige a verificação em duas etapas de todos os usuários. |
| `BATUTA_TRUST_PROXY` | `1` quando há um proxy na frente, na mesma rede privada. Ele precisa substituir o `X-Forwarded-For`. |
| `BATUTA_FORGEJO_URL` | Endereço do Forgejo. Precisa ser HTTPS, exceto na própria máquina. |
| `BATUTA_FORGEJO_TOKEN` ou `BATUTA_FORGEJO_TOKEN_FILE` | Token do Forgejo ou o arquivo que o contém. |
| `BATUTA_GITHUB_CLI` | `1` usa o login do `gh`. |
| `BATUTA_GITHUB_TOKEN` ou `BATUTA_GITHUB_TOKEN_FILE` | Token do GitHub. Tem prioridade sobre o `gh`. |
| `BATUTA_PUSH_URL` | Servidor das [notificações no celular](aplicativo.md#notificações). Vazio: desligadas. |
| `BATUTA_PUSH_CHANNEL` | Canal de envio. O nome só pode ter algarismos. |
| `BATUTA_PUSH_KEY` ou `BATUTA_PUSH_KEY_FILE` | Chave de API da conta no servidor de notificações. |
| `BATUTA_PUSH_APP` | ID do app no servidor de notificações. Padrão: `br.com.batuta.batuta`. |

### Runner (`runner/.env`)

| Variável | Para que serve |
|---|---|
| `BATUTA_URL` | Endereço do servidor. Padrão: `http://127.0.0.1:8090`. |
| `BATUTA_RUNNER_TOKEN` | Token criado em **Ajustes**. Obrigatória. |
| `BATUTA_ROOTS` | Diretórios permitidos, separados por `:`. Obrigatória. |
| `BATUTA_WORKTREES` | Onde ficam os diretórios das tarefas. Padrão: `~/.local/share/batuta/worktrees`. |
| `BATUTA_ANTHROPIC_API_KEY` | Habilita o perfil **Claude (API)**. |
| `BATUTA_CLAUDE_OAUTH_TOKEN` | Token de `claude setup-token`. Necessário para usar a conta em tarefas isoladas. |
| `BATUTA_CLAUDE_TOKEN_<NOME>` | Outra conta do Claude, com o nome que aparece no painel. |
| `BATUTA_LITELLM_URL`, `BATUTA_LITELLM_KEY` | Endereço e chave do LiteLLM. |
| `BATUTA_LITELLM_MODELS` | Modelos do LiteLLM que aparecem no painel, separados por vírgula. |
| `BATUTA_LITELLM_SANDBOX_URL` | Endereço do LiteLLM visto dos containers. Padrão: `http://litellm:4000`. |
| `BATUTA_SANDBOX_MEMORY` | Memória máxima de cada container de agente. Padrão: `6g`. |

`BATUTA_BACKUPS`, definida ao rodar `make backup`, muda a pasta das cópias.

## Problemas comuns

**O painel não abre.** Veja `journalctl --user -u batuta-server -n 50`. Se o registro diz que o MySQL está indisponível,
rode `docker compose up -d`. Se a senha foi recusada, o `BATUTA_DSN` está diferente de `MYSQL_PASSWORD`.

**O runner aparece desconectado.** Veja `journalctl --user -u batuta-runner -n 50`:

- `401`: o token está errado ou o runner foi revogado. Crie outro em **Ajustes**.
- `defina BATUTA_...`: falta preencher o `runner/.env`.
- Nada no registro: `runner/.env` não existia quando o serviço tentou começar. Rode `systemctl --user start batuta-runner`.

**O push ou o clone falha por permissão.** O runner não consegue digitar senhas. Se a sua chave SSH tem senha, ele
também não enxerga o agente SSH da sua sessão gráfica. Após o login, rode:

```sh
systemctl --user import-environment SSH_AUTH_SOCK
systemctl --user restart batuta-runner
```

**"O perfil de conta encontrou uma chave de API".** O Claude Code desta máquina está configurado com uma chave. O runner
para nesse caso, para não gerar cobrança sem você saber. Remova a chave da configuração do Claude Code ou use o perfil
**Claude (API)**.

**"Falta a imagem dos agentes".** Rode `make sandbox`.

**"O Docker não está disponível para o runner".** Confira se `docker ps` funciona sem `sudo` com o mesmo usuário.

**Uma tarefa isolada para por falta de memória.** Aumente `BATUTA_SANDBOX_MEMORY` e reinicie o runner.

**"Diretório fora de BATUTA_ROOTS".** Inclua a pasta em `BATUTA_ROOTS` e reinicie o runner.

**Um projeto mostra "Falha ao sincronizar".** A mensagem diz o motivo, em geral um token sem permissão ou o nome do
repositório errado. O sistema tenta de novo a cada minuto.
