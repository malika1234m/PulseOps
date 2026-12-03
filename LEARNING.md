# Learn Go with PulseOps

Read the examples as small snippets inside a Go function unless they declare a package, type, method, or test. Add imports from the standard library as needed.

Start with [check.go](backend/internal/monitor/check.go), then follow a completed result through [engine.go](backend/internal/monitor/engine.go), [store.go](backend/internal/repository/store.go), and [server.go](backend/internal/handler/server.go).

## Packages and modules

A package groups related Go files. A module is the versioned unit that owns packages and declares dependency versions.

```go
// In go.mod: module pulseops
package monitor
import "net/http"
var _ = http.MethodGet
```

**In PulseOps**

See [`backend/go.mod`](backend/go.mod) and [`backend/internal/monitor/check.go`](backend/internal/monitor/check.go), Check. The package boundary keeps HTTP checking reusable and internal packages private to the module.

**Interview question**

What does internal mean? Only code within the parent module tree may import that package.

**Exercise**

Run go list ./... in backend and explain which imports are standard library packages.

## Variables and data types

A variable has a static type. A short declaration infers the type from the expression.

```go
attempts := 2
var monitorID int64 = 23
_ = time.Duration(attempts) * time.Second
_ = monitorID
```

**In PulseOps**

See [`backend/cmd/server/main.go`](backend/cmd/server/main.go), number and run. Types distinguish a database identifier from a duration and force explicit conversion when units change.

**Interview question**

Where may you use :=? Inside a function, and at least one variable on the left must be new in that scope.

**Exercise**

Add a test for number that passes a value outside its configured range.

## Structs

A struct groups named fields that describe one value or dependency.

```go
type Result struct {
    Success bool
    Status  int
}
outcome := Result{Success: true, Status: 204}
fmt.Println(outcome.Status)
```

**In PulseOps**

See [`backend/internal/monitor/check.go`](backend/internal/monitor/check.go), Target and Result. Workers pass complete, typed check results to the persistence layer.

**Interview question**

What is the zero value of a struct? A value with each field set to its own zero value.

**Exercise**

Identify which Result fields carry meaningful zeros on a request timeout.

## Interfaces

An interface specifies methods a value must have. Implementations satisfy it implicitly.

```go
type Pinger interface {
    Ping(context.Context) error
}
func ready(ctx context.Context, db Pinger) bool {
    return db.Ping(ctx) == nil
}
```

**In PulseOps**

See [`backend/internal/monitor/engine.go`](backend/internal/monitor/engine.go), Store and Engine.Run. The engine can use a real repository in production and an in-memory test double in unit tests.

**Interview question**

When does a type implement an interface? When its method set includes every method in that interface.

**Exercise**

Extend the engine test store to return a synthetic scheduling error once.

## Methods

A method declares a receiver before its name, which attaches behavior to a named type.

```go
type Limits struct{ Workers int }
func (l Limits) QueueCapacity() int {
    return l.Workers
}
```

**In PulseOps**

See [`backend/internal/notification/delivery.go`](backend/internal/notification/delivery.go), Delivery.Run and Delivery.send. Methods group notification behavior with its shared dependencies.

**Interview question**

When is a pointer receiver useful? When mutating the receiver or avoiding copies of a value with identity, large data, or a lock.

**Exercise**

Compare the receivers for Delivery.Run and Server.Routes and explain the difference.

## Pointers

A pointer refers to a value’s address. A nil pointer can represent an absent optional value.

```go
var expires *time.Time
value := time.Now().Add(24 * time.Hour)
expires = &value
fmt.Println(expires.UTC())
```

**In PulseOps**

See [`backend/internal/monitor/check.go`](backend/internal/monitor/check.go), Result.TLSExpires and Check. An HTTP response may have no associated TLS expiration date.

**Interview question**

Is Go pass-by-reference? No. Go always passes by value, including when the copied value is a pointer.

**Exercise**

Explain why a pointer models optional expiration more clearly than a zero date.

## Error handling

Operations return errors as values. Handle expected failures locally and return unexpected failures to an appropriate boundary.

```go
res, err := client.Do(req)
if err != nil {
    return fmt.Errorf("send check: %w", err)
}
defer res.Body.Close()
return nil
```

**In PulseOps**

See [`backend/internal/handler/server.go`](backend/internal/handler/server.go), dbError, and backend/internal/repository/store.go, Record. The API distinguishes a missing row from an unexpected database failure without exposing internals.

**Interview question**

How do you detect a wrapped sentinel error? Use errors.Is. Use errors.As to match an error type.

**Exercise**

Locate the policy that turns pgx.ErrNoRows into a 404, then add a test for a missing monitor.

## Goroutines

A goroutine is a lightweight concurrent execution started with go or WaitGroup.Go.

```go
done := make(chan struct{})
go func() {
    defer close(done)
    fmt.Println("work finished")
}()
<-done
```

