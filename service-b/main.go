package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"regexp"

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

type ViaCEPResponse struct {
	CEP         string `json:"cep"`
	Logradouro  string `json:"logradouro"`
	Complemento string `json:"complemento"`
	Bairro      string `json:"bairro"`
	Localidade  string `json:"localidade"`
	UF          string `json:"uf"`
	IBGE        string `json:"ibge"`
	GIA         string `json:"gia"`
	DDD         string `json:"ddd"`
	SIAFI       string `json:"siafi"`
}

type WeatherAPIResponse struct {
	Location struct {
		Name string `json:"name"`
	} `json:"location"`
	Current struct {
		TempC float64 `json:"temp_c"`
		TempF float64 `json:"temp_f"`
	} `json:"current"`
}

var (
	tracer        trace.Tracer
	weatherAPIKey string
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
			semconv.ServiceName("service-b"),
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
	tracer = tp.Tracer("service-b")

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

func searchCEP(ctx context.Context, cep string) (*ViaCEPResponse, error) {
	_, span := tracer.Start(ctx, "search_cep")
	defer span.End()

	// Adicionar atributos ao span
	span.SetAttributes(semconv.HTTPMethod("GET"))
	span.SetAttributes(semconv.HTTPURL(fmt.Sprintf("https://viacep.com.br/ws/%s/json/", cep)))

	// Fazer requisição para a API ViaCEP
	url := fmt.Sprintf("https://viacep.com.br/ws/%s/json/", cep)
	resp, err := http.Get(url)
	if err != nil {
		span.RecordError(err)
		return nil, fmt.Errorf("failed to fetch CEP data: %v", err)
	}
	defer resp.Body.Close()

	// Adicionar status code ao span
	span.SetAttributes(semconv.HTTPStatusCode(resp.StatusCode))

	// Verificar se a resposta foi bem-sucedida
	if resp.StatusCode != http.StatusOK {
		errorMsg := fmt.Sprintf("CEP API returned status %d", resp.StatusCode)
		span.RecordError(fmt.Errorf("%s", errorMsg))
		return nil, fmt.Errorf("%s", errorMsg)
	}

	// Ler o corpo da resposta
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		span.RecordError(err)
		return nil, fmt.Errorf("failed to read response body: %v", err)
	}

	// Verificar se o CEP foi encontrado
	if string(body) == `{"erro":true}` {
		span.RecordError(fmt.Errorf("CEP not found"))
		return nil, fmt.Errorf("CEP not found")
	}

	// Decodificar a resposta
	var viaCEPResp ViaCEPResponse
	if err := json.Unmarshal(body, &viaCEPResp); err != nil {
		span.RecordError(err)
		return nil, fmt.Errorf("failed to unmarshal CEP response: %v", err)
	}

	// Verificar se o CEP tem localidade
	if viaCEPResp.Localidade == "" {
		span.RecordError(fmt.Errorf("CEP has no locality"))
		return nil, fmt.Errorf("CEP has no locality")
	}

	return &viaCEPResp, nil
}

func getWeather(ctx context.Context, city string) (*WeatherAPIResponse, error) {
	_, span := tracer.Start(ctx, "get_weather")
	defer span.End()

	// Codificar o nome da cidade para URL (tratar espaços e caracteres especiais)
	encodedCity := url.QueryEscape(city)

	// Adicionar atributos ao span
	span.SetAttributes(semconv.HTTPMethod("GET"))
	span.SetAttributes(semconv.HTTPURL(fmt.Sprintf("https://api.weatherapi.com/v1/current.json?key=%s&q=%s", weatherAPIKey, encodedCity)))

	// Fazer requisição para a API WeatherAPI.com
	apiURL := fmt.Sprintf("https://api.weatherapi.com/v1/current.json?key=%s&q=%s", weatherAPIKey, encodedCity)
	resp, err := http.Get(apiURL)
	if err != nil {
		span.RecordError(err)
		return nil, fmt.Errorf("failed to fetch weather data: %v", err)
	}
	defer resp.Body.Close()

	// Adicionar status code ao span
	span.SetAttributes(semconv.HTTPStatusCode(resp.StatusCode))

	// Verificar se a resposta foi bem-sucedida
	if resp.StatusCode != http.StatusOK {
		errorMsg := fmt.Sprintf("weather API returned status %d", resp.StatusCode)
		span.RecordError(fmt.Errorf("%s", errorMsg))
		return nil, fmt.Errorf("%s", errorMsg)
	}

	// Ler o corpo da resposta
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		span.RecordError(err)
		return nil, fmt.Errorf("failed to read weather response body: %v", err)
	}

	// Decodificar a resposta
	var weatherResp WeatherAPIResponse
	if err := json.Unmarshal(body, &weatherResp); err != nil {
		span.RecordError(err)
		return nil, fmt.Errorf("failed to unmarshal weather response: %v", err)
	}

	return &weatherResp, nil
}

func convertTemperatures(tempC float64) (float64, float64) {
	// Converter Celsius para Fahrenheit
	tempF := (tempC * 9 / 5) + 32

	// Converter Celsius para Kelvin
	tempK := tempC + 273.15

	return tempF, tempK
}

func handleWeather(c *gin.Context) {
	ctx := c.Request.Context()
	spanCtx, span := tracer.Start(ctx, "handle_weather_request")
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

	// Buscar informações do CEP
	viaCEPResp, err := searchCEP(spanCtx, req.CEP)
	if err != nil {
		span.RecordError(err)
		if err.Error() == "CEP not found" {
			span.SetAttributes(semconv.HTTPStatusCode(404))
			c.JSON(http.StatusNotFound, gin.H{"message": "can not find zipcode"})
			return
		}
		span.SetAttributes(semconv.HTTPStatusCode(500))
		c.JSON(http.StatusInternalServerError, gin.H{"message": "Failed to search CEP"})
		return
	}

	// Buscar informações do clima
	weatherResp, err := getWeather(spanCtx, viaCEPResp.Localidade)
	if err != nil {
		span.RecordError(err)
		span.SetAttributes(semconv.HTTPStatusCode(500))
		c.JSON(http.StatusInternalServerError, gin.H{"message": "Failed to get weather data"})
		return
	}

	// Converter temperatura para Kelvin
	tempK := weatherResp.Current.TempC + 273.15

	// Criar resposta
	response := WeatherResponse{
		City:  viaCEPResp.Localidade,
		TempC: weatherResp.Current.TempC,
		TempF: weatherResp.Current.TempF,
		TempK: tempK,
	}

	// Retornar sucesso
	span.SetAttributes(semconv.HTTPStatusCode(200))
	c.JSON(http.StatusOK, response)
}

func main() {
	// Inicializar o tracer
	cleanup := initTracer()
	defer cleanup()

	// Obter a chave da API do OpenWeather
	weatherAPIKey = os.Getenv("WEATHER_API_KEY")
	if weatherAPIKey == "" {
		log.Fatal("WEATHER_API_KEY environment variable is required")
	}

	// Configurar o Gin
	gin.SetMode(gin.ReleaseMode)
	r := gin.Default()

	// Adicionar middleware para logging
	r.Use(gin.Logger())
	r.Use(gin.Recovery())

	// Rota para buscar clima por CEP
	r.POST("/weather", handleWeather)

	// Rota de health check
	r.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "healthy"})
	})

	port := ":8081"
	log.Printf("Service B starting on port %s", port)
	log.Printf("Weather API Key configured: %s", weatherAPIKey[:10]+"...")

	if err := r.Run(port); err != nil {
		log.Fatalf("Failed to start server: %v", err)
	}
}
