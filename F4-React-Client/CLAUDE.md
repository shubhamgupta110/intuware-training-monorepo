# CLAUDE.md

## Project Overview
F4 React Client is the F3 task board (React 19 and Vite) connected to the Go API in `../B4-CORS`.

## Setup
Install dependencies:
npm install

The API must be running with `CORS_ALLOWED_ORIGINS=http://localhost:5173`. See `README.md`.

## Available Commands
- npm run dev: Start the development server.
- npm run build: Build the production application.
- npm run lint: Run Oxlint.
- npm run preview: Preview the production build. The API does not allow its origin by default.

## Architecture
- `src/api` contains all communication with the API. Components never call `fetch` themselves.
- `src/api/tokenStorage.js` is the only file that uses `sessionStorage`.
- `App.jsx` shows `AuthForm` or `TaskManager`, depending on whether the user is logged in.
- `TaskManager.jsx` holds the task state. It changes the state only after the API accepts a change.
- `src/taskStatuses.js` lists the statuses: `todo`, `in_progress` and `done`.

## Development Guidelines
- Use reusable React components.
- Use functional components and React Hooks.
- Use useState for application state.
- Use useEffect to load tasks from the API.
- Keep task data managed through React state.
- Pass data and functions through props.
- Use unique keys when rendering lists.
- Avoid direct DOM manipulation.
- Do not use dangerouslySetInnerHTML with untrusted input.
- Keep existing application features working when making changes.
- Do not add dependencies without asking.

## Token Rules
- Never log tokens or passwords.
- A refresh token works only once. Always save the complete new pair, and never run two refreshes at the same time.
- Send protected requests through `sendAuthenticatedRequest`.

## Project Requirements
- Maintain List and Kanban views.
- Keep task counters and filters synchronized.
- Support task creation, editing, deletion, status changes and undo through the API.
