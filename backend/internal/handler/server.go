package handler

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/time/rate"
)

type Server struct {
	DB          *pgxpool.Pool
	Secret      []byte
	Secure      bool
	mu          sync.Mutex
	listeners   map[int64]map[chan struct{}]bool
	authLimits  map[string]limit
	globalAuth  *rate.Limiter
	publicLimit *rate.Limiter
}

type limit struct {
	bucket *rate.Limiter
	last   time.Time
}

type authenticated func(http.ResponseWriter, *http.Request, int64)

func (s *Server) Routes() http.Handler {
	s.listeners = make(map[int64]map[chan struct{}]bool)
	s.authLimits = make(map[string]limit)
	s.globalAuth = rate.NewLimiter(10, 30)
	s.publicLimit = rate.NewLimiter(30, 60)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) { reply(w, 200, map[string]string{"status": "ok"}) })
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		if err := s.DB.Ping(r.Context()); err != nil {
			fail(w, 503, "Database unavailable")
			return
		}
		reply(w, 200, map[string]string{"status": "ready"})
	})
	mux.HandleFunc("POST /api/register", s.limitAuth(s.register))
	mux.HandleFunc("POST /api/login", s.limitAuth(s.login))
	mux.HandleFunc("POST /api/logout", s.logout)
	mux.HandleFunc("GET /api/me", s.auth(s.me))
	mux.HandleFunc("PUT /api/me/password", s.auth(s.changePassword))
	mux.HandleFunc("GET /api/overview", s.auth(s.overview))
	mux.HandleFunc("GET /api/monitors", s.auth(s.monitors))
	mux.HandleFunc("POST /api/monitors", s.auth(s.saveMonitor))
	mux.HandleFunc("GET /api/monitors/{id}", s.auth(s.monitorDetail))
	mux.HandleFunc("PUT /api/monitors/{id}", s.auth(s.saveMonitor))
	mux.HandleFunc("DELETE /api/monitors/{id}", s.auth(s.deleteMonitor))
	mux.HandleFunc("GET /api/incidents", s.auth(s.incidents))
	mux.HandleFunc("GET /api/events", s.events)
	mux.HandleFunc("GET /api/channels", s.auth(s.channels))
	mux.HandleFunc("GET /api/notification-history", s.auth(s.notificationHistory))
	mux.HandleFunc("POST /api/channels", s.auth(s.saveChannel))
	mux.HandleFunc("PUT /api/channels/{id}", s.auth(s.saveChannel))
	mux.HandleFunc("DELETE /api/channels/{id}", s.auth(s.deleteChannel))
	mux.HandleFunc("GET /api/status-pages", s.auth(s.pages))
	mux.HandleFunc("POST /api/status-pages", s.auth(s.savePage))
	mux.HandleFunc("PUT /api/status-pages/{id}", s.auth(s.savePage))
	mux.HandleFunc("DELETE /api/status-pages/{id}", s.auth(s.deletePage))
	mux.HandleFunc("POST /api/status-pages/{id}/maintenance", s.auth(s.addMaintenance))
	mux.HandleFunc("DELETE /api/status-pages/{id}/maintenance/{announcement}", s.auth(s.deleteMaintenance))
	mux.HandleFunc("GET /api/public/{slug}", func(w http.ResponseWriter, r *http.Request) {
		if !s.publicLimit.Allow() {
			fail(w, 429, "Try again shortly")
			return
		}
		s.publicPage(w, r)
	})
	return http.NewCrossOriginProtection().Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "no-store")
		mux.ServeHTTP(w, r)
	}))
}

func reply(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if status != 204 {
		_ = json.NewEncoder(w).Encode(value)
	}
}

func fail(w http.ResponseWriter, status int, message string) {
	reply(w, status, map[string]string{"error": message})
}

