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

	"github.com/golang-jwt/jwt/v5"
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
	mux.HandleFunc("GET /api/events", s.auth(s.events))
	mux.HandleFunc("GET /api/channels", s.auth(s.channels))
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
		user, ok := s.identity(r)
		if !ok {
			fail(w, 401, "Sign in to continue")
			return
		}
		next(w, r, user)
	}
}

func (s *Server) identity(r *http.Request) (int64, bool) {
	token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	if token == "" {
		if cookie, err := r.Cookie("pulse_session"); err == nil {
			token = cookie.Value
		}
	}
	claims := &jwt.RegisteredClaims{}
	parsed, err := jwt.ParseWithClaims(token, claims, func(*jwt.Token) (any, error) { return s.Secret, nil },
		jwt.WithValidMethods([]string{"HS256"}), jwt.WithIssuer("pulseops"), jwt.WithExpirationRequired())
	if err != nil || !parsed.Valid {
		return 0, false
	}
	user, err := strconv.ParseInt(claims.Subject, 10, 64)
	return user, err == nil && user > 0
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

func (s *Server) events(w http.ResponseWriter, r *http.Request, user int64) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		fail(w, 500, "Streaming unavailable")
		return
	}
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
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("X-Accel-Buffering", "no")
	write := func(message string) bool {
		_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(10 * time.Second))
		_, err := fmt.Fprint(w, message)
		if err == nil {
			flusher.Flush()
		}
		return err == nil
	}
	if !write("event: changed\ndata: {}\n\n") {
		return
	}
	tick := time.NewTicker(20 * time.Second)
	defer tick.Stop()
	expiry := time.NewTimer(10 * time.Minute)
	defer expiry.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-expiry.C:
			return
		case <-tick.C:
			if !write(": heartbeat\n\n") {
				return
			}
		case <-ch:
			if !write("event: changed\ndata: {}\n\n") {
				return
			}
		}
	}
}
