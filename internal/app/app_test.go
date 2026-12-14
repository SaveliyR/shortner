package app

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"shortener/internal/auth"
)

const testBaseURL = "http://localhost:8080"

// userURLJSON describes the GET /api/user/urls response contract.
// It is defined here intentionally: we test what the client sees,
// not the internal storage types.
type userURLJSON struct {
	ShortURL    string `json:"short_url"`
	OriginalURL string `json:"original_url"`
}

func newTestApp() http.Handler {
	return New(testBaseURL).Handler()
}

// doRequest sends an HTTP request to the handler and returns the recorded response.
func doRequest(t *testing.T, h http.Handler, method, target, body string, cookie *http.Cookie) *httptest.ResponseRecorder {
	t.Helper()

	req := httptest.NewRequest(method, target, strings.NewReader(body))
	if cookie != nil {
		req.AddCookie(cookie)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// shorten calls POST /api/shorten and returns the created short URL
// along with the user cookie (from the response, or the one passed in).
func shorten(t *testing.T, h http.Handler, originalURL string, cookie *http.Cookie) (string, *http.Cookie) {
	t.Helper()

	body := fmt.Sprintf(`{"url": %q}`, originalURL)
	rec := doRequest(t, h, http.MethodPost, "/api/shorten", body, cookie)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /api/shorten: status = %d, want 201; body: %s", rec.Code, rec.Body.String())
	}

	var resp shortenResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("POST /api/shorten: failed to parse response %q: %v", rec.Body.String(), err)
	}

	userCookie := cookie
	for _, c := range rec.Result().Cookies() {
		if c.Name == auth.CookieName {
			userCookie = c
		}
	}
	return resp.Result, userCookie
}

// findUserIDCookie returns the cookie named auth.CookieName from the response (or nil).
func findUserIDCookie(rec *httptest.ResponseRecorder) *http.Cookie {
	for _, c := range rec.Result().Cookies() {
		if c.Name == auth.CookieName {
			return c
		}
	}
	return nil
}

// assertValidCookie checks that the cookie passes authentication.
func assertValidCookie(t *testing.T, c *http.Cookie) string {
	t.Helper()

	if c == nil {
		t.Fatal("the service must issue a cookie")
	}
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.AddCookie(c)
	userID, state := auth.CheckCookie(req)
	if state != auth.StateValid {
		t.Fatalf("issued cookie fails authentication: value %q, state %v", c.Value, state)
	}
	return userID
}

// --- Short URL creation ---

func TestShortenCreatesShortURL(t *testing.T) {
	h := newTestApp()
	rec := doRequest(t, h, http.MethodPost, "/api/shorten", `{"url": "https://example.com/some/long/path"}`, nil)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", ct)
	}

	var resp shortenResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to parse response %q: %v", rec.Body.String(), err)
	}
	if !strings.HasPrefix(resp.Result, testBaseURL+"/") {
		t.Errorf("result = %q, want prefix %q", resp.Result, testBaseURL+"/")
	}
	if resp.Result == testBaseURL+"/" {
		t.Error("result must contain a short id")
	}
}

func TestShortenBadRequest(t *testing.T) {
	h := newTestApp()
	cases := map[string]string{
		"not JSON":          `this is not JSON`,
		"empty url field":   `{"url": ""}`,
		"missing url field": `{"link": "https://example.com"}`,
		"relative URL":      `{"url": "example.com/path"}`,
		"non-http scheme":   `{"url": "ftp://example.com/file"}`,
		"empty body":        ``,
	}

	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			rec := doRequest(t, h, http.MethodPost, "/api/shorten", body, nil)
			if rec.Code != http.StatusBadRequest {
				t.Errorf("status = %d, want 400; body: %s", rec.Code, rec.Body.String())
			}
		})
	}
}

// --- Redirect by short URL ---

func TestRedirectToOriginal(t *testing.T) {
	h := newTestApp()
	original := "https://example.com/some/long/path"
	shortURL, _ := shorten(t, h, original, nil)

	id := strings.TrimPrefix(shortURL, testBaseURL+"/")
	rec := doRequest(t, h, http.MethodGet, "/"+id, "", nil)

	if rec.Code != http.StatusTemporaryRedirect {
		t.Fatalf("status = %d, want 307", rec.Code)
	}
	if loc := rec.Header().Get("Location"); loc != original {
		t.Errorf("Location = %q, want %q", loc, original)
	}
}

func TestRedirectNotFound(t *testing.T) {
	h := newTestApp()
	rec := doRequest(t, h, http.MethodGet, "/no-such-id", "", nil)
	if rec.Code != http.StatusNotFound {
		t.Errorf("status = %d, want 404", rec.Code)
	}
}

// --- Cookie: issued to a new user ---

func TestShortenIssuesCookieToNewUser(t *testing.T) {
	h := newTestApp()
	rec := doRequest(t, h, http.MethodPost, "/api/shorten", `{"url": "https://example.com/"}`, nil)

	cookie := findUserIDCookie(rec)
	userID := assertValidCookie(t, cookie)
	if userID == "" {
		t.Error("cookie must contain a user id")
	}

	// Value format: userID:signature.
	if !strings.HasPrefix(cookie.Value, userID+":") {
		t.Errorf("cookie value = %q, want userID:signature format", cookie.Value)
	}
}

// --- Cookie: authentication ---

func TestShortenWithTamperedCookieIssuesNewCookie(t *testing.T) {
	h := newTestApp()
	// Valid userID:signature format, but the signature belongs to another user.
	tampered := &http.Cookie{Name: auth.CookieName, Value: "someone:" + auth.Sign("someone-else")}

	rec := doRequest(t, h, http.MethodPost, "/api/shorten", `{"url": "https://example.com/"}`, tampered)

	issued := findUserIDCookie(rec)
	if issued == nil {
		t.Fatal("the service must issue a new cookie when the cookie is invalid")
	}
	if issued.Value == tampered.Value {
		t.Error("the service must not accept a tampered cookie")
	}
	assertValidCookie(t, issued)
}

