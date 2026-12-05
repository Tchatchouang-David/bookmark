package main

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed static/*
var staticFiles embed.FS

type application struct {
	db *pgxpool.Pool
}

type bookmark struct {
	ID          int64     `json:"id"`
	Title       string    `json:"title"`
	URL         string    `json:"url"`
	Description string    `json:"description"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type bookmarkInput struct {
	Title       string `json:"title"`
	URL         string `json:"url"`
	Description string `json:"description"`
}

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, databaseURL())
	if err != nil {
		log.Fatalf("connect to PostgreSQL: %v", err)
	}
	defer pool.Close()

	if err := pool.Ping(ctx); err != nil {
		log.Fatalf("PostgreSQL is not available: %v", err)
	}
	if err := createSchema(ctx, pool); err != nil {
		log.Fatalf("initialize database schema: %v", err)
	}

	app := &application{db: pool}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/bookmarks", app.listBookmarks)
	mux.HandleFunc("POST /api/bookmarks", app.createBookmark)
	mux.HandleFunc("PUT /api/bookmarks/{id}", app.updateBookmark)
	mux.HandleFunc("DELETE /api/bookmarks/{id}", app.deleteBookmark)
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})

	staticFS, err := fs.Sub(staticFiles, "static")
	if err != nil {
		log.Fatalf("load frontend files: %v", err)
	}
	mux.Handle("/", http.FileServer(http.FS(staticFS)))

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	server := &http.Server{
		Addr:              ":" + port,
		Handler:           logRequests(mux),
		ReadHeaderTimeout: 5 * time.Second,
	}

	log.Printf("Bookmark is running at http://localhost:%s", port)
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatalf("start HTTP server: %v", err)
	}
}

func databaseURL() string {
	if value := os.Getenv("DATABASE_URL"); value != "" {
		return value
	}

	host := envOr("PGHOST", "localhost")
	port := envOr("PGPORT", "5432")
	user := envOr("PGUSER", "postgres")
	password := os.Getenv("PGPASSWORD")
	database := envOr("PGDATABASE", "bookmark")
	sslmode := envOr("PGSSLMODE", "disable")

	connection := &url.URL{
		Scheme: "postgres",
		Host:   net.JoinHostPort(host, port),
		Path:   "/" + database,
		User:   url.UserPassword(user, password),
	}
	query := connection.Query()
	query.Set("sslmode", sslmode)
	connection.RawQuery = query.Encode()
	return connection.String()
}

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func createSchema(ctx context.Context, db *pgxpool.Pool) error {
	const query = `
		CREATE TABLE IF NOT EXISTS bookmarks (
			id BIGSERIAL PRIMARY KEY,
			title VARCHAR(120) NOT NULL,
			url TEXT NOT NULL,
			description TEXT NOT NULL DEFAULT '',
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		);
	`
	_, err := db.Exec(ctx, query)
	return err
}

func (app *application) listBookmarks(w http.ResponseWriter, r *http.Request) {
	search := strings.TrimSpace(r.URL.Query().Get("search"))
	pattern := "%" + search + "%"

	rows, err := app.db.Query(r.Context(), `
		SELECT id, title, url, description, created_at, updated_at
		FROM bookmarks
		WHERE title ILIKE $1 OR url ILIKE $1 OR description ILIKE $1
		ORDER BY created_at DESC, id DESC
	`, pattern)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Could not load bookmarks.")
		return
	}
	defer rows.Close()

	bookmarks := make([]bookmark, 0)
	for rows.Next() {
		var item bookmark
		if err := rows.Scan(&item.ID, &item.Title, &item.URL, &item.Description, &item.CreatedAt, &item.UpdatedAt); err != nil {
			writeError(w, http.StatusInternalServerError, "Could not read bookmarks.")
			return
		}
		bookmarks = append(bookmarks, item)
	}
	if err := rows.Err(); err != nil {
		writeError(w, http.StatusInternalServerError, "Could not read bookmarks.")
		return
	}

	writeJSON(w, http.StatusOK, bookmarks)
}

func (app *application) createBookmark(w http.ResponseWriter, r *http.Request) {
	input, ok := decodeBookmarkInput(w, r)
	if !ok {
		return
	}
	if message := validateBookmark(input); message != "" {
		writeError(w, http.StatusBadRequest, message)
		return
	}

	var created bookmark
	err := app.db.QueryRow(r.Context(), `
		INSERT INTO bookmarks (title, url, description)
		VALUES ($1, $2, $3)
		RETURNING id, title, url, description, created_at, updated_at
	`, input.Title, input.URL, input.Description).Scan(
		&created.ID, &created.Title, &created.URL, &created.Description, &created.CreatedAt, &created.UpdatedAt,
	)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Could not save this bookmark.")
		return
	}

	writeJSON(w, http.StatusCreated, created)
}

func (app *application) updateBookmark(w http.ResponseWriter, r *http.Request) {
	id, ok := bookmarkID(w, r)
	if !ok {
		return
	}
	input, ok := decodeBookmarkInput(w, r)
	if !ok {
		return
	}
	if message := validateBookmark(input); message != "" {
		writeError(w, http.StatusBadRequest, message)
		return
	}

	var updated bookmark
	err := app.db.QueryRow(r.Context(), `
		UPDATE bookmarks
		SET title = $1, url = $2, description = $3, updated_at = NOW()
		WHERE id = $4
		RETURNING id, title, url, description, created_at, updated_at
	`, input.Title, input.URL, input.Description, id).Scan(
		&updated.ID, &updated.Title, &updated.URL, &updated.Description, &updated.CreatedAt, &updated.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "Bookmark not found.")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Could not update this bookmark.")
		return
	}

	writeJSON(w, http.StatusOK, updated)
}

func (app *application) deleteBookmark(w http.ResponseWriter, r *http.Request) {
	id, ok := bookmarkID(w, r)
	if !ok {
		return
	}

	result, err := app.db.Exec(r.Context(), "DELETE FROM bookmarks WHERE id = $1", id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Could not delete this bookmark.")
		return
	}
	if result.RowsAffected() == 0 {
		writeError(w, http.StatusNotFound, "Bookmark not found.")
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func decodeBookmarkInput(w http.ResponseWriter, r *http.Request) (bookmarkInput, bool) {
	var input bookmarkInput
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		writeError(w, http.StatusBadRequest, "Please provide valid bookmark details.")
		return bookmarkInput{}, false
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		writeError(w, http.StatusBadRequest, "Please send only one JSON object.")
		return bookmarkInput{}, false
	}

	input.Title = strings.TrimSpace(input.Title)
	input.URL = strings.TrimSpace(input.URL)
	input.Description = strings.TrimSpace(input.Description)
	return input, true
}

func validateBookmark(input bookmarkInput) string {
	if input.Title == "" {
		return "A title is required."
	}
	if len([]rune(input.Title)) > 120 {
		return "The title must not exceed 120 characters."
	}
	if input.URL == "" {
		return "A link URL is required."
	}
	parsed, err := url.ParseRequestURI(input.URL)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return "Please enter a valid link beginning with http:// or https://."
	}
	if len([]rune(input.Description)) > 2000 {
		return "The description must not exceed 2,000 characters."
	}
	return ""
}

func bookmarkID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		writeError(w, http.StatusBadRequest, "Invalid bookmark ID.")
		return 0, false
	}
	return id, true
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	if status != http.StatusNoContent {
		_ = json.NewEncoder(w).Encode(value)
	}
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

func logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		log.Printf("%s %s %s", r.Method, r.URL.Path, time.Since(start).Round(time.Millisecond))
	})
}
