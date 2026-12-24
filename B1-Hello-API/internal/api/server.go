package api

import "net/http"

// NewServer returns an HTTP handler with the API routes registered.
func NewServer(version string) http.Handler {
	router := http.NewServeMux()

	router.HandleFunc("GET /health", func(responseWriter http.ResponseWriter, request *http.Request) {
		writeJSON(responseWriter, http.StatusOK, map[string]string{"status": "ok"})
	})

	router.HandleFunc("GET /version", func(responseWriter http.ResponseWriter, request *http.Request) {
		writeJSON(responseWriter, http.StatusOK, map[string]string{"version": version})
	})

	taskHandler := &taskHandler{store: NewTaskStore()}

	router.HandleFunc("GET /tasks", taskHandler.list)
	router.HandleFunc("GET /tasks/{id}", taskHandler.get)
	router.HandleFunc("POST /tasks", taskHandler.create)
	router.HandleFunc("PUT /tasks/{id}", taskHandler.update)
	router.HandleFunc("DELETE /tasks/{id}", taskHandler.delete)

	return router
}
