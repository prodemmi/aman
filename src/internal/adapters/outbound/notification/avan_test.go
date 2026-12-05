package notification

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"aman/internal/domains/notification"
	"aman/internal/ports/outbound"
)

func TestServiceSendsAvanProviderRequests(t *testing.T) {
	var payloads []map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/providers/1/send" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		if r.Header.Get("X-API-KEY") != "test-key" {
			t.Errorf("X-API-KEY = %q", r.Header.Get("X-API-KEY"))
		}
		if r.Header.Get("Idempotency-Key") == "" {
			t.Error("missing Idempotency-Key header")
		}
		var payload map[string]any
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Error(err)
		}
		payloads = append(payloads, payload)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	service := NewService()
	provider := outbound.NotificationProvider{BaseURL: server.URL + "/providers/1/", APIKey: "test-key"}

	if err := service.SendSMS(provider, "+15551234567", "code 12345"); err != nil {
		t.Fatal(err)
	}
	if err := service.SendEmail(provider, "user@example.com", "Login code", "code 12345"); err != nil {
		t.Fatal(err)
	}

	if len(payloads) != 2 {
		t.Fatalf("requests = %d", len(payloads))
	}
	if payloads[0]["recipient"] != "+15551234567" || payloads[0]["text"] != "code 12345" || payloads[0]["quick_send"] != true {
		t.Fatalf("sms payload = %#v", payloads[0])
	}
	if payloads[1]["recipient"] != "user@example.com" || payloads[1]["title"] != "Login code" || payloads[1]["description"] != "code 12345" {
		t.Fatalf("email payload = %#v", payloads[1])
	}
}

func TestServiceReportsAvanFailure(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "bad key", http.StatusUnauthorized)
	}))
	defer server.Close()

	err := NewService().SendSMS(outbound.NotificationProvider{BaseURL: server.URL}, "+15551234567", "code")
	if !errors.Is(err, notification.ErrSendFailed) {
		t.Fatalf("error = %v", err)
	}
}

func TestServiceLogsOnlyInDevelopmentWithoutProvider(t *testing.T) {
	t.Setenv("APP_ENV", "production")
	if err := NewService().SendSMS(outbound.NotificationProvider{}, "+15551234567", "code"); !errors.Is(err, notification.ErrSendFailed) {
		t.Fatalf("production error = %v", err)
	}
	t.Setenv("APP_ENV", "development")
	if err := NewService().SendEmail(outbound.NotificationProvider{}, "user@example.com", "subject", "body"); err != nil {
		t.Fatal(err)
	}
}
