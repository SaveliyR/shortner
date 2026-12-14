package auth

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func requestWithCookie(value *string) *http.Request {
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	if value != nil {
		r.AddCookie(&http.Cookie{Name: CookieName, Value: *value})
	}

	return r
}

func TestNewCookieValueFormat(t *testing.T) {
	cookie := NewCookie("user-42")

	if cookie.Name != CookieName {
		t.Errorf("cookie name = %q, want %q", cookie.Name, CookieName)
	}
	if !strings.HasPrefix(cookie.Value, "user-42:") {
		t.Errorf("cookie value = %q, want prefix %q", cookie.Value, "user-42:")
	}
	if !cookie.HttpOnly {
		t.Error("cookie must be HttpOnly")
	}

	parts := strings.Split(cookie.Value, ":")
	if len(parts) != 2 {
		t.Fatalf("cookie value = %q, want userID:signature format", cookie.Value)
	}
	if parts[1] != Sign("user-42") {
		t.Errorf("cookie signature = %q, want %q", parts[1], Sign("user-42"))
	}
}

func TestCheckCookieValid(t *testing.T) {
	r := requestWithCookie(strPtr("user-42:" + Sign("user-42")))

	userID, state := CheckCookie(r)
	if state != StateValid {
		t.Fatalf("state = %v, want StateValid", state)
	}
	if userID != "user-42" {
		t.Errorf("userID = %q, want %q", userID, "user-42")
	}
}

func TestCheckCookieAbsent(t *testing.T) {
	userID, state := CheckCookie(requestWithCookie(nil))
	if state != StateAbsent {
		t.Errorf("state = %v, want StateAbsent", state)
	}
	if userID != "" {
		t.Errorf("userID = %q, want an empty string", userID)
	}
}

func TestCheckCookieMalformed(t *testing.T) {
	// Empty value and values without the correct userID:signature format.
	cases := map[string]string{
		"empty value":     "",
		"no colon":        "user-42",
		"colon only":      ":",
		"empty userID":    ":" + Sign("user-42"),
		"empty signature": "user-42:",
		"too many parts":  "user-42:sig:extra",
	}

	for name, value := range cases {
		t.Run(name, func(t *testing.T) {
			userID, state := CheckCookie(requestWithCookie(&value))
			if state != StateMalformed {
				t.Errorf("state = %v, want StateMalformed (value %q)", state, value)
			}
			if userID != "" {
				t.Errorf("userID = %q, want an empty string", userID)
			}
		})
	}
}

func TestCheckCookieTampered(t *testing.T) {
	t.Run("tampered userID", func(t *testing.T) {
		// Signature of user-42, but the userID is replaced with user-99.
		value := "user-99:" + Sign("user-42")
		_, state := CheckCookie(requestWithCookie(&value))
		if state != StateBadSignature {
			t.Errorf("state = %v, want StateBadSignature", state)
		}
	})

	t.Run("tampered signature", func(t *testing.T) {
		sig := Sign("user-42")
		// Flip the first character of the signature while staying in hex.
		flipped := "0"
		if sig[0] == '0' {
			flipped = "1"
		}
		value := "user-42:" + flipped + sig[1:]
		_, state := CheckCookie(requestWithCookie(&value))
		if state != StateBadSignature {
			t.Errorf("state = %v, want StateBadSignature", state)
		}
	})

	t.Run("signature is not hex", func(t *testing.T) {
		value := "user-42:not-a-hex-signature"
		_, state := CheckCookie(requestWithCookie(&value))
		if state != StateBadSignature {
			t.Errorf("state = %v, want StateBadSignature", state)
		}
	})
}

func TestSignProperties(t *testing.T) {
	// The signature is deterministic and differs for different user IDs.
	if Sign("a") != Sign("a") {
		t.Error("Sign must be deterministic: the same input must yield the same signature")
	}
	if Sign("a") == Sign("b") {
		t.Error("different user IDs must yield different signatures")
	}
	if len(Sign("a")) != 64 {
		t.Errorf("signature length = %d hex chars, want 64 (SHA-256)", len(Sign("a")))
	}
}

func TestGenerateUserID(t *testing.T) {
	first, err := GenerateUserID()
	if err != nil {
		t.Fatalf("GenerateUserID: %v", err)
	}
	second, err := GenerateUserID()
	if err != nil {
		t.Fatalf("GenerateUserID: %v", err)
	}
	if first == second {
		t.Error("GenerateUserID must return unique IDs")
	}
	if len(first) != 32 {
		t.Errorf("userID length = %d, want 32 hex chars", len(first))
	}
}

func strPtr(s string) *string { return &s }
