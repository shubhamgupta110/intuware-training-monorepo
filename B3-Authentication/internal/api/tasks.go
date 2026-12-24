package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"
)

const (
	defaultPage    = 1
	defaultLimit   = 10
	maxLimit       = 100
	maxTitleLength = 200
)

// taskHandler serves the /tasks endpoints.
type taskHandler struct {
	store *TaskStore
}

// taskInput is the request body for POST and PUT.
// Pointers distinguish a missing field from an empty one.
type taskInput struct {
	Title  *string `json:"title"`
	Status *string `json:"status"`
}

// taskList is the response body for GET /tasks.
type taskList struct {
	Data  []Task `json:"data"`
	Page  int    `json:"page"`
	Limit int    `json:"limit"`
	Total int    `json:"total"`
}

func (handler *taskHandler) list(responseWriter http.ResponseWriter, request *http.Request, user User) {
	taskStatus, pageNumber, pageLimit, queryError := parseListQuery(request)

	if queryError != nil {
		writeError(responseWriter, http.StatusBadRequest, "invalid_query", queryError.Error())
		return
	}

	taskItems, totalTasks := handler.store.List(user.ID, taskStatus, pageNumber, pageLimit)

	writeJSON(responseWriter, http.StatusOK, taskList{
		Data:  taskItems,
		Page:  pageNumber,
		Limit: pageLimit,
		Total: totalTasks,
	})
}

func (handler *taskHandler) get(responseWriter http.ResponseWriter, request *http.Request, user User) {
	taskID, isValid := parseID(responseWriter, request)

	if !isValid {
		return
	}

	task, taskFound := handler.store.Get(user.ID, taskID)

	if !taskFound {
		writeNotFound(responseWriter)
		return
	}

	writeJSON(responseWriter, http.StatusOK, task)
}

func (handler *taskHandler) create(responseWriter http.ResponseWriter, request *http.Request, user User) {
	taskTitle, taskStatus, isValid := readTask(responseWriter, request, false)

	if !isValid {
		return
	}

	createdTask := handler.store.Create(user.ID, taskTitle, taskStatus)

	responseWriter.Header().Set("Location", fmt.Sprintf("/tasks/%d", createdTask.ID))
	writeJSON(responseWriter, http.StatusCreated, createdTask)
}

func (handler *taskHandler) update(responseWriter http.ResponseWriter, request *http.Request, user User) {
	taskID, isValid := parseID(responseWriter, request)

	if !isValid {
		return
	}

	taskTitle, taskStatus, isValid := readTask(responseWriter, request, true)

	if !isValid {
		return
	}

	updatedTask, taskFound := handler.store.Update(user.ID, taskID, taskTitle, taskStatus)

	if !taskFound {
		writeNotFound(responseWriter)
		return
	}

	writeJSON(responseWriter, http.StatusOK, updatedTask)
}

func (handler *taskHandler) delete(responseWriter http.ResponseWriter, request *http.Request, user User) {
	taskID, isValid := parseID(responseWriter, request)

	if !isValid {
		return
	}

	if !handler.store.Delete(user.ID, taskID) {
		writeNotFound(responseWriter)
		return
	}

	responseWriter.WriteHeader(http.StatusNoContent)
}

func writeNotFound(responseWriter http.ResponseWriter) {
	writeError(responseWriter, http.StatusNotFound, "not_found", "task not found")
}

// parseID reads the {id} path value. If it is invalid, parseID writes
// the error response and returns false.
func parseID(responseWriter http.ResponseWriter, request *http.Request) (int, bool) {
	taskID, conversionError := strconv.Atoi(request.PathValue("id"))

	if conversionError != nil || taskID < 1 {
		writeError(responseWriter, http.StatusBadRequest, "invalid_id", "id must be a positive integer")
		return 0, false
	}

	return taskID, true
}

// readTask decodes and validates the request body. If it is invalid,
// readTask writes the error response and returns false.
func readTask(responseWriter http.ResponseWriter, request *http.Request, requireStatus bool) (taskTitle, taskStatus string, isValid bool) {
	var taskRequest taskInput

	if decodingError := json.NewDecoder(request.Body).Decode(&taskRequest); decodingError != nil {
		writeError(responseWriter, http.StatusBadRequest, "invalid_json", "request body must be valid JSON")
		return "", "", false
	}

	taskTitle, taskStatus, validationError := validateTask(taskRequest, requireStatus)

	if validationError != nil {
		writeError(responseWriter, http.StatusBadRequest, "validation_error", validationError.Error())
		return "", "", false
	}

	return taskTitle, taskStatus, true
}

// validateTask checks the input and returns the cleaned title and status.
// A missing status defaults to todo unless requireStatus is set.
func validateTask(taskRequest taskInput, requireStatus bool) (taskTitle, taskStatus string, validationError error) {
	if taskRequest.Title == nil {
		return "", "", errors.New("title is required")
	}

	taskTitle = strings.TrimSpace(*taskRequest.Title)

	if taskTitle == "" {
		return "", "", errors.New("title must not be blank")
	}

	if utf8.RuneCountInString(taskTitle) > maxTitleLength {
		return "", "", fmt.Errorf("title must be at most %d characters", maxTitleLength)
	}

	if taskRequest.Status == nil {
		if requireStatus {
			return "", "", errors.New("status is required")
		}

		return taskTitle, StatusTodo, nil
	}

	if !validStatus(*taskRequest.Status) {
		return "", "", errors.New("status must be one of: todo, in_progress, done")
	}

	return taskTitle, *taskRequest.Status, nil
}

func validStatus(taskStatus string) bool {
	return taskStatus == StatusTodo ||
		taskStatus == StatusInProgress ||
		taskStatus == StatusDone
}

// parseListQuery reads the status, page and limit query parameters.
// Missing or empty parameters use their defaults.
func parseListQuery(request *http.Request) (taskStatus string, pageNumber, pageLimit int, queryError error) {
	queryParameters := request.URL.Query()

	pageNumber = defaultPage
	pageLimit = defaultLimit

	if pageValue := queryParameters.Get("page"); pageValue != "" {
		pageNumber, queryError = strconv.Atoi(pageValue)

		if queryError != nil || pageNumber < 1 {
			return "", 0, 0, errors.New("page must be a positive integer")
		}
	}

	if limitValue := queryParameters.Get("limit"); limitValue != "" {
		pageLimit, queryError = strconv.Atoi(limitValue)

		if queryError != nil || pageLimit < 1 || pageLimit > maxLimit {
			return "", 0, 0, fmt.Errorf("limit must be an integer from 1 to %d", maxLimit)
		}
	}

	taskStatus = queryParameters.Get("status")

	if taskStatus != "" && !validStatus(taskStatus) {
		return "", 0, 0, errors.New("status must be one of: todo, in_progress, done")
	}

	return taskStatus, pageNumber, pageLimit, nil
}
