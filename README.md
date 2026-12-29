# Intuware Training

This repository contains my Intuware training projects. Each project has its own folder.

## Projects

| Folder | Contents |
|---|---|
| `F0-Hello-Repo` | Git and GitHub workflow practice, imported with its original commit history |
| `B1-Hello-API` | Go HTTP API: B1 (health and version endpoints) and B2 (in-memory task CRUD) |
| `B3-Authentication` | Go HTTP API: B1 and B2 plus user accounts, JWT and an admin role |

B2 was built directly on top of B1, so both are in `B1-Hello-API`. B3 started as a copy of that code and has its own [README](B3-Authentication/README.md). Its server needs the `JWT_SECRET` environment variable to start.

## Running B1-Hello-API

Requires the Go version listed in `B1-Hello-API/go.mod`.

```
cd B1-Hello-API
go run ./cmd/api
```

The server listens on port 8080. Set the `PORT` environment variable to change it.

## Checks

Run these inside `B1-Hello-API`:

```
go build ./...
go vet ./...
go test -count=1 ./...
```

## Workflow

- Keep `main` stable.
- After the initial setup, create a branch for every change and merge it through a pull request.
- Never commit secrets or `.env` files.
