# Servidor do Batuta com o painel embutido. Construa a partir da raiz do projeto.
FROM node:24-alpine AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY docs /src/docs
COPY web .
RUN npm run build

FROM golang:1.26-alpine AS server
WORKDIR /src/server
COPY server/go.mod server/go.sum ./
RUN go mod download
COPY server .
COPY --from=web /src/server/internal/webui/dist ./internal/webui/dist
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /batuta ./cmd/batuta && mkdir /data

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=server /batuta /batuta
# A chave que cifra as variáveis e a verificação em duas etapas.
COPY --from=server --chown=nonroot:nonroot /data /data
VOLUME /data
ENV BATUTA_ADDR=0.0.0.0:8090 BATUTA_KEY_FILE=/data/secret.key
EXPOSE 8090
ENTRYPOINT ["/batuta"]
