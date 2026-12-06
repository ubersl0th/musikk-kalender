// Package config loads runtime configuration from environment variables.
package config

import (
	"errors"
	"fmt"
	"os"
	"time"
)

type Config struct {
	Addr          string
	DBPath        string
	AdminPassword string
	SessionSecret []byte
	Location      *time.Location
	// DevNow, when non-zero, freezes "now" for testing unlock behaviour.
	DevNow time.Time
	// Secure controls the Secure flag on cookies (off for plain-http local dev).
	Secure bool
	// TrustProxy uses X-Forwarded-For for the login rate limiter.
	TrustProxy bool
	// Dev serves assets from disk instead of the embedded FS.
	Dev bool
}

func Load() (Config, error) {
	c := Config{
		Addr:          ":" + getenv("PORT", "8080"),
		DBPath:        getenv("DB_PATH", "musikk-kalender.db"),
		AdminPassword: os.Getenv("ADMIN_PASSWORD"),
		SessionSecret: []byte(os.Getenv("SESSION_SECRET")),
		Secure:        os.Getenv("INSECURE_COOKIES") != "true",
		Dev:           os.Getenv("DEV") == "true",
		TrustProxy:    os.Getenv("TRUST_PROXY") == "true",
	}

	tz := getenv("TIMEZONE", "Europe/Oslo")
	loc, err := time.LoadLocation(tz)
	if err != nil {
		return c, fmt.Errorf("TIMEZONE %q: %w", tz, err)
	}
	c.Location = loc

	if v := os.Getenv("DEV_NOW"); v != "" {
		t, err := time.ParseInLocation("2006-01-02T15:04", v, loc)
		if err != nil {
			return c, fmt.Errorf("DEV_NOW must look like 2026-12-06T10:00: %w", err)
		}
		c.DevNow = t
	}

	var errs []error
	if len(c.AdminPassword) < 8 {
		errs = append(errs, errors.New("ADMIN_PASSWORD must be set (min 8 chars)"))
	}
	if len(c.SessionSecret) < 32 {
		errs = append(errs, errors.New("SESSION_SECRET must be set (min 32 chars)"))
	}
	return c, errors.Join(errs...)
}

// Now returns the current time in the configured location (or DevNow).
func (c Config) Now() time.Time {
	if !c.DevNow.IsZero() {
		return c.DevNow
	}
	return time.Now().In(c.Location)
}

func getenv(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
