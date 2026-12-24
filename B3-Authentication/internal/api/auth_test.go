package api

import (
	"bytes"
	"fmt"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"
)

const testEmail = "user@example.com"

// registeredUser is the response body of POST /auth/register.
type registeredUser struct {
	ID    string `json:"id"`
	Email string `json:"email"`
	Role  string `json:"role"`
	TokenPair
}

func serverTestConfig() Config {
	config := tokenTestConfig()
	config.Version = "test"
	config.BcryptCost = bcrypt.MinCost // keeps the tests fast

	return config
}

func newTestServerWithConfig(testContext *testing.T, config Config) http.Handler {
	testContext.Helper()

	httpHandler, serverError := NewServer(config)

	if serverError != nil {
		testContext.Fatalf("NewServer: %v", serverError)
	}

	return httpHandler
}

func newTestServer(testContext *testing.T) http.Handler {
	testContext.Helper()

	return newTestServerWithConfig(testContext, serverTestConfig())
}

func credentialsBody(email, password string) string {
	return fmt.Sprintf(`{"email":%q,"password":%q}`, email, password)
}

func refreshBody(refreshToken string) string {
	return fmt.Sprintf(`{"refresh_token":%q}`, refreshToken)
}

// registerTestUser registers testEmail with testPassword.
func registerTestUser(testContext *testing.T, httpHandler http.Handler) registeredUser {
	testContext.Helper()

	return decodeResponse[registeredUser](
		testContext,
		performRequest(testContext, httpHandler, "POST", "/auth/register", credentialsBody(testEmail, testPassword)),
		http.StatusCreated,
	)
}

// checkTokenResponse checks the parts shared by every response with tokens.
func checkTokenResponse(testContext *testing.T, responseRecorder *httptest.ResponseRecorder, tokenPair TokenPair) {
	testContext.Helper()

	if tokenPair.AccessToken == "" || tokenPair.RefreshToken == "" {
		testContext.Error("a token is missing from the response")
	}

	if tokenPair.TokenType != "Bearer" || tokenPair.ExpiresIn != 900 {
		testContext.Errorf("token_type = %q, expires_in = %d", tokenPair.TokenType, tokenPair.ExpiresIn)
	}

	if cacheControl := responseRecorder.Header().Get("Cache-Control"); cacheControl != "no-store" {
		testContext.Errorf("Cache-Control = %q, want no-store", cacheControl)
	}
}

func TestRegister(testContext *testing.T) {
	httpHandler := newTestServer(testContext)

	// The role in the body must be ignored: nobody may choose their own role.
	requestBody := fmt.Sprintf(`{"email":"  User@Example.COM ","password":%q,"role":"admin"}`, testPassword)
	responseRecorder := performRequest(testContext, httpHandler, "POST", "/auth/register", requestBody)
	user := decodeResponse[registeredUser](testContext, responseRecorder, http.StatusCreated)

	if user.ID == "" {
		testContext.Error("user ID is empty")
	}

	if user.Email != testEmail {
		testContext.Errorf("email = %q, want %q", user.Email, testEmail)
	}

	if user.Role != RoleUser {
		testContext.Errorf("role = %q, want %q", user.Role, RoleUser)
	}

	checkTokenResponse(testContext, responseRecorder, user.TokenPair)

	// The access token must belong to the new user.
	userID, tokenError := NewTokenService(serverTestConfig()).verifyAccessToken(user.AccessToken)

	if tokenError != nil || userID != user.ID {
		testContext.Errorf("access token belongs to %q (%v), want %q", userID, tokenError, user.ID)
	}
}

