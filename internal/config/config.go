package config

import (
	"errors"
	"fmt"
	"net"
	"os"
	"strings"
	"time"
)

type Config struct {
	Env         string
	DatabaseURL string
	SessionTTL  time.Duration
	Server      Server
}

type Server struct {
	Host           string
	Port           string
	AllowedOrigins []string
}

// Load lee la configuración de las variables de entorno
func Load() (*Config, error) {
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		return nil, errors.New("config: falta DATABASE_URL")
	}

	sessionTTL, err := time.ParseDuration(getEnv("SESSION_TTL", "720h"))
	if err != nil {
		return nil, fmt.Errorf("config: SESSION_TTL debe ser una duración como 720h o 24h")
	}

	return &Config{
		Env:         getEnv("APP_ENV", "development"),
		DatabaseURL: databaseURL,
		SessionTTL:  sessionTTL,
		Server: Server{
			Host:           getEnv("HOST", "localhost"),
			Port:           getEnv("PORT", "8080"),
			AllowedOrigins: splitList(os.Getenv("ALLOWED_ORIGINS")),
		},
	}, nil
}

func (c *Config) IsProduction() bool {
	return c.Env == "production"
}

// "localhost" + "8080" -> "localhost:8080"
func (c *Config) Addr() string {
	return net.JoinHostPort(c.Server.Host, c.Server.Port)
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

// "a, b,c"  -> ["a", "b", "c"]
func splitList(s string) []string {
	var out []string
	for part := range strings.SplitSeq(s, ",") {
		if p := strings.TrimSpace(part); p != "" {
			out = append(out, p)
		}
	}
	return out
}
