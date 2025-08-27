# Sistema de Clima por CEP com OpenTelemetry e Zipkin

Este projeto implementa um sistema distribuído que recebe um CEP brasileiro, identifica a cidade e retorna as informações de clima atual, implementando OpenTelemetry (OTEL) e Zipkin para observabilidade.

## Arquitetura

O sistema é composto por dois serviços principais:

- **Service A (Input)**: Recebe CEPs via HTTP POST, valida o formato e encaminha para o Service B
- **Service B (Orquestração)**: Processa CEPs válidos, busca informações de localização e clima, retornando temperaturas em Celsius, Fahrenheit e Kelvin

### Componentes de Observabilidade

- **OpenTelemetry Collector**: Recebe traces e métricas dos serviços
- **Zipkin**: Visualização de traces distribuídos

## Estrutura do Projeto

```
.
├── docker-compose.yml
├── .docker/
│   └── otel-collector-config.yaml
├── service-a/
│   ├── main.go
│   ├── Dockerfile
│   ├── go.mod
│   └── go.sum
├── service-b/
│   ├── main.go
│   ├── Dockerfile
│   ├── go.mod
│   └── go.sum
└── README.md
```

## Requisitos

- Docker e Docker Compose
- Go 1.21+
- Chave de API do WeatherAPI.com (WEATHER_API_KEY)

## Configuração

1. **Definir a chave da API do WeatherAPI.com:**

   ```bash
   export WEATHER_API_KEY=sua_chave_aqui
   ```

2. **Iniciar os serviços:**
   ```bash
   docker-compose up --build
   ```

## Endpoints

### Service A (Porta 8080)

- `POST /cep` - Recebe CEP e retorna informações de clima
- `GET /health` - Health check

**Exemplo de requisição:**

```json
{
  "cep": "29902555"
}
```

**Respostas:**

- **200**: Informações de clima
- **422**: CEP inválido
- **404**: CEP não encontrado
- **500**: Erro interno

### Service B (Porta 8081)

- `POST /weather` - Processa CEP e retorna clima
- `GET /health` - Health check

## Observabilidade

### Zipkin

Acesse a interface do Zipkin em: http://localhost:9411

### OpenTelemetry

O OTEL Collector está configurado para:

- Receber traces via OTLP (gRPC na porta 4317, HTTP na porta 4318)
- Exportar traces para Zipkin
- Processar e agrupar traces em lotes

## Desenvolvimento

### Estrutura dos Serviços

Cada serviço implementa:

- Validação de entrada
- Tracing distribuído com OpenTelemetry
- Health checks
- Logging estruturado
- Tratamento de erros padronizado

### Adicionando Novos Serviços

Para adicionar um novo serviço:

1. Criar diretório com `main.go`, `Dockerfile`, `go.mod`
2. Adicionar ao `docker-compose.yml`
3. Configurar variáveis de ambiente para OTEL
4. Implementar health check e tracing

## Testes

### Teste Básico

```bash
# Testar Service A
curl -X POST http://localhost:8080/cep \
  -H "Content-Type: application/json" \
  -d '{"cep": "29902555"}'

# Testar Service B diretamente
curl -X POST http://localhost:8081/weather \
  -H "Content-Type: application/json" \
  -d '{"cep": "29902555"}'
```

### Teste de Observabilidade

1. Fazer algumas requisições para gerar traces
2. Acessar Zipkin em http://localhost:9411
3. Visualizar traces distribuídos entre os serviços

## Troubleshooting

### Problemas Comuns

1. **Service não inicia**: Verificar logs com `docker-compose logs service-name`
2. **CEP não encontrado**: Verificar se o CEP é válido e existe
3. **Erro de API**: Verificar se `WEATHER_API_KEY` está configurada
4. **Traces não aparecem**: Verificar se OTEL Collector está rodando

### Logs

```bash
# Ver logs de todos os serviços
docker-compose logs

# Ver logs de um serviço específico
docker-compose logs service-a
docker-compose logs service-b
docker-compose logs otel-collector
docker-compose logs zipkin
```

## Contribuição

1. Fork o projeto
2. Crie uma branch para sua feature
3. Commit suas mudanças
4. Push para a branch
5. Abra um Pull Request

## Licença

Este projeto está sob a licença MIT.
