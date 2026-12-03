# PulseOps

PulseOps monitors public websites and APIs, records their response times and availability, and alerts teams about outages, recoveries, and expiring TLS certificates. It is a Go modular monolith with a React workspace and shareable public status pages.

## Features

- Configure HTTP methods, expected status codes, timeouts, intervals, and incident thresholds per monitor.
- Run real HTTP checks in a bounded Go worker pool and persist results in PostgreSQL.
- View live check and incident updates through Server-Sent Events.
- Send email and Discord alerts from a durable PostgreSQL outbox and inspect delivery attempts in Notifications.
- Publish selected service health, 30 days of daily uptime, and maintenance announcements.
- Inspect process health, database readiness, and optional Prometheus and Grafana metrics.

## Screenshots

![Overview dashboard showing live check history and an active incident in a test workspace](docs/screenshots/overview.png)

[Landing page](docs/screenshots/landing.png) · [Public status page](docs/screenshots/status.png)

## Run locally

Install Docker and the Docker Compose plugin. From the repository root:

```bash
cp .env.example .env
sed -i "s/^POSTGRES_PASSWORD=.*/POSTGRES_PASSWORD=$(openssl rand -hex 24)/;s/^JWT_SECRET=.*/JWT_SECRET=$(openssl rand -hex 32)/;s/^GRAFANA_ADMIN_PASSWORD=.*/GRAFANA_ADMIN_PASSWORD=$(openssl rand -hex 24)/" .env
docker compose up --build
```

