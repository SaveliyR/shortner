package main

import (
	"log"
	"net/http"
	"os"
	"shortener/internal/app"
)

const (
	defaultAddr    = ":8080"
	defaultBaseURL = "http://localhost:8080"
)

func envOr(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return fallback
}

func main() {
	addr := envOr("SERVER_ADDR", defaultAddr)
	baseURL := envOr("BASE_URL", defaultBaseURL)

	handler := app.New(baseURL).Handler()

	log.Printf("Listening on %s", addr)
	if err := http.ListenAndServe(addr, handler); err != nil {
		log.Fatalf("server stopped: %v", err)
	}
}
