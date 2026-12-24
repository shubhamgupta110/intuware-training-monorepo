package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// performRequest sends an HTTP request to the handler and returns the recorded response.
func performRequest(testContext *testing.T, httpHandler http.Handler, httpMethod, requestPath, requestBody string) *httptest.ResponseRecorder {
	testContext.Helper()

	responseRecorder := httptest.NewRecorder()
	httpRequest := httptest.NewRequest(httpMethod, requestPath, strings.NewReader(requestBody))

	httpHandler.ServeHTTP(responseRecorder, httpRequest)

	return responseRecorder
}

// decodeResponse checks the status code and decodes the JSON response body.
func decodeResponse[ResponseType any](testContext *testing.T, responseRecorder *httptest.ResponseRecorder, expectedStatusCode int) ResponseType {
	testContext.Helper()

	if responseRecorder.Code != expectedStatusCode {
		testContext.Fatalf(
			"status = %d, want %d; body: %s",
			responseRecorder.Code,
			expectedStatusCode,
			responseRecorder.Body,
		)
	}

	var responseData ResponseType

	if decodingError := json.Unmarshal(responseRecorder.Body.Bytes(), &responseData); decodingError != nil {
		testContext.Fatalf("invalid JSON response: %v", decodingError)
	}

	return responseData
}

// checkErrorResponse checks the status code and the standard error format.
func checkErrorResponse(testContext *testing.T, responseRecorder *httptest.ResponseRecorder, expectedStatusCode int, expectedErrorCode string) {
	testContext.Helper()

	responseData := decodeResponse[struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}](testContext, responseRecorder, expectedStatusCode)

	if responseData.Error.Code != expectedErrorCode {
		testContext.Errorf("error code = %q, want %q", responseData.Error.Code, expectedErrorCode)
	}

	if responseData.Error.Message == "" {
		testContext.Error("error message is empty")
	}
}

func TestTaskCRUD(testContext *testing.T) {
	httpHandler := newAuthenticatedTestServer(testContext)

	responseRecorder := performRequest(testContext, httpHandler, "POST", "/tasks", `{"title":" first "}`)
	expectedTask := Task{ID: 1, Title: "first", Status: StatusTodo}

	if actualTask := decodeResponse[Task](testContext, responseRecorder, http.StatusCreated); actualTask != expectedTask {
		testContext.Errorf("created = %+v, want %+v", actualTask, expectedTask)
	}

	if actualLocation := responseRecorder.Header().Get("Location"); actualLocation != "/tasks/1" {
		testContext.Errorf("Location = %q, want /tasks/1", actualLocation)
	}

	if actualTask := decodeResponse[Task](
		testContext,
		performRequest(testContext, httpHandler, "GET", "/tasks/1", ""),
		http.StatusOK,
	); actualTask != expectedTask {
		testContext.Errorf("got = %+v, want %+v", actualTask, expectedTask)
	}

	expectedTask = Task{ID: 1, Title: "changed", Status: StatusDone}
	responseRecorder = performRequest(testContext, httpHandler, "PUT", "/tasks/1", `{"title":"changed","status":"done"}`)

	if actualTask := decodeResponse[Task](testContext, responseRecorder, http.StatusOK); actualTask != expectedTask {
		testContext.Errorf("updated = %+v, want %+v", actualTask, expectedTask)
	}

	if actualTask := decodeResponse[Task](
		testContext,
		performRequest(testContext, httpHandler, "GET", "/tasks/1", ""),
		http.StatusOK,
	); actualTask != expectedTask {
		testContext.Errorf("after update = %+v, want %+v", actualTask, expectedTask)
	}

	responseRecorder = performRequest(testContext, httpHandler, "DELETE", "/tasks/1", "")

	if responseRecorder.Code != http.StatusNoContent || responseRecorder.Body.Len() != 0 {
		testContext.Errorf(
			"delete = %d with body %q, want 204 with no body",
			responseRecorder.Code,
			responseRecorder.Body,
		)
	}

	checkErrorResponse(
		testContext,
		performRequest(testContext, httpHandler, "GET", "/tasks/1", ""),
		http.StatusNotFound,
		"not_found",
	)
}

