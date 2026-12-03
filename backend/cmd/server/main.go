package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"pulseops/internal/handler"
	"pulseops/internal/monitor"
	"pulseops/internal/notification"
	"pulseops/internal/repository"
	"pulseops/migrations"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	if err := run(); err != nil {
		slog.Error("server stopped", "error", err)
		os.Exit(1)
	}
}

func number(name string, fallback, minimum, maximum int) (int, error) {
	raw := os.Getenv(name)
	if raw == "" {
		return fallback, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < minimum || n > maximum {
		return 0, fmt.Errorf("%s must be between %d and %d", name, minimum, maximum)
	}
	return n, nil
}

func run() error {
	secret := os.Getenv("JWT_SECRET")
	if len(secret) < 32 {
		return fmt.Errorf("JWT_SECRET must contain at least 32 bytes")
	}
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		return fmt.Errorf("DATABASE_URL is required")
	}
	workerCount, err := number("MONITOR_WORKERS", 8, 1, 64)
	if err != nil {
		return err
	}
	days, err := number("RETENTION_DAYS", 90, 1, 365)
	if err != nil {
		return err
	}
	secure := os.Getenv("COOKIE_SECURE") != "false"
	smtpFrom := os.Getenv("SMTP_FROM")
	if smtpFrom != "" && !handler.ValidEmail(smtpFrom) {
		return fmt.Errorf("SMTP_FROM must be a plain email address")
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	startup, done := context.WithTimeout(ctx, 20*time.Second)
	defer done()
	config, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return fmt.Errorf("invalid DATABASE_URL")
	}
	config.ConnConfig.RuntimeParams["timezone"] = "UTC"
	config.ConnConfig.RuntimeParams["statement_timeout"] = "8000"
	db, err := pgxpool.NewWithConfig(startup, config)
	if err != nil {
		return err
	}
	defer db.Close()

	// A dedicated session lock makes this a single monitoring and delivery process per database.
	lock, err := db.Acquire(startup)
	if err != nil {
		return err
	}
	defer lock.Release()
	var acquired bool
	if err = lock.QueryRow(startup, "SELECT pg_try_advisory_lock(663485022)").Scan(&acquired); err != nil {
		return err
	}
	if !acquired {
		return fmt.Errorf("another PulseOps instance owns the database scheduler")
	}
	if err = migrations.Apply(startup, db); err != nil {
		return err
	}

	api := &handler.Server{DB: db, Secret: []byte(secret), Secure: secure}
	routes := api.Routes()
	mux := http.NewServeMux()
	mux.Handle("/", routes)
	var checks, failures atomic.Uint64
	mux.HandleFunc("GET /metrics", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; version=0.0.4")
		fmt.Fprintf(w, "# TYPE pulseops_checks_total counter\npulseops_checks_total %d\n# TYPE pulseops_failed_checks_total counter\npulseops_failed_checks_total %d\n# TYPE pulseops_workers gauge\npulseops_workers %d\n", checks.Load(), failures.Load(), workerCount)
	})
	checker := monitor.Client()
	webhooks := monitor.Client()
	webhooks.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	engine := monitor.Engine{
		Store: repository.Store{DB: db}, Workers: workerCount, Retention: time.Duration(days) * 24 * time.Hour, Changed: api.Changed,
		Check: func(ctx context.Context, target monitor.Target) monitor.Result {
			result := monitor.Check(ctx, checker, target)
			checks.Add(1)
			if !result.Success {
				failures.Add(1)
			}
			return result
		},
	}
	delivery := notification.Delivery{DB: db, Changed: api.Changed, Webhooks: webhooks, SMTPAddress: os.Getenv("SMTP_ADDRESS"),
		SMTPUser: os.Getenv("SMTP_USER"), SMTPPassword: os.Getenv("SMTP_PASSWORD"), From: smtpFrom}
	address := os.Getenv("LISTEN_ADDR")
	if address == "" {
		address = ":8080"
	}
	server := &http.Server{Addr: address, Handler: mux, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second,
		WriteTimeout: 20 * time.Second, IdleTimeout: 60 * time.Second, BaseContext: func(net.Listener) context.Context { return ctx }}
	var background sync.WaitGroup
	background.Go(func() { engine.Run(ctx) })
	background.Go(func() { delivery.Run(ctx) })
	// A lost lock session must stop the scheduler before another instance takes over.
	background.Go(func() {
		ticker := time.NewTicker(5 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				probe, stop := context.WithTimeout(ctx, 3*time.Second)
				err := lock.Conn().Ping(probe)
				stop()
				if err != nil {
					if ctx.Err() == nil {
						slog.Error("scheduler lock connection lost", "error", err)
					}
					cancel()
					return
				}
			}
		}
	})
	stopped := make(chan error, 1)
	go func() {
		slog.Info("PulseOps listening", "address", server.Addr, "workers", workerCount)
		stopped <- server.ListenAndServe()
	}()
	select {
	case <-ctx.Done():
	case err = <-stopped:
		cancel()
	}
	shutdown, stop := context.WithTimeout(context.Background(), 10*time.Second)
	defer stop()
	shutdownErr := server.Shutdown(shutdown)
	background.Wait()
	if err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return shutdownErr
}
