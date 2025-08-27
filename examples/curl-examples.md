# Exemplos de Uso com cURL

Este arquivo contém exemplos práticos de como usar a API do Sistema de Clima por CEP.

## Pré-requisitos

- Serviços rodando (execute `docker-compose up --build`)
- Chave de API do OpenWeather configurada

## Health Checks

### Service A
```bash
curl http://localhost:8080/health
```

**Resposta esperada:**
```json
{
  "status": "healthy"
}
```

### Service B
```bash
curl http://localhost:8081/health
```

**Resposta esperada:**
```json
{
  "status": "healthy"
}
```

## Service A - Endpoint Principal

### CEP Válido
```bash
curl -X POST http://localhost:8080/cep \
  -H "Content-Type: application/json" \
  -d '{"cep": "29902555"}'
```

**Resposta esperada (200):**
```json
{
  "city": "São Paulo",
  "temp_C": 28.5,
  "temp_F": 83.3,
  "temp_K": 301.65
}
```

### CEP Inválido (formato incorreto)
```bash
curl -X POST http://localhost:8080/cep \
  -H "Content-Type: application/json" \
  -d '{"cep": "123"}'
```

**Resposta esperada (422):**
```json
{
  "message": "invalid zipcode"
}
```

### CEP Não Encontrado
```bash
curl -X POST http://localhost:8080/cep \
  -H "Content-Type: application/json" \
  -d '{"cep": "99999999"}'
```

**Resposta esperada (404):**
```json
{
  "message": "can not find zipcode"
}
```

### Requisição Malformada
```bash
curl -X POST http://localhost:8080/cep \
  -H "Content-Type: application/json" \
  -d '{"invalid": "data"}'
```

**Resposta esperada (400):**
```json
{
  "error": "Invalid request format"
}
```

## Service B - Endpoint Direto

### Buscar Clima por CEP
```bash
curl -X POST http://localhost:8081/weather \
  -H "Content-Type: application/json" \
  -d '{"cep": "29902555"}'
```

**Resposta esperada (200):**
```json
{
  "city": "São Paulo",
  "temp_C": 28.5,
  "temp_F": 83.3,
  "temp_K": 301.65
}
```

## Exemplos de CEPs Brasileiros

### São Paulo - SP
```bash
curl -X POST http://localhost:8080/cep \
  -H "Content-Type: application/json" \
  -d '{"cep": "01310200"}'
```

### Rio de Janeiro - RJ
```bash
curl -X POST http://localhost:8080/cep \
  -H "Content-Type: application/json" \
  -d '{"cep": "20040020"}'
```

### Belo Horizonte - MG
```bash
curl -X POST http://localhost:8080/cep \
  -H "Content-Type: application/json" \
  -d '{"cep": "30112000"}'
```

### Brasília - DF
```bash
curl -X POST http://localhost:8080/cep \
  -H "Content-Type: application/json" \
  -d '{"cep": "70040901"}'
```

### Salvador - BA
```bash
curl -X POST http://localhost:8080/cep \
  -H "Content-Type: application/json" \
  -d '{"cep": "40026010"}'
```

## Testes de Performance

### Múltiplas Requisições Simultâneas
```bash
# Executar 5 requisições simultâneas
for i in {1..5}; do
  curl -X POST http://localhost:8080/cep \
    -H "Content-Type: application/json" \
    -d '{"cep": "29902555"}' &
done
wait
```

### Teste de Carga
```bash
# Executar 10 requisições sequenciais
for i in {1..10}; do
  echo "Requisição $i:"
  curl -X POST http://localhost:8080/cep \
    -H "Content-Type: application/json" \
    -d '{"cep": "29902555"}' \
    -w "Tempo: %{time_total}s\n"
done
```

## Testes de Validação

### CEPs com Formato Incorreto
```bash
# CEP muito curto
curl -X POST http://localhost:8080/cep \
  -H "Content-Type: application/json" \
  -d '{"cep": "123"}'

# CEP muito longo
curl -X POST http://localhost:8080/cep \
  -H "Content-Type: application/json" \
  -d '{"cep": "123456789"}'

# CEP com letras
curl -X POST http://localhost:8080/cep \
  -H "Content-Type: application/json" \
  -d '{"cep": "abc12345"}'

# CEP com caracteres especiais
curl -X POST http://localhost:8080/cep \
  -H "Content-Type: application/json" \
  -d '{"cep": "123-456"}'
```

### Requisições Malformadas
```bash
# Sem Content-Type
curl -X POST http://localhost:8080/cep \
  -d '{"cep": "29902555"}'

# JSON inválido
curl -X POST http://localhost:8080/cep \
  -H "Content-Type: application/json" \
  -d '{"cep": "29902555"'

# Campo CEP ausente
curl -X POST http://localhost:8080/cep \
  -H "Content-Type: application/json" \
  -d '{"other": "value"}'

# CEP vazio
curl -X POST http://localhost:8080/cep \
  -H "Content-Type: application/json" \
  -d '{"cep": ""}'
```

## Verificação de Observabilidade

### Verificar Zipkin
```bash
curl http://localhost:9411
```

### Verificar OTEL Collector
```bash
curl http://localhost:4318/
```

## Scripts Úteis

### Teste Completo
```bash
#!/bin/bash
echo "🧪 Teste completo do sistema..."

# Health checks
echo "1. Health checks..."
curl -s http://localhost:8080/health | jq .
curl -s http://localhost:8081/health | jq .

# Teste principal
echo "2. Teste principal..."
curl -s -X POST http://localhost:8080/cep \
  -H "Content-Type: application/json" \
  -d '{"cep": "29902555"}' | jq .

echo "✅ Teste concluído!"
```

### Monitor de Performance
```bash
#!/bin/bash
echo "⚡ Monitor de performance..."

for i in {1..5}; do
  start=$(date +%s%N)
  response=$(curl -s -X POST http://localhost:8080/cep \
    -H "Content-Type: application/json" \
    -d '{"cep": "29902555"}')
  end=$(date +%s%N)
  
  duration=$(( (end - start) / 1000000 ))
  echo "Requisição $i: ${duration}ms"
done

echo "📊 Performance média calculada"
```

## Troubleshooting

### Verificar Status dos Serviços
```bash
# Verificar se os containers estão rodando
docker-compose ps

# Ver logs dos serviços
docker-compose logs service-a
docker-compose logs service-b
docker-compose logs otel-collector
docker-compose logs zipkin
```

### Verificar Portas
```bash
# Verificar se as portas estão sendo usadas
netstat -an | grep 8080
netstat -an | grep 8081
netstat -an | grep 9411
```

### Reiniciar Serviços
```bash
# Reiniciar todos os serviços
docker-compose restart

# Reiniciar serviço específico
docker-compose restart service-a
docker-compose restart service-b
```