func TestRegisterErrors(testContext *testing.T) {
	httpHandler := newTestServer(testContext)
	registerTestUser(testContext, httpHandler)

	testCases := []struct {
		name               string
		requestBody        string
		expectedStatusCode int
		expectedErrorCode  string
	}{
		{"malformed JSON", `{bad`, 400, "invalid_json"},
		{"empty body", ``, 400, "invalid_json"},
		{"wrong JSON type", `{"email":1,"password":2}`, 400, "invalid_json"},
		{"missing email", `{"password":"long-enough"}`, 400, "validation_error"},
		{"invalid email", credentialsBody("not-an-email", testPassword), 400, "validation_error"},
		{"missing password", `{"email":"new@example.com"}`, 400, "validation_error"},
		{"short password", credentialsBody("new@example.com", "1234567"), 400, "validation_error"},
		{"long password", credentialsBody("new@example.com", strings.Repeat("a", 73)), 400, "validation_error"},
		{"duplicate email", credentialsBody(testEmail, testPassword), 409, "email_taken"},
		{"duplicate email, other case", credentialsBody("USER@example.com", testPassword), 409, "email_taken"},
	}

	for _, testCase := range testCases {
		testContext.Run(testCase.name, func(testContext *testing.T) {
			checkErrorResponse(
				testContext,
				performRequest(testContext, httpHandler, "POST", "/auth/register", testCase.requestBody),
				testCase.expectedStatusCode,
				testCase.expectedErrorCode,
			)
		})
	}
}

func TestLogin(testContext *testing.T) {
	httpHandler := newTestServer(testContext)
	user := registerTestUser(testContext, httpHandler)

	for _, email := range []string{testEmail, " USER@Example.com "} {
		responseRecorder := performRequest(testContext, httpHandler, "POST", "/auth/login", credentialsBody(email, testPassword))
		tokenPair := decodeResponse[TokenPair](testContext, responseRecorder, http.StatusOK)

		checkTokenResponse(testContext, responseRecorder, tokenPair)

		userID, tokenError := NewTokenService(serverTestConfig()).verifyAccessToken(tokenPair.AccessToken)

		if tokenError != nil || userID != user.ID {
			testContext.Errorf("login as %q: access token belongs to %q (%v), want %q", email, userID, tokenError, user.ID)
		}
	}
}

func TestLoginErrors(testContext *testing.T) {
	httpHandler := newTestServer(testContext)
	registerTestUser(testContext, httpHandler)

	badRequests := []struct {
		name              string
		requestBody       string
		expectedErrorCode string
	}{
		{"malformed JSON", `{bad`, "invalid_json"},
		{"empty body", ``, "invalid_json"},
		{"missing email", `{"password":"long-enough"}`, "validation_error"},
		{"missing password", `{"email":"user@example.com"}`, "validation_error"},
	}

	for _, testCase := range badRequests {
		testContext.Run(testCase.name, func(testContext *testing.T) {
			checkErrorResponse(
				testContext,
				performRequest(testContext, httpHandler, "POST", "/auth/login", testCase.requestBody),
				http.StatusBadRequest,
				testCase.expectedErrorCode,
			)
		})
	}

	// All of these must look the same, so that the response does not
	// reveal whether an email is registered.
	wrongCredentials := []struct {
		name        string
		requestBody string
	}{
		{"wrong password", credentialsBody(testEmail, "wrong-password")},
		{"unknown email", credentialsBody("unknown@example.com", testPassword)},
		{"malformed email", credentialsBody("not-an-email", testPassword)},
		{"too long password", credentialsBody(testEmail, strings.Repeat("a", 100))},
	}

	firstBody := ""

	for _, testCase := range wrongCredentials {
		testContext.Run(testCase.name, func(testContext *testing.T) {
			responseRecorder := performRequest(testContext, httpHandler, "POST", "/auth/login", testCase.requestBody)
			checkErrorResponse(testContext, responseRecorder, http.StatusUnauthorized, "invalid_credentials")

			if firstBody == "" {
				firstBody = responseRecorder.Body.String()
			}

			if actualBody := responseRecorder.Body.String(); actualBody != firstBody {
				testContext.Errorf("body = %s, want the same as for a wrong password: %s", actualBody, firstBody)
			}
		})
	}
}

