package api

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const testAdminEmail = "admin@example.com"

// newAdminTestServer returns a server with a configured admin user, and the
// tokens of that admin.
func newAdminTestServer(testContext *testing.T) (http.Handler, TokenPair) {
	testContext.Helper()

	config := serverTestConfig()
	config.AdminEmail = testAdminEmail
	config.AdminPassword = testPassword

	httpHandler := newTestServerWithConfig(testContext, config)

	adminPair := decodeResponse[TokenPair](
		testContext,
		performRequest(testContext, httpHandler, "POST", "/auth/login", credentialsBody(testAdminEmail, testPassword)),
		http.StatusOK,
	)

	return httpHandler, adminPair
}

// checkForbidden checks that a logged-in client gets 403 without user data.
func checkForbidden(testContext *testing.T, client http.Handler) {
	testContext.Helper()

	responseRecorder := performRequest(testContext, client, "GET", "/admin/users", "")
	checkErrorResponse(testContext, responseRecorder, http.StatusForbidden, "forbidden")

	// The caller is already authenticated, so logging in again cannot help.
	if challenge := responseRecorder.Header().Get("WWW-Authenticate"); challenge != "" {
		testContext.Errorf("WWW-Authenticate = %q, want none on a 403", challenge)
	}

	if strings.Contains(responseRecorder.Body.String(), "@example.com") {
		testContext.Error("the 403 response contains user data")
	}
}

func TestAdminListsUsers(testContext *testing.T) {
	httpHandler, adminPair := newAdminTestServer(testContext)
	adminID := readClaims(testContext, adminPair.AccessToken)["sub"]

	// Registered out of order, to check that the list is sorted by email.
	userIDs := make(map[string]string)

	for _, email := range []string{"zoe@example.com", "bob@example.com", "carol@example.com"} {
		user := decodeResponse[registeredUser](
			testContext,
			performRequest(testContext, httpHandler, "POST", "/auth/register", credentialsBody(email, testPassword)),
			http.StatusCreated,
		)
		userIDs[email] = user.ID
	}

	adminClient := withAuthorization(httpHandler, "Bearer "+adminPair.AccessToken)
	responseRecorder := performRequest(testContext, adminClient, "GET", "/admin/users", "")

	if responseRecorder.Code != http.StatusOK {
		testContext.Fatalf("status = %d, want 200; body: %s", responseRecorder.Code, responseRecorder.Body)
	}

	// The exact body also proves that no other field, such as a password
	// hash, is sent.
	expectedBody := fmt.Sprintf(
		`{"data":[`+
			`{"id":%q,"email":"admin@example.com","role":"admin"},`+
			`{"id":%q,"email":"bob@example.com","role":"user"},`+
			`{"id":%q,"email":"carol@example.com","role":"user"},`+
			`{"id":%q,"email":"zoe@example.com","role":"user"}]}`,
		adminID,
		userIDs["bob@example.com"],
		userIDs["carol@example.com"],
		userIDs["zoe@example.com"],
	)

	if actualBody := strings.TrimSpace(responseRecorder.Body.String()); actualBody != expectedBody {
		testContext.Errorf("body = %s, want %s", actualBody, expectedBody)
	}
}

func TestNormalUserIsForbidden(testContext *testing.T) {
	httpHandler, _ := newAdminTestServer(testContext)

	testContext.Run("normal user", func(testContext *testing.T) {
		checkForbidden(testContext, registerClient(testContext, httpHandler, "normal@example.com"))
	})

	testContext.Run("registered with admin role in the body", func(testContext *testing.T) {
		requestBody := fmt.Sprintf(`{"email":"sneaky@example.com","password":%q,"role":"admin"}`, testPassword)
		user := decodeResponse[registeredUser](
			testContext,
			performRequest(testContext, httpHandler, "POST", "/auth/register", requestBody),
			http.StatusCreated,
		)

		checkForbidden(testContext, withAuthorization(httpHandler, "Bearer "+user.AccessToken))
	})

	testContext.Run("admin role in a signed token", func(testContext *testing.T) {
		// Correctly signed, so only looking up the stored role can stop it.
		claims := readClaims(testContext, registerTestUser(testContext, httpHandler).AccessToken)
		claims["role"] = RoleAdmin
		tokenString := signClaims(testContext, claims, jwt.SigningMethodHS256, testJWTSecret)

		checkForbidden(testContext, withAuthorization(httpHandler, "Bearer "+tokenString))
	})
}

func TestAdminRouteRequiresValidToken(testContext *testing.T) {
	httpHandler, adminPair := newAdminTestServer(testContext)

	// Every token here belongs to the admin, so the role is never the problem.
	expiredClaims := readClaims(testContext, adminPair.AccessToken)
	expiredClaims["exp"] = time.Now().Add(-time.Minute).Unix()

	testCases := []struct {
		name              string
		client            http.Handler
		expectedErrorCode string
	}{
		{"no header", httpHandler, "missing_token"},
		{"malformed", withAuthorization(httpHandler, "Bearer not-a-token"), "invalid_token"},
		{"refresh token", withAuthorization(httpHandler, "Bearer "+adminPair.RefreshToken), "invalid_token"},
		{
			"expired",
			withAuthorization(httpHandler, "Bearer "+signClaims(testContext, expiredClaims, jwt.SigningMethodHS256, testJWTSecret)),
			"token_expired",
		},
	}

	for _, testCase := range testCases {
		testContext.Run(testCase.name, func(testContext *testing.T) {
			responseRecorder := performRequest(testContext, testCase.client, "GET", "/admin/users", "")
			checkErrorResponse(testContext, responseRecorder, http.StatusUnauthorized, testCase.expectedErrorCode)

			if challenge := responseRecorder.Header().Get("WWW-Authenticate"); challenge != "Bearer" {
				testContext.Errorf("WWW-Authenticate = %q, want Bearer", challenge)
			}
		})
	}
}

func TestAdminCanUseOwnTasks(testContext *testing.T) {
	httpHandler, adminPair := newAdminTestServer(testContext)
	adminClient := withAuthorization(httpHandler, "Bearer "+adminPair.AccessToken)

	createdTask := createTestTask(testContext, adminClient, "admin task", StatusTodo)

	tasks := decodeResponse[taskList](
		testContext,
		performRequest(testContext, adminClient, "GET", "/tasks", ""),
		http.StatusOK,
	)

	if tasks.Total != 1 || len(tasks.Data) != 1 || tasks.Data[0] != createdTask {
		testContext.Errorf("tasks = %+v, want only %+v", tasks, createdTask)
	}
}
