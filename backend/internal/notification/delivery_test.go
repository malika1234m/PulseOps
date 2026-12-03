package notification

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDiscordDelivery(t *testing.T) {
	endpoint := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.Header.Get("Content-Type") != "application/json" {
			t.Error("expected a JSON POST")
		}
		var payload struct {
			Content         string
			AllowedMentions struct{ Parse []string } `json:"allowed_mentions"`
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Error(err)
		}
		if payload.Content != "API is down @everyone" || payload.AllowedMentions.Parse == nil || len(payload.AllowedMentions.Parse) != 0 {
			t.Errorf("unexpected notification: %+v", payload)
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer endpoint.Close()
	delivery := Delivery{Webhooks: endpoint.Client()}
	err := delivery.send(context.Background(), queued{Kind: "discord", Destination: endpoint.URL, Message: "API is down @everyone"})
	if err != nil {
		t.Fatal(err)
	}
}

func TestWebhookErrorDoesNotExposeDestination(t *testing.T) {
	endpoint := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer endpoint.Close()
	delivery := Delivery{Webhooks: endpoint.Client()}
	err := delivery.send(context.Background(), queued{Kind: "discord", Destination: endpoint.URL + "/secret-token"})
	if err == nil || strings.Contains(err.Error(), "secret-token") || !strings.Contains(err.Error(), "429") {
		t.Fatalf("unexpected error: %v", err)
	}
}
