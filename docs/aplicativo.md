# Aplicativo para celular

O aplicativo mostra o que os agentes estão fazendo e permite responder de qualquer lugar.

- **Pendências:** permita ou negue comandos, responda perguntas e aprove planos.
- **Tarefas:** veja quem trabalha, quem espera você, e converse com o agente ao vivo.
- **Assistente:** peça tarefas novas e confirme as propostas.

Criar projetos, configurar o fluxo e enviar PRs continua no painel.

## Requisitos

O celular precisa alcançar o Batuta por HTTPS. Veja [Servidor para várias máquinas](servidor.md).

## Instalar no Android

Em uma máquina com o [Flutter](https://docs.flutter.dev/get-started/install):

```sh
make app    # cria app/build/app/outputs/flutter-apk/app-release.apk
```

Envie o arquivo para o celular e abra-o, ou conecte o cabo USB e rode `adb install -r` com o caminho dele. O pacote é
assinado com a chave de desenvolvimento desta máquina: gere as atualizações na mesma máquina.

No iPhone, é preciso um Mac com o Xcode e uma conta de desenvolvedor da Apple. Essa versão ainda não foi testada.

## Entrar

Informe o endereço do servidor, o usuário, a senha e o código da verificação em duas etapas. O acesso vale por 90 dias.

Se perder o celular, abra **Ajustes** no painel e use **Sair dos outros aparelhos**.

## Notificações

Com as notificações ligadas, o celular avisa quando um agente pede permissão, faz uma pergunta, termina ou falha, mesmo
com o aplicativo fechado. O aviso sai 15 segundos depois do pedido: se você responder antes pelo painel, ele não é enviado.

A notificação leva o nome do projeto, o título da tarefa e o motivo. Comandos, perguntas e respostas não saem do Batuta.
O texto passa pelo servidor de notificações e pelo Google (ou pela Apple, no iPhone).

O envio usa o Firebase e um servidor [pusherl](#o-que-o-servidor-de-notificações-precisa-oferecer). Configure nesta ordem:

1. **Firebase:** no [console](https://console.firebase.google.com), crie um projeto e adicione um aplicativo Android com o
   pacote `br.com.batuta.batuta`. Baixe o `google-services.json` e salve-o em `app/android/app/`. O git ignora esse arquivo.
2. **Chave de envio:** no Firebase, em **Configurações do projeto > Contas de serviço**, gere uma chave privada. Ela permite
   enviar notificações: guarde-a só no pusherl.
3. **Canal:** no pusherl, crie um canal com nome numérico, como `1001`. A rota de envio só aceita algarismos.
4. **App:** no pusherl, crie um app com o ID `br.com.batuta.batuta`, a chave do passo 2 e o canal do passo 3.
5. **Batuta:** preencha no `.env` do servidor e reinicie-o:

   ```sh
   BATUTA_PUSH_URL=https://push.exemplo.com
   BATUTA_PUSH_CHANNEL=1001
   BATUTA_PUSH_KEY=          # a chave de API da conta no pusherl
   ```

6. Gere e instale o aplicativo de novo com `make app`, entre e permita as notificações.
7. Envie um teste. Na instalação local, rode na raiz do projeto:

   ```sh
   bin/batuta test-push root
   ```

   No servidor com Docker:

   ```sh
   docker compose -f deploy/server/compose.yml run --rm batuta test-push root
   ```

Sair do aplicativo ou usar **Sair dos outros aparelhos** também encerra as notificações daquele aparelho.

### O que o servidor de notificações precisa oferecer

`POST /api/register` e `POST /api/notify/<canal>`, com a chave em `Authorization: Bearer`. O formato está em
`server/internal/app/push.go`.
