package api

import (
	"net/http"
	"strings"
)

// authenticatedHandler is an HTTP handler that also needs the logged-in user.
// It cannot be registered as a route directly, so a handler of this type
// that is not wrapped in requireAuth does not compile.
type authenticatedHandler func(responseWriter http.ResponseWriter, request *http.Request, user User)

// authMiddleware checks access tokens and finds the user they belong to.
type authMiddleware struct {
	users  *UserStore
	tokens *TokenService
}

// requireAuth calls next only for requests with a valid access token.
// All other requests get a 401 response.
func (middleware *authMiddleware) requireAuth(next authenticatedHandler) http.HandlerFunc {
	return func(responseWriter http.ResponseWriter, request *http.Request) {
		accessToken, tokenFound := bearerToken(request)

		if !tokenFound {
			setAuthChallenge(responseWriter)
			writeError(responseWriter, http.StatusUnauthorized, "missing_token", "a bearer access token is required")
			return
		}

		userID, tokenError := middleware.tokens.verifyAccessToken(accessToken)

		if tokenError != nil {
			setAuthChallenge(responseWriter)
			writeTokenError(responseWriter, tokenError)
			return
		}

		// The token can outlive the user, for example after a restart
		// has emptied the in-memory store.
		user, userFound := middleware.users.GetByID(userID)

		if !userFound {
			setAuthChallenge(responseWriter)
			writeTokenError(responseWriter, errTokenInvalid)
			return
		}

		next(responseWriter, request, user)
	}
}

// requireAdmin calls next only for users with the admin role. Other users get
// a 403 response: they are logged in, so a 401 would be wrong. It must be
// used inside requireAuth, which loads the user and their role from the store.
func requireAdmin(next authenticatedHandler) authenticatedHandler {
	return func(responseWriter http.ResponseWriter, request *http.Request, user User) {
		if user.Role != RoleAdmin {
			writeError(responseWriter, http.StatusForbidden, "forbidden", "admin role is required")
			return
		}

		next(responseWriter, request, user)
	}
}

// bearerToken reads the token from an "Authorization: Bearer <token>" header.
func bearerToken(request *http.Request) (string, bool) {
	scheme, token, _ := strings.Cut(request.Header.Get("Authorization"), " ")
	token = strings.TrimSpace(token)

	if !strings.EqualFold(scheme, "Bearer") || token == "" {
		return "", false
	}

	return token, true
}

// setAuthChallenge tells the client how to authenticate. HTTP requires
// this header on 401 responses from protected routes.
func setAuthChallenge(responseWriter http.ResponseWriter) {
	responseWriter.Header().Set("WWW-Authenticate", "Bearer")
}
