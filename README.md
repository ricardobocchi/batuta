# IA Project Manager

Quadro kanban em que agentes de IA trabalham nas tarefas, conversam com você e registram o que fazem.
Perguntas, pedidos de permissão e falhas de todos os projetos chegam a uma única caixa de pendências.

| Pasta | O que é |
|---|---|
| `server/` | API em Go + Fiber, regras, MySQL e SSE. Embute o build do front. |
| `web/` | Painel em Vue 3 + Vite + Tailwind. |
| `runner/` | Processo em TypeScript que executa os agentes pelo Claude Agent SDK, na máquina do código. |

## Primeira execução

Requer Go 1.26, Node 20.19+, Docker e o Claude Code com login feito (`claude`, depois `/login`).

1. Crie o `.env` na raiz, se ainda não existir, a partir de `.env.example`.
2. `docker compose up -d` sobe o MySQL em `127.0.0.1:3307`.
3. `(cd web && npm ci) && (cd runner && npm ci) && make build`
4. `./bin/iapm` abre em http://127.0.0.1:8090. Na primeira vez, a senha do `root` aparece no terminal.
   Para defini-la você mesmo, use `IAPM_ROOT_PASSWORD`.
5. Em **Ajustes**, crie um runner e copie o token para `runner/.env` (veja `runner/.env.example`).
6. `make runner`
7. Em **Projetos**, cadastre o projeto com o runner e o caminho do repositório.

## Início automático e backup

`make install` cria três serviços do seu usuário no systemd, sem precisar de sudo:

| Serviço | O que faz |
|---|---|
| `iapm-server` | Servidor. Começa com a sua sessão e volta sozinho se cair. |
| `iapm-runner` | Runner dos agentes. Só começa quando `runner/.env` existe. |
| `iapm-backup.timer` | Backup diário em `~/.local/share/iapm/backups`, com as 14 cópias mais recentes. |

- Registros: `journalctl --user -u iapm-server -f`. Na primeira execução, a senha do `root` aparece ali; troque-a em **Ajustes**.
- Depois de atualizar o código: `make install` de novo. Isso reinicia o runner e interrompe agentes em execução.
- Os serviços param quando você encerra a sessão. Para mantê-los ligados: `loginctl enable-linger`.
- Se a sua chave SSH tem senha, o runner não enxerga o agente SSH da sessão gráfica e o push falha.
  Rode `systemctl --user import-environment SSH_AUTH_SOCK && systemctl --user restart iapm-runner` após o login.
- `make backup` faz uma cópia na hora. As cópias ficam no mesmo disco; copie-as para outro lugar se forem importantes.
- `make uninstall` remove os serviços e mantém os dados.

Para restaurar, pare o servidor e carregue a cópia. Isso substitui os dados atuais:

```sh
systemctl --user stop iapm-server
gunzip -c ARQUIVO.sql.gz | docker compose exec -T mysql sh -c 'MYSQL_PWD=$MYSQL_ROOT_PASSWORD mysql -uroot iapm'
systemctl --user start iapm-server
```

## Perfis de IA

| Perfil | Credencial | Cobrança |
|---|---|---|
| `claude-account` | Login do Claude Code na máquina do runner | Limites do seu plano |
| `claude-api` | `IAPM_ANTHROPIC_API_KEY` em `runner/.env` | Por uso |

O runner retira do ambiente qualquer outra chave e interrompe a execução se o Claude Code informar uma
credencial diferente da do perfil. O perfil nunca é trocado automaticamente.
Use o perfil de conta só para o seu próprio uso: as regras da Anthropic não permitem atender outras pessoas com ele.

Para acrescentar outra IA, implemente `Adapter` (`runner/src/protocol.ts`) e registre-o em `runner/src/main.ts`.

## Forgejo e GitHub

Configure um ou os dois no `.env` (veja `.env.example`) e escolha o serviço e o repositório em **Projetos**.

1. Issues abertas viram tarefas no backlog; fechar a issue conclui a tarefa. A sincronização roda a cada minuto.
2. A primeira mensagem ao agente cria o branch `iapm/<id>-<título>` e um diretório só da tarefa (git worktree),
   a partir de `origin/<branch base>`. Seu diretório de trabalho não é tocado, e tarefas do mesmo projeto rodam em paralelo.
3. Em **Alterações**, você revisa o diff e envia. O sistema faz o commit do que faltar, o push e abre o PR.
   Se algo mudar depois da revisão, o envio é recusado. Nunca há push forçado.
4. Comentários novos no PR viram pendência, e o agente consegue lê-los.
5. O merge é feito por você no serviço de git e conclui a tarefa.

O push usa as credenciais de git da máquina do runner (o remoto `origin`). Os tokens de API ficam só no servidor;
o agente apenas lê issues e PRs por ferramentas do quadro. Arquivos ignorados pelo git, como `.env` e
`node_modules`, não existem no diretório da tarefa. Para criá-los, preencha **Preparar o diretório da tarefa** no
projeto, por exemplo `cp "$IAPM_REPO/.env" . && npm ci`. O comando roda uma vez por diretório.

## Fluxo de agentes

Em uma tarefa, **Iniciar fluxo** encadeia quatro papéis. Exige branch base no projeto.

1. **Planejar**: estuda o código e apresenta um plano, que espera sua aprovação.
2. **Desenvolver**: implementa e escreve testes.
3. **Testar**: executa os testes em uma sessão nova e relata o resultado.
4. **Revisar**: lê o diff, também em sessão nova.

Se o teste ou a revisão pedir mudanças, a tarefa volta ao desenvolvimento. Depois de 3 rodadas, o fluxo pausa e
espera sua orientação. Ao final, a tarefa vai para **Em revisão** e o envio continua com você.

Cada etapa pode usar um perfil de IA diferente, e todas menos o desenvolvimento podem ser puladas. Quem planeja, testa
e revisa não tem as ferramentas de edição, mas ainda pode pedir permissão para comandos do terminal.

Duas opções reduzem as perguntas. O **comando de teste** do projeto roda sem pedir permissão, inclusive com código que o
agente acabou de escrever. Ao iniciar o fluxo, você também pode liberar as edições do desenvolvedor no diretório da
tarefa.

## Segurança

- Quem entra no painel consegue mandar um agente executar código no runner. Mantenha o servidor em
  `127.0.0.1` ou atrás de VPN/HTTPS; com HTTPS, defina `IAPM_SECURE_COOKIE=1`.
- Agentes só iniciam dentro de `IAPM_ROOTS`. Isso limita onde eles começam, **não é um isolamento**: os comandos
  rodam com o seu usuário. A proteção é a aprovação de cada ação no painel.
- Valem as configurações do seu Claude Code (`~/.claude` e `.claude` do projeto), inclusive o que você já permitiu ou negou lá.

## Desenvolvimento

- `make -j check`: lint, formatação e testes das três partes. Os testes usam um MySQL descartável em memória (porta 3308).
- `make fmt`: formata tudo.
- `make sqlc`: regenera `server/internal/db` depois de mudar `migrations/` ou `queries/`.
- `cd web && npm run dev`: front com recarga automática, usando a API na porta 8090.
