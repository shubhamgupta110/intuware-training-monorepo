package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"testing"
)

// TestConcurrentRequests sends overlapping requests to one server.
// Run it with -race to check that the store's locking is correct.
func TestConcurrentRequests(testContext *testing.T) {
	const workerCount = 50

	httpHandler := newAuthenticatedTestServer(testContext)
	assignedTaskIDs := make([]int, workerCount)

	var waitGroup sync.WaitGroup

	for workerIndex := range workerCount {
		waitGroup.Go(func() {
			// Use Errorf here instead of helpers that call Fatalf,
			// because Fatalf must only run in the main test goroutine.
			responseRecorder := performRequest(
				testContext,
				httpHandler,
				"POST",
				"/tasks",
				fmt.Sprintf(`{"title":"new %d"}`, workerIndex),
			)

			var createdTask Task

			if decodingError := json.Unmarshal(responseRecorder.Body.Bytes(), &createdTask); decodingError != nil || responseRecorder.Code != http.StatusCreated {
				testContext.Errorf(
					"worker %d: POST = %d, body %s",
					workerIndex,
					responseRecorder.Code,
					responseRecorder.Body,
				)
				return
			}

			assignedTaskIDs[workerIndex] = createdTask.ID
			taskPath := fmt.Sprintf("/tasks/%d", createdTask.ID)

			if responseRecorder := performRequest(testContext, httpHandler, "GET", taskPath, ""); responseRecorder.Code != http.StatusOK {
				testContext.Errorf("worker %d: GET = %d, want 200", workerIndex, responseRecorder.Code)
			}

			if responseRecorder := performRequest(testContext, httpHandler, "GET", "/tasks", ""); responseRecorder.Code != http.StatusOK {
				testContext.Errorf("worker %d: list = %d, want 200", workerIndex, responseRecorder.Code)
			}

			updateRequestBody := fmt.Sprintf(`{"title":"updated %d","status":"done"}`, workerIndex)

			if responseRecorder := performRequest(testContext, httpHandler, "PUT", taskPath, updateRequestBody); responseRecorder.Code != http.StatusOK {
				testContext.Errorf("worker %d: PUT = %d, want 200", workerIndex, responseRecorder.Code)
			}

			// Even-numbered workers delete their task.
			if workerIndex%2 == 0 {
				if responseRecorder := performRequest(testContext, httpHandler, "DELETE", taskPath, ""); responseRecorder.Code != http.StatusNoContent {
					testContext.Errorf("worker %d: DELETE = %d, want 204", workerIndex, responseRecorder.Code)
				}
			}
		})
	}

	waitGroup.Wait()

	if testContext.Failed() {
		return // the final checks assume every request succeeded
	}

	seenTaskIDs := make(map[int]bool)

	for workerIndex, taskID := range assignedTaskIDs {
		if seenTaskIDs[taskID] {
			testContext.Errorf("ID %d was assigned more than once", taskID)
		}

		seenTaskIDs[taskID] = true

		responseRecorder := performRequest(
			testContext,
			httpHandler,
			"GET",
			fmt.Sprintf("/tasks/%d", taskID),
			"",
		)

		if workerIndex%2 == 0 {
			checkErrorResponse(testContext, responseRecorder, http.StatusNotFound, "not_found")
			continue
		}

		expectedTask := Task{
			ID:     taskID,
			Title:  fmt.Sprintf("updated %d", workerIndex),
			Status: StatusDone,
		}

		actualTask := decodeResponse[Task](testContext, responseRecorder, http.StatusOK)

		if actualTask != expectedTask {
			testContext.Errorf("task = %+v, want %+v", actualTask, expectedTask)
		}
	}

	finalTaskList := decodeResponse[taskList](
		testContext,
		performRequest(testContext, httpHandler, "GET", "/tasks", ""),
		http.StatusOK,
	)

	if finalTaskList.Total != workerCount/2 {
		testContext.Errorf("total = %d, want %d", finalTaskList.Total, workerCount/2)
	}
}
