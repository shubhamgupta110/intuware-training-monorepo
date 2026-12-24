package api

import "net/http"

// adminHandler serves the /admin endpoints.
type adminHandler struct {
	users *UserStore
}

// userList is the response body for GET /admin/users.
type userList struct {
	Data []User `json:"data"`
}

// listUsers returns every user. Password hashes are left out because
// User excludes them from JSON.
func (handler *adminHandler) listUsers(responseWriter http.ResponseWriter, request *http.Request, user User) {
	writeJSON(responseWriter, http.StatusOK, userList{Data: handler.users.List()})
}
