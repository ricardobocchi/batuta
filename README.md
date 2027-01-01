# Batuta

O Batuta é um quadro kanban em que agentes de IA trabalham nas tarefas, conversam com você e registram o que fazem.
Perguntas, pedidos de permissão e falhas de todos os projetos chegam a uma única caixa de pendências.

| Pasta | O que é |
|---|---|
| `server/` | API em Go + Fiber, regras, MySQL e SSE. Embute o build do front. |
| `web/` | Painel em Vue 3 + Vite + Tailwind. |
| `runner/` | Processo em TypeScript que executa os agentes pelo Claude Agent SDK, na máquina do código. |
| `app/` | Aplicativo para celular em Flutter. |

## Documentação

- **[Instalação](docs/instalacao.md)**: requisitos, configuração, serviços, backup e problemas comuns
- **[Guia de uso](docs/uso.md)**: assistente, projetos, agentes, fluxo, envio de PRs e segurança
- **[Servidor para várias máquinas](docs/servidor.md)**: Docker, HTTPS e mudança dos dados
- **[Servidor no Docker Swarm](docs/swarm.md)**: atrás de um proxy que já existe
- **[Aplicativo para celular](docs/aplicativo.md)**: instalação e uso

A documentação também está no painel, em **Ajuda**.

## Início rápido

Requer Docker, Go 1.26, Node 20.19+ e o Claude Code com login feito.

```sh
cp .env.example .env    # troque as senhas; a do MySQL se repete em BATUTA_DSN
docker compose up -d
(cd web && npm ci) && (cd runner && npm ci)
make install            # painel em http://127.0.0.1:8090
```

A senha do `root` e a conexão do runner estão em [Primeiro acesso](docs/instalacao.md#primeiro-acesso).

## Desenvolvimento

- `make -j check`: lint, formatação e testes das três partes. Os testes usam um MySQL descartável em memória (porta 3308).
- `make check-app`: o mesmo para o aplicativo. Requer o Flutter.
- `make fmt`: formata tudo.
- `make sqlc`: regenera `server/internal/db` depois de mudar `migrations/` ou `queries/`.
- `cd web && npm run dev`: front com recarga automática, usando a API na porta 8090.

Para acrescentar outra IA, implemente `Adapter` (`runner/src/protocol.ts`) e registre-o em `runner/src/main.ts`.
O assistente usa `AssistantAdapter`, no mesmo arquivo.

## Licença

[MIT](LICENSE)
