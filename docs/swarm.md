# Servidor no Docker Swarm

Para quem já tem um Swarm com um proxy cuidando do HTTPS. Sem isso, o caminho mais simples é
[Servidor para várias máquinas](servidor.md), que também explica o papel do servidor e dos runners.

O Batuta roda em uma cópia só, e o MySQL fica preso a um nó, onde estão os dados.

## 1. Imagem

Construa a partir da raiz do projeto e envie a um registro que os nós alcancem:

```sh
docker build -f deploy/server/Dockerfile -t registro.exemplo.com/batuta:1 .
docker push registro.exemplo.com/batuta:1
```

## 2. Publicar

Em um nó manager:

```sh
git clone https://github.com/ricardobocchi/batuta.git && cd batuta
deploy/swarm/deploy.sh    # na primeira vez, cria deploy/swarm/.env
```

Preencha `deploy/swarm/.env` com a imagem, a rede overlay do proxy e o nó do banco. Depois:

- **Para trazer os dados** de uma máquina que já usa o Batuta, interrompa os agentes e gere o arquivo nela, com
  `systemctl --user stop batuta-runner batuta-server` e `make export`. Copie-o por `scp` e rode:

  ```sh
  deploy/swarm/deploy.sh batuta-mudanca-….tar
  ```

- **Para começar do zero:**

  ```sh
  deploy/swarm/deploy.sh
  docker service logs batuta_app 2>&1 | grep Senha    # a senha do root
  ```

O arquivo de mudança contém as conversas e a chave das **Variáveis**: apague-o depois. A importação só aceita um banco
vazio.

A pasta `deploy/swarm/secrets/` guarda as senhas e a chave que abre as **Variáveis**. Faça uma cópia dela em outro lugar
seguro: sem `secret.key`, as variáveis secretas e a verificação em duas etapas se perdem. O git a ignora.

## 3. Proxy

Na rede do proxy, o Batuta atende por `batuta`, na porta 8090. Com o nginx:

```nginx
server {
    listen 443 ssl;
    server_name batuta.exemplo.com;
    resolver 127.0.0.11 valid=30s;

    ssl_certificate /etc/letsencrypt/live/batuta.exemplo.com/fullchain.pem;
    ssl_certificate_key /etc/letsencrypt/live/batuta.exemplo.com/privkey.pem;

    location / {
        set $upstream http://batuta:8090;
        proxy_pass $upstream;
        proxy_http_version 1.1;
        proxy_set_header Host $host;
        # Só o endereço visto pelo proxy: o que vem do navegador pode ser forjado para burlar o limite de tentativas.
        proxy_set_header X-Forwarded-For $remote_addr;
        # Os runners se conectam por WebSocket.
        proxy_set_header Upgrade $http_upgrade;
        proxy_set_header Connection $connection_upgrade;
        proxy_read_timeout 1h;
        proxy_send_timeout 1h;
        add_header Strict-Transport-Security "max-age=31536000" always;
    }
}
```

O `$connection_upgrade` precisa desta regra no bloco `http`:

```nginx
map $http_upgrade $connection_upgrade {
    default upgrade;
    ''      close;
}
```

Emita o certificado **antes** de incluir o bloco: sem os arquivos dele, o nginx não inicia, e os outros sites caem junto.

Abra o endereço e entre. O servidor só libera o painel depois que você ativa a
[verificação em duas etapas](uso.md#verificação-em-duas-etapas). Em seguida,
[conecte as máquinas](servidor.md#conectar-as-máquinas).

## Mudar a configuração e atualizar

Edite `deploy/swarm/secrets/batuta.env` (Forgejo, GitHub e [notificações](aplicativo.md#notificações)) ou a imagem em
`deploy/swarm/.env` e rode `deploy/swarm/deploy.sh` de novo. Use uma tag nova a cada versão.

## Backup

No nó do banco:

```sh
BATUTA_SERVICE=batuta_mysql deploy/backup.sh
```

## Comandos de manutenção

No nó em que o Batuta está rodando (`docker service ps batuta_app`):

```sh
app=$(docker ps -q --filter label=com.docker.swarm.service.name=batuta_app)
docker exec $app /batuta reset-2fa root    # perdi o celular e os códigos de recuperação
docker exec $app /batuta test-push root    # testa as notificações
```
