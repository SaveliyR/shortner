package app

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"shortener/internal/auth"
	"shortener/internal/storage"
)

const (
	defaultBaseURL = "http://localhost:8080"

	shortIDBytes  = 3
	maxIDAttempts = 5
)

type App struct {
	storage *storage.Memory
	baseURL string
}

func New(baseURL string) *App {
	if baseURL == "" {
		baseURL = defaultBaseURL
	}
	return &App{
		storage: storage.NewMemory(),
		baseURL: baseURL,
	}
}

type shortenResponse struct {
	Result string `json:"result"`
}

type shortenRequest struct {
	URL string `json:"url"`
}

func validateURL(raw string) error {
	if raw == "" {
		return errors.New("url field is required")
	}

	u, err := url.ParseRequestURI(raw)
	if err != nil || u.Host == "" {
		return errors.New("invalid url")
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return errors.New("invalid url")
	}
	return nil
}

func (a *App) newShortID() (string, error) {
	for i := 0; i < maxIDAttempts; i++ {
		b := make([]byte, shortIDBytes)
		if _, err := rand.Read(b); err != nil {
			return "", err
		}
		id := hex.EncodeToString(b)
		if !a.storage.Contains(id) {
			return id, nil
		}
	}
	return "", errors.New("failed to generate unique short id")
}

func respondJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)

	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(payload); err != nil {
		log.Printf("respondJSON: failed to encode payload: %s", err)
	}
}

func (a *App) handleRedirect(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")

	originalURL, ok := a.storage.Get(id)
	if !ok {
		http.Error(w, "short link not found", http.StatusNotFound)
		return
	}

	http.Redirect(w, r, originalURL, http.StatusTemporaryRedirect)
}

func (a *App) handleUserURLs(w http.ResponseWriter, r *http.Request) {
	userID, state := auth.CheckCookie(r)

	switch state {
	case auth.StateMalformed:
		http.Error(w, "cookie malformed", http.StatusUnauthorized)
		return
	case auth.StateAbsent, auth.StateBadSignature:
		newID, err := auth.GenerateUserID()
		if err != nil {
			http.Error(w, "failed to generate user id", http.StatusInternalServerError)
			return
		}

		http.SetCookie(w, auth.NewCookie(newID))
		w.WriteHeader(http.StatusNoContent)
		return
	}

	urls := a.storage.GetUserURLs(userID)
	if len(urls) == 0 {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	respondJSON(w, http.StatusOK, urls)

}

func (a *App) handleShorten(w http.ResponseWriter, r *http.Request) {
	userID, state := auth.CheckCookie(r)
	if state != auth.StateValid {
		newID, err := auth.GenerateUserID()
		if err != nil {
			http.Error(w, "failed to generate user id", http.StatusInternalServerError)
			return
		}
		userID = newID
		http.SetCookie(w, auth.NewCookie(userID))
	}

	var req shortenRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if err := validateURL(req.URL); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	id, err := a.newShortID()
	if err != nil {
		http.Error(w, "failed to generate short id", http.StatusInternalServerError)
		return
	}

	shortURL := a.baseURL + "/" + id
	a.storage.Save(id, storage.UserURL{ShortURL: shortURL, OriginalURL: req.URL}, userID)

	respondJSON(w, http.StatusCreated, shortenResponse{Result: shortURL})
}

func (a *App) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /", a.handleIndex)
	mux.HandleFunc("POST /api/shorten", a.handleShorten)
	mux.HandleFunc("GET /api/user/urls", a.handleUserURLs)
	mux.HandleFunc("GET /{id}", a.handleRedirect)
	return mux
}

func (a *App) handleIndex(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	fmt.Fprintln(w, "URL shortener service")
	fmt.Fprintln(w, `POST /api/shorten - generate short link (body: {"url": "https://example.com/...")`)
	fmt.Fprintln(w, "GET /{id} - follow short URL")
	fmt.Fprintln(w, "GET /api/user/urls - list of saved URLs")
}
