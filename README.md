# PipelinePulse – GitHub Actions Analytics

A Kubernetes-native service that collects GitHub Actions workflow data across an organisation and exposes it through a REST API, Prometheus metrics, and Grafana dashboards.

## Architecture

```mermaid
graph TB
    subgraph "Kubernetes Cluster"
        CronJob[Collector CronJob<br/>every 15 min]
        API[API Service<br/>:8081]
        DB[(PostgreSQL 15)]
        Prometheus[Prometheus]
        Grafana[Grafana]
    end

    subgraph "External"
        GitHub[GitHub API]
    end

    CronJob -->|pulls workflow runs| GitHub
    CronJob -->|upserts| DB
    CronJob -->|exposes /metrics| Prometheus
    API -->|reads| DB
    Prometheus -->|scrapes| CronJob
    Prometheus -->|scrapes| API
    Grafana -->|queries| Prometheus
    Grafana -->|queries| DB
```

## Quick Start

### Prerequisites

- Go 1.21+
- Docker / Docker Compose
- A GitHub Personal Access Token with `repo`, `workflow`, `read:org` scopes

### Local development

```bash
# Copy and edit the config
cp config.example.yaml config.yaml
# Set github.token and github.organization

# Start full stack (PostgreSQL, collector, API, Prometheus, Grafana)
GITHUB_TOKEN=ghp_... GITHUB_ORG=your-org docker compose up

# Or build and run manually
go build -o github-actions-collector ./cmd/collector
go build -o github-actions-api       ./cmd/api

./github-actions-collector migrate          # create schema
./github-actions-collector run --once       # one-shot collection
./github-actions-api                        # start REST API on :8080
```

**Local service ports:**

| Service    | Port  |
|------------|-------|
| Collector metrics / health | 8080  |
| REST API   | 8081  |
| Grafana    | 3000  |
| Prometheus | 9090  |
| PostgreSQL | 5432  |

### Kubernetes

```bash
# Apply manifests in order
kubectl apply -f deployments/kubernetes/00-namespace-config.yaml
kubectl apply -f deployments/kubernetes/01-postgres.yaml
kubectl apply -f deployments/kubernetes/02-collector-cronjob.yaml
```

Edit the `Secret` in `00-namespace-config.yaml` to supply your GitHub token and database password before applying.

## Configuration

Configuration is loaded from a YAML file (`--config`) and overridden by environment variables with the `GHA_ANALYTICS_` prefix.

| Env variable | Default | Description |
|---|---|---|
| `GHA_ANALYTICS_GITHUB_TOKEN` | – | **Required.** GitHub PAT |
| `GHA_ANALYTICS_GITHUB_ORG` | – | **Required.** Organisation name |
| `GHA_ANALYTICS_DB_HOST` | `localhost` | PostgreSQL host |
| `GHA_ANALYTICS_DB_PORT` | `5432` | PostgreSQL port |
| `GHA_ANALYTICS_DB_USER` | `postgres` | PostgreSQL user |
| `GHA_ANALYTICS_DB_PASSWORD` | – | PostgreSQL password |
| `GHA_ANALYTICS_DB_NAME` | `github_actions_analytics` | Database name |
| `GHA_ANALYTICS_SERVER_PORT` | `8080` | HTTP port (metrics + health for collector; REST API for api service) |
| `GHA_ANALYTICS_COLLECTOR_INTERVAL` | `15m` | Collection interval |
| `GHA_ANALYTICS_COLLECTOR_INITIAL_LOOKBACK_DAYS` | `30` | Days of history on first run |
| `GHA_ANALYTICS_COLLECTOR_RETENTION_DAYS` | `90` | Days to retain data |
| `GHA_ANALYTICS_COLLECTOR_WORKERS` | `5` | Parallel workers |
| `GHA_ANALYTICS_COLLECTOR_SKIP_ARCHIVED` | `false` | Skip archived repos |
| `GHA_ANALYTICS_LOG_LEVEL` | `info` | `debug`/`info`/`warn`/`error` |
| `GHA_ANALYTICS_LOG_FORMAT` | `json` | `json` or `text` |

See `config.example.yaml` for all options.

## REST API

Base URL: `http://host:8081/api/v1`

| Method | Path | Description |
|--------|------|-------------|
| `GET` | `/health` | Health check |
| `GET` | `/api/v1/repositories` | List repositories |
| `GET` | `/api/v1/repositories/:name/runs` | Runs for a repository |
| `GET` | `/api/v1/repositories/:name/workflows` | Workflows for a repository |
| `GET` | `/api/v1/runs` | List workflow runs (filterable) |
| `GET` | `/api/v1/runs/:run_id` | Single workflow run |
| `GET` | `/api/v1/runs/:run_id/jobs` | Jobs for a run |
| `GET` | `/api/v1/stats/daily` | Daily aggregated statistics |
| `GET` | `/api/v1/stats/overview` | Last-30-day global overview |
| `GET` | `/api/v1/failures` | Failure reason aggregations |

**Common query parameters:** `limit`, `offset`, `from` (YYYY-MM-DD), `to`, `repository`, `workflow`, `branch`, `conclusion`, `status`, `event`, `scope`

Example:
```bash
curl "http://localhost:8081/api/v1/runs?repository=my-org/my-repo&conclusion=failure&from=2024-01-01&limit=20"
```

## Prometheus Metrics

The collector exposes metrics on `http://host:8080/metrics`:

| Metric | Type | Description |
|--------|------|-------------|
| `github_actions_collections_total` | Counter | Total collection cycles |
| `github_actions_collection_duration_seconds` | Histogram | Duration per cycle |
| `github_actions_collection_errors_total` | Counter | Errors by type |
| `github_actions_repositories_collected_total` | Counter | Repositories collected |
| `github_actions_workflow_runs_collected_total` | Counter | Workflow runs collected |
| `github_actions_workflow_jobs_processed_total` | Counter | Jobs processed |
| `github_actions_data_cleaned_up_total` | Counter | Records deleted |

## Collector CLI

```
github-actions-collector run [--once] [--interval 15m]   Run collector
github-actions-collector migrate                         Apply DB migrations
github-actions-collector version                         Show version

Flags:
  -c, --config string      Config file path
  -l, --log-level string   Log level (default "info")
```

## Technology Stack

| Component | Technology |
|-----------|-----------|
| Language | Go 1.21+ |
| Database | PostgreSQL 15+ |
| ORM | GORM v2 |
| REST framework | Gin |
| Config | Viper (YAML + env) |
| Logging | Logrus |
| Metrics | Prometheus Go client |
| GitHub SDK | google/go-github v58 |
| Deployment | Kubernetes 1.25+ (CronJob) |
| Monitoring | Prometheus 2.45+, Grafana 10+ |

## Project Structure

```
cmd/
  collector/   Collector binary entry point
  api/         REST API binary entry point
internal/
  api/         Gin server, route handlers
  collector/   Collection orchestration, Prometheus metrics
  config/      Viper config loading
  storage/     GORM/PostgreSQL implementation
pkg/
  github/      go-github wrapper (rate limiting, caching, converters)
  models/      GORM models, DB schema migrations
deployments/
  kubernetes/  Namespace, PostgreSQL, CronJob manifests
  prometheus/  prometheus.yml
  grafana/     Grafana datasource provisioning
scripts/
  init-db.sql  PostgreSQL initialisation
```
