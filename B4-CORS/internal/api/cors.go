package api

import (
	"net/http"
	"slices"
)

const (
	corsAllowedMethods = "GET, POST, PUT, DELETE"
	corsAllowedHeaders = "Authorization, Content-Type"
)

// corsMiddleware tells browsers which origins may read the responses of next.
// It answers preflight requests itself, because they never carry a token and
// would fail the login check. It does not replace that check: requests from
// unknown origins still reach next, but the browser hides the response.
func corsMiddleware(allowedOrigins []string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(responseWriter http.ResponseWriter, request *http.Request) {
		responseHeader := responseWriter.Header()

		// The response depends on the origin, so caches must not reuse it
		// for another one.
		responseHeader.Add("Vary", "Origin")

		origin := request.Header.Get("Origin")
		originAllowed := slices.Contains(allowedOrigins, origin)

		if originAllowed {
			responseHeader.Set("Access-Control-Allow-Origin", origin)
		}

		if !isPreflight(request) {
			next.ServeHTTP(responseWriter, request)
			return
		}

		if originAllowed {
			responseHeader.Set("Access-Control-Allow-Methods", corsAllowedMethods)
			responseHeader.Set("Access-Control-Allow-Headers", corsAllowedHeaders)
		}

		responseWriter.WriteHeader(http.StatusNoContent)
	})
}

// isPreflight reports whether a browser is asking for permission to send
// another request. An OPTIONS request without these headers is not a preflight.
func isPreflight(request *http.Request) bool {
	return request.Method == http.MethodOptions &&
		request.Header.Get("Origin") != "" &&
		request.Header.Get("Access-Control-Request-Method") != ""
}
