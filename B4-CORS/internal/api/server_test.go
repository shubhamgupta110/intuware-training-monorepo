package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestB1Endpoints(t *testing.T) {
	tests := []struct {
		path string
		want string
	}{
		{"/health", `{"status":"ok"}`},
		{"/version", `{"version":"test"}`},
	}

	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, tt.path, nil)
			newTestServer(t).ServeHTTP(rec, req)

			if rec.Code != http.StatusOK {
				t.Errorf("status = %d, want %d", rec.Code, http.StatusOK)
			}
			if got := rec.Header().Get("Content-Type"); got != "application/json" {
				t.Errorf("Content-Type = %q, want application/json", got)
			}
			if got := strings.TrimSpace(rec.Body.String()); got != tt.want {
				t.Errorf("body = %s, want %s", got, tt.want)
			}
		})
	}
}

// newCORSTestServer returns a real server that allows only the React origin.
func newCORSTestServer(testContext *testing.T) http.Handler {
	testContext.Helper()

	config := serverTestConfig()
	config.CORSAllowedOrigins = []string{reactOrigin}

	return newTestServerWithConfig(testContext, config)
}

// performRequestWithHeaders is performRequest with extra request headers.
func performRequestWithHeaders(testContext *testing.T, httpHandler http.Handler, httpMethod, requestPath, requestBody string, headers map[string]string) *httptest.ResponseRecorder {
	testContext.Helper()

	withHeaders := http.HandlerFunc(func(responseWriter http.ResponseWriter, request *http.Request) {
		for name, value := range headers {
			request.Header.Set(name, value)
		}

		httpHandler.ServeHTTP(responseWriter, request)
	})

	return performRequest(testContext, withHeaders, httpMethod, requestPath, requestBody)
}

// TestServerAnswersPreflightWithoutToken also covers protected routes:
// browsers never send a token with a preflight.
func TestServerAnswersPreflightWithoutToken(testContext *testing.T) {
	httpHandler := newCORSTestServer(testContext)

	for _, requestPath := range []string{"/tasks", "/tasks/1", "/auth/login", "/admin/users"} {
		testContext.Run(requestPath, func(testContext *testing.T) {
			responseRecorder := performRequestWithHeaders(testContext, httpHandler, "OPTIONS", requestPath, "", preflightHeaders(reactOrigin))

			if responseRecorder.Code != http.StatusNoContent {
				testContext.Errorf("status = %d, want 204", responseRecorder.Code)
			}

			checkHeader(testContext, responseRecorder, "Access-Control-Allow-Origin", reactOrigin)
			checkHeader(testContext, responseRecorder, "Access-Control-Allow-Methods", "GET, POST, PUT, DELETE")
			checkHeader(testContext, responseRecorder, "Access-Control-Allow-Headers", "Authorization, Content-Type")
		})
	}
}

// TestServerErrorsHaveCORSHeaders checks that errors keep their status and
// that React can read them.
func TestServerErrorsHaveCORSHeaders(testContext *testing.T) {
	httpHandler := newCORSTestServer(testContext)
	originHeader := map[string]string{"Origin": reactOrigin}

	testContext.Run("missing token", func(testContext *testing.T) {
		responseRecorder := performRequestWithHeaders(testContext, httpHandler, "GET", "/tasks", "", originHeader)

		checkErrorResponse(testContext, responseRecorder, http.StatusUnauthorized, "missing_token")
		checkHeader(testContext, responseRecorder, "WWW-Authenticate", "Bearer")
		checkHeader(testContext, responseRecorder, "Access-Control-Allow-Origin", reactOrigin)
	})

	testContext.Run("unknown path", func(testContext *testing.T) {
		responseRecorder := performRequestWithHeaders(testContext, httpHandler, "GET", "/unknown", "", originHeader)

		if responseRecorder.Code != http.StatusNotFound {
			testContext.Errorf("status = %d, want 404", responseRecorder.Code)
		}

		checkHeader(testContext, responseRecorder, "Access-Control-Allow-Origin", reactOrigin)
	})
}

// TestServerReactFlow registers, logs in, and creates and lists a task,
// as the React frontend will.
func TestServerReactFlow(testContext *testing.T) {
	httpHandler := newCORSTestServer(testContext)
	headers := map[string]string{"Origin": reactOrigin, "Content-Type": "application/json"}
	credentials := credentialsBody(testEmail, testPassword)

	registerResponse := performRequestWithHeaders(testContext, httpHandler, "POST", "/auth/register", credentials, headers)
	decodeResponse[registeredUser](testContext, registerResponse, http.StatusCreated)
	checkHeader(testContext, registerResponse, "Access-Control-Allow-Origin", reactOrigin)

	loginResponse := performRequestWithHeaders(testContext, httpHandler, "POST", "/auth/login", credentials, headers)
	tokenPair := decodeResponse[TokenPair](testContext, loginResponse, http.StatusOK)
	checkHeader(testContext, loginResponse, "Access-Control-Allow-Origin", reactOrigin)

	headers["Authorization"] = "Bearer " + tokenPair.AccessToken

	createResponse := performRequestWithHeaders(testContext, httpHandler, "POST", "/tasks", `{"title":"from React"}`, headers)
	createdTask := decodeResponse[Task](testContext, createResponse, http.StatusCreated)
	checkHeader(testContext, createResponse, "Access-Control-Allow-Origin", reactOrigin)

	listResponse := performRequestWithHeaders(testContext, httpHandler, "GET", "/tasks", "", headers)
	tasks := decodeResponse[taskList](testContext, listResponse, http.StatusOK)
	checkHeader(testContext, listResponse, "Access-Control-Allow-Origin", reactOrigin)

	if len(tasks.Data) != 1 || tasks.Data[0] != createdTask {
		testContext.Errorf("tasks = %+v, want only %+v", tasks.Data, createdTask)
	}
}

// TestServerGivesNoPermission covers an origin that is not in the list,
// and the default configuration, which allows no origin at all.
func TestServerGivesNoPermission(testContext *testing.T) {
	testCases := []struct {
		name        string
		httpHandler http.Handler
		origin      string
	}{
		{"unknown origin", newCORSTestServer(testContext), "https://evil.example"},
		{"no allowed origins", newTestServer(testContext), reactOrigin},
	}

	for _, testCase := range testCases {
		testContext.Run(testCase.name+" preflight", func(testContext *testing.T) {
			responseRecorder := performRequestWithHeaders(testContext, testCase.httpHandler, "OPTIONS", "/tasks", "", preflightHeaders(testCase.origin))

			if responseRecorder.Code != http.StatusNoContent {
				testContext.Errorf("status = %d, want 204", responseRecorder.Code)
			}

			checkNoPermission(testContext, responseRecorder)
		})

		testContext.Run(testCase.name+" request", func(testContext *testing.T) {
			responseRecorder := performRequestWithHeaders(testContext, testCase.httpHandler, "GET", "/tasks", "", map[string]string{"Origin": testCase.origin})

			checkErrorResponse(testContext, responseRecorder, http.StatusUnauthorized, "missing_token")
			checkNoPermission(testContext, responseRecorder)
		})
	}
}
