# CLAUDE.md

## Project

B3 Authentication: a Go HTTP API for tasks with user accounts, JWT and an admin role. It started as a copy of `../B1-Hello-API` (B1 and B2). See `README.md` for the endpoints and `LEARNINGS.md` for the reasoning.

## Commands

Run from this folder. `JWT_SECRET` (at least 32 bytes) must be set to start the server, but not for the tests.

```
go run ./cmd/api
gofmt -l .
go build ./...
go vet ./...
go test -count=1 ./...
go test -race -count=1 ./...
```

## Architecture

- `cmd/api/main.go` loads the configuration and starts the server. Everything else is in `internal/api`.
- `NewServer(config)` creates the in-memory stores and registers every route.
- Protected handlers have the type `authenticatedHandler`, with an extra `User` parameter. Register them through `auth.requireAuth(...)`, and admin routes through `auth.requireAuth(requireAdmin(...))`.
- `TaskStore` methods take the owner's ID first. A task of another owner counts as not found.

## Conventions

- Standard library first. The only dependencies are `golang.org/x/crypto` (bcrypt) and `golang-jwt/jwt`. Ask before adding another.
- Use descriptive names, as in the existing code (`responseWriter`, `tokenError`).
- Write responses with `writeJSON` and `writeError`, so that all errors have the same format.
- Stores return copies and protect their maps with a mutex.

## Security rules

- Never log or return passwords, password hashes, tokens or the JWT secret.
- Never commit secrets or `.env` files, and never add a default for `JWT_SECRET`.
- Create refresh tokens only through `issueTokenPair`, which records them as active.
- Look up and remove a refresh token under one lock, so that it works only once.
- Accept only HS256, and always check the expiry and the token type.
- Take the user and role from the user store, never from the request body or a token claim.
- 401 means not authenticated. 403 means authenticated but not allowed. Another user's task gives 404.
- Login must not reveal whether the email or the password was wrong.

## Workflow

- Plan first, then write the tests, show them failing, and wait for approval before implementing.
- Run all checks after every step and fix failures before continuing. Do not weaken tests to make them pass.
- Keep the B1 and B2 behaviour working. Do not change `../B1-Hello-API`.
- Work on a feature branch and merge through a pull request. Never work directly on `main`.
- Commit, push or open a pull request only when asked.
