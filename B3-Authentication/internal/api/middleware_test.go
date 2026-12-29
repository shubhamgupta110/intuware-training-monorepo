package api

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// taskRoutes lists every task endpoint. All of them must be protected.
var taskRoutes = []struct {
	httpMethod  string
	requestPath string
	requestBody string
}{
	{"GET", "/tasks", ""},
	{"GET", "/tasks/1", ""},
	{"POST", "/tasks", `{"title":"new task"}`},
	{"PUT", "/tasks/1", `{"title":"changed","status":"done"}`},
	{"DELETE", "/tasks/1", ""},
}

// withAuthorization returns a handler that adds the given Authorization
// header to every request before passing it on.
func withAuthorization(httpHandler http.Handler, headerValue string) http.Handler {
	return http.HandlerFunc(func(responseWriter http.ResponseWriter, request *http.Request) {
		request.Header.Set("Authorization", headerValue)
		httpHandler.ServeHTTP(responseWriter, request)
	})
}

// registerClient registers a new user and returns a handler that sends
// every request as that user.
func registerClient(testContext *testing.T, httpHandler http.Handler, email string) http.Handler {
	testContext.Helper()

	user := decodeResponse[registeredUser](
		testContext,
		performRequest(testContext, httpHandler, "POST", "/auth/register", credentialsBody(email, testPassword)),
		http.StatusCreated,
	)

	return withAuthorization(httpHandler, "Bearer "+user.AccessToken)
}

// newAuthenticatedTestServer returns a new server on which every request
// is sent by one logged-in user.
func newAuthenticatedTestServer(testContext *testing.T) http.Handler {
	testContext.Helper()

	return registerClient(testContext, newTestServer(testContext), testEmail)
}

func createTestTask(testContext *testing.T, client http.Handler, title, status string) Task {
	testContext.Helper()

	return decodeResponse[Task](
		testContext,
		performRequest(testContext, client, "POST", "/tasks", fmt.Sprintf(`{"title":%q,"status":%q}`, title, status)),
		http.StatusCreated,
	)
}

func TestTaskRoutesRequireValidToken(testContext *testing.T) {
	httpHandler := newTestServer(testContext)
	user := registerTestUser(testContext, httpHandler)
	client := withAuthorization(httpHandler, "Bearer "+user.AccessToken)

	// Task 1 belongs to this user, so only the bad token can cause a failure.
	originalTask := createTestTask(testContext, client, "original", StatusTodo)

	realClaims := readClaims(testContext, user.AccessToken)
	wrongSecret := []byte(strings.Repeat("x", minJWTSecretLength))

	expiredClaims := readClaims(testContext, user.AccessToken)
	expiredClaims["exp"] = time.Now().Add(-time.Minute).Unix()

	unknownUserPair := issueTestTokenPair(testContext, NewTokenService(serverTestConfig()), "unknown-user")

	testCases := []struct {
		name              string
		authorization     string // empty means no header
		expectedErrorCode string
	}{
		{"no header", "", "missing_token"},
		{"other scheme", "Basic dXNlcjpwYXNz", "missing_token"},
		{"scheme only", "Bearer", "missing_token"},
		{"empty token", "Bearer  ", "missing_token"},
		{"token without scheme", user.AccessToken, "missing_token"},
		{"malformed", "Bearer not-a-token", "invalid_token"},
		{"wrong secret", "Bearer " + signClaims(testContext, realClaims, jwt.SigningMethodHS256, wrongSecret), "invalid_token"},
		{"algorithm none", "Bearer " + signClaims(testContext, realClaims, jwt.SigningMethodNone, jwt.UnsafeAllowNoneSignatureType), "invalid_token"},
		{"refresh token", "Bearer " + user.RefreshToken, "invalid_token"},
		{"unknown user", "Bearer " + unknownUserPair.AccessToken, "invalid_token"},
		{"expired", "Bearer " + signClaims(testContext, expiredClaims, jwt.SigningMethodHS256, testJWTSecret), "token_expired"},
	}

	for _, testCase := range testCases {
		requestHandler := httpHandler

		if testCase.authorization != "" {
			requestHandler = withAuthorization(httpHandler, testCase.authorization)
		}

		for _, route := range taskRoutes {
			testContext.Run(testCase.name+" "+route.httpMethod+" "+route.requestPath, func(testContext *testing.T) {
				responseRecorder := performRequest(testContext, requestHandler, route.httpMethod, route.requestPath, route.requestBody)
				checkErrorResponse(testContext, responseRecorder, http.StatusUnauthorized, testCase.expectedErrorCode)

				if challenge := responseRecorder.Header().Get("WWW-Authenticate"); challenge != "Bearer" {
					testContext.Errorf("WWW-Authenticate = %q, want Bearer", challenge)
				}
			})
		}
	}

	// None of the rejected requests may have changed anything.
	tasks := decodeResponse[taskList](testContext, performRequest(testContext, client, "GET", "/tasks", ""), http.StatusOK)

	if tasks.Total != 1 || len(tasks.Data) != 1 || tasks.Data[0] != originalTask {
		testContext.Errorf("tasks after rejected requests = %+v, want only %+v", tasks, originalTask)
	}
}

