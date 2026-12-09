package notification

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	"aman/internal/domains/notification"
	"aman/internal/ports/outbound"

	"github.com/google/uuid"
)

var _ outbound.Notifier = (*Service)(nil)

// Service delivers OTP codes through Avan provider endpoints. Provider errors
// are wrapped into domain errors so callers handle a single error type.
type Service struct {
	client *http.Client
}

func NewService() *Service {
	return &Service{client: &http.Client{Timeout: 10 * time.Second}}
}

func (s *Service) SendSMS(provider outbound.NotificationProvider, to, message string) error {
	if to == "" || message == "" {
		return notification.ErrInvalid
	}
	if strings.TrimSpace(provider.BaseURL) == "" {
		return logInDevelopment("sms", to, message)
	}
	return s.send(provider, map[string]any{
		"recipient":  to,
		"text":       message,
		"quick_send": true,
	})
}

func (s *Service) SendEmail(provider outbound.NotificationProvider, to, subject, body string) error {
	if to == "" || subject == "" {
		return notification.ErrInvalid
	}
	if strings.TrimSpace(provider.BaseURL) == "" {
		return logInDevelopment("email", to, subject+"\n"+body)
	}
	return s.send(provider, map[string]any{
		"recipient":   to,
		"title":       subject,
		"description": body,
		"quick_send":  true,
	})
}

func (s *Service) send(provider outbound.NotificationProvider, payload any) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("%w: %v", notification.ErrSendFailed, err)
	}

	endpoint := strings.TrimRight(strings.TrimSpace(provider.BaseURL), "/") + "/send"
	req, err := http.NewRequest(http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("%w: %v", notification.ErrSendFailed, err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", uuid.NewString())
	if provider.APIKey != "" {
		req.Header.Set("X-API-KEY", provider.APIKey)
	}

	resp, err := s.client.Do(req)
	if err != nil {
		return fmt.Errorf("%w: %v", notification.ErrSendFailed, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		detail, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<10))
		return fmt.Errorf("%w: avan returned %s: %s", notification.ErrSendFailed, resp.Status, strings.TrimSpace(string(detail)))
	}
	return nil
}

// logInDevelopment is the only path that writes an OTP into the logs, and it
// refuses to run outside development.
func logInDevelopment(channel, to, message string) error {
	if os.Getenv("APP_ENV") != "development" {
		return fmt.Errorf("%w: avan provider base url is not configured", notification.ErrSendFailed)
	}
	slog.Info("notification sent (dev)", "channel", channel, "to", to, "message", message)
	return nil
}
