package api

import (
	"strings"
	"testing"
	"time"
)

// environment returns a getenv function backed by a map, so tests
// do not depend on the real environment variables.
func environment(variables map[string]string) func(string) string {
	return func(name string) string {
		return variables[name]
	}
}

func TestLoadConfig(testContext *testing.T) {
	jwtSecret := strings.Repeat("s", minJWTSecretLength)

	config, configError := LoadConfig("test", environment(map[string]string{
		"JWT_SECRET":     jwtSecret,
		"ADMIN_EMAIL":    "admin@example.com",
		"ADMIN_PASSWORD": "admin-password",
	}))

	if configError != nil {
		testContext.Fatalf("unexpected error: %v", configError)
	}

	if config.Version != "test" || string(config.JWTSecret) != jwtSecret {
		testContext.Error("version or JWT secret was not loaded")
	}

	if config.AdminEmail != "admin@example.com" || config.AdminPassword != "admin-password" {
		testContext.Error("admin credentials were not loaded")
	}

	if config.AccessTokenLifetime != 15*time.Minute {
		testContext.Errorf("access token lifetime = %v, want 15m", config.AccessTokenLifetime)
	}

	if config.RefreshTokenLifetime != 7*24*time.Hour {
		testContext.Errorf("refresh token lifetime = %v, want 168h", config.RefreshTokenLifetime)
	}
}

func TestLoadConfigAdminIsOptional(testContext *testing.T) {
	config, configError := LoadConfig("test", environment(map[string]string{
		"JWT_SECRET": strings.Repeat("s", minJWTSecretLength),
	}))

	if configError != nil {
		testContext.Fatalf("unexpected error: %v", configError)
	}

	if config.AdminEmail != "" || config.AdminPassword != "" {
		testContext.Error("admin credentials should be empty")
	}
}

func TestLoadConfigErrors(testContext *testing.T) {
	validSecret := strings.Repeat("s", minJWTSecretLength)
	shortSecret := strings.Repeat("s", minJWTSecretLength-1)

	testCases := []struct {
		name          string
		variables     map[string]string
		expectedError string
	}{
		{"missing secret", nil, "JWT_SECRET is required"},
		{"blank secret", map[string]string{"JWT_SECRET": strings.Repeat(" ", 40)}, "JWT_SECRET is required"},
		{"short secret", map[string]string{"JWT_SECRET": shortSecret}, "JWT_SECRET must be at least 32 bytes"},
		{
			"admin email only",
			map[string]string{"JWT_SECRET": validSecret, "ADMIN_EMAIL": "admin@example.com"},
			"ADMIN_EMAIL and ADMIN_PASSWORD must be set together",
		},
		{
			"admin password only",
			map[string]string{"JWT_SECRET": validSecret, "ADMIN_PASSWORD": "admin-password"},
			"ADMIN_EMAIL and ADMIN_PASSWORD must be set together",
		},
	}

	for _, testCase := range testCases {
		testContext.Run(testCase.name, func(testContext *testing.T) {
			_, configError := LoadConfig("test", environment(testCase.variables))

			if configError == nil {
				testContext.Fatal("expected an error")
			}

			// An exact match also proves that no secret value is in the message.
			if configError.Error() != testCase.expectedError {
				testContext.Errorf("error = %q, want %q", configError, testCase.expectedError)
			}
		})
	}
}