// TestTokenIsCheckedBeforeTheRequest makes sure that callers without a
// token learn nothing about the request, such as whether the ID is valid.
func TestTokenIsCheckedBeforeTheRequest(testContext *testing.T) {
	httpHandler := newTestServer(testContext)

	for _, requestPath := range []string{"/tasks/abc", "/tasks/999", "/tasks?page=0"} {
		checkErrorResponse(
			testContext,
			performRequest(testContext, httpHandler, "GET", requestPath, ""),
			http.StatusUnauthorized,
			"missing_token",
		)
	}
}

func TestBearerSchemeIsCaseInsensitive(testContext *testing.T) {
	httpHandler := newTestServer(testContext)
	user := registerTestUser(testContext, httpHandler)

	for _, scheme := range []string{"Bearer", "bearer", "BEARER"} {
		client := withAuthorization(httpHandler, scheme+" "+user.AccessToken)

		if responseRecorder := performRequest(testContext, client, "GET", "/tasks", ""); responseRecorder.Code != http.StatusOK {
			testContext.Errorf("scheme %q: status = %d, want 200", scheme, responseRecorder.Code)
		}
	}
}

func TestPublicRoutesNeedNoToken(testContext *testing.T) {
	httpHandler := newTestServer(testContext)

	for _, requestPath := range []string{"/health", "/version"} {
		if responseRecorder := performRequest(testContext, httpHandler, "GET", requestPath, ""); responseRecorder.Code != http.StatusOK {
			testContext.Errorf("%s = %d, want 200", requestPath, responseRecorder.Code)
		}
	}
}

// checkTaskIsHidden checks that a client cannot read, change or delete a
// task, and that the response is the same as for a task that does not exist.
func checkTaskIsHidden(testContext *testing.T, client http.Handler, taskID int) {
	testContext.Helper()

	for _, route := range taskRoutes {
		if !strings.HasSuffix(route.requestPath, "/1") {
			continue // not a route for a single task
		}

		hiddenResponse := performRequest(testContext, client, route.httpMethod, fmt.Sprintf("/tasks/%d", taskID), route.requestBody)
		missingResponse := performRequest(testContext, client, route.httpMethod, "/tasks/999999", route.requestBody)

		checkErrorResponse(testContext, hiddenResponse, http.StatusNotFound, "not_found")

		if hiddenResponse.Body.String() != missingResponse.Body.String() {
			testContext.Errorf("%s: body = %s, want the same as for a missing task: %s", route.httpMethod, hiddenResponse.Body, missingResponse.Body)
		}
	}
}

func TestUsersCannotReachOtherUsersTasks(testContext *testing.T) {
	config := serverTestConfig()
	config.AdminEmail = "admin@example.com"
	config.AdminPassword = testPassword

	httpHandler := newTestServerWithConfig(testContext, config)
	firstClient := registerClient(testContext, httpHandler, "first@example.com")
	secondClient := registerClient(testContext, httpHandler, "second@example.com")

	adminPair := decodeResponse[TokenPair](
		testContext,
		performRequest(testContext, httpHandler, "POST", "/auth/login", credentialsBody("admin@example.com", testPassword)),
		http.StatusOK,
	)
	adminClient := withAuthorization(httpHandler, "Bearer "+adminPair.AccessToken)

	firstTask := createTestTask(testContext, firstClient, "private", StatusTodo)

	testContext.Run("other user", func(testContext *testing.T) {
		checkTaskIsHidden(testContext, secondClient, firstTask.ID)
	})

	testContext.Run("admin", func(testContext *testing.T) {
		checkTaskIsHidden(testContext, adminClient, firstTask.ID)
	})

	// The owner still has the unchanged task.
	actualTask := decodeResponse[Task](
		testContext,
		performRequest(testContext, firstClient, "GET", fmt.Sprintf("/tasks/%d", firstTask.ID), ""),
		http.StatusOK,
	)

	if actualTask != firstTask {
		testContext.Errorf("task = %+v, want %+v", actualTask, firstTask)
	}
}