// TestEveryRefreshTokenWorksOnce covers all three places that issue
// refresh tokens: register, login and refresh itself.
func TestEveryRefreshTokenWorksOnce(testContext *testing.T) {
	httpHandler := newTestServer(testContext)
	user := registerTestUser(testContext, httpHandler)

	loginPair := decodeResponse[TokenPair](
		testContext,
		performRequest(testContext, httpHandler, "POST", "/auth/login", credentialsBody(testEmail, testPassword)),
		http.StatusOK,
	)

	// useOnce refreshes successfully, checks that the same token then
	// fails, and returns the refresh token of the new pair.
	useOnce := func(source, refreshToken string) string {
		responseRecorder := performRequest(testContext, httpHandler, "POST", "/auth/refresh", refreshBody(refreshToken))
		newPair := decodeResponse[TokenPair](testContext, responseRecorder, http.StatusOK)

		checkTokenResponse(testContext, responseRecorder, newPair)

		if newPair.RefreshToken == refreshToken {
			testContext.Errorf("%s: refresh returned the same refresh token", source)
		}

		userID, tokenError := NewTokenService(serverTestConfig()).verifyAccessToken(newPair.AccessToken)

		if tokenError != nil || userID != user.ID {
			testContext.Errorf("%s: new access token belongs to %q (%v), want %q", source, userID, tokenError, user.ID)
		}

		checkErrorResponse(
			testContext,
			performRequest(testContext, httpHandler, "POST", "/auth/refresh", refreshBody(refreshToken)),
			http.StatusUnauthorized,
			"invalid_token",
		)

		return newPair.RefreshToken
	}

	rotatedToken := useOnce("register", user.RefreshToken)
	useOnce("login", loginPair.RefreshToken)
	useOnce("refresh", rotatedToken)
}

func TestConcurrentRefreshRequests(testContext *testing.T) {
	const workerCount = 20

	httpHandler := newTestServer(testContext)
	requestBody := refreshBody(registerTestUser(testContext, httpHandler).RefreshToken)

	var successCount, unauthorizedCount atomic.Int32
	var waitGroup sync.WaitGroup

	startSignal := make(chan struct{})

	for range workerCount {
		waitGroup.Go(func() {
			<-startSignal // release all workers together

			switch performRequest(testContext, httpHandler, "POST", "/auth/refresh", requestBody).Code {
			case http.StatusOK:
				successCount.Add(1)
			case http.StatusUnauthorized:
				unauthorizedCount.Add(1)
			}
		})
	}

	close(startSignal)
	waitGroup.Wait()

	if successCount.Load() != 1 || unauthorizedCount.Load() != workerCount-1 {
		testContext.Errorf(
			"%d requests got 200 and %d got 401, want 1 and %d",
			successCount.Load(),
			unauthorizedCount.Load(),
			workerCount-1,
		)
	}
}

func TestRefreshErrors(testContext *testing.T) {
	httpHandler := newTestServer(testContext)
	user := registerTestUser(testContext, httpHandler)

	expiredConfig := serverTestConfig()
	expiredConfig.RefreshTokenLifetime = -time.Minute
	expiredServer := newTestServerWithConfig(testContext, expiredConfig)
	expiredUser := registerTestUser(testContext, expiredServer)

	testCases := []struct {
		name               string
		httpHandler        http.Handler
		requestBody        string
		expectedStatusCode int
		expectedErrorCode  string
	}{
		{"malformed JSON", httpHandler, `{bad`, 400, "invalid_json"},
		{"empty body", httpHandler, ``, 400, "invalid_json"},
		{"missing token", httpHandler, `{}`, 400, "validation_error"},
		{"malformed token", httpHandler, refreshBody("not-a-token"), 401, "invalid_token"},
		{"access token", httpHandler, refreshBody(user.AccessToken), 401, "invalid_token"},
		{"expired token", expiredServer, refreshBody(expiredUser.RefreshToken), 401, "token_expired"},
	}

	for _, testCase := range testCases {
		testContext.Run(testCase.name, func(testContext *testing.T) {
			checkErrorResponse(
				testContext,
				performRequest(testContext, testCase.httpHandler, "POST", "/auth/refresh", testCase.requestBody),
				testCase.expectedStatusCode,
				testCase.expectedErrorCode,
			)
		})
	}
}