func dbError(w http.ResponseWriter, err error) {
	if errors.Is(err, pgx.ErrNoRows) {
		fail(w, 404, "Resource not found")
		return
	}
	slog.Error("database operation failed", "error", err)
	fail(w, 500, "Something went wrong")
}

func read(w http.ResponseWriter, r *http.Request, out any) bool {
	if strings.TrimSpace(strings.Split(r.Header.Get("Content-Type"), ";")[0]) != "application/json" {
		fail(w, 415, "Send an application/json body")
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, 32<<10)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if decoder.Decode(out) != nil || decoder.Decode(new(any)) != io.EOF {
		fail(w, 400, "Invalid JSON body")
		return false
	}
	return true
}

func id(r *http.Request) int64 {
	v, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	return v
}

func (s *Server) auth(next authenticated) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if session, ok := s.authorize(w, r); ok {
			next(w, r, session.user)
		}
	}
}

func (s *Server) limitAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		host, _, _ := net.SplitHostPort(r.RemoteAddr)
		s.mu.Lock()
		now := time.Now()
		entry, exists := s.authLimits[host]
		if !exists && len(s.authLimits) >= 2048 {
			for k, v := range s.authLimits {
				if now.Sub(v.last) > 10*time.Minute {
					delete(s.authLimits, k)
				}
			}
		}
		allowed := false
		if exists || len(s.authLimits) < 2048 {
			if !exists {
				entry.bucket = rate.NewLimiter(rate.Every(6*time.Second), 8)
			}
			entry.last = now
			s.authLimits[host] = entry
			allowed = entry.bucket.Allow() && s.globalAuth.Allow()
		}
		s.mu.Unlock()
		if !allowed {
			fail(w, 429, "Too many sign-in attempts. Try again shortly.")
			return
		}
		next(w, r)
	}
}

func (s *Server) Changed(user int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for ch := range s.listeners[user] {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}

func (s *Server) events(w http.ResponseWriter, r *http.Request) {
	session, ok := s.authorize(w, r)
	if !ok {
		return
	}
	s.streamEvents(w, r, session, 20*time.Second, 10*time.Second)
}

func (s *Server) streamEvents(w http.ResponseWriter, r *http.Request, session sessionIdentity, heartbeat, writeTimeout time.Duration) {
	user := session.user
	controller := http.NewResponseController(w)
	ch := make(chan struct{}, 1)
	s.mu.Lock()
	if len(s.listeners[user]) >= 5 {
		s.mu.Unlock()
		fail(w, 429, "Too many open live connections")
		return
	}
	if s.listeners[user] == nil {
		s.listeners[user] = make(map[chan struct{}]bool)
	}
	s.listeners[user][ch] = true
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		delete(s.listeners[user], ch)
		if len(s.listeners[user]) == 0 {
			delete(s.listeners, user)
		}
		s.mu.Unlock()
	}()
	// Re-check after registering the listener so revocation cannot race subscription.
	if active, err := s.sessionActive(r.Context(), session); err != nil || !active {
		if err != nil {
			dbError(w, err)
		} else {
			fail(w, 401, "Sign in to continue")
		}
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("X-Accel-Buffering", "no")
	write := func(message string) bool {
		if err := controller.SetWriteDeadline(time.Now().Add(writeTimeout)); err != nil {
			return false
		}
		if _, err := fmt.Fprint(w, message); err != nil || controller.Flush() != nil {
			return false
		}
		// Without clearing this deadline, the idle time can outlast the write budget.
		return controller.SetWriteDeadline(time.Time{}) == nil
	}
	if !write("event: changed\ndata: {}\n\n") {
		return
	}
	tick := time.NewTicker(heartbeat)
	defer tick.Stop()
	for {
		event := "event: changed\ndata: {}\n\n"
		select {
		case <-r.Context().Done():
			return
		case <-tick.C:
			event = ": heartbeat\n\n"
		case <-ch:
		}
		active, err := s.sessionActive(r.Context(), session)
		if err != nil || !active || !write(event) {
			return
		}
	}
}
