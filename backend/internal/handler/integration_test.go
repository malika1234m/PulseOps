package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"pulseops/internal/monitor"
	"pulseops/internal/repository"
	"pulseops/migrations"
)

func TestSessionValidation(t *testing.T) {
	server := Server{Secret: []byte("test-key-for-unit-tests-at-least-32-bytes")}
	recorder := httptest.NewRecorder()
	session, err := server.newSession(42)
	if err != nil {
		t.Fatal(err)
	}
	server.setSessionCookie(recorder, session)
	cookie := recorder.Result().Cookies()[0]
	if !cookie.HttpOnly || cookie.SameSite != http.SameSiteStrictMode {
		t.Fatalf("insecure cookie: %v", cookie)
	}
	req := httptest.NewRequest("GET", "/api/me", nil)
	req.AddCookie(cookie)
	if identity, ok := server.identity(req); !ok || identity.user != 42 || identity.id != session.id {
		t.Fatal("valid session rejected")
	}
	req.Header.Set("Authorization", "Bearer "+cookie.Value+"a")
	if _, ok := server.identity(req); ok {
		t.Fatal("invalid signature accepted")
	}
}

func TestAPIAndRepository(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set TEST_DATABASE_URL to run PostgreSQL integration tests")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	config, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	schema := fmt.Sprintf("test_%d", time.Now().UnixNano())
	admin, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	if _, err = admin.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	defer admin.Exec(context.Background(), "DROP SCHEMA "+schema+" CASCADE")
	config.ConnConfig.RuntimeParams["search_path"] = schema
	db, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = migrations.Apply(ctx, db); err != nil {
		t.Fatal(err)
	}
	app := &Server{DB: db, Secret: []byte("integration-test-secret-longer-than-32-bytes")}
	mux := http.NewServeMux()
	mux.Handle("/", app.Routes())
	mux.HandleFunc("GET /test/events", func(w http.ResponseWriter, r *http.Request) {
		if session, ok := app.authorize(w, r); ok {
			app.streamEvents(w, r, session, 150*time.Millisecond, 75*time.Millisecond)
		}
	})
	httpServer := httptest.NewServer(mux)
	defer httpServer.Close()
	newClient := func() *http.Client {
		jar, _ := cookiejar.New(nil)
		return &http.Client{Jar: jar, Timeout: 5 * time.Second}
	}
	alice, bob := newClient(), newClient()
	call := func(client *http.Client, method, path string, body any, want int) string {
		t.Helper()
		var reader io.Reader
		if body != nil {
			payload, _ := json.Marshal(body)
			reader = bytes.NewReader(payload)
		}
		req, err := http.NewRequestWithContext(ctx, method, httpServer.URL+path, reader)
		if err != nil {
			t.Fatal(err)
		}
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		response, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		raw, _ := io.ReadAll(response.Body)
		if response.StatusCode != want {
			t.Fatalf("%s %s status %d, want %d: %s", method, path, response.StatusCode, want, raw)
		}
		return string(raw)
	}
	pass := "test password 123"
	call(alice, "GET", "/api/overview", nil, 401)
	call(alice, "POST", "/api/register", credentials{Email: "alice@example.com", Password: pass}, 200)
	call(bob, "POST", "/api/register", credentials{Email: "bob@example.com", Password: pass}, 200)
	call(alice, "GET", "/api/me", nil, 200)
	call(alice, "POST", "/api/monitors", monitorInput{Name: "Restricted", URL: "http://localhost:8080"}, 400)
	var responseCode atomic.Int32
	endpoint := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(int(responseCode.Load()))
	}))
	defer endpoint.Close()
	checker := monitor.Client()
	// Route this integration fixture locally, keeping the production transport configuration unchanged.
	checker.Transport.(*http.Transport).DialContext = func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, endpoint.Listener.Addr().String())
	}
	input := monitorInput{Name: "API", URL: "http://example.com", Method: "GET", Expected: 200, Interval: 15, Timeout: 2, Threshold: 2}
	call(alice, "POST", "/api/monitors", input, 200)
	call(alice, "POST", "/api/channels", channelInput{Kind: "email", Destination: "alerts@example.com", Downtime: true, Recovery: true, SSL: true}, 200)
	call(bob, "GET", "/api/monitors/1", nil, 404)
	call(bob, "PUT", "/api/monitors/1", input, 404)
	call(bob, "DELETE", "/api/monitors/1", nil, 404)
	store := repository.Store{DB: db}
	targets, err := store.Due(ctx, 5)
	if err != nil || len(targets) != 1 {
		t.Fatalf("due: %+v, %v", targets, err)
	}
	stream, err := http.NewRequestWithContext(ctx, "GET", httpServer.URL+"/test/events", nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := alice.Do(stream)
	if err != nil {
		t.Fatal(err)
	}
	frame := make([]byte, len("event: changed\ndata: {}\n\n"))
	if _, err = io.ReadFull(res.Body, frame); err != nil {
		t.Fatal(err)
	}
	app.Changed(1)
	if _, err = io.ReadFull(res.Body, frame); err != nil {
		t.Fatal(err)
	}
	heartbeat := make([]byte, len(": heartbeat\n\n"))
	if _, err = io.ReadFull(res.Body, heartbeat); err != nil || string(heartbeat) != ": heartbeat\n\n" {
		t.Fatalf("idle stream did not send a heartbeat: %q, %v", heartbeat, err)
	}
	res.Body.Close()
	target := targets[0]
	record := func(success bool) {
		t.Helper()
		expiry := time.Now().Add(24 * time.Hour).Truncate(time.Second)
		responseCode.Store(http.StatusServiceUnavailable)
		if success {
			responseCode.Store(http.StatusOK)
		}
		result := monitor.Check(ctx, checker, target)
		if result.Success != success || result.Status != int(responseCode.Load()) {
			t.Fatalf("unexpected HTTP check: %+v", result)
		}
		result.TLSExpires = &expiry
		changed, err := store.Record(ctx, target, result)
		if err != nil || !changed {
			t.Fatalf("record: %t %v", changed, err)
		}
	}
	record(false)
	if content := call(alice, "GET", "/api/incidents", nil, 200); strings.TrimSpace(content) != "[]" {
		t.Fatal(content)
	}
	record(false)
	record(false)
	if content := call(alice, "GET", "/api/overview", nil, 200); !strings.Contains(content, `"active_incidents":1`) {
		t.Fatal(content)
	}
	call(bob, "POST", "/api/status-pages", pageInput{Slug: "invalid", Title: "Cross-account", MonitorIDs: []int64{1}}, 400)
	response := call(alice, "POST", "/api/status-pages", pageInput{Slug: "production", Title: "Production", Published: true, MonitorIDs: []int64{1}}, 200)
	var page struct{ ID int64 }
	if err = json.Unmarshal([]byte(response), &page); err != nil {
		t.Fatal(err)
	}
	pagePath := fmt.Sprintf("/api/status-pages/%d", page.ID)
	call(alice, "POST", pagePath+"/maintenance", map[string]any{"title": "Maintenance", "body": "Planned service update", "starts_at": time.Now().UTC(), "ends_at": time.Now().UTC().Add(time.Hour)}, 200)
	public := call(newClient(), "GET", "/api/public/production", nil, 200)
	if !strings.Contains(public, "Maintenance") || !strings.Contains(public, `"state":"down"`) || strings.Contains(public, "example.com") {
		t.Fatal(public)
	}
	call(alice, "GET", "/api/status-pages", nil, 200)
	record(true)
	detail := call(alice, "GET", "/api/monitors/1", nil, 200)
	if !strings.Contains(detail, `"state":"up"`) || !strings.Contains(detail, "resolved_at") {
		t.Fatal(detail)
	}
	var incidentCount, downtime, recovery int
	if err = db.QueryRow(ctx, `SELECT (SELECT count(*) FROM incidents WHERE resolved_at IS NOT NULL),
 count(*) FILTER(WHERE event_key LIKE 'downtime:%'),count(*) FILTER(WHERE event_key LIKE 'recovery:%') FROM notification_history`).Scan(&incidentCount, &downtime, &recovery); err != nil {
		t.Fatal(err)
	}
	if incidentCount != 1 || downtime != 1 || recovery != 1 {
		t.Fatalf("incidents=%d downtime=%d recovery=%d", incidentCount, downtime, recovery)
	}
	alerts := call(alice, "GET", "/api/notification-history", nil, 200)
	if !strings.Contains(alerts, `"status":"queued"`) || !strings.Contains(alerts, `"event":"recovery"`) || strings.Contains(alerts, "alerts@example.com") {
		t.Fatal(alerts)
	}
	if content := call(bob, "GET", "/api/notification-history", nil, 200); strings.TrimSpace(content) != "[]" {
		t.Fatal(content)
	}
	input.Paused = true
	call(alice, "PUT", "/api/monitors/1", input, 200)
	if changed, err := store.Record(ctx, target, monitor.Result{}); changed || err != nil {
		t.Fatalf("stale result accepted: %t %v", changed, err)
	}
	if err = store.Prune(ctx, time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRow(ctx, "SELECT count(*) FROM results").Scan(&incidentCount); err != nil || incidentCount != 0 {
		t.Fatalf("retention rows=%d err=%v", incidentCount, err)
	}
	// Preserve a copy of the old cookie to verify server-side invalidation.
	base, err := url.Parse(httpServer.URL)
	if err != nil {
		t.Fatal(err)
	}
	oldCookie := alice.Jar.Cookies(base)[0]
	secondSession := newClient()
	call(secondSession, "POST", "/api/login", credentials{Email: "alice@example.com", Password: pass}, 200)
	oldSession := newClient()
	oldSession.Jar.SetCookies(base, []*http.Cookie{oldCookie})
	revokedStream, err := oldSession.Do(stream)
	if err != nil {
		t.Fatal(err)
	}
	defer revokedStream.Body.Close()
	if _, err = io.ReadFull(revokedStream.Body, frame); err != nil {
		t.Fatal(err)
	}
	call(alice, "PUT", "/api/me/password", map[string]string{"current": pass, "password": "a different password"}, 204)
	// The stream can emit a scheduled heartbeat before the update commits.
	if _, err = io.Copy(io.Discard, revokedStream.Body); err != nil {
		t.Fatalf("revoked live session did not close: %v", err)
	}
	call(oldSession, "GET", "/api/me", nil, 401)
	call(secondSession, "GET", "/api/me", nil, 401)
	call(alice, "GET", "/api/me", nil, 200)
	newCookie := alice.Jar.Cookies(base)[0]
	call(alice, "POST", "/api/logout", nil, 204)
	alice.Jar.SetCookies(base, []*http.Cookie{newCookie})
	call(alice, "GET", "/api/me", nil, 401)
	call(alice, "POST", "/api/login", credentials{Email: "alice@example.com", Password: pass}, 401)
	call(alice, "POST", "/api/login", credentials{Email: "alice@example.com", Password: "a different password"}, 200)
}
