package main

import (
	"os"
	"time"

	"github.com/joho/godotenv"

	"aman/internal/adapters/inbound/http"
	"aman/internal/adapters/outbound/geoip"
	"aman/internal/adapters/outbound/notification"
	"aman/internal/adapters/outbound/otpgen"
	"aman/internal/adapters/outbound/postgres"
	"aman/internal/adapters/outbound/security"
	"aman/internal/adapters/outbound/webhook"
	"aman/internal/domains/services"
	"aman/internal/monitoring"

	"go.uber.org/fx"
)

func main() {
	if os.Getenv("APP_ENV") == "staging" {
		_ = godotenv.Load(".staging.env")
	} else {
		_ = godotenv.Load()
	}

	monitoring.Init()
	defer monitoring.Flush(2 * time.Second)
	monitoring.SetupSlog()

	app := fx.New(
		postgres.Module(),
		geoip.Module(),
		security.Module(),
		otpgen.Module(),
		notification.Module(),
		webhook.Module(),
		services.Module(),
		httpadapter.Module(),
	)

	app.Run()
}
