// Package config reads runtime settings from environment variables.
package config

import (
	"os"
	"strconv"
)

type Config struct {
	Port          string
	Host          string
	DBPath        string
	SessionKey    string
	SecureCookies bool
	SkipSeed      bool
}

func (c Config) Addr() string { return c.Host + ":" + c.Port }

func getenv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func getbool(key string) bool {
	b, _ := strconv.ParseBool(os.Getenv(key))
	return b
}

// FromEnv builds the configuration. Every setting has a sensible default so
// `go run ./cmd/server` works without any setup.
func FromEnv() Config {
	return Config{
		Port:          getenv("PORT", "8080"),
		Host:          getenv("HOST", ""),
		DBPath:        getenv("DB_PATH", "data/payroll.db"),
		SessionKey:    os.Getenv("SESSION_KEY"),
		SecureCookies: getbool("COOKIE_SECURE"),
		SkipSeed:      getbool("SKIP_SEED"),
	}
}
