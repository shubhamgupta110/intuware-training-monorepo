package api

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"net/http"
)

// authHandler serves the /auth endpoints.
// It must never log or return passwords, password hashes or request bodies.
type authHandler struct {
	users      *UserStore
	tokens     *TokenService
	bcryptCost int

	// dummyPasswordHash belongs to no user. Login compares against it when
	// the email is unknown, so both cases take about the same time.
	dummyPasswordHash string
}

// credentialsInput is the request body for register and login.
// It has no role field, so a role sent by the client is ignored.
type credentialsInput struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

// refreshInput is the request body for refresh.
type refreshInput struct {
	RefreshToken string `json:"refresh_token"`
}

// registerResponse is the new user and their first token pair in one object.
type registerResponse struct {
	User
	TokenPair
}

func newAuthHandler(userStore *UserStore, tokenService *TokenService, bcryptCost int) (*authHandler, error) {
	dummyPasswordHash, hashingError := hashPassword(rand.Text(), bcryptCost)

	if hashingError != nil {
		return nil, hashingError
	}

	return &authHandler{
		users:             userStore,
		tokens:            tokenService,
		bcryptCost:        bcryptCost,
		dummyPasswordHash: dummyPasswordHash,
	}, nil
}

func (handler *authHandler) register(responseWriter http.ResponseWriter, request *http.Request) {
	var credentials credentialsInput

	if !readJSON(responseWriter, request, &credentials) {
		return
	}

	email, emailError := normalizeEmail(credentials.Email)

	if emailError != nil {
		writeError(responseWriter, http.StatusBadRequest, "validation_error", emailError.Error())
		return
	}

	if passwordError := validatePassword(credentials.Password); passwordError != nil {
		writeError(responseWriter, http.StatusBadRequest, "validation_error", passwordError.Error())
		return
	}

	passwordHash, hashingError := hashPassword(credentials.Password, handler.bcryptCost)

	if hashingError != nil {
		writeInternalError(responseWriter)
		return
	}

	user, created := handler.users.Create(email, passwordHash, RoleUser)

	if !created {
		writeError(responseWriter, http.StatusConflict, "email_taken", "email is already registered")
		return
	}

	tokenPair, tokenError := handler.tokens.issueTokenPair(user.ID)

	if tokenError != nil {
		writeInternalError(responseWriter)
		return
	}

	writeTokens(responseWriter, http.StatusCreated, registerResponse{User: user, TokenPair: tokenPair})
}

func (handler *authHandler) login(responseWriter http.ResponseWriter, request *http.Request) {
	var credentials credentialsInput

	if !readJSON(responseWriter, request, &credentials) {
		return
	}

	if credentials.Email == "" || credentials.Password == "" {
		writeError(responseWriter, http.StatusBadRequest, "validation_error", "email and password are required")
		return
	}

	user, userFound := handler.findUser(credentials.Email)
	passwordHash := handler.dummyPasswordHash

	if userFound {
		passwordHash = user.PasswordHash
	}

	// Always compare, even for an unknown user. The response and its timing
	// must not reveal whether the email or the password was wrong.
	passwordCorrect := passwordMatches(passwordHash, credentials.Password)

	if !userFound || !passwordCorrect {
		writeError(responseWriter, http.StatusUnauthorized, "invalid_credentials", "email or password is incorrect")
		return
	}

	handler.respondWithNewTokens(responseWriter, user.ID)
}

func (handler *authHandler) refresh(responseWriter http.ResponseWriter, request *http.Request) {
	var refreshRequest refreshInput

	if !readJSON(responseWriter, request, &refreshRequest) {
		return
	}

	if refreshRequest.RefreshToken == "" {
		writeError(responseWriter, http.StatusBadRequest, "validation_error", "refresh_token is required")
		return
	}

	// The old token is used up before a new pair is issued.
	userID, tokenError := handler.tokens.consumeRefreshToken(refreshRequest.RefreshToken)

	if tokenError != nil {
		writeTokenError(responseWriter, tokenError)
		return
	}

	handler.respondWithNewTokens(responseWriter, userID)
}

// findUser looks up a user by an email as typed by the client.
// A malformed email is treated like an unknown one.
func (handler *authHandler) findUser(email string) (User, bool) {
	normalizedEmail, emailError := normalizeEmail(email)

	if emailError != nil {
		return User{}, false
	}

	return handler.users.GetByEmail(normalizedEmail)
}

func (handler *authHandler) respondWithNewTokens(responseWriter http.ResponseWriter, userID string) {
	tokenPair, tokenError := handler.tokens.issueTokenPair(userID)

	if tokenError != nil {
		writeInternalError(responseWriter)
		return
	}

	writeTokens(responseWriter, http.StatusOK, tokenPair)
}

// readJSON decodes the request body into target. If it is not valid JSON,
// readJSON writes the error response and returns false.
func readJSON(responseWriter http.ResponseWriter, request *http.Request, target any) bool {
	if decodingError := json.NewDecoder(request.Body).Decode(target); decodingError != nil {
		writeError(responseWriter, http.StatusBadRequest, "invalid_json", "request body must be valid JSON")
		return false
	}

	return true
}

// writeTokens writes a response containing tokens, which must not be cached.
func writeTokens(responseWriter http.ResponseWriter, status int, responseBody any) {
	responseWriter.Header().Set("Cache-Control", "no-store")
	writeJSON(responseWriter, status, responseBody)
}

// writeTokenError writes the 401 response for a rejected token.
func writeTokenError(responseWriter http.ResponseWriter, tokenError error) {
	if errors.Is(tokenError, errTokenExpired) {
		writeError(responseWriter, http.StatusUnauthorized, "token_expired", errTokenExpired.Error())
		return
	}

	writeError(responseWriter, http.StatusUnauthorized, "invalid_token", errTokenInvalid.Error())
}

func writeInternalError(responseWriter http.ResponseWriter) {
	writeError(responseWriter, http.StatusInternalServerError, "internal_error", "something went wrong")
}
