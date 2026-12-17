package auth

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
	"github.com/stretchr/testify/require"
)

const (
	testAudience = "https://gorush.test"
	testClientID = "gorush-caller"
	testKID      = "test-key-1"
)

// fakeIssuer is an in-process OIDC issuer: it serves a discovery document and
// a JWKS and mints signed tokens, so tests exercise real signature and claim
// checks without touching the network. Modeled on sdk-go's bearerauth
// harness.
type fakeIssuer struct {
	server *httptest.Server
	key    *rsa.PrivateKey
	signer jose.Signer

	mu       sync.Mutex
	hangJWKS bool
	failJWKS bool
	release  chan struct{}
}

func newFakeIssuer(t *testing.T) *fakeIssuer {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	signer, err := jose.NewSigner(
		jose.SigningKey{Algorithm: jose.RS256, Key: key},
		(&jose.SignerOptions{}).WithType("JWT").WithHeader("kid", testKID),
	)
	require.NoError(t, err)

	fi := &fakeIssuer{key: key, signer: signer, release: make(chan struct{})}
	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/openid-configuration", fi.discovery)
	mux.HandleFunc("/jwks.json", fi.jwks)
	fi.server = httptest.NewServer(mux)
	// Cleanups run LIFO: unblock hanging JWKS handlers before Close waits
	// for them.
	t.Cleanup(fi.server.Close)
	t.Cleanup(func() { close(fi.release) })
	return fi
}

func (f *fakeIssuer) URL() string { return f.server.URL }

// setHangJWKS makes the JWKS endpoint block until the test ends.
func (f *fakeIssuer) setHangJWKS(hang bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.hangJWKS = hang
}

// setFailJWKS makes the JWKS endpoint answer 500.
func (f *fakeIssuer) setFailJWKS(fail bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.failJWKS = fail
}

func (f *fakeIssuer) discovery(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"issuer":                                f.server.URL,
		"jwks_uri":                              f.server.URL + "/jwks.json",
		"id_token_signing_alg_values_supported": []string{"RS256"},
		"response_types_supported":              []string{"code"},
		"subject_types_supported":               []string{"public"},
	})
}

func (f *fakeIssuer) jwks(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	hang := f.hangJWKS
	fail := f.failJWKS
	f.mu.Unlock()
	if fail {
		http.Error(w, "boom", http.StatusInternalServerError)
		return
	}
	if hang {
		select {
		case <-f.release:
		case <-r.Context().Done():
		}
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{
		Key:       &f.key.PublicKey,
		KeyID:     testKID,
		Use:       "sig",
		Algorithm: string(jose.RS256),
	}}})
}

// claims returns Signet-shaped access-token claims; extra overrides any key
// and a nil value deletes it.
func (f *fakeIssuer) claims(extra map[string]any) map[string]any {
	now := time.Now()
	c := map[string]any{
		"iss":       f.server.URL,
		"sub":       "client:" + testClientID,
		"aud":       testAudience,
		"iat":       now.Unix(),
		"nbf":       now.Add(-30 * time.Second).Unix(),
		"exp":       now.Add(time.Hour).Unix(),
		"type":      "access",
		"client_id": testClientID,
		"scope":     "push:send stats:read",
	}
	maps.Copy(c, extra)
	for k, v := range c {
		if v == nil {
			delete(c, k)
		}
	}
	return c
}

// sign mints an RS256 token signed by the issuer's published key.
func (f *fakeIssuer) sign(t *testing.T, extra map[string]any) string {
	t.Helper()
	return signWith(t, f.signer, f.claims(extra))
}

func signWith(t *testing.T, signer jose.Signer, claims map[string]any) string {
	t.Helper()
	raw, err := jwt.Signed(signer).Claims(claims).Serialize()
	require.NoError(t, err)
	return raw
}

// signUnknownKID mints an RS256 token with a key the JWKS does not publish.
func (f *fakeIssuer) signUnknownKID(t *testing.T) string {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	signer, err := jose.NewSigner(
		jose.SigningKey{Algorithm: jose.RS256, Key: key},
		(&jose.SignerOptions{}).WithType("JWT").WithHeader("kid", "unknown-kid"),
	)
	require.NoError(t, err)
	return signWith(t, signer, f.claims(nil))
}

// signHS256 mints a symmetric token, which an issuer with a JWKS must never
// accept.
func (f *fakeIssuer) signHS256(t *testing.T) string {
	t.Helper()
	signer, err := jose.NewSigner(
		jose.SigningKey{Algorithm: jose.HS256, Key: []byte("0123456789abcdef0123456789abcdef")},
		(&jose.SignerOptions{}).WithType("JWT").WithHeader("kid", testKID),
	)
	require.NoError(t, err)
	return signWith(t, signer, f.claims(nil))
}

// signNone builds an unsigned alg=none token by hand (go-jose refuses to).
func (f *fakeIssuer) signNone(t *testing.T) string {
	t.Helper()
	header, err := json.Marshal(map[string]string{"alg": "none", "typ": "JWT", "kid": testKID})
	require.NoError(t, err)
	payload, err := json.Marshal(f.claims(nil))
	require.NoError(t, err)
	enc := base64.RawURLEncoding
	return enc.EncodeToString(header) + "." + enc.EncodeToString(payload) + "."
}
