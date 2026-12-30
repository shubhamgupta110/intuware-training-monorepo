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
		{
			"wildcard origin",
			map[string]string{"JWT_SECRET": validSecret, "CORS_ALLOWED_ORIGINS": "*"},
			"CORS_ALLOWED_ORIGINS must list exact origins, not *",
		},
		{
			"wildcard beside a real origin",
			map[string]string{"JWT_SECRET": validSecret, "CORS_ALLOWED_ORIGINS": "http://localhost:5173, *"},
			"CORS_ALLOWED_ORIGINS must list exact origins, not *",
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

// TestLoadConfigCORSAllowedOrigins checks that multiple allowed origins
// are loaded and separated correctly from the environment variable.
func TestLoadConfigCORSAllowedOrigins(testContext *testing.T) {
	config, configError := LoadConfig("test", environment(map[string]string{
		"JWT_SECRET":           strings.Repeat("s", minJWTSecretLength),
		"CORS_ALLOWED_ORIGINS": "http://localhost:5173, http://localhost:3000",
	}))

	if configError != nil {
		testContext.Fatalf("unexpected error: %v", configError)
	}

	expectedOrigins := []string{
		"http://localhost:5173",
		"http://localhost:3000",
	}

	if len(config.CORSAllowedOrigins) != len(expectedOrigins) {
		testContext.Fatalf(
			"got %d origins, want %d",
			len(config.CORSAllowedOrigins),
			len(expectedOrigins),
		)
	}

	for index, expectedOrigin := range expectedOrigins {
		if config.CORSAllowedOrigins[index] != expectedOrigin {
			testContext.Errorf(
				"origin[%d] = %q, want %q",
				index,
				config.CORSAllowedOrigins[index],
				expectedOrigin,
			)
		}
	}
}

// TestLoadConfigCORSOriginsAreOptional checks that no origin is allowed
// when the environment variable is not set.
func TestLoadConfigCORSOriginsAreOptional(testContext *testing.T) {
	config, configError := LoadConfig("test", environment(map[string]string{
		"JWT_SECRET": strings.Repeat("s", minJWTSecretLength),
	}))

	if configError != nil {
		testContext.Fatalf("unexpected error: %v", configError)
	}

	if len(config.CORSAllowedOrigins) != 0 {
		testContext.Errorf("origins = %q, want none", config.CORSAllowedOrigins)
	}
}

// TestLoadConfigCORSIgnoresBlankOrigins checks that extra commas and
// spaces do not add empty origins to the list.
func TestLoadConfigCORSIgnoresBlankOrigins(testContext *testing.T) {
	config, configError := LoadConfig("test", environment(map[string]string{
		"JWT_SECRET":           strings.Repeat("s", minJWTSecretLength),
		"CORS_ALLOWED_ORIGINS": "http://localhost:5173, ,",
	}))

	if configError != nil {
		testContext.Fatalf("unexpected error: %v", configError)
	}

	if len(config.CORSAllowedOrigins) != 1 || config.CORSAllowedOrigins[0] != "http://localhost:5173" {
		testContext.Errorf("origins = %q, want only http://localhost:5173", config.CORSAllowedOrigins)
	}
}
