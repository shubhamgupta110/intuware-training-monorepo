package api

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

const (
	defaultAccessTokenLifetime  = 15 * time.Minute
	defaultRefreshTokenLifetime = 7 * 24 * time.Hour
	defaultBcryptCost           = 12

	// minJWTSecretLength is in bytes. HS256 needs a key of at least 256 bits.
	minJWTSecretLength = 32
)

// Config holds the settings needed to build the server.
// It contains secrets, so it must never be logged.
type Config struct {
	Version              string
	JWTSecret            []byte
	AccessTokenLifetime  time.Duration
	RefreshTokenLifetime time.Duration
	BcryptCost           int

	// AdminEmail and AdminPassword are either both set or both empty.
	AdminEmail    string
	AdminPassword string

	// CORSAllowedOrigins lists the origins that browsers may call the API from.
	// An empty list allows no other origin.
	CORSAllowedOrigins []string
}

// LoadConfig reads the configuration using getenv, which is os.Getenv
// outside of tests. Its errors never contain the configured values.
func LoadConfig(version string, getenv func(string) string) (Config, error) {
	jwtSecret := getenv("JWT_SECRET")

	if strings.TrimSpace(jwtSecret) == "" {
		return Config{}, errors.New("JWT_SECRET is required")
	}

	if len(jwtSecret) < minJWTSecretLength {
		return Config{}, fmt.Errorf("JWT_SECRET must be at least %d bytes", minJWTSecretLength)
	}

	adminEmail := getenv("ADMIN_EMAIL")
	adminPassword := getenv("ADMIN_PASSWORD")

	if (adminEmail == "") != (adminPassword == "") {
		return Config{}, errors.New("ADMIN_EMAIL and ADMIN_PASSWORD must be set together")
	}

	corsAllowedOrigins, corsError := parseAllowedOrigins(getenv("CORS_ALLOWED_ORIGINS"))

	if corsError != nil {
		return Config{}, corsError
	}

	return Config{
		Version:              version,
		JWTSecret:            []byte(jwtSecret),
		AccessTokenLifetime:  defaultAccessTokenLifetime,
		RefreshTokenLifetime: defaultRefreshTokenLifetime,
		BcryptCost:           defaultBcryptCost,
		AdminEmail:           adminEmail,
		AdminPassword:        adminPassword,
		CORSAllowedOrigins:   corsAllowedOrigins,
	}, nil
}

// parseAllowedOrigins splits a comma-separated list of origins.
// It ignores blank entries and rejects the wildcard.
func parseAllowedOrigins(originList string) ([]string, error) {
	var allowedOrigins []string

	for _, entry := range strings.Split(originList, ",") {
		origin := strings.TrimSpace(entry)

		if origin == "" {
			continue
		}

		if origin == "*" {
			return nil, errors.New("CORS_ALLOWED_ORIGINS must list exact origins, not *")
		}

		allowedOrigins = append(allowedOrigins, origin)
	}

	return allowedOrigins, nil
}
