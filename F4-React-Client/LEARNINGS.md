# LEARNINGS.md

## Project: F3 React Task Board

### What I Learned

1. React Components
   - Dividing the application into reusable components.
   - Understanding component responsibilities.

2. React State Management
   - Using useState to manage task data.
   - Keeping multiple components synchronized through shared state and props.

3. useEffect
   - Using useEffect to synchronize task data with LocalStorage.

4. Controlled Forms
   - Managing form input values using React state.

5. List Rendering
   - Rendering task lists using map().
   - Using unique keys for list items.

6. Conditional Rendering
   - Displaying tasks based on filters and task status.

7. React Application Structure
   - Organizing components into separate files.
   - Separating application logic from UI components.

8. XSS Prevention
   - React JSX escapes text values by default.
   - Avoiding unsafe HTML rendering with untrusted user input.

### Testing and Debugging
- Tested task creation, editing and deletion.
- Tested task completion and undo functionality.
- Tested filters and sorting.
- Tested List and Kanban views.
- Verified LocalStorage persistence after browser refresh.
- Checked synchronization of task counters and views.

### Project Documentation
- Created BEFORE_AFTER.md.
- Updated README.md.
- Created CLAUDE.md.


## Project: F4 React Client for the Go API (Week 6)

### Origins and CORS

An origin is the scheme, host and port together. The client (`http://localhost:5173`) and the API (`http://localhost:8080`) have different ports, so they are different origins. By default, a browser does not let a page read responses from another origin. With CORS headers, the API tells the browser which origins may.

### The CORS error

I started B4 without `CORS_ALLOWED_ORIGINS` and requested permission to log in from `http://localhost:5173`. The response was:

```text
HTTP/1.1 204 No Content
Vary: Origin
```

The status is a success, but `Access-Control-Allow-Origin` is missing. The browser therefore blocks the login, and the real `POST` is never sent.

Browser console message:

> TODO: paste the exact message from the browser console here.

In JavaScript, `fetch` only reports a general network error. A stopped server looks the same, so the console is the place to find the cause.

### The preflight

After setting `CORS_ALLOWED_ORIGINS=http://localhost:5173`, the same request returned:

```text
HTTP/1.1 204 No Content
Access-Control-Allow-Headers: Authorization, Content-Type
Access-Control-Allow-Methods: GET, POST, PUT, DELETE
Access-Control-Allow-Origin: http://localhost:5173
Vary: Origin
```

A preflight is an `OPTIONS` request that the browser sends by itself to ask for permission before the real request.

| Request | Preflight | Reason |
|---|---|---|
| `POST /auth/login` | Yes | `Content-Type: application/json` |
| `GET /tasks` | Yes | `Authorization` header |
| `PUT` and `DELETE /tasks/{id}` | Yes | The method, and the `Authorization` header |
| `GET /health` | No | Simple method, no special headers |

Without a preflight, the request reaches the API even if the origin is not allowed. The browser only hides the response.

A preflight never contains the token. The API must therefore answer it before the login check, otherwise it would always get a 401.

### CORS is not authentication

- `curl` ignores CORS, because only browsers enforce it.
- `GET /tasks` without a token returns 401 even from the allowed origin.
- CORS protects users in a browser. The access token protects the tasks.

### Tokens

- The access token is sent with every task request. When the API rejects it, the client uses the refresh token once and repeats the request.
- A refresh token works only once. React StrictMode loads the tasks twice in development, so both requests can fail together. They must share one refresh, otherwise the second one fails and the user is logged out.
- A 401 from login means a wrong email or password, so it must not start a refresh.
- `sessionStorage` survives a page refresh, but scripts on the page can read it. Preventing XSS is therefore still important.

### Working with an API instead of LocalStorage

- `completed` could only be true or false. `status` has three values, so the button became a select and Kanban has three columns.
- `PUT` replaces the whole task, so it needs both the title and the status.
- `DELETE` returns 204 without a body, so the client must not parse it as JSON.
- The task list has pages of at most 100 tasks. The client loads all pages, because the counters need every task.
- Requests can fail, so the screen changes only after the API accepts the change.

### Testing

Tested with a script that runs the client's API files against the real B4 server:

- [x] Register, login, duplicate email, short password and wrong password
- [x] Create, update to each status, delete, and delete a missing task
- [x] A list of 105 tasks across two pages
- [x] Three simultaneous rejected requests cause exactly one refresh
- [x] Invalid tokens end the session, and a network error does not
- [x] A second user cannot see or change the tasks of the first user

To check in the browser at `http://localhost:5173`:

- [ ] The CORS error appears without `CORS_ALLOWED_ORIGINS`
- [ ] Register, log in and log out
- [ ] Create, edit, change status, delete and undo
- [ ] Tasks and login survive a page refresh
- [ ] Filters, sorting, counters, List View and Kanban View
- [ ] The session message appears after restarting the API
- [ ] A task title stays in the input when the API is stopped
- [ ] Tasks still load after more than 15 minutes, when the access token has expired
- [ ] No CORS errors in the console during login and task operations
