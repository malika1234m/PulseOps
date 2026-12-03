# Working on PulseOps

- Use simple Go and keep the application a modular monolith. Use context cancellation, explicit errors, slog and parameterized SQL.
- Keep scheduler concurrency bounded and prevent overlapping checks. Keep checks, incident transitions and notification intents atomic. Document where goroutines and channels deliberately share state.
- Keep monitoring HTTP/S egress restricted to validated public addresses, default ports, and validated redirects. Preserve tenant ownership on all protected resource mutations and reads. Keep secrets out of source, screenshots, logs and test fixtures.
- Use real PostgreSQL and HTTP integrations for application behavior. Label reproducible test data. Never present simulated metrics or benchmarks as production observations.
- Test Go with go fmt, go vet, go test and the race detector. Enable TEST_DATABASE_URL for integration tests. Use lint, type checking, tests and the production build on frontend changes.
- Keep README.md, LEARNING.md, and DEVELOPMENT_PROGRESS.md current. Explain new Go concepts with working snippets, implementation file and function references, interview questions and exercises.
- Work on feature branches and preserve unrelated changes. Never provision paid infrastructure without explicit approval.
