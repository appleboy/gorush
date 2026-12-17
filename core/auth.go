package core

import (
	"context"
	"crypto/subtle"
	"errors"
	"slices"
	"strings"
)

// Authentication error classes. Authenticators return errors that wrap one of
// these sentinels so the HTTP and gRPC layers can map them to status codes.
var (
	// ErrInvalidToken means the credential is missing, malformed, or failed
	// verification or policy. HTTP 401, gRPC Unauthenticated.
	ErrInvalidToken = errors.New("invalid token")
	// ErrInsufficientScope means the credential is valid but lacks a scope
	// the route requires. HTTP 403, gRPC PermissionDenied.
	ErrInsufficientScope = errors.New("insufficient scope")
	// ErrAuthUnavailable means verification could not complete (for example
	// a JWKS fetch timed out) and the token may still be valid.
	// HTTP 503, gRPC Unavailable.
	ErrAuthUnavailable = errors.New("authenticator unavailable")
)

// StaticSubject is the Principal subject used for static bearer tokens.
const StaticSubject = "static"

// Principal is the authenticated caller.
type Principal struct {
	// Subject is StaticSubject for static tokens and the JWT "sub" otherwise.
	Subject string
	// ClientID is the JWT "client_id"; empty for static tokens.
	ClientID string
	// Scopes are the OAuth scopes granted to the token.
	Scopes []string
	// AllScopes is true for static tokens: they pass every scope check.
	AllScopes bool
}

// HasScope reports whether the principal may use scope. An empty scope means
// "no scope required" and always passes.
func (p *Principal) HasScope(scope string) bool {
	if scope == "" {
		return true
	}
	if p == nil {
		return false
	}
	return p.AllScopes || slices.Contains(p.Scopes, scope)
}

// Authenticator verifies a bearer token and returns the caller's Principal.
type Authenticator interface {
	// Enabled reports whether authentication is required at all. A disabled
	// authenticator keeps the API open, which preserves the behavior of
	// configs that set neither static tokens nor OAuth.
	Enabled() bool
	// Authenticate verifies bearerToken (without the "Bearer " prefix).
	// Errors wrap ErrInvalidToken or ErrAuthUnavailable and never contain
	// the token itself.
	Authenticate(ctx context.Context, bearerToken string) (*Principal, error)
}

type principalKey struct{}

// WithPrincipal returns a copy of ctx carrying p.
func WithPrincipal(ctx context.Context, p *Principal) context.Context {
	return context.WithValue(ctx, principalKey{}, p)
}

// PrincipalFromContext returns the Principal stored by WithPrincipal, if any.
func PrincipalFromContext(ctx context.Context) (*Principal, bool) {
	p, ok := ctx.Value(principalKey{}).(*Principal)
	return p, ok && p != nil
}

// Compile-time check that *TokenAuth implements Authenticator.
var _ Authenticator = (*TokenAuth)(nil)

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

// Authenticate implements Authenticator for static tokens. A match returns a
// principal that carries every scope; anything else returns ErrInvalidToken.
func (a *TokenAuth) Authenticate(_ context.Context, bearerToken string) (*Principal, error) {
	if !a.Valid(bearerToken) {
		return nil, ErrInvalidToken
	}
	return &Principal{Subject: StaticSubject, AllScopes: true}, nil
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