**In PulseOps**

See [`backend/internal/monitor/engine.go`](backend/internal/monitor/engine.go), Engine.Run. Several websites can be checked while others are waiting on network I/O.

**Interview question**

What happens if main returns while goroutines are running? The process exits without waiting for them.

**Exercise**

Trace the exact places where PulseOps starts background goroutines.

## Channels

Channels synchronize and transfer values between goroutines. A buffered channel can receive values until it is full.

```go
jobs := make(chan int64, 2)
select {
case jobs <- 23:
    fmt.Println("queued")
default:
    fmt.Println("queue full")
}
```

**In PulseOps**

See [`backend/internal/monitor/engine.go`](backend/internal/monitor/engine.go), Engine.Run, and backend/internal/handler/server.go, events. Bounded queues enforce backpressure and SSE channels coalesce multiple update signals.

**Interview question**

What does receiving from a closed channel return? Once buffered values are drained, the zero value and ok=false.

**Exercise**

Explain which goroutine closes jobs and what would happen if a worker closed it instead.

## WaitGroups

A WaitGroup lets one goroutine wait for work started by other goroutines to finish.

```go
var group sync.WaitGroup
for range 4 {
    group.Go(func() { fmt.Println("worker finished") })
}
group.Wait()
```

**In PulseOps**

See [`backend/cmd/server/main.go`](backend/cmd/server/main.go), run, and backend/internal/monitor/engine.go, Engine.Run. The process waits for workers and background services to stop before closing PostgreSQL.

**Interview question**

Does a WaitGroup propagate errors or cancel work? No. Use a context for cancellation and an explicit mechanism for errors.

**Exercise**

Move a test-only worker cleanup after Wait and observe which operations are guaranteed to finish.

## Mutexes

A mutex protects a shared critical section so that operations ordered within it are atomic with respect to other holders.

```go
var mu sync.Mutex
active := map[int64]bool{}
mu.Lock()
active[42] = true
mu.Unlock()
```

**In PulseOps**

See [`backend/internal/monitor/engine.go`](backend/internal/monitor/engine.go), Engine.Run. Scheduling and worker completion both access the in-flight map.

**Interview question**

Can you copy a mutex after first use? No. Use a pointer if a value owns a shared mutex.

**Exercise**

Explain why the queue send and mark-active operation both occur under the same lock.

## Worker pools

A worker pool uses a fixed number of reusable goroutines and a shared queue.

```go
jobs := make(chan int, 2)
var pool sync.WaitGroup
for range 2 {
    pool.Go(func() {
        for job := range jobs { fmt.Println(job) }
    })
}
jobs <- 1
close(jobs)
pool.Wait()
```

**In PulseOps**

See [`backend/internal/monitor/engine.go`](backend/internal/monitor/engine.go), Engine.Run. Probe bursts cannot create an unlimited number of goroutines.

**Interview question**

What happens when the queue is full in PulseOps? The scheduler leaves work due and tries again on a later tick.

**Exercise**

Run the benchmark with 1, 2, and 4 workers and compare batch time.

## Context

A context carries cancellation and deadlines through a call chain.

```go
ctx, cancel := context.WithTimeout(parent, time.Second)
defer cancel()
req, err := http.NewRequestWithContext(ctx, "GET", endpoint, nil)
_ = req
_ = err
```

**In PulseOps**

See [`backend/internal/monitor/check.go`](backend/internal/monitor/check.go), Check, and backend/cmd/server/main.go, run. A slow or canceled request cannot hold a worker indefinitely.

**Interview question**

Who should call the cancel function? The code that creates the derived context should call it when work ends.

**Exercise**

Reduce the test timeout and explain how cancellation reaches the network request.

## HTTP servers

The standard HTTP server accepts requests and dispatches them to handlers registered on a ServeMux.

```go
mux := http.NewServeMux()
mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
    w.WriteHeader(http.StatusOK)
})
server := &http.Server{Addr: ":8080", Handler: mux}
```

**In PulseOps**

See [`backend/cmd/server/main.go`](backend/cmd/server/main.go), run, and backend/internal/handler/server.go, Routes. The server controls timeouts and streams events using familiar net/http interfaces.

**Interview question**

How does ReadHeaderTimeout help? It limits how long a connection may take to send request headers.

**Exercise**

Add a test for the health endpoint with httptest.NewRecorder.

## REST APIs

REST-style HTTP endpoints use resources, standard methods, and status codes.

```go
mux.HandleFunc("GET /monitors/{id}", func(w http.ResponseWriter, r *http.Request) {
    w.Header().Set("Content-Type", "application/json")
    _ = json.NewEncoder(w).Encode(map[string]string{"id": r.PathValue("id")})
})
```

**In PulseOps**