func TestShortenWithValidCookieDoesNotSetCookie(t *testing.T) {
	h := newTestApp()
	valid := auth.NewCookie("user-42")

	rec := doRequest(t, h, http.MethodPost, "/api/shorten", `{"url": "https://example.com/"}`, valid)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201", rec.Code)
	}
	if findUserIDCookie(rec) != nil {
		t.Error("no new cookie must be issued when the provided cookie is valid")
	}
}

// --- User URL list ---

func TestUserURLsReturnsOnlyOwnURLs(t *testing.T) {
	h := newTestApp()

	// User A shortens two links.
	firstShort, cookieA := shorten(t, h, "https://example.com/one", nil)
	secondShort, cookieA := shorten(t, h, "https://example.com/two", cookieA)

	// User B — one.
	_, cookieB := shorten(t, h, "https://example.com/three", nil)

	// A's list: exactly their two links.
	rec := doRequest(t, h, http.MethodGet, "/api/user/urls", "", cookieA)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body: %s", rec.Code, rec.Body.String())
	}

	var listA []userURLJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &listA); err != nil {
		t.Fatalf("failed to parse response %q: %v", rec.Body.String(), err)
	}
	want := []userURLJSON{
		{ShortURL: firstShort, OriginalURL: "https://example.com/one"},
		{ShortURL: secondShort, OriginalURL: "https://example.com/two"},
	}
	if len(listA) != len(want) {
		t.Fatalf("URL count = %d, want %d; response: %s", len(listA), len(want), rec.Body.String())
	}
	for i := range want {
		if listA[i] != want[i] {
			t.Errorf("URL[%d] = %+v, want %+v", i, listA[i], want[i])
		}
	}

	// B's list: only B's link.
	rec = doRequest(t, h, http.MethodGet, "/api/user/urls", "", cookieB)
	var listB []userURLJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &listB); err != nil {
		t.Fatalf("failed to parse response %q: %v", rec.Body.String(), err)
	}
	if len(listB) != 1 || listB[0].OriginalURL != "https://example.com/three" {
		t.Errorf("list B = %v, want a single link to /three", listB)
	}
}

func TestUserURLsNoContentForEmptyList(t *testing.T) {
	h := newTestApp()

	// Valid cookie of a user with no links yet.
	userID, err := auth.GenerateUserID()
	if err != nil {
		t.Fatalf("GenerateUserID: %v", err)
	}
	rec := doRequest(t, h, http.MethodGet, "/api/user/urls", "", auth.NewCookie(userID))

	if rec.Code != http.StatusNoContent {
		t.Errorf("status = %d, want 204", rec.Code)
	}
	if body := rec.Body.String(); body != "" {
		t.Errorf("response body must be empty, got %q", body)
	}
	if findUserIDCookie(rec) != nil {
		t.Error("no new cookie must be issued when the provided cookie is valid")
	}
}

func TestUserURLsUnauthorizedForMalformedCookie(t *testing.T) {
	h := newTestApp()
	cases := map[string]string{
		"empty value":     "",
		"no signature":    "user-42",
		"colon only":      ":",
		"empty userID":    ":abc123",
		"empty signature": "user-42:",
		"too many parts":  "a:b:c",
	}

	for name, value := range cases {
		t.Run(name, func(t *testing.T) {
			cookie := &http.Cookie{Name: auth.CookieName, Value: value}
			rec := doRequest(t, h, http.MethodGet, "/api/user/urls", "", cookie)
			if rec.Code != http.StatusUnauthorized {
				t.Errorf("status = %d, want 401; body: %s", rec.Code, rec.Body.String())
			}
		})
	}
}

func TestUserURLsAbsentCookieGetsNewCookieAnd204(t *testing.T) {
	h := newTestApp()
	rec := doRequest(t, h, http.MethodGet, "/api/user/urls", "", nil)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204", rec.Code)
	}
	assertValidCookie(t, findUserIDCookie(rec))
}

func TestUserURLsBadSignatureGetsNewCookieAnd204(t *testing.T) {
	h := newTestApp()
	tampered := &http.Cookie{Name: auth.CookieName, Value: "someone:" + auth.Sign("someone-else")}
	rec := doRequest(t, h, http.MethodGet, "/api/user/urls", "", tampered)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204", rec.Code)
	}
	issued := findUserIDCookie(rec)
	if issued == nil {
		t.Fatal("the service must issue a new cookie when the signature is invalid")
	}
	assertValidCookie(t, issued)
}

// --- Integration: a URL is bound to the user who provided the cookie ---

func TestShortenBindsURLToCookieUser(t *testing.T) {
	h := newTestApp()

	// First request: get the new user's cookie.
	shortURL, cookie := shorten(t, h, "https://example.com/first", nil)

	// Second request with the same cookie: the link must land in the same list.
	_, cookie = shorten(t, h, "https://example.com/second", cookie)

	rec := doRequest(t, h, http.MethodGet, "/api/user/urls", "", cookie)
	var list []userURLJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatalf("failed to parse response %q: %v", rec.Body.String(), err)
	}
	if len(list) != 2 {
		t.Fatalf("URL count = %d, want 2; response: %s", len(list), rec.Body.String())
	}
	if list[0].ShortURL != shortURL || list[0].OriginalURL != "https://example.com/first" {
		t.Errorf("URL[0] = %+v, want the first shortened URL %q", list[0], shortURL)
	}
}
