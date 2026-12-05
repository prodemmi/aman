package outbound

// NotificationProvider points at one Avan provider endpoint and its API key.
type NotificationProvider struct {
	BaseURL string
	APIKey  string
}

// Notifier is the outbound port implemented by the notification adapter.
type Notifier interface {
	SendSMS(provider NotificationProvider, to, message string) error
	SendEmail(provider NotificationProvider, to, subject, body string) error
}
