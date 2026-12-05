# Bookmark

A small full-stack bookmark manager built with **Go**, **PostgreSQL**, and a plain **HTML/CSS/JavaScript** frontend.

Save a title, URL, and optional description. Your bookmarks are stored in PostgreSQL and can be searched, edited, or deleted. The **Navigate** action opens a saved URL in a new browser tab.

## Features

- Create, list, update, and delete bookmarks
- Search bookmark titles, URLs, and descriptions
- Open links in a new tab using `target="_blank"` and `rel="noopener noreferrer"`
- Validate URLs on the backend; only `http` and `https` links are accepted
- Automatically create the `bookmarks` table when the Go app starts
- Responsive frontend served by the Go backend
- Docker Compose setup for the app and PostgreSQL

## Project structure

```text
bookmark/
├── main.go              # Go HTTP server, API handlers, PostgreSQL access
├── go.mod
├── Dockerfile
├── compose.yaml
├── .env.example
├── README.md
└── static/
    ├── index.html
    ├── styles.css
    └── app.js
```

## Option 1: Run with Docker Compose

Docker and the Docker Compose plugin are required.

1. Copy the example environment file:

   ```bash
   cp .env.example .env
   ```

2. Edit `.env` and set a password for PostgreSQL. Keep this file private.

3. Start the database and app:

   ```bash
   docker compose up --build
   ```

4. Open the app at <http://localhost:8080> (or the `APP_PORT` you configured).

To stop the containers:

```bash
docker compose down
```

To stop the containers **and delete the PostgreSQL data volume**:

```bash
docker compose down -v
```

The second command permanently deletes the local bookmark database data.

## Option 2: Run Go locally

Requirements:

- Go 1.22 or newer
- PostgreSQL 14 or newer

### 1. Create the database

For example, using `psql` as a PostgreSQL administrator:

```sql
CREATE USER bookmark_user WITH PASSWORD 'choose-a-password';
CREATE DATABASE bookmark OWNER bookmark_user;
```

### 2. Configure the connection

From the project directory, set the database environment variables. Adjust the values for your PostgreSQL installation.

```bash
export PGHOST=localhost
export PGPORT=5432
export PGUSER=bookmark_user
export PGPASSWORD='choose-a-password'
export PGDATABASE=bookmark
export PGSSLMODE=disable
export PORT=8080
```

Alternatively, provide one connection string:

```bash
export DATABASE_URL='postgres://bookmark_user:choose-a-password@localhost:5432/bookmark?sslmode=disable'
```

`DATABASE_URL` takes precedence over the individual `PG*` variables.

### 3. Download dependencies and run

```bash
go mod tidy
go run .
```

Open <http://localhost:8080>.

The Go server creates the `bookmarks` table automatically on startup, so no separate migration command is needed for this starter project.

## API endpoints

All API responses use JSON, except a successful delete, which returns HTTP `204 No Content`.

| Method | Endpoint | Purpose |
|---|---|---|
| `GET` | `/api/bookmarks` | List all bookmarks |
| `GET` | `/api/bookmarks?search=go` | Search title, URL, and description |
| `POST` | `/api/bookmarks` | Create a bookmark |
| `PUT` | `/api/bookmarks/{id}` | Update a bookmark |
| `DELETE` | `/api/bookmarks/{id}` | Delete a bookmark |
| `GET` | `/health` | Basic health check |

### Example create request

```bash
curl -X POST http://localhost:8080/api/bookmarks \
  -H 'Content-Type: application/json' \
  -d '{
    "title": "Go documentation",
    "url": "https://go.dev/doc/",
    "description": "Official Go language documentation."
  }'
```

## Database table

The app creates this table if it does not already exist:

```sql
CREATE TABLE IF NOT EXISTS bookmarks (
    id BIGSERIAL PRIMARY KEY,
    title VARCHAR(120) NOT NULL,
    url TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
```

## Notes

- This starter is intended for local use or as a foundation for a larger app. It does not include user accounts or authentication, so do not expose it publicly without adding access control.
- The default Docker Compose password is only a development convenience. Change it before any deployment.
- The frontend is embedded into the Go executable, so the app can serve its UI without a separate frontend development server.
