package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strings"
)

const (
	CookieName = "user_id"
	secretKey  = "super-secret-key"
)

type State int

const (
	StateValid State = iota
	StateAbsent
	StateMalformed
	StateBadSignature
)

func GenerateUserID() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func Sign(userID string) string {
	h := hmac.New(sha256.New, []byte(secretKey))
	h.Write([]byte(userID))
	return hex.EncodeToString(h.Sum(nil))
}

func NewCookie(userID string) *http.Cookie {
	return &http.Cookie{
		Name:     CookieName,
		Value:    userID + ":" + Sign(userID),
		Path:     "/",
		HttpOnly: true,
	}
}

func splitValue(value string) (userID, signature string, ok bool) {
	parts := strings.Split(value, ":")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return "", "", false
	}
	return parts[0], parts[1], true
}

func verifySignature(userID, signature string) bool {
	expected, err := hex.DecodeString(Sign(userID))
	if err != nil {
		return false
	}

	actual, err := hex.DecodeString(signature)
	if err != nil {
		return false
	}
	return hmac.Equal(expected, actual)
}

func CheckCookie(r *http.Request) (string, State) {
	cookie, err := r.Cookie(CookieName)
	if err != nil {
		return "", StateAbsent
	}

	userID, signature, ok := splitValue(cookie.Value)
	if !ok {
		return "", StateMalformed
	}
	if !verifySignature(userID, signature) {
		return userID, StateBadSignature
	}

	return userID, StateValid
}
