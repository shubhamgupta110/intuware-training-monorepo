# F4 – React Client for the Go API

The F3 task board connected to the Go API in `../B4-CORS`. Users register or log in, and their tasks are stored by the API instead of in LocalStorage.

## Features

- Register, log in and log out.
- Add, edit and delete tasks.
- Set the status of a task: To Do, In Progress or Done.
- Filter tasks by status and sort them by title.
- View tasks in List View and Kanban View.
- Display the total number of tasks and the number per status.
- Undo the last edit or delete.
- Show errors from the API, and return to the login form when the session has expired.

## Running the application

Requires Node.js and Go. The API and the client run at the same time in two terminals.

### 1. Start the API

In PowerShell, from the `B4-CORS` folder:

```powershell
$bytes = New-Object byte[] 32
[Security.Cryptography.RandomNumberGenerator]::Create().GetBytes($bytes)
$env:JWT_SECRET = [Convert]::ToBase64String($bytes)
$env:CORS_ALLOWED_ORIGINS = "http://localhost:5173"
go run ./cmd/api
```

The API listens on `http://localhost:8080`. It keeps everything in memory, so a restart removes all users and tasks.

### 2. Start the client

From the `F4-React-Client` folder:

```bash
npm install
npm run dev
```

Open `http://localhost:5173`. Do not use `http://127.0.0.1:5173`: the browser treats it as a different origin, and the API does not allow it.

The client always uses port 5173. If the port is busy, Vite stops with an error.

## Project structure

```text
src/
├── api/
│   ├── apiClient.js       sends requests, handles errors and refreshes tokens
│   ├── authApi.js         register, login and logout
│   ├── taskApi.js         list, create, update and delete tasks
│   └── tokenStorage.js    stores the tokens in sessionStorage
├── components/
│   ├── AuthForm.jsx       login and registration form
│   ├── TaskManager.jsx    task state and all task actions
│   ├── Header.jsx
│   ├── KanbanBoard.jsx
│   ├── TaskBoard.jsx
│   ├── TaskCounters.jsx
│   ├── TaskFilters.jsx
│   ├── TaskForm.jsx
│   └── TaskList.jsx
├── App.jsx                shows the login form or the task board
├── taskStatuses.js        the task statuses and their labels
└── main.jsx
```

## Tokens

| Token | Lifetime | Use |
|---|---|---|
| Access token | 15 minutes | Sent as `Authorization: Bearer <token>` with every task request |
| Refresh token | 7 days, works once | Exchanged for a new pair when the API rejects the access token |

Both are kept in `sessionStorage`: they survive a page refresh and are removed when the tab closes.

## Known limits

- Scripts running on the page could read the tokens in `sessionStorage`.
- The API has no logout endpoint. Logging out removes the tokens from the browser only.
- Undoing a delete creates the task again, with a new ID and at the end of the list.
- A duplicated browser tab shares the same refresh token, so one of the tabs may be logged out.

## Checks

```bash
npm run lint
npm run build
```

## Documentation

- `LEARNINGS.md` – What I learned, including the CORS error and preflight requests.
- `BEFORE_AFTER.md` – The comparison of F2 and F3, kept from the F3 project.
