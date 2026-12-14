# URL Shortener

HTTP service that turns long URLs into short ones, identifies users by a
signed cookie, and returns the list of URLs a user has shortened.
All data is stored **in memory** - no database.

## Requirements

- Go 1.22+ (uses `net/http` routing with path patterns).

## Run

From the repository root:

```bash
go run ./cmd/shortener
```

The service listens on `:8080` and builds short links with the base URL
`http://localhost:8080`. Both can be overridden via environment variables:

```bash
SERVER_ADDR=":9090" BASE_URL="http://localhost:9090" go run ./cmd/shortener
```

## Tests

```bash
go test ./...
```

## API

### Create a short link

```bash
curl -i -X POST http://localhost:8080/api/shorten \
  -H "Content-Type: application/json" \
  -d '{"url": "https://example.com/some/long/path"}'
```

Response — `201 Created`:

```json
{
  "result": "http://localhost:8080/abc123"
}
```

A `user_id` cookie is issued to new users (or when the provided cookie
is absent/invalid).

### Follow a short link

```bash
curl -i http://localhost:8080/abc123
```

Response — `307 Temporary Redirect` with `Location` set to the original
URL. Unknown ids return `404 Not Found`.

### List a user's URLs

```bash
curl -i --cookie "user_id=<cookie value>" http://localhost:8080/api/user/urls
```

Response — `200 OK`:

```json
[
  {
    "short_url": "http://localhost:8080/abc123",
    "original_url": "https://example.com/some/long/path"
  }
]
```

| Situation | Response |
|---|---|
| User has URLs | `200 OK` + JSON array |
| User has no URLs | `204 No Content` |
| No cookie in request | new cookie + `204 No Content` |
| Cookie signature invalid | new cookie + `204 No Content` |
| Cookie present but empty or without a user id | `401 Unauthorized` |

## How authentication works

1. The `user_id` cookie holds `userID:signature`.
2. `signature` is HMAC-SHA256 of `userID` in hex, keyed by the
   `secretKey` constant (acceptable for this study project, not in
   production).
3. The server recomputes the signature and compares it with `hmac.Equal`,
   so manually modified cookie values are rejected.
4. If the cookie is absent or the signature check fails, the service
   generates a new unique `userID`, signs it, and sets the cookie.
5. Every shortened URL is bound to the `userID` from the request cookie,
   so `GET /api/user/urls` returns only the current user's links.

## Project layout

```
cmd/shortener/main.go         - entry point: starts the HTTP server
internal/app/app.go           - HTTP handlers and routes
internal/auth/cookie.go       - signed cookie (HMAC-SHA256)
internal/storage/memory.go    - in-memory storage (maps + mutex)
```
