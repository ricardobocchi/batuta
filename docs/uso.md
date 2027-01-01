# Guia de uso

Antes de começar, siga a [instalação](instalacao.md) até o runner aparecer como **Conectado**.

- [Como as peças se encaixam](#como-as-peças-se-encaixam)
- [Começar com o assistente](#começar-com-o-assistente)
- [Projetos](#projetos)
- [Tarefas e quadro](#tarefas-e-quadro)
- [Conversar com um agente](#conversar-com-um-agente)
- [Fluxo de agentes](#fluxo-de-agentes)
- [Revisar e enviar](#revisar-e-enviar)
- [Isolamento em Docker](#isolamento-em-docker)
- [Variáveis para os agentes](#variáveis-para-os-agentes)
- [Pendências e avisos](#pendências-e-avisos)
- [Histórico e decisões](#histórico-e-decisões)
- [Usuários e runners](#usuários-e-runners)
- [Segurança](#segurança)

## Como as peças se encaixam

- **Projeto**: um repositório na máquina de um runner.
- **Tarefa**: uma tarefa, um bug ou uma funcionalidade do projeto. É onde você conversa com os agentes.
- **Agente**: a IA trabalhando em uma tarefa. Ele registra no quadro o que faz.
- **Assistente**: a IA que administra o painel. Cria projetos e tarefas, mas não mexe em código.

O caminho comum é: criar a tarefa, iniciar o fluxo, aprovar o plano, revisar o diff, enviar o PR e fazer o merge.

## Começar com o assistente

O **Assistente** faz por você o que os formulários fazem. Alguns pedidos:

- "Crie o repositório `acme/loja` no GitHub, clone em `/home/voce/projetos/loja` e cadastre o projeto."
- "Cadastre como projeto o repositório `acme/api`, que já existe no Forgejo."
- "Quero melhorar o checkout. Me ajude a pensar no que fazer e depois crie as tarefas."
- "O que está esperando por mim?"
- "Inicie o fluxo na tarefa do login, sem a etapa de planejamento."

Você pode escrever a qualquer momento, mesmo enquanto ele responde ou com uma confirmação aberta.
Converse antes de decidir: o assistente guarda o contexto até você clicar em **Nova conversa**.

| O que ele faz | Precisa da sua confirmação |
|---|---|
| Consultar projetos, tarefas, pendências e repositórios | Não |
| Criar e alterar tarefas | Não |
| Criar repositório, privado por padrão | Sim |
| Clonar repositório | Sim |
| Criar ou alterar projeto | Sim |
| Iniciar o fluxo de agentes | Sim |

A confirmação mostra tudo o que será executado. Quando há várias, elas seguem a ordem. Se você recusar uma ou ela
falhar, as seguintes são canceladas e o assistente propõe um ajuste. Ao recusar, você pode dizer o que mudar.

O assistente não apaga nada, não mexe em usuários nem runners, não vê tokens e não lê arquivos ou código. Cada usuário
tem a própria conversa.

## Projetos

Em **Projetos > Novo projeto**:

| Campo | O que preencher |
|---|---|
| Runner | A máquina em que está o código |
| Caminho do repositório | Caminho completo, dentro de `BATUTA_ROOTS` |
| Serviço de git e repositório | Opcionais. Ligam issues e PRs |
| Criar tarefas a partir das issues abertas | Marcado, **todas** as issues abertas entram no quadro |
| Branch base | De onde saem os branches das tarefas e para onde vão os PRs |
| Preparar o diretório da tarefa | Comando que roda uma vez em cada diretório novo |
| Comando de teste | Usado pelo fluxo de agentes |
| Isolar os agentes em um container Docker | Recomendado. Veja [Isolamento em Docker](#isolamento-em-docker) |

**Com branch base**, cada tarefa ganha branch e diretório próprios. Vários agentes trabalham ao mesmo tempo e a sua pasta
não é tocada. É o modo recomendado, e o fluxo e o envio de PRs dependem dele.

**Sem branch base**, o agente trabalha direto na sua pasta, um por vez.

O diretório da tarefa começa só com o que está no git. Arquivos ignorados, como `.env` e `node_modules`, não vão junto.
Resolva com o comando de preparação, que recebe em `$BATUTA_REPO` o caminho do repositório original:

```sh
cp "$BATUTA_REPO/.env" . && npm ci
```

Os comandos de preparação e de teste rodam **sem pedir permissão**.

Arquivar um projeto tira as tarefas dele do quadro geral e impede novos trabalhos. Nada é apagado.

## Tarefas e quadro

O quadro mostra todos os projetos ou um só, pela barra lateral. Filtre por tipo e prioridade ou busque no título e na
descrição. Arraste para mudar o status, ou use **Detalhes** na tarefa.

- **Fundo âmbar**: um agente parou e espera você.
- **Ponto verde pulsando**: um agente está trabalhando.
- **Vermelho**: falhou.

Capriche na descrição: ela é o que o agente recebe. Diga o resultado esperado e como saber que ficou pronto.

Tarefas ligadas a issues são concluídas quando a issue fecha. Os agentes nunca concluem uma tarefa: eles param em
**Em revisão**.

## Conversar com um agente

Abra a tarefa, escreva o que fazer e envie com `Ctrl+Enter`. O agente já conhece o título e a descrição. Escolha a IA ao
lado do botão de enviar: suas contas do Claude, a API ou os modelos do LiteLLM.

Durante o trabalho, ele pode:

- **perguntar**: responda escolhendo uma opção ou escrevendo a sua;
- **pedir permissão** para um comando ou uma edição. Você pode permitir uma vez, permitir ações como aquela até o fim do
  turno ou negar e dizer o que fazer.

**Falar com o agente enquanto ele trabalha:** escreva na conversa da tarefa, a qualquer momento. Ele lê a mensagem assim
que termina a ação atual, sem parar o trabalho. Serve para corrigir o rumo ("use a biblioteca que já existe"), responder
a algo que você viu ou perguntar como está indo. Se ele estiver esperando uma resposta sua, lê depois que você responder.

**Acompanhar como no terminal:** a conversa mostra ao vivo o que o agente escreve e pensa, cada ferramenta usada, se ela
ainda está rodando, quanto demorou e o começo do resultado. Clique em uma linha para ver o comando, a edição e a saída.
A linha verde no fim diz o que ele faz agora, como "Pensando" ou "Escrevendo um arquivo". O serviço da IA às vezes entrega
a resposta de uma vez, e então ela aparece inteira. **Mostrar comandos e resultados completos** abre tudo de uma vez. O trabalho de subagentes aparece recuado.

Os resultados ficam gravados no painel, e saídas muito longas são cortadas no meio. O conteúdo de arquivos lidos não é
gravado, mas o que um comando imprimir é. Só os segredos cadastrados em **Variáveis** são escondidos.

Para achar os agentes, use **Trabalhando agora**, na barra lateral: um clique abre a conversa.

| Você quer | Use |
|---|---|
| Ajustar o rumo ou perguntar algo | Mensagem na conversa |
| Que ele pare já | **Interromper**, e depois mande a nova orientação |
| Mudar o que a tarefa pede | Mensagem agora e **Detalhes** para corrigir a descrição |

Você pode fechar o navegador: o agente continua e as perguntas ficam em **Pendências**. **Interromper** para o agente, e
a próxima mensagem retoma a conversa de onde parou.

O valor em dólares é uma estimativa do Claude Code. No perfil da conta, ele não é cobrado.

## Fluxo de agentes

**Iniciar fluxo**, na tarefa, encadeia quatro papéis. Exige branch base no projeto.

1. **Planejar**: estuda o código e apresenta um plano. Você aprova ou pede mudanças.
2. **Desenvolver**: implementa e escreve testes.
3. **Testar**: roda os testes em uma sessão nova.
4. **Revisar**: lê o diff em outra sessão nova e procura problemas.

Se o teste ou a revisão reprovar, a tarefa volta ao desenvolvimento. Depois de 3 rodadas, o fluxo pausa e espera sua
orientação. Ele também pausa se um agente falhar ou se você interromper. **Retomar** continua do mesmo ponto.

Em qualquer etapa, você pode escrever na conversa para o agente que está trabalhando. O que você disser também é passado
às etapas seguintes.

Ao iniciar, você escolhe a IA de cada etapa, pula as que não quiser, menos o desenvolvimento, e pode deixar o
desenvolvedor editar arquivos da tarefa sem perguntar.

| Situação | Sugestão |
|---|---|
| Mudança pequena e clara | Só a conversa, ou o fluxo sem planejamento |
| Funcionalidade ou bug difícil | Fluxo completo |
| Dúvida sobre o que fazer | Assistente, ou conversa na tarefa se depender do código |

Quatro etapas consomem mais do seu plano do que uma conversa.

## Revisar e enviar

Na aba **Alterações**, confira o diff e clique no botão de envio. O sistema faz o commit do que faltar, o push e abre o
PR, com as decisões registradas e `Closes #n` quando há issue. Se algo mudar depois da sua revisão, ele recusa o envio e
pede que você confira de novo. Nunca há push forçado.

Depois do envio:

- **Comentários no PR** viram pendência. Peça ao agente para ler e tratar, revise e envie de novo.
- **O merge** é feito por você no Forgejo ou no GitHub. Ele conclui a tarefa e remove o diretório dela.
- **PR fechado sem merge**: a tarefa continua aberta, e a próxima mensagem começa um branch novo.

A sincronização roda a cada minuto. **Projetos > Sincronizar** faz na hora.

## Isolamento em Docker

Ligue em **Projetos > Editar**. Exige branch base e a [preparação da instalação](instalacao.md#isolar-os-agentes-em-docker).

| O agente isolado | |
|---|---|
| Lê e escreve | O diretório da tarefa e uma pasta pessoal só dele |
| Só lê | O histórico do git do projeto e o seu `~/.claude/CLAUDE.md` |
| Não alcança | Suas chaves SSH, o token do runner, seus outros projetos, o Docker e o resto do disco |
| Usa a rede | Internet e rede local, para instalar dependências e falar com a IA |

O commit e o push continuam fora do container, feitos pelo sistema depois da sua revisão. Hooks de git do projeto não
rodam nesse envio, porque o agente poderia alterá-los.

**Rodar comandos no container sem pedir permissão** deixa o agente trabalhar sem interrupções. Perguntas e a aprovação do
plano continuam chegando a você.

O que muda no dia a dia:

- Enquanto o agente trabalha, a aba **Alterações** não abre.
- O comando de preparação também roda no container. Lá, `$BATUTA_REPO` é só para leitura.
- O agente não tem Docker. Testes que sobem containers, como um banco, não funcionam nesse modo.
- Projetos com submódulos do git não são suportados.
- Ligar ou desligar o isolamento em uma tarefa em andamento começa uma sessão nova, e o agente esquece a conversa.

O isolamento reduz muito o estrago de um erro, mas não é absoluto. O agente tem internet e recebe a credencial da IA que
está usando, então um conteúdo malicioso ainda poderia tentar enviar o código ou essa credencial para fora. E o código que
ele escreve roda na sua máquina quando você o executa: revise antes.

## Variáveis para os agentes

Em **Variáveis**, cadastre o que os agentes precisam para trabalhar: tokens de API, URLs de homologação, usuários de
teste. Cada uma vale para todos os projetos ou só para um. Se o nome se repetir, vale a do projeto.

O agente recebe cada valor como variável de ambiente e lê o nome e a descrição. Escreva em **Para que serve** quando usar
e o que não fazer, como "API de homologação, só leitura". O comando de preparação do projeto também recebe as variáveis.
Uma mudança vale a partir da próxima execução, e não para um agente que já está trabalhando.

Marque **É um segredo** para tokens, senhas e chaves:

- O valor é cifrado no banco e não volta para a tela. Para trocar, grave outro.
- Nas conversas e pendências, ele aparece como `[NOME]`.
- O envio do PR é recusado se o valor estiver escrito nas alterações ou nos commits da tarefa.

**O agente consegue ler os segredos que recebe.** As proteções acima evitam vazamentos por descuido, mas não impedem um
agente enganado por um conteúdo malicioso de enviar um valor para fora. Por isso:

- cadastre tokens com o mínimo de permissão, de homologação sempre que der, e nunca os de produção;
- prefira limitar cada segredo ao projeto que precisa dele.

As credenciais das IAs, do Forgejo e do GitHub não entram aqui: elas ficam nos arquivos `.env`, longe das tarefas. O
assistente só vê os nomes das variáveis.

## Pendências e avisos

**Pendências** reúne tudo o que espera você, de todos os projetos: propostas do assistente, planos, perguntas,
permissões, comentários e falhas. Dá para responder ali mesmo. O número aparece no menu e no título da aba.

**Ativar notificações do navegador** avisa quando um agente precisa de você, termina ou falha, mesmo com o painel
fechado, enquanto o navegador estiver aberto. Ative em cada navegador que você usa; em **Ajustes** dá para desativar.

- O navegador exige HTTPS, ou o painel aberto na própria máquina (`127.0.0.1` ou `localhost`).
- O aviso sai 15 segundos depois do pedido: se você responder antes, ele não é enviado.
- A entrega passa pelo serviço do navegador (Google, Mozilla, Microsoft ou Apple), com o conteúdo cifrado.
- No Android, funciona pelo Chrome sem instalar nada. Para o aplicativo, veja [Notificações](aplicativo.md#notificações).

## Histórico e decisões

**Histórico** mostra quem fez o quê, você ou os agentes, em todos os projetos ou em um. Cada tarefa tem o próprio
histórico e a aba **Decisões**, em que os agentes registram as escolhas e os motivos.

## Usuários e runners

- **root**: cria usuários e runners, além de tudo o que o administrador faz.
- **administrador**: gerencia projetos e tarefas e trabalha com os agentes.
- **IA**: não é um usuário com senha. Os agentes aparecem no histórico com o papel e o perfil usados.

Um usuário desativado perde o acesso na hora. Trocar a senha encerra as outras sessões. Revogar um runner invalida o
token dele.

### Verificação em duas etapas

Em **Ajustes**, ative a verificação para o login pedir também um código do seu aplicativo de autenticação. Guarde os
códigos de recuperação: cada um permite entrar uma vez sem o celular. O root pode remover a verificação de um
administrador. Para a do próprio root, rode `batuta reset-2fa root` na máquina do servidor.

**Sair dos outros aparelhos** encerra o acesso de todos os outros navegadores e aplicativos.

## Segurança

- **Quem entra no painel consegue executar código na máquina do runner.** Dê acesso só a quem você daria um terminal.
- **Sem o [isolamento](#isolamento-em-docker), os comandos dos agentes rodam com o seu usuário.** A proteção é a sua
  aprovação: leia o comando antes de permitir.
- Valem as permissões do seu Claude Code, em `~/.claude` e no `.claude` do projeto. O que já está liberado lá não gera
  pergunta. O assistente ignora essas configurações, e as tarefas isoladas ignoram as de `~/.claude`.
- **Issues e comentários são escritos por terceiros.** Os agentes são instruídos a tratá-los como dados, mas isso não é
  garantia. Desconfie de um pedido de permissão que não combina com a tarefa.
- Mantenha o painel em `127.0.0.1` ou atrás de uma VPN. Para deixá-lo na internet, use o
  [pacote para servidores](servidor.md), que já traz HTTPS e exige a verificação em duas etapas.