Open [http://localhost:8088](http://localhost:8088), register an account, and add an HTTPS endpoint you own or are authorized to monitor. A first check is scheduled immediately. DNS resolution and outbound HTTP/HTTPS must be available to the backend. Compose binds the app and observability UIs to loopback by default.

Run `docker compose --profile observability up --build` for Grafana on port 3000 and Prometheus on port 9090. Sign in to Grafana as `admin` with the password in `.env` and open **PulseOps monitoring engine** in the **PulseOps** folder. The provisioned dashboard shows scrape health, workers, and check attempt and failure rates. Both counters include retries.

## Architecture

```mermaid
flowchart LR
    Browser --> Nginx
    Nginx --> API["net/http REST + SSE"]
    API --> DB[("PostgreSQL")]
    Scheduler -->|"Query due monitors"| DB
    Scheduler -->|"Bounded channel"| Workers["Go worker pool"]
    Workers -->|"HTTP/S"| Endpoints["Public endpoints"]
    Workers -->|"Atomic checks, incidents and alert intents"| DB
    Workers -->|"Signal account"| API
    Delivery -->|"Read and update outbox"| DB
    Delivery --> SMTP
    Delivery --> Discord
    Prometheus -->|"Scrape /metrics"| API
    Grafana --> Prometheus
```

```mermaid
sequenceDiagram
    participant S as Scheduler
    participant W as Worker
    participant T as Target
    participant P as PostgreSQL
    participant B as Browser
    S->>P: Read due monitors
    S->>W: Admit unique monitor ID to bounded queue
    W->>T: Resolve DNS, validate addresses, check HTTP
    opt Transient read-only failure
        W->>T: Retry with backoff
    end
    W->>P: Commit result, incident transition, and alert intents
    P-->>W: Commit acknowledged
    W-->>B: Send account-scoped SSE invalidation
    B->>B: Re-fetch account data through REST
```

```mermaid
erDiagram
    USERS ||--o{ SESSIONS : signs_in
    USERS ||--o{ MONITORS : owns
    MONITORS ||--o{ RESULTS : produces
    MONITORS ||--o{ INCIDENTS : triggers
    USERS ||--o{ NOTIFICATION_CHANNELS : configures
    NOTIFICATION_CHANNELS ||--o{ NOTIFICATION_HISTORY : receives
    MONITORS ||--o{ NOTIFICATION_HISTORY : emits
    USERS ||--o{ STATUS_PAGES : publishes
    STATUS_PAGES ||--o{ STATUS_PAGE_MONITORS : includes
    MONITORS ||--o{ STATUS_PAGE_MONITORS : appears_on
    STATUS_PAGES ||--o{ MAINTENANCE : announces
```

| Path | Responsibility |
| --- | --- |
| `backend/cmd/server` | Configuration, structured logging, process lifecycle, health and metrics |
| `backend/internal/monitor` | HTTP checks, egress policy, scheduling, bounded work and retries |
| `backend/internal/repository` | Due queries, transactional results, incident transitions and alert intents |
| `backend/internal/handler` | REST routes, JWT authentication, ownership, streaming and input validation |
| `backend/internal/notification` | Outbox polling and email or Discord delivery |
| `backend/migrations` | Embedded SQL schema |
| `frontend/src` | React, TypeScript, Vite, Tailwind, Radix-based shadcn components, Recharts and Lucide |
| `infrastructure` | Nginx deployment config, Prometheus scraping and Grafana datasource |
| `docs` | [API](docs/API.md), [engineering](docs/ENGINEERING.md), [EC2 deployment](docs/DEPLOYMENT.md), screenshots |

Handlers own HTTP-facing SQL projections, and the repository owns scheduler writes and incident transitions. The scheduler and checker share one package because admission, cancellation, and check outcomes are developed and tested together.

## Configuration

| Variable | Purpose |
| --- | --- |
| `POSTGRES_DB`, `POSTGRES_USER`, `POSTGRES_PASSWORD` | Compose PostgreSQL credentials. Use a hex password so it is safe in a connection URL. |
| `DATABASE_URL` | PostgreSQL DSN for a directly started Go server. Compose supplies this automatically. |
| `JWT_SECRET` | 32 bytes minimum. Generate a fresh value for each deployment. |
| `COOKIE_SECURE` | Set to `true` behind HTTPS and `false` for local HTTP. |
| `APP_PORT`, `LISTEN_ADDR` | Compose frontend port (8088 by default) and direct Go listener (8080 by default). |
| `MONITOR_WORKERS` | Fixed workers and queue capacity, default 8, range 1–64. |
| `RETENTION_DAYS` | Monitoring results retention, default 90 days, range 1–365. |
| `SMTP_ADDRESS`, `SMTP_FROM`, `SMTP_USER`, `SMTP_PASSWORD` | Email relay using STARTTLS and optional SMTP authentication. |
| `GRAFANA_PORT`, `GRAFANA_ADMIN_PASSWORD` | Local Grafana port and initial administrator password for the observability profile. |

## API and testing

See [API reference](docs/API.md) for requests, responses, authentication, and SSE. Start with [LEARNING.md](LEARNING.md) for a guided tour of the Go code.

```bash
cd backend
go fmt ./...
go vet ./...
go test ./...
go test -race ./...
go test -run '^$' -bench BenchmarkHTTPChecks -benchtime=3x ./internal/monitor
```

For the PostgreSQL integration suite:

```bash
docker run --rm -d --name pulseops-test-db -p 127.0.0.1:55432:5432 \
  -e POSTGRES_USER=pulseops -e POSTGRES_PASSWORD=test-only \
  -e POSTGRES_DB=pulseops_test postgres:16-alpine
until docker exec pulseops-test-db pg_isready -U pulseops -d pulseops_test; do sleep 1; done
cd backend
TEST_DATABASE_URL='postgres://pulseops:test-only@127.0.0.1:55432/pulseops_test?sslmode=disable' go test -race ./...
docker stop pulseops-test-db
```

The integration suite creates an isolated PostgreSQL schema. The benchmark compares one worker and four workers for batches of 16 simulated HTTP requests with a fixed delay. It measures local behavior and should be rerun on the machine whose results you want to report.

```bash
cd frontend
npm ci
npm run lint
npm run typecheck
npm test
npm run build
npx playwright install chromium
npm run test:e2e
```

Start PulseOps before running Playwright. The end-to-end test uses a reserved `.invalid` domain to exercise incident detection without contacting a real website. The Go integration test uses a local HTTP fixture to verify response handling and recovery. Override the target with `PULSEOPS_TEST_ENDPOINT` and the app URL with `PULSEOPS_E2E_URL`.

## Engineering decisions

- A fixed-size queue applies backpressure. The scheduler deduplicates in-flight monitor IDs, and a PostgreSQL advisory lock keeps the engine and outbox on one active process per database.
- Result persistence, incident transitions, and notification creation commit in the same transaction. An edit or pause invalidates an older result through a monitor revision number.
- The HTTP dialer validates resolved addresses and dials only those addresses. Each redirect is checked before it is followed. HTTP is limited to port 80 and HTTPS to port 443.
- Account resources are scoped by user ID in SQL. Credentials are hashed with bcrypt and the browser uses an HttpOnly SameSite Strict JWT cookie. PostgreSQL tracks active sessions so logout and password changes revoke old tokens.
- The service is designed for a single regional instance. Distributed leases, segmented egress, long-term aggregates, and multi-region probes are future improvements.

See [Engineering notes](docs/ENGINEERING.md), [AWS EC2 deployment](docs/DEPLOYMENT.md), and [Development progress](DEVELOPMENT_PROGRESS.md).
