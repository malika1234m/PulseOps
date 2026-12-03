package monitor

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestRestrictedDestinations(t *testing.T) {
	for _, raw := range []string{"file:///etc/passwd", "http://127.0.0.1", "http://169.254.169.254", "http://100.100.100.200", "http://168.63.129.16", "http://[::1]", "http://[::ffff:10.0.0.1]", "https://public.example:8443", "http://user@public.example", "https://public.example/#fragment"} {
		t.Run(raw, func(t *testing.T) {
			if ValidateURL(raw) == nil {
				t.Fatal("restricted destination accepted")
			}
		})
	}
	if ValidateURL("https://example.com:443/health") != nil {
		t.Fatal("public HTTPS was rejected")
	}
	client := Client()
	transport := client.Transport.(*http.Transport)
	if _, err := transport.DialContext(context.Background(), "tcp", "localhost:80"); err == nil || !strings.Contains(err.Error(), "restricted") {
		t.Fatalf("localhost resolution returned %v", err)
	}
}

func TestCheck(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/healthy":
			w.WriteHeader(204)
		case "/slow":
			<-r.Context().Done()
		case "/redirect":
			http.Redirect(w, r, "http://127.0.0.1/", 302)
		case "/follow":
			http.Redirect(w, r, "/healthy", 307)
		default:
			w.WriteHeader(503)
		}
	}))
	defer server.Close()
	client := Client()
	// Inject a loopback dial only in this test. The real transport always validates DNS and IPs.
	transport := client.Transport.(*http.Transport)
	transport.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, server.Listener.Addr().String())
	}
	for _, tc := range []struct {
		path, method     string
		expected, status int
		success          bool
	}{
		{"/healthy", "GET", 204, 204, true},
		{"/failure", "GET", 204, 503, false},
		{"/slow", "GET", 204, 0, false},
		{"/redirect", "GET", 204, 0, false},
		{"/redirect", "GET", 302, 302, true},
		{"/follow", "GET", 204, 204, true},
		{"/follow", "POST", 204, 307, false},
	} {
		t.Run(tc.method+tc.path, func(t *testing.T) {
			res := Check(context.Background(), client, Target{URL: "http://public.example" + tc.path, Method: tc.method, Expected: tc.expected, Timeout: 1})
			if res.Success != tc.success || res.Status != tc.status {
				t.Fatalf("unexpected result: %+v", res)
			}
			if tc.path == "/slow" && (res.Latency < 900 || !strings.Contains(res.Error, "timed out")) {
				t.Fatalf("timeout not recorded: %+v", res)
			}
		})
	}
}

func TestRetry(t *testing.T) {
	calls := 0
	e := Engine{Check: func(context.Context, Target) Result {
		calls++
		return Result{At: time.Now(), Success: calls == 2, Status: 503}
	}}
	if e.runCheck(context.Background(), Target{Method: "POST"}).Success || calls != 1 {
		t.Fatal("POST retried")
	}
	calls = 0
	if !e.runCheck(context.Background(), Target{Method: "GET"}).Success || calls != 2 {
		t.Fatal("GET retry did not recover")
	}
}
