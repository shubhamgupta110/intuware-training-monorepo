package api

import (
	"encoding/json"
	"net/http"
)

// writeJSON writes v as a JSON response with the given status code.
func writeJSON(responseWriter http.ResponseWriter, status int, v any) {
	responseWriter.Header().Set("Content-Type", "application/json")
	responseWriter.WriteHeader(status)
	json.NewEncoder(responseWriter).Encode(v)
}

// writeError writes an error in the format used by every endpoint:
// {"error": {"code": "...", "message": "..."}}
func writeError(responseWriter http.ResponseWriter, status int, code, message string) {
	writeJSON(responseWriter, status, map[string]any{
		"error": map[string]string{"code": code, "message": message},
	})
}
