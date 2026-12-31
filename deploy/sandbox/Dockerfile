# Ferramentas disponíveis para os agentes nas tarefas isoladas. O Claude Code vem do runner, montado só para leitura.
# Para outro ambiente, crie uma imagem a partir desta e informe o nome no projeto:
#   FROM batuta-agent
#   RUN apt-get update && apt-get install -y --no-install-recommends default-jdk maven && rm -rf /var/lib/apt/lists/*
FROM node:22-bookworm
RUN apt-get update \
 && apt-get install -y --no-install-recommends jq ripgrep python3-pip python3-venv \
 && rm -rf /var/lib/apt/lists/*
COPY --from=golang:1.26-bookworm /usr/local/go /usr/local/go
ENV PATH=/usr/local/go/bin:$PATH
