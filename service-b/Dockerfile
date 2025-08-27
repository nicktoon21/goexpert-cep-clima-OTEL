FROM golang:1.21-alpine AS builder

WORKDIR /app

# Copiar go mod files (go.sum é opcional)
COPY go.mod ./
COPY go.sum* ./

# Baixar dependências
RUN go mod download

# Copiar código fonte
COPY . .

# Build da aplicação
RUN CGO_ENABLED=0 GOOS=linux go build -a -installsuffix cgo -o main .

# Imagem final
FROM alpine:latest

RUN apk --no-cache add ca-certificates

WORKDIR /root/

# Copiar o binário compilado
COPY --from=builder /app/main .

# Expor a porta
EXPOSE 8081

# Comando para executar
CMD ["./main"]