// TestPasswordsAreNeverExposed checks every kind of auth response and
// everything written to the standard logger while handling the requests.
func TestPasswordsAreNeverExposed(testContext *testing.T) {
	const wrongPassword = "some-wrong-password"
	const bcryptPrefix = "$2a$"

	var logOutput bytes.Buffer

	previousWriter := log.Writer()
	log.SetOutput(&logOutput)
	defer log.SetOutput(previousWriter)

	httpHandler := newTestServer(testContext)

	requests := []struct {
		requestPath        string
		requestBody        string
		expectedStatusCode int
	}{
		{"/auth/register", credentialsBody(testEmail, testPassword), 201},
		{"/auth/register", credentialsBody(testEmail, testPassword), 409},
		{"/auth/register", credentialsBody("not-an-email", testPassword), 400},
		{"/auth/register", credentialsBody("new@example.com", testPassword+strings.Repeat("a", 72)), 400},
		{"/auth/login", credentialsBody(testEmail, testPassword), 200},
		{"/auth/login", credentialsBody(testEmail, wrongPassword), 401},
	}

	for _, request := range requests {
		responseRecorder := performRequest(testContext, httpHandler, "POST", request.requestPath, request.requestBody)

		if responseRecorder.Code != request.expectedStatusCode {
			testContext.Errorf("%s = %d, want %d", request.requestPath, responseRecorder.Code, request.expectedStatusCode)
		}

		responseBody := responseRecorder.Body.String()

		for _, secret := range []string{testPassword, wrongPassword, bcryptPrefix} {
			if strings.Contains(responseBody, secret) {
				testContext.Errorf("%s response with status %d contains a password or hash", request.requestPath, responseRecorder.Code)
			}
		}
	}

	for _, secret := range []string{testPassword, wrongPassword, bcryptPrefix} {
		if strings.Contains(logOutput.String(), secret) {
			testContext.Error("the log contains a password or hash")
		}
	}
}

func TestCreateAdmin(testContext *testing.T) {
	config := serverTestConfig()
	config.AdminEmail = " Admin@Example.com "
	config.AdminPassword = testPassword

	userStore := NewUserStore()

	if adminError := createAdmin(userStore, config); adminError != nil {
		testContext.Fatalf("createAdmin: %v", adminError)
	}

	admin, found := userStore.GetByEmail("admin@example.com")

	if !found {
		testContext.Fatal("the admin was not created")
	}

	if admin.Role != RoleAdmin {
		testContext.Errorf("role = %q, want %q", admin.Role, RoleAdmin)
	}

	if !passwordMatches(admin.PasswordHash, testPassword) {
		testContext.Error("the admin password was not stored as a matching hash")
	}

	// The same configuration must also work through the real login route.
	responseRecorder := performRequest(
		testContext,
		newTestServerWithConfig(testContext, config),
		"POST",
		"/auth/login",
		credentialsBody("admin@example.com", testPassword),
	)

	if responseRecorder.Code != http.StatusOK {
		testContext.Errorf("admin login = %d, want 200", responseRecorder.Code)
	}
}

func TestCreateAdminIsOptional(testContext *testing.T) {
	userStore := NewUserStore()

	if adminError := createAdmin(userStore, serverTestConfig()); adminError != nil {
		testContext.Fatalf("createAdmin: %v", adminError)
	}

	if len(userStore.users) != 0 {
		testContext.Errorf("%d users were created, want none", len(userStore.users))
	}
}

func TestInvalidAdminStopsStartup(testContext *testing.T) {
	testCases := []struct {
		name             string
		adminEmail       string
		adminPassword    string
		expectedVariable string
	}{
		{"invalid email", "bad-admin-email", testPassword, "ADMIN_EMAIL"},
		{"short password", "admin@example.com", "sh0rt!", "ADMIN_PASSWORD"},
	}

	for _, testCase := range testCases {
		testContext.Run(testCase.name, func(testContext *testing.T) {
			config := serverTestConfig()
			config.AdminEmail = testCase.adminEmail
			config.AdminPassword = testCase.adminPassword

			_, serverError := NewServer(config)

			if serverError == nil {
				testContext.Fatal("expected an error")
			}

			if !strings.Contains(serverError.Error(), testCase.expectedVariable) {
				testContext.Errorf("error %q does not name %s", serverError, testCase.expectedVariable)
			}

			if strings.Contains(serverError.Error(), testCase.adminEmail) || strings.Contains(serverError.Error(), testCase.adminPassword) {
				testContext.Error("the error contains a configured value")
			}
		})
	}
}
