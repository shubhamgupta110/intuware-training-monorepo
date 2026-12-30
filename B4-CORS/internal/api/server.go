package api

import (
	"errors"
	"fmt"
	"log"
	"net/http"
)

// NewServer returns an HTTP handler with the API routes registered.
// It fails if the configured admin user is not valid.
func NewServer(config Config) (http.Handler, error) {
	log.Println("Creating API server")
	userStore := NewUserStore()

	if adminError := createAdmin(userStore, config); adminError != nil {
		log.Printf("Failed to create admin user: %v\n", adminError)
		return nil, adminError
	}

	tokenService := NewTokenService(config)
	authHandler, authError := newAuthHandler(userStore, tokenService, config.BcryptCost)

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

	auth := &authMiddleware{users: userStore, tokens: tokenService}
	taskHandler := &taskHandler{store: NewTaskStore()}

	router.HandleFunc("GET /tasks", auth.requireAuth(taskHandler.list))
	router.HandleFunc("GET /tasks/{id}", auth.requireAuth(taskHandler.get))
	router.HandleFunc("POST /tasks", auth.requireAuth(taskHandler.create))
	router.HandleFunc("PUT /tasks/{id}", auth.requireAuth(taskHandler.update))
	router.HandleFunc("DELETE /tasks/{id}", auth.requireAuth(taskHandler.delete))

	adminHandler := &adminHandler{users: userStore}

	router.HandleFunc("GET /admin/users", auth.requireAuth(requireAdmin(adminHandler.listUsers)))

	// CORS wraps the whole router, so preflights are answered before the login check.
	return corsMiddleware(config.CORSAllowedOrigins, router), nil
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
