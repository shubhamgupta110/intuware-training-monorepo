package api

import (
	"errors"
	"fmt"
	"net/http"
)

// NewServer returns an HTTP handler with the API routes registered.
// It fails if the configured admin user is not valid.
func NewServer(config Config) (http.Handler, error) {
	userStore := NewUserStore()

	if adminError := createAdmin(userStore, config); adminError != nil {
		return nil, adminError
	}

	authHandler, authError := newAuthHandler(userStore, NewTokenService(config), config.BcryptCost)

	if authError != nil {
		return nil, authError
	}

	router := http.NewServeMux()

	router.HandleFunc("GET /health", func(responseWriter http.ResponseWriter, request *http.Request) {
		writeJSON(responseWriter, http.StatusOK, map[string]string{"status": "ok"})
	})

	router.HandleFunc("GET /version", func(responseWriter http.ResponseWriter, request *http.Request) {
		writeJSON(responseWriter, http.StatusOK, map[string]string{"version": config.Version})
	})

	router.HandleFunc("POST /auth/register", authHandler.register)
	router.HandleFunc("POST /auth/login", authHandler.login)
	router.HandleFunc("POST /auth/refresh", authHandler.refresh)

	taskHandler := &taskHandler{store: NewTaskStore()}

	router.HandleFunc("GET /tasks", taskHandler.list)
	router.HandleFunc("GET /tasks/{id}", taskHandler.get)
	router.HandleFunc("POST /tasks", taskHandler.create)
	router.HandleFunc("PUT /tasks/{id}", taskHandler.update)
	router.HandleFunc("DELETE /tasks/{id}", taskHandler.delete)

	return router, nil
}

// createAdmin adds the configured admin user, if there is one.
// Its errors name the invalid setting but never contain its value.
func createAdmin(userStore *UserStore, config Config) error {
	if config.AdminEmail == "" && config.AdminPassword == "" {
		return nil
	}

	email, emailError := normalizeEmail(config.AdminEmail)

	if emailError != nil {
		return fmt.Errorf("ADMIN_EMAIL: %w", emailError)
	}

	if passwordError := validatePassword(config.AdminPassword); passwordError != nil {
		return fmt.Errorf("ADMIN_PASSWORD: %w", passwordError)
	}

	passwordHash, hashingError := hashPassword(config.AdminPassword, config.BcryptCost)

	if hashingError != nil {
		return hashingError
	}

	if _, created := userStore.Create(email, passwordHash, RoleAdmin); !created {
		return errors.New("ADMIN_EMAIL: email is already registered")
	}

	return nil
}
