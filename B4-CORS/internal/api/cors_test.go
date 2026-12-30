package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

const reactOrigin = "http://localhost:5173"

// testAllowedOrigins has two entries, so the tests can check that each
// origin gets its own value back.
var testAllowedOrigins = []string{reactOrigin, "http://localhost:3000"}

// performCORSRequest sends one request through the CORS middleware. Behind it
// is a fake handler that replies 401, like the login check does for a request
// without a token. The returned bool tells whether that handler was called.
func performCORSRequest(testContext *testing.T, allowedOrigins []string, httpMethod string, headers map[string]string) (*httptest.ResponseRecorder, bool) {
	testContext.Helper()

	nextCalled := false
	next := http.HandlerFunc(func(responseWriter http.ResponseWriter, request *http.Request) {
		nextCalled = true
		responseWriter.WriteHeader(http.StatusUnauthorized)
	})

	httpRequest := httptest.NewRequest(httpMethod, "/tasks", nil)

	for name, value := range headers {
		httpRequest.Header.Set(name, value)
	}

	responseRecorder := httptest.NewRecorder()
	corsMiddleware(allowedOrigins, next).ServeHTTP(responseRecorder, httpRequest)

	// These two rules apply to every response.
	checkHeader(testContext, responseRecorder, "Vary", "Origin")
	checkHeader(testContext, responseRecorder, "Access-Control-Allow-Credentials", "")

	return responseRecorder, nextCalled
}

// preflightHeaders returns the headers a browser sends to ask whether
// a page from the given origin may create a task.
func preflightHeaders(origin string) map[string]string {
	return map[string]string{
		"Origin":                         origin,
		"Access-Control-Request-Method":  "POST",
		"Access-Control-Request-Headers": "authorization,content-type",
	}
}

// checkHeader checks a response header. An empty expectedValue means
// that the header must be missing.
func checkHeader(testContext *testing.T, responseRecorder *httptest.ResponseRecorder, name, expectedValue string) {
	testContext.Helper()

	if actualValue := responseRecorder.Header().Get(name); actualValue != expectedValue {
		testContext.Errorf("%s = %q, want %q", name, actualValue, expectedValue)
	}
}

// checkPassedOn checks that the request reached the next handler and
// that the response of that handler was kept.
func checkPassedOn(testContext *testing.T, responseRecorder *httptest.ResponseRecorder, nextCalled bool) {
	testContext.Helper()

	if !nextCalled {
		testContext.Error("next handler was not called")
	}

	if responseRecorder.Code != http.StatusUnauthorized {
		testContext.Errorf("status = %d, want 401 from the next handler", responseRecorder.Code)
	}
}

// checkPreflightAnswered checks that the middleware answered the preflight
// itself, so that it never reached the login check.
func checkPreflightAnswered(testContext *testing.T, responseRecorder *httptest.ResponseRecorder, nextCalled bool) {
	testContext.Helper()

	if nextCalled {
		testContext.Error("next handler was called for a preflight")
	}

	if responseRecorder.Code != http.StatusNoContent {
		testContext.Errorf("status = %d, want 204", responseRecorder.Code)
	}
}

// checkNoPermission checks that no header gives the origin any permission.
func checkNoPermission(testContext *testing.T, responseRecorder *httptest.ResponseRecorder) {
	testContext.Helper()

	checkHeader(testContext, responseRecorder, "Access-Control-Allow-Origin", "")
	checkHeader(testContext, responseRecorder, "Access-Control-Allow-Methods", "")
	checkHeader(testContext, responseRecorder, "Access-Control-Allow-Headers", "")
}

func TestCORSAllowedOrigins(testContext *testing.T) {
	for _, origin := range testAllowedOrigins {
		testContext.Run(origin, func(testContext *testing.T) {
			responseRecorder, nextCalled := performCORSRequest(testContext, testAllowedOrigins, "GET", map[string]string{"Origin": origin})

			checkPassedOn(testContext, responseRecorder, nextCalled)
			checkHeader(testContext, responseRecorder, "Access-Control-Allow-Origin", origin)
		})
	}
}

func TestCORSAllowedPreflight(testContext *testing.T) {
	responseRecorder, nextCalled := performCORSRequest(testContext, testAllowedOrigins, "OPTIONS", preflightHeaders(reactOrigin))

	checkPreflightAnswered(testContext, responseRecorder, nextCalled)
	checkHeader(testContext, responseRecorder, "Access-Control-Allow-Origin", reactOrigin)
	checkHeader(testContext, responseRecorder, "Access-Control-Allow-Methods", "GET, POST, PUT, DELETE")
	checkHeader(testContext, responseRecorder, "Access-Control-Allow-Headers", "Authorization, Content-Type")
}

// TestCORSUnknownOrigins checks that only exact matches get permission,
// for normal requests and for preflights.
func TestCORSUnknownOrigins(testContext *testing.T) {
	testCases := []struct {
		name   string
		origin string
	}{
		{"other site", "https://evil.example"},
		{"other port", "http://localhost:5174"},
		{"other scheme", "https://localhost:5173"},
		{"trailing slash", "http://localhost:5173/"},
		{"lookalike", "http://localhost:5173.evil.com"},
	}

	for _, testCase := range testCases {
		testContext.Run(testCase.name+" request", func(testContext *testing.T) {
			responseRecorder, nextCalled := performCORSRequest(testContext, testAllowedOrigins, "GET", map[string]string{"Origin": testCase.origin})

			checkPassedOn(testContext, responseRecorder, nextCalled)
			checkNoPermission(testContext, responseRecorder)
		})

		testContext.Run(testCase.name+" preflight", func(testContext *testing.T) {
			responseRecorder, nextCalled := performCORSRequest(testContext, testAllowedOrigins, "OPTIONS", preflightHeaders(testCase.origin))

			checkPreflightAnswered(testContext, responseRecorder, nextCalled)
			checkNoPermission(testContext, responseRecorder)
		})
	}
}

// TestCORSPassesOnOtherRequests covers requests that are not preflights
// and get no permission.
func TestCORSPassesOnOtherRequests(testContext *testing.T) {
	testCases := []struct {
		name           string
		allowedOrigins []string
		httpMethod     string
		headers        map[string]string
	}{
		{"no origin", testAllowedOrigins, "GET", nil},
		{"ordinary OPTIONS", testAllowedOrigins, "OPTIONS", nil},
		{"OPTIONS without origin", testAllowedOrigins, "OPTIONS", map[string]string{"Access-Control-Request-Method": "POST"}},
		{"empty list", nil, "GET", map[string]string{"Origin": reactOrigin}},
	}

	for _, testCase := range testCases {
		testContext.Run(testCase.name, func(testContext *testing.T) {
			responseRecorder, nextCalled := performCORSRequest(testContext, testCase.allowedOrigins, testCase.httpMethod, testCase.headers)

			checkPassedOn(testContext, responseRecorder, nextCalled)
			checkNoPermission(testContext, responseRecorder)
		})
	}
}

// TestCORSOptionsWithoutRequestMethod checks that an OPTIONS request with an
// allowed origin is not a preflight unless it names the requested method.
func TestCORSOptionsWithoutRequestMethod(testContext *testing.T) {
	responseRecorder, nextCalled := performCORSRequest(testContext, testAllowedOrigins, "OPTIONS", map[string]string{"Origin": reactOrigin})

	checkPassedOn(testContext, responseRecorder, nextCalled)
	checkHeader(testContext, responseRecorder, "Access-Control-Allow-Origin", reactOrigin)
}
