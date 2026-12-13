package config

import (
	"os"

	"github.com/joho/godotenv"
)

type Config struct {
	Port               string
	ProjectID          string
	StorageBucket      string
	CredentialsFile    string
	AllowedOrigin      string
	SuperadminEmail    string
	SuperadminPassword string
}

func Load() Config {
	_ = godotenv.Load() // .env opsional; environment variable tetap diutamakan
	return Config{
		Port:               env("PORT", "8080"),
		ProjectID:          env("FIREBASE_PROJECT_ID", "kasirin-c35a2"),
		StorageBucket:      env("FIREBASE_STORAGE_BUCKET", "kasirin-c35a2.firebasestorage.app"),
		CredentialsFile:    env("GOOGLE_CREDENTIALS_FILE", "./serviceAccountKey.json"),
		AllowedOrigin:      env("ALLOWED_ORIGIN", "http://localhost:4200"),
		SuperadminEmail:    env("SUPERADMIN_EMAIL", "aminiqbaal@outlook.com"),
		SuperadminPassword: env("SUPERADMIN_PASSWORD", "123"),
	}
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
