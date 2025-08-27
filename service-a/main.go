package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"regexp"
	"time"

	"github.com/gin-gonic/gin"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.17.0"
	"go.opentelemetry.io/otel/trace"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

type CEPRequest struct {
	CEP string `json:"cep" binding:"required"`
}

type WeatherResponse struct {
	City  string  `json:"city"`
	TempC float64 `json:"temp_C"`
	TempF float64 `json:"temp_F"`
	TempK float64 `json:"temp_K"`
}

var (
	tracer      trace.Tracer
	serviceBURL string
)

func initTracer() func() {
	ctx := context.Background()

	// Configurar o endpoint do OTEL Collector
	otlpEndpoint := os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT")
	if otlpEndpoint == "" {
		otlpEndpoint = "localhost:4317"
	}

	// Remover o protocolo http:// se presente
	if len(otlpEndpoint) > 7 && otlpEndpoint[:7] == "http://" {
		otlpEndpoint = otlpEndpoint[7:]
	}

	// Criar o cliente OTLP
	conn, err := grpc.DialContext(ctx, otlpEndpoint, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		log.Printf("Warning: Failed to create gRPC connection to collector: %v", err)
		log.Printf("Continuing without tracing...")
		return func() {}
	}

	// Criar o exporter OTLP
	exporter, err := otlptracegrpc.New(ctx, otlptracegrpc.WithGRPCConn(conn))
	if err != nil {
		log.Fatalf("Failed to create OTLP exporter: %v", err)
	}

	// Configurar o resource
	res, err := resource.New(ctx,
		resource.WithAttributes(
			semconv.ServiceName("service-a"),
		),
	)
	if err != nil {
		log.Fatalf("Failed to create resource: %v", err)
	}

	// Configurar o TracerProvider
	tp := sdktrace.NewTracerProvider(
		sdktrace.WithBatcher(exporter),
		sdktrace.WithResource(res),
	)
	otel.SetTracerProvider(tp)

	// Configurar o tracer global
	tracer = tp.Tracer("service-a")

	return func() {
		if err := tp.Shutdown(ctx); err != nil {
			log.Printf("Error shutting down tracer provider: %v", err)
		}
	}
}

func validateCEP(cep string) bool {
	// Validar se contém exatamente 8 dígitos
	matched, _ := regexp.MatchString(`^\d{8}$`, cep)
	return matched
}

func forwardToServiceB(ctx context.Context, cep string) (*WeatherResponse, error) {
	spanCtx, span := tracer.Start(ctx, "forward_to_service_b")
	defer span.End()

	// Adicionar atributos ao span
	span.SetAttributes(semconv.HTTPMethod("POST"))
	span.SetAttributes(semconv.HTTPURL(serviceBURL))

	// Preparar a requisição
	reqBody := CEPRequest{CEP: cep}
	jsonData, err := json.Marshal(reqBody)
	if err != nil {
		span.RecordError(err)
		return nil, fmt.Errorf("failed to marshal request: %v", err)
	}

	// Criar a requisição HTTP
	req, err := http.NewRequestWithContext(spanCtx, "POST", serviceBURL+"/weather", bytes.NewBuffer(jsonData))
	if err != nil {
		span.RecordError(err)
		return nil, fmt.Errorf("failed to create request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")

	// Fazer a requisição
	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		span.RecordError(err)
		return nil, fmt.Errorf("failed to make request: %v", err)
	}
	defer resp.Body.Close()

	// Adicionar status code ao span
	span.SetAttributes(semconv.HTTPStatusCode(resp.StatusCode))

	// Verificar o status da resposta
	if resp.StatusCode != http.StatusOK {
		var errorResp map[string]string
		if err := json.NewDecoder(resp.Body).Decode(&errorResp); err != nil {
			return nil, fmt.Errorf("service B returned status %d", resp.StatusCode)
		}

		// Verificar se há uma mensagem de erro válida
		errorMessage, exists := errorResp["message"]
		if !exists || errorMessage == "" {
			errorMessage = "unknown error"
		}

		return nil, fmt.Errorf("service B error: %s", errorMessage)
	}

	// Decodificar a resposta
	var weatherResp WeatherResponse
	if err := json.NewDecoder(resp.Body).Decode(&weatherResp); err != nil {
		span.RecordError(err)
		return nil, fmt.Errorf("failed to decode response: %v", err)
	}

	return &weatherResp, nil
}

func handleCEP(c *gin.Context) {
	ctx := c.Request.Context()
	spanCtx, span := tracer.Start(ctx, "handle_cep_request")
	defer span.End()

	var req CEPRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		span.SetAttributes(semconv.HTTPStatusCode(400))
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request format"})
		return
	}

	// Adicionar CEP ao span
	span.SetAttributes(semconv.HTTPMethod("POST"))

	// Validar o CEP
	if !validateCEP(req.CEP) {
		span.SetAttributes(semconv.HTTPStatusCode(422))
		span.RecordError(fmt.Errorf("invalid zipcode: %s", req.CEP))
		c.JSON(http.StatusUnprocessableEntity, gin.H{"message": "invalid zipcode"})
		return
	}

	// Encaminhar para o Serviço B
	weatherResp, err := forwardToServiceB(spanCtx, req.CEP)
	if err != nil {
		span.RecordError(err)
		// Se o erro vier do Serviço B, retornar o status apropriado
		if err.Error() == "service B error: invalid zipcode" {
			span.SetAttributes(semconv.HTTPStatusCode(422))
			c.JSON(http.StatusUnprocessableEntity, gin.H{"message": "invalid zipcode"})
			return
		}
		if err.Error() == "service B error: can not find zipcode" {
			span.SetAttributes(semconv.HTTPStatusCode(404))
			c.JSON(http.StatusNotFound, gin.H{"message": "can not find zipcode"})
			return
		}
		span.SetAttributes(semconv.HTTPStatusCode(500))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Internal server error"})
		return
	}

	// Retornar sucesso
	span.SetAttributes(semconv.HTTPStatusCode(200))
	c.JSON(http.StatusOK, weatherResp)
}

func main() {
	// Inicializar o tracer
	cleanup := initTracer()
	defer cleanup()

	// Obter a URL do Serviço B
	serviceBURL = os.Getenv("SERVICE_B_URL")
	if serviceBURL == "" {
		serviceBURL = "http://localhost:8081"
	}

	// Configurar o Gin
	gin.SetMode(gin.ReleaseMode)
	r := gin.Default()

	// Adicionar middleware para logging
	r.Use(gin.Logger())
	r.Use(gin.Recovery())

	// Rota para receber CEPs
	r.POST("/cep", handleCEP)

	// Rota de health check
	r.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "healthy"})
	})

	port := ":8080"
	log.Printf("Service A starting on port %s", port)
	log.Printf("Service B URL: %s", serviceBURL)

	if err := r.Run(port); err != nil {
		log.Fatalf("Failed to start server: %v", err)
	}
}