func TestListTasks(testContext *testing.T) {
	httpHandler := newAuthenticatedTestServer(testContext)

	// An empty list must be [], not null.
	if responseRecorder := performRequest(testContext, httpHandler, "GET", "/tasks", ""); !strings.Contains(responseRecorder.Body.String(), `"data":[]`) {
		testContext.Errorf("empty list body = %s, want data to be []", responseRecorder.Body)
	}

	// 25 tasks: IDs 1-20 are todo and IDs 21-25 are done.
	for taskNumber := 1; taskNumber <= 25; taskNumber++ {
		taskStatus := StatusTodo

		if taskNumber > 20 {
			taskStatus = StatusDone
		}

		requestBody := fmt.Sprintf(`{"title":"task %d","status":%q}`, taskNumber, taskStatus)

		decodeResponse[Task](
			testContext,
			performRequest(testContext, httpHandler, "POST", "/tasks", requestBody),
			http.StatusCreated,
		)
	}

	testCases := []struct {
		query           string
		expectedFirstID int
		expectedCount   int
		expectedTotal   int
	}{
		{"", 1, 10, 25},
		{"?page=2&limit=10", 11, 10, 25},
		{"?page=3&limit=10", 21, 5, 25},
		{"?page=9", 0, 0, 25},
		{"?page=9223372036854775807&limit=10", 0, 0, 25},
		{"?status=done", 21, 5, 5},
		{"?status=done&page=2&limit=2", 23, 2, 5},
		{"?status=in_progress", 0, 0, 0},
		{"?status=todo&page=2&limit=10", 11, 10, 20},
		{"?status=todo&page=3&limit=10", 0, 0, 20},
	}

	for _, testCase := range testCases {
		testContext.Run(testCase.query, func(testContext *testing.T) {
			actualTaskList := decodeResponse[taskList](
				testContext,
				performRequest(testContext, httpHandler, "GET", "/tasks"+testCase.query, ""),
				http.StatusOK,
			)

			if actualTaskList.Total != testCase.expectedTotal {
				testContext.Errorf("total = %d, want %d", actualTaskList.Total, testCase.expectedTotal)
			}

			if len(actualTaskList.Data) != testCase.expectedCount {
				testContext.Fatalf("got %d items, want %d", len(actualTaskList.Data), testCase.expectedCount)
			}

			for taskIndex, actualTask := range actualTaskList.Data {
				expectedTaskID := testCase.expectedFirstID + taskIndex

				if actualTask.ID != expectedTaskID {
					testContext.Errorf("item %d has ID %d, want %d", taskIndex, actualTask.ID, expectedTaskID)
				}
			}
		})
	}
}

func TestTaskErrors(testContext *testing.T) {
	httpHandler := newAuthenticatedTestServer(testContext)

	decodeResponse[Task](
		testContext,
		performRequest(testContext, httpHandler, "POST", "/tasks", `{"title":"existing"}`),
		http.StatusCreated,
	)

	validRequestBody := `{"title":"x","status":"todo"}`
	longTitleRequestBody := fmt.Sprintf(`{"title":%q}`, strings.Repeat("a", maxTitleLength+1))

	testCases := []struct {
		name               string
		httpMethod         string
		requestPath        string
		requestBody        string
		expectedStatusCode int
		expectedErrorCode  string
	}{
		{"malformed JSON", "POST", "/tasks", `{bad`, 400, "invalid_json"},
		{"empty body", "POST", "/tasks", ``, 400, "invalid_json"},
		{"missing title", "POST", "/tasks", `{}`, 400, "validation_error"},
		{"blank title", "POST", "/tasks", `{"title":"  "}`, 400, "validation_error"},
		{"long title", "POST", "/tasks", longTitleRequestBody, 400, "validation_error"},
		{"bad status", "POST", "/tasks", `{"title":"x","status":"nope"}`, 400, "validation_error"},
		{"PUT missing status", "PUT", "/tasks/1", `{"title":"x"}`, 400, "validation_error"},
		{"non-numeric ID", "GET", "/tasks/abc", ``, 400, "invalid_id"},
		{"zero ID", "GET", "/tasks/0", ``, 400, "invalid_id"},
		{"page zero", "GET", "/tasks?page=0", ``, 400, "invalid_query"},
		{"page not a number", "GET", "/tasks?page=x", ``, 400, "invalid_query"},
		{"limit too large", "GET", "/tasks?limit=1000", ``, 400, "invalid_query"},
		{"unknown status filter", "GET", "/tasks?status=bogus", ``, 400, "invalid_query"},
		{"GET missing task", "GET", "/tasks/99", ``, 404, "not_found"},
		{"PUT missing task", "PUT", "/tasks/99", validRequestBody, 404, "not_found"},
		{"DELETE missing task", "DELETE", "/tasks/99", ``, 404, "not_found"},
	}

	for _, testCase := range testCases {
		testContext.Run(testCase.name, func(testContext *testing.T) {
			checkErrorResponse(
				testContext,
				performRequest(testContext, httpHandler, testCase.httpMethod, testCase.requestPath, testCase.requestBody),
				testCase.expectedStatusCode,
				testCase.expectedErrorCode,
			)
		})
	}
}
