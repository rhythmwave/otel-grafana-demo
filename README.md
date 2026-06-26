# OTel + Grafana Demo

A production-ready OpenTelemetry demo with Go service, OTel Collector, and Grafana stack.

## Architecture

```
┌─────────────┐     ┌──────────────────┐     ┌─────────────────────┐
│  Go Service │────▶│  OTel Collector  │────▶│  Grafana Cloud      │
│  (HTTP API) │     │  (OTLP gRPC)     │     │  ┌─ Prometheus      │
│             │     │                  │     │  ├─ Tempo           │
│  Traces     │     │  Processors:     │     │  └─ Loki (optional) │
│  Metrics    │     │  - batch         │     └─────────────────────┘
│  Logs       │     │  - memory limit  │
└─────────────┘     └──────────────────┘
```

## Quick Start

```bash
# Start everything
docker compose up -d

# Generate traffic
./scripts/traffic.sh

# Open Grafana
open http://localhost:3000
# Default login: admin / admin
```

## What's Included

- **Go HTTP service** — Instrumented with OTel SDK (traces + metrics)
- **OTel Collector** — Receives OTLP, exports to Prometheus + Tempo
- **Prometheus** — Metrics storage + query
- **Grafana** — Dashboards with pre-configured Tempo + Prometheus datasources
- **Load generator** — Synthetic traffic script

## Metrics Exposed

| Metric | Type | Description |
|--------|------|-------------|
| `http_requests_total` | Counter | Total HTTP requests |
| `http_request_duration_ms` | Histogram | Request latency |
| `http_requests_in_flight` | Gauge | Current in-flight requests |

## Dashboards

Pre-built Grafana dashboards:
- **Service Overview** — Request rate, latency P50/P95/P99, error rate
- **Trace Explorer** — Jump from metrics to traces via Tempo

## Project Structure

```
.
├── cmd/server/main.go          # Entry point
├── internal/
│   ├── handler/                # HTTP handlers
│   └── middleware/             # OTel instrumentation middleware
├── config/
│   ├── otel-collector.yaml     # Collector config
│   ├── prometheus.yml          # Prometheus config
│   └── grafana/                # Datasource provisioning
├── docker-compose.yml          # Full stack
├── Dockerfile                  # Multi-stage Go build
└── scripts/traffic.sh          # Load generator
```

## Use Cases

- **Portfolio demo** — Shows OTel + Grafana integration skills
- **Reference architecture** — Starting point for instrumenting real services
- **CKA/K8s prep** — Deploy on local Kind/Minikube cluster

## Tech Stack

- Go 1.22+
- OpenTelemetry SDK v1.28+
- OTel Collector 0.100+
- Grafana 11.x
- Prometheus 2.x
- Tempo 2.x

## License

MIT
