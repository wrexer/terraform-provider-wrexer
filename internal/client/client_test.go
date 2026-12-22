package client

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestClientAuthAndErrorHandling(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer wx_test_123" {
			t.Errorf("expected Bearer wx_test_123, got %q", got)
		}
		switch r.URL.Path {
		case "/ok":
			_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
		case "/missing":
			w.WriteHeader(http.StatusNotFound)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "App not found"})
		case "/bad":
			w.WriteHeader(http.StatusPaymentRequired)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "Insufficient balance"})
		}
	}))
	defer srv.Close()

	c := New(srv.URL, "wx_test_123")

	var okResp map[string]string
	if err := c.Do(context.Background(), http.MethodGet, "/ok", nil, &okResp); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if okResp["status"] != "ok" {
		t.Fatalf("unexpected body: %#v", okResp)
	}

	err := c.Do(context.Background(), http.MethodGet, "/missing", nil, nil)
	if !IsNotFound(err) {
		t.Fatalf("expected IsNotFound(err) == true, got %v", err)
	}

	err = c.Do(context.Background(), http.MethodGet, "/bad", nil, nil)
	if err == nil || err.Error() != "wrexer API error (HTTP 402): Insufficient balance" {
		t.Fatalf("unexpected 402 error: %v", err)
	}
}