func TestListContainsOnlyOwnTasks(testContext *testing.T) {
	httpHandler := newTestServer(testContext)
	firstClient := registerClient(testContext, httpHandler, "first@example.com")
	secondClient := registerClient(testContext, httpHandler, "second@example.com")
	emptyClient := registerClient(testContext, httpHandler, "empty@example.com")

	// The users take turns, so their task IDs are mixed.
	for taskNumber := 1; taskNumber <= 3; taskNumber++ {
		createTestTask(testContext, firstClient, fmt.Sprintf("first %d", taskNumber), StatusTodo)
		createTestTask(testContext, secondClient, fmt.Sprintf("second %d", taskNumber), StatusDone)
	}

	testCases := []struct {
		name           string
		client         http.Handler
		query          string
		expectedTitles []string
		expectedTotal  int
	}{
		{"first user", firstClient, "", []string{"first 1", "first 2", "first 3"}, 3},
		{"second user", secondClient, "", []string{"second 1", "second 2", "second 3"}, 3},
		{"user without tasks", emptyClient, "", nil, 0},
		{"own status", firstClient, "?status=todo", []string{"first 1", "first 2", "first 3"}, 3},
		{"status only others have", firstClient, "?status=done", nil, 0},
		{"second page", firstClient, "?page=2&limit=2", []string{"first 3"}, 3},
	}

	for _, testCase := range testCases {
		testContext.Run(testCase.name, func(testContext *testing.T) {
			tasks := decodeResponse[taskList](
				testContext,
				performRequest(testContext, testCase.client, "GET", "/tasks"+testCase.query, ""),
				http.StatusOK,
			)

			if tasks.Total != testCase.expectedTotal {
				testContext.Errorf("total = %d, want %d", tasks.Total, testCase.expectedTotal)
			}

			var actualTitles []string

			for _, task := range tasks.Data {
				actualTitles = append(actualTitles, task.Title)
			}

			if strings.Join(actualTitles, ",") != strings.Join(testCase.expectedTitles, ",") {
				testContext.Errorf("titles = %q, want %q", actualTitles, testCase.expectedTitles)
			}
		})
	}
}

func TestOwnerComesOnlyFromTheToken(testContext *testing.T) {
	httpHandler := newTestServer(testContext)
	victim := registerTestUser(testContext, httpHandler)
	victimClient := withAuthorization(httpHandler, "Bearer "+victim.AccessToken)
	attackerClient := registerClient(testContext, httpHandler, "attacker@example.com")

	// Try to choose the owner in the body, when creating and when updating.
	ownerFields := fmt.Sprintf(`"owner_id":%q,"OwnerID":%q,"ownerId":%q`, victim.ID, victim.ID, victim.ID)
	createResponse := performRequest(testContext, attackerClient, "POST", "/tasks", `{"title":"planted",`+ownerFields+`}`)
	createdTask := decodeResponse[Task](testContext, createResponse, http.StatusCreated)
	taskPath := fmt.Sprintf("/tasks/%d", createdTask.ID)

	updateResponse := performRequest(testContext, attackerClient, "PUT", taskPath, `{"title":"planted","status":"done",`+ownerFields+`}`)

	// The exact bodies also prove that responses do not mention the owner.
	expectedCreateBody := fmt.Sprintf(`{"id":%d,"title":"planted","status":"todo"}`, createdTask.ID)
	expectedUpdateBody := fmt.Sprintf(`{"id":%d,"title":"planted","status":"done"}`, createdTask.ID)

	if actualBody := strings.TrimSpace(createResponse.Body.String()); actualBody != expectedCreateBody {
		testContext.Errorf("create body = %s, want %s", actualBody, expectedCreateBody)
	}

	if actualBody := strings.TrimSpace(updateResponse.Body.String()); actualBody != expectedUpdateBody {
		testContext.Errorf("update body = %s, want %s", actualBody, expectedUpdateBody)
	}

	// The task must still belong to the user who created it.
	if responseRecorder := performRequest(testContext, attackerClient, "GET", taskPath, ""); responseRecorder.Code != http.StatusOK {
		testContext.Errorf("creator: GET = %d, want 200", responseRecorder.Code)
	}

	checkTaskIsHidden(testContext, victimClient, createdTask.ID)
}
