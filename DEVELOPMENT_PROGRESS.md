# Development progress

## Implementation plan and completed phases

1. Initialize an empty repository on `feat/pulseops` and establish the Go module, application entry point, and React workspace.
2. Build and test HTTP/S checking, public-address validation, DNS pinning, timeouts, retries, and a bounded worker pool.
3. Add PostgreSQL schema migrations, retention, historical queries, and transactional check persistence.
4. Add tenant-scoped REST APIs, account sessions, and authentication rate limits.
5. Connect the scheduler to automatic incident creation and recovery.
6. Build the responsive React landing page, authentication, dashboard, monitors, incidents, and settings.
7. Add SSE, notification channels and outbox, public status pages, and maintenance.
8. Run the Go race checks, PostgreSQL integration, frontend and Chromium workflows. Reproduce the local HTTP fan-out benchmark.
9. Add Compose, Docker images, Nginx, CI, and optional observability.
10. Add architecture, API, deployment, screenshots, and an implementation-linked Go study guide.

## Known limitations and follow-up

- The Cloud environment did not complete direct HTTPS checks against the public example endpoint. The running application correctly recorded the connection failure and opened an incident. The healthy, slow, and failing HTTP cases were verified separately against local fixtures.
- Live SMTP and Discord provider deliveries require a configured relay and webhook. The suite covers durable alert creation and a local Discord-protocol fixture.
- An alert can be delivered twice if the provider accepts it and the outbox cannot save the result. Add provider-level idempotency where supported.
- Deployments use one active scheduler per database and one region. Add database leases and a distributed event bus before horizontal scaling.
- Monitor retention deletes old rows in 5,000-row batches each hour. Evaluate partition expiration with higher-volume data.
- No EC2 instance was provisioned. To verify a deployment on an existing instance, follow [the EC2 guide](docs/DEPLOYMENT.md).

## Verification

- Backend passed formatting, `go vet ./...`, `go test ./...` and `go test -race ./...`, with PostgreSQL integration enabled. The database suite covered tenant isolation, settings, result retention, deduplication, incident recovery, and SSE.
- The HTTP benchmark ran three batches per sub-benchmark. This Cloud run measured approximately 185 ms per 16-request batch with one worker and 42.6 ms with four workers.
- Frontend linting, TypeScript checking, two component tests and the production build passed. Chromium verified the registration-to-public-status flow and mobile navigation.
- Docker images built with the Cloud session CA mounted as a build secret for registry access. The CA override was kept outside the repository.

## Release audit

- Added database-backed JWT revocation, password-change session rotation, and SSE heartbeat and revocation tests.
- Made expected redirect statuses observable and prevented mutation-capable checks from following redirects. The check result distinguishes DNS, certificate, timeout, and redirect-policy failures.
- Exposed account-scoped alert delivery history, added a Grafana dashboard, and moved Compose, Prometheus, Grafana, and browser smoke tests into GitHub Actions.
- Expanded verification to include actual healthy and failed responses from a local HTTP fixture, session invalidation, delivery history, and publishing and unpublishing a status page with maintenance.
- Confirmed the full browser flow on the Vite development server and on the Compose stack. The regression check covers navigating between protected views while live updates are active.
- The frontend production build, ESLint, TypeScript, component tests, and dependency audit passed. The audit reported zero npm vulnerabilities.
