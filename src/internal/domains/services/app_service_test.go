package services

import (
	"testing"

	"aman/internal/adapters/outbound/postgres"
	"aman/internal/adapters/outbound/security"
	"aman/internal/domains/app"
	"aman/internal/ports/inbound"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestAppFromInputNormalizesAuthConfiguration(t *testing.T) {
	got, err := appFromInput(uuid.New(), inbound.AppInput{
		Name:                    "Example",
		CallbackURL:             "https://example.com/callback",
		OTPLength:               5,
		AllowedCountries:        " ca, US,ca ",
		AuthPageCaptchaProvider: app.CaptchaProviderGoogle,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.AllowedCountries) != 2 || got.AllowedCountries[0] != "CA" || got.AllowedCountries[1] != "US" {
		t.Fatalf("countries = %#v, want [CA US]", got.AllowedCountries)
	}
	if got.AuthPageCaptchaProvider != app.CaptchaProviderGoogle {
		t.Fatalf("captcha provider = %q", got.AuthPageCaptchaProvider)
	}
}

func TestAppFromInputSupportsAppsWithoutCallback(t *testing.T) {
	for _, input := range []inbound.AppInput{
		{Name: "Custom API", OTPLength: 5, CustomAuthEnabled: true},
		{Name: "Hosted page", OTPLength: 5, AuthPageEnabled: true},
	} {
		if _, err := appFromInput(uuid.New(), input); err != nil {
			t.Fatalf("%s should not require a callback: %v", input.Name, err)
		}
	}

	_, err := appFromInput(uuid.New(), inbound.AppInput{Name: "Managed", OTPLength: 5})
	require.Error(t, err)
}

func TestAppFromInputRejectsMalformedCountryCode(t *testing.T) {
	for _, raw := range []string{"USA", "U1", "A"} {
		t.Run(raw, func(t *testing.T) {
			_, err := appFromInput(uuid.New(), inbound.AppInput{
				Name:             "Example",
				CallbackURL:      "https://example.com/callback",
				OTPLength:        5,
				AllowedCountries: raw,
			})
			if err == nil {
				t.Fatalf("expected invalid country code %q to be rejected", raw)
			}
		})
	}
}

func TestAppServiceEncryptsNotificationAPIKeys(t *testing.T) {
	t.Setenv("APP_SECRET", "test-secret")
	cipher := security.NewSecretCipher()
	var stored app.App
	repo := &postgres.MockAppRepository{
		CreateFn: func(a app.App) (app.App, error) {
			stored = a
			return a, nil
		},
		FindByIDFn: func(string) (*app.App, error) {
			return &stored, nil
		},
		UpdateFn: func(a app.App) (app.App, error) {
			stored = a
			return a, nil
		},
	}
	svc := NewAppService(repo, cipher)

	input := inbound.AppInput{
		Name:         "Example",
		CallbackURL:  "https://example.com/callback",
		OTPLength:    5,
		OTPChannel:   app.OTPChannelBoth,
		SMSBaseURL:   "https://avan.example/providers/1",
		SMSAPIKey:    "sms-secret",
		EmailBaseURL: "https://avan.example/providers/2",
		EmailAPIKey:  "email-secret",
	}
	created, err := svc.Create(t.Context(), input)
	require.NoError(t, err)
	require.NotEqual(t, "sms-secret", created.SMSAPIKey)
	require.NotEqual(t, "email-secret", created.EmailAPIKey)
	require.Equal(t, "sms-secret", mustDecrypt(t, cipher, created.SMSAPIKey))
	require.Equal(t, "email-secret", mustDecrypt(t, cipher, created.EmailAPIKey))

	input.SMSAPIKey = ""
	input.EmailAPIKey = ""
	updated, err := svc.Update(t.Context(), created.ID.String(), input)
	require.NoError(t, err)
	require.Equal(t, created.SMSAPIKey, updated.SMSAPIKey)
	require.Equal(t, created.EmailAPIKey, updated.EmailAPIKey)

	input.SMSAPIKey = "new-sms-secret"
	updated, err = svc.Update(t.Context(), created.ID.String(), input)
	require.NoError(t, err)
	require.Equal(t, "new-sms-secret", mustDecrypt(t, cipher, updated.SMSAPIKey))
	require.Equal(t, created.EmailAPIKey, updated.EmailAPIKey)
}

func mustDecrypt(t *testing.T, cipher *security.SecretCipher, ciphertext string) string {
	t.Helper()
	plain, err := cipher.Decrypt(ciphertext)
	require.NoError(t, err)
	return plain
}
