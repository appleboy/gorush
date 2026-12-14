package core

import (
	"crypto/subtle"
	"strings"
)

// TokenAuth validates static bearer tokens using constant-time comparison.
// A zero-value or empty TokenAuth is disabled and accepts every request.
type TokenAuth struct {
	tokens [][]byte
}

// NewTokenAuth builds a TokenAuth from the configured tokens. Empty strings
// are ignored so that a config such as `tokens: [""]` does not enable a blank
// token.
func NewTokenAuth(tokens []string) *TokenAuth {
	a := &TokenAuth{}
	for _, t := range tokens {
		if t == "" {
			continue
		}
		a.tokens = append(a.tokens, []byte(t))
	}
	return a
}

// Enabled reports whether at least one non-empty token is configured.
func (a *TokenAuth) Enabled() bool {
	return a != nil && len(a.tokens) > 0
}

// Valid reports whether token matches one of the configured tokens.
// Every configured token is compared to avoid leaking which one matched.
func (a *TokenAuth) Valid(token string) bool {
	if !a.Enabled() || token == "" {
		return false
	}
	given := []byte(token)
	match := 0
	for _, t := range a.tokens {
		match |= subtle.ConstantTimeCompare(given, t)
	}
	return match == 1
}

// ValidAuthorization validates an "Authorization" header value of the form
// "Bearer <token>". The scheme is matched case-insensitively and exactly one
// space-separated token must follow it.
func (a *TokenAuth) ValidAuthorization(header string) bool {
	token, ok := ParseBearerToken(header)
	if !ok {
		return false
	}
	return a.Valid(token)
}

// ParseBearerToken extracts the token from "Bearer <token>". It returns false
// when the scheme is not Bearer (case-insensitive) or when the value does not
// consist of exactly the scheme and a single token separated by one space.
func ParseBearerToken(header string) (string, bool) {
	scheme, token, found := strings.Cut(header, " ")
	if !found || !strings.EqualFold(scheme, "Bearer") {
		return "", false
	}
	if token == "" || strings.ContainsAny(token, " \t\r\n") {
		return "", false
	}
	return token, true
}
