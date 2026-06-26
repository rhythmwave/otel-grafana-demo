package main

import (
	"context"
	"fmt"
	"log"
	"math/rand"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetricgrpc"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc"
	"go.opentelemetry.io/otel/metric"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.26.0"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

var (
	tracer = otel.Tracer("otel-demo-server")
	meter  = otel.Meter("otel-demo-server")

	requestCounter   metric.Int64Counter
	durationHistogram metric.Float64Histogram
	inFlightGauge    metric.Int64UpDownCounter
)

func initMetrics() error {
	ctx := context.Background()

	var err error
	requestCounter, err = meter.Int64Counter(
		"http.requests.total",
		metric.WithDescription("Total number of HTTP requests"),
		metric.WithUnit("{request}"),
	)
	if err != nil {
		return fmt.Errorf("create request counter: %w", err)
	}

	durationHistogram, err = meter.Float64Histogram(
		"http.request.duration.ms",
		metric.WithDescription("HTTP request duration in milliseconds"),
		metric.WithUnit("ms"),
	)
	if err != nil {
		return fmt.Errorf("create duration histogram: %w", err)
	}

	inFlightGauge, err = meter.Int64UpDownCounter(
		"http.requests.in_flight",
		metric.WithDescription("Number of in-flight HTTP requests"),
		metric.WithUnit("{request}"),
	)
	if err != nil {
		return fmt.Errorf("create in-flight gauge: %w", err)
	}

	_ = ctx
	return nil
}

func initTelemetry(ctx context.Context, collectorEndpoint string) (func(context.Context) error, error) {
	// Connect to collector
	conn, err := grpc.NewClient(collectorEndpoint,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		return nil, fmt.Errorf("connect to collector: %w", err)
	}

	// Resource
	res, err := resource.Merge(
		resource.Default(),
		resource.NewWithAttributes(
			semconv.SchemaURL,
			semconv.ServiceName("otel-demo-server"),
			semconv.ServiceVersion("1.0.0"),
			attribute.String("environment", "demo"),
		),
	)
	if err != nil {
		return nil, fmt.Errorf("create resource: %w", err)
	}

	// Trace exporter
	traceExporter, err := otlptracegrpc.New(ctx,
		otlptracegrpc.WithGRPCConn(conn),
	)
	if err != nil {
		return nil, fmt.Errorf("create trace exporter: %w", err)
	}

	tp := sdktrace.NewTracerProvider(
		sdktrace.WithBatcher(traceExporter),
		sdktrace.WithResource(res),
		sdktrace.WithSampler(sdktrace.AlwaysSample()),
	)
	otel.SetTracerProvider(tp)

	// Metric exporter
	metricExporter, err := otlpmetricgrpc.New(ctx,
		otlpmetricgrpc.WithGRPCConn(conn),
	)
	if err != nil {
		return nil, fmt.Errorf("create metric exporter: %w", err)
	}

	mp := sdkmetric.NewMeterProvider(
		sdkmetric.WithReader(sdkmetric.NewPeriodicReader(metricExporter, sdkmetric.WithInterval(5*time.Second))),
		sdkmetric.WithResource(res),
	)
	otel.SetMeterProvider(mp)

	return func(ctx context.Context) error {
		if err := tp.Shutdown(ctx); err != nil {
			return err
		}
		return mp.Shutdown(ctx)
	}, nil
}

// Handlers

func healthHandler(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusOK)
	fmt.Fprintln(w, `{"status":"ok"}`)
}

func helloHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	_, span := tracer.Start(ctx, "hello-handler",
		trace.WithAttributes(
			attribute.String("user.id", r.URL.Query().Get("user_id")),
		),
	)
	defer span.End()

	// Simulate some work
	time.Sleep(time.Duration(rand.Intn(50)) * time.Millisecond)

	name := r.URL.Query().Get("name")
	if name == "" {
		name = "world"
	}

	span.SetAttributes(attribute.String("response.name", name))

	fmt.Fprintf(w, `{"message":"hello %s"}`, name)
}

func slowHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	_, span := tracer.Start(ctx, "slow-handler")
	defer span.End()

	// Simulate slow DB call
	delay := time.Duration(100+rand.Intn(400)) * time.Millisecond
	time.Sleep(delay)

	span.SetAttributes(attribute.Float64("db.duration_ms", float64(delay.Milliseconds())))

	fmt.Fprintf(w, `{"status":"done","delay_ms":%d}`, delay.Milliseconds())
}

func errorHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	_, span := tracer.Start(ctx, "error-handler")
	defer span.End()

	// Simulate random errors
	if rand.Float64() < 0.3 {
		span.SetAttributes(attribute.Bool("error", true))
		http.Error(w, `{"error":"simulated failure"}`, http.StatusInternalServerError)
		return
	}

	fmt.Fprintln(w, `{"status":"ok"}`)
}

func main() {
	// Determine collector endpoint
	collectorEndpoint := os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT")
	if collectorEndpoint == "" {
		collectorEndpoint = "localhost:4317"
	}

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	// Init telemetry
	shutdown, err := initTelemetry(ctx, collectorEndpoint)
	if err != nil {
		log.Fatalf("init telemetry: %v", err)
	}
	defer shutdown(ctx)

	if err := initMetrics(); err != nil {
		log.Fatalf("init metrics: %v", err)
	}

	// Wrap handlers with OTel instrumentation
	mux := http.NewServeMux()
	mux.Handle("GET /health", otelhttp.NewHandler(http.HandlerFunc(healthHandler), "health"))
	mux.Handle("GET /hello", otelhttp.NewHandler(http.HandlerFunc(helloHandler), "hello"))
	mux.Handle("GET /slow", otelhttp.NewHandler(http.HandlerFunc(slowHandler), "slow"))
	mux.Handle("GET /error", otelhttp.NewHandler(http.HandlerFunc(errorHandler), "error"))

	// Root handler with middleware
	handler := otelhttp.NewHandler(mux, "server",
		otelhttp.WithMeterProvider(otel.GetMeterProvider()),
	)

	srv := &http.Server{
		Addr:         ":" + port,
		Handler:      handler,
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	// Start server
	go func() {
		log.Printf("🚀 Server listening on :%s", port)
		log.Printf("📊 Collector: %s", collectorEndpoint)
		if err := srv.ListenAndServe(); err != http.ErrServerClosed {
			log.Fatalf("server: %v", err)
		}
	}()

	<-ctx.Done()
	log.Println("⏳ Shutting down...")

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer shutdownCancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Fatalf("shutdown: %v", err)
	}

	log.Println("✅ Server stopped")
}