See [`backend/internal/handler/server.go`](backend/internal/handler/server.go), Routes, and backend/internal/handler/monitors.go, monitorDetail. Explicit resource routes give the frontend stable entry points for account-scoped operations.

**Interview question**

What is idempotence? Repeating a request has the same intended server-side effect as making it once. PUT and DELETE should be idempotent by HTTP semantics.

**Exercise**

Compare a missing monitor response with an unauthenticated monitor response.

## Middleware

Middleware wraps an HTTP handler to apply behavior before or after it runs.

```go
func headers(next http.Handler) http.Handler {
    return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        w.Header().Set("X-Content-Type-Options", "nosniff")
        next.ServeHTTP(w, r)
    })
}
```

**In PulseOps**

See [`backend/internal/handler/server.go`](backend/internal/handler/server.go), auth and Routes. Routes share authentication and browser-origin checks without duplicating them in every handler.

**Interview question**

Where should authentication occur? Before a protected handler reads or changes tenant resources.

**Exercise**

Trace how `identity` reads the JWT in `backend/internal/handler/session.go`, how `authorize` checks the PostgreSQL session, and how the user ID reaches the delete query. Reuse an expired test session in the integration suite and check that it returns HTTP 401.

## Dependency injection

Pass the objects or functions a component needs explicitly. Tests can then supply controlled substitutes.

```go
func runCheck(check func() bool) string {
    if check() { return "up" }
    return "down"
}
status := runCheck(func() bool { return true })
fmt.Println(status)
```

**In PulseOps**

See [`backend/internal/monitor/engine.go`](backend/internal/monitor/engine.go), Engine.Check and Engine.Store. Tests control probe results independently from DNS, HTTP, and PostgreSQL.

**Interview question**

Do you need an injection container? No. Constructors, structs and function values often suffice.

**Exercise**

Inject a check that waits on cancellation and test that the engine exits promptly.

## Database connections

A client pool manages reusable connections. Multi-step state transitions use one transaction from the pool.

```go
tx, err := db.Begin(ctx)
if err != nil { return err }
defer tx.Rollback(ctx)
if _, err = tx.Exec(ctx, "DELETE FROM results WHERE checked_at < $1", cutoff); err != nil {
    return err
}
return tx.Commit(ctx)
```

**In PulseOps**

See [`backend/cmd/server/main.go`](backend/cmd/server/main.go), run, and backend/internal/repository/store.go, Record. Pooling limits database connections and transactions make related writes succeed or fail together.

**Interview question**

Why parameterize a SQL query? Parameters carry data independently from SQL syntax and prevent user input from becoming code.

**Exercise**

Describe which incident and outbox updates roll back if the final monitor update fails.

## Graceful shutdown

Graceful shutdown stops taking requests, cancels background work, and waits before releasing shared resources.

```go
root, stop := signal.NotifyContext(context.Background(), os.Interrupt)
defer stop()
<-root.Done()
ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
defer cancel()
_ = server.Shutdown(ctx)
```

**In PulseOps**

See [`backend/cmd/server/main.go`](backend/cmd/server/main.go), run. The server closes active streams and waits for context-aware workers before exiting.

**Interview question**

Why should the shutdown deadline use a fresh context? The signal context is already canceled.

**Exercise**

Start a check against a slow test endpoint, cancel the parent context, and observe the shutdown path.

## Unit testing

Tests are functions taking testing.T. They isolate a behavior and fail with enough detail to reproduce a regression.

```go
func TestExpiration(t *testing.T) {
    start := time.Unix(0, 0)
    end := start.Add(time.Hour)
    if end.Sub(start) != time.Hour {
        t.Fatalf("unexpected duration: %v", end.Sub(start))
    }
}
```

**In PulseOps**

See [`backend/internal/monitor/check_test.go`](backend/internal/monitor/check_test.go), TestCheck and TestRetry. Local HTTP fixtures let tests exercise success, timeout, failure, and redirect handling deterministically.

**Interview question**

What is the difference between unit and integration tests? Unit tests focus on a small behavior. Integration tests exercise boundaries such as PostgreSQL or a real HTTP server.

**Exercise**

Add a local test response that returns the wrong status without returning a server error.

## Concurrency and race conditions

A data race happens when concurrent accesses to the same memory are unordered and at least one is a write.

```go
var count atomic.Int64
var group sync.WaitGroup
for range 8 {
    group.Go(func() { count.Add(1) })
}
group.Wait()
fmt.Println(count.Load())
```

**In PulseOps**

See [`backend/cmd/server/main.go`](backend/cmd/server/main.go), run, and backend/internal/monitor/engine_test.go, TestEngineBoundsAndCancellation. Workers update metrics concurrently and the engine protects multi-step scheduling invariants with a mutex.

**Interview question**

Does passing go test -race prove every code path is race-free? No. The detector reports races from paths that ran.

**Exercise**

Temporarily remove the lock in the in-flight test fixture, run with -race, and restore the lock.
