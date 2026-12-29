# B3 Authentication

A Go HTTP API for tasks with user accounts. It extends B1 (health and version endpoints) and B2 (task CRUD) with:

- registration and login, with passwords hashed by bcrypt
- short-lived JWT access tokens and single-use refresh tokens
- tasks that only their owner can see
- one admin-only endpoint

All data is kept in memory and is lost when the server stops.

## Requirements

Go, in the version listed in `go.mod` or newer.

## Configuration

The server reads environment variables. It does not load `.env` files itself. `.env.example` lists the settings.

| Variable | Required | Description |
|---|---|---|
| `JWT_SECRET` | Yes | Signs the tokens. At least 32 bytes. The server does not start without it |
| `ADMIN_EMAIL` | No | Creates one admin user at startup. Must be set together with `ADMIN_PASSWORD` |
| `ADMIN_PASSWORD` | No | Password of that admin, 8 characters to 72 bytes |
| `PORT` | No | Defaults to `8080` |

Never commit real values.

## Running the server

In PowerShell, from this folder:

```powershell
# Create a random secret for this window
$bytes = New-Object byte[] 32
[Security.Cryptography.RandomNumberGenerator]::Create().GetBytes($bytes)
$env:JWT_SECRET = [Convert]::ToBase64String($bytes)

# Optional: create an admin user
$env:ADMIN_EMAIL = "admin@example.com"
$env:ADMIN_PASSWORD = "choose-a-password"

go run ./cmd/api
```

A new secret makes all existing tokens invalid.

## Endpoints

| Method and path | Access | Success | Errors |
|---|---|---|---|
| `GET /health` | Public | 200 | |
| `GET /version` | Public | 200 | |
| `POST /auth/register` | Public | 201, user and tokens | 400, 409 |
| `POST /auth/login` | Public | 200, tokens | 400, 401 |
| `POST /auth/refresh` | Refresh token in the body | 200, new tokens | 400, 401 |
| `GET /tasks` | Access token | 200, own tasks | 400, 401 |
| `POST /tasks` | Access token | 201 | 400, 401 |
| `GET /tasks/{id}` | Access token | 200 | 400, 401, 404 |
| `PUT /tasks/{id}` | Access token | 200 | 400, 401, 404 |
| `DELETE /tasks/{id}` | Access token | 204 | 400, 401, 404 |
| `GET /admin/users` | Access token of an admin | 200, all users | 401, 403 |

`GET /tasks` accepts the query parameters `status` (`todo`, `in_progress`, `done`), `page` and `limit` (1 to 100, default 10).

Protected endpoints need the header `Authorization: Bearer <access token>`.

### Tokens

| | Lifetime | Notes |
|---|---|---|
| Access token | 15 minutes | Sent with every protected request |
| Refresh token | 7 days | Works once. Each refresh returns a new pair |

### Errors

Every error from an endpoint has the same format:

```json
{"error": {"code": "invalid_token", "message": "token is invalid"}}
```

| Status | Codes |
|---|---|
| 400 | `invalid_json`, `validation_error`, `invalid_id`, `invalid_query` |
| 401 | `missing_token`, `invalid_token`, `token_expired`, `invalid_credentials` |
| 403 | `forbidden` |
| 404 | `not_found`, also for tasks of other users |
| 409 | `email_taken` |
| 500 | `internal_error` |

## Examples

Start the server with an admin as shown above. Then run these in a second PowerShell window:

```powershell
$api = "http://localhost:8080"

# Register. The response contains the user and the first tokens
$body = @{ email = "user@example.com"; password = "a-long-password" } | ConvertTo-Json
$user = Invoke-RestMethod -Method Post -Uri "$api/auth/register" -ContentType "application/json" -Body $body

# Log in
$tokens = Invoke-RestMethod -Method Post -Uri "$api/auth/login" -ContentType "application/json" -Body $body
$headers = @{ Authorization = "Bearer $($tokens.access_token)" }

# Create a task and list your own tasks
$task = @{ title = "Learn JWT" } | ConvertTo-Json
Invoke-RestMethod -Method Post -Uri "$api/tasks" -Headers $headers -ContentType "application/json" -Body $task
(Invoke-RestMethod -Uri "$api/tasks" -Headers $headers).data

# Exchange the refresh token for a new pair
$refresh = @{ refresh_token = $tokens.refresh_token } | ConvertTo-Json
$tokens = Invoke-RestMethod -Method Post -Uri "$api/auth/refresh" -ContentType "application/json" -Body $refresh

# List all users as the admin
$adminBody = @{ email = "admin@example.com"; password = "choose-a-password" } | ConvertTo-Json
$admin = Invoke-RestMethod -Method Post -Uri "$api/auth/login" -ContentType "application/json" -Body $adminBody
(Invoke-RestMethod -Uri "$api/admin/users" -Headers @{ Authorization = "Bearer $($admin.access_token)" }).data
```

`Invoke-RestMethod` reports 4xx responses as errors. To see the error body, use `curl.exe`:

```powershell
curl.exe -i http://localhost:8080/tasks
```

## Checks

```powershell
gofmt -l .
go build ./...
go vet ./...
go test -count=1 ./...
go test -race -count=1 ./...
```

`gofmt -l .` prints nothing when all files are formatted. The race detector needs a C compiler such as `gcc`.

## Project structure

```
cmd/api/main.go          loads the configuration and starts the server
internal/api/
  config.go              environment variables
  server.go              routes and admin creation
  auth.go                register, login, refresh
  middleware.go          access token and admin checks
  tokens.go              JWTs and the record of active refresh tokens
  users.go               users, email and password rules, bcrypt
  tasks.go               task handlers and validation
  store.go               task storage, separated by owner
  admin.go               admin endpoint
  respond.go             JSON and error responses
  *_test.go              tests
```

## Known limits

This is a training project. Before real use it would need at least:

- a database, because all data is lost on restart
- HTTPS, because tokens and passwords are otherwise sent in plain text
- rate limiting, because passwords can be guessed without any limit
- logout and password reset

Registering also reveals whether an email address already has an account.
