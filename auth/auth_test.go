package auth

import (
	"context"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/appleboy/gorush/config"
	"github.com/appleboy/gorush/core"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func oauthConfig(issuer string) config.SectionAPIAuthOAuth {
	return config.SectionAPIAuthOAuth{
		Enabled:        true,
		Issuer:         issuer,
		Audience:       testAudience,
		RequiredClaims: map[string]string{"type": "access"},
		VerifyTimeout:  5 * time.Second,
	}
}

func newTestOAuth(t *testing.T, o config.SectionAPIAuthOAuth) *OAuthAuthenticator {
	t.Helper()
	a, err := NewOAuthAuthenticator(t.Context(), &o)
	require.NoError(t, err)
	return a
}

func TestOAuthAuthenticateValid(t *testing.T) {
	fi := newFakeIssuer(t)
	a := newTestOAuth(t, oauthConfig(fi.URL()))
	assert.True(t, a.Enabled())

	p, err := a.Authenticate(t.Context(), fi.sign(t, nil))
	require.NoError(t, err)
	assert.Equal(t, "client:"+testClientID, p.Subject)
	assert.Equal(t, testClientID, p.ClientID)
	assert.Equal(t, []string{"push:send", "stats:read"}, p.Scopes)
	assert.False(t, p.AllScopes)
	assert.True(t, p.HasScope("push:send"))
	assert.False(t, p.HasScope("admin"))
}

func TestOAuthAuthenticateInvalid(t *testing.T) {
	fi := newFakeIssuer(t)
	o := oauthConfig(fi.URL())
	o.AllowedClientIDs = []string{testClientID, "other-svc"}
	a := newTestOAuth(t, o)
	now := time.Now()

	tests := []struct {
		name  string
		token string
	}{
		{"empty", ""},
		{"garbage", "not-a-jwt"},
		{"wrong aud", fi.sign(t, map[string]any{"aud": "https://other.test"})},
		{"wrong iss", fi.sign(t, map[string]any{"iss": "https://evil.test"})},
		{"expired", fi.sign(t, map[string]any{"exp": now.Add(-time.Minute).Unix()})},
		{"nbf in future", fi.sign(t, map[string]any{"nbf": now.Add(time.Hour).Unix()})},
		{"unknown kid", fi.signUnknownKID(t)},
		{"alg none", fi.signNone(t)},
		{"hs256", fi.signHS256(t)},
		{"refresh token", fi.sign(t, map[string]any{"type": "refresh"})},
		{"missing type claim", fi.sign(t, map[string]any{"type": nil})},
		{"non-string type claim", fi.sign(t, map[string]any{"type": true})},
		{"client_id not allowed", fi.sign(t, map[string]any{"client_id": "intruder"})},
		{"client_id missing", fi.sign(t, map[string]any{"client_id": nil})},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, err := a.Authenticate(t.Context(), tt.token)
			assert.Nil(t, p)
			require.ErrorIs(t, err, core.ErrInvalidToken)
			require.NotErrorIs(t, err, core.ErrAuthUnavailable)
			if tt.token != "" {
				assert.NotContains(t, err.Error(), tt.token)
			}
		})
	}
}

func TestOAuthRequiredClaimsOptional(t *testing.T) {
	fi := newFakeIssuer(t)
	o := oauthConfig(fi.URL())
	o.RequiredClaims = nil
	a := newTestOAuth(t, o)

	// Without required_claims a refresh-shaped token is accepted; this is
	// why the docs ask for a claim only access tokens carry, such as
	// {type: access}.
	_, err := a.Authenticate(t.Context(), fi.sign(t, map[string]any{"type": "refresh"}))
	require.NoError(t, err)
}

func TestOAuthSkipAudience(t *testing.T) {
	fi := newFakeIssuer(t)
	o := oauthConfig(fi.URL())
	o.Audience = ""
	o.SkipAudience = true
	a := newTestOAuth(t, o)

	_, err := a.Authenticate(t.Context(), fi.sign(t, map[string]any{"aud": nil}))
	require.NoError(t, err)
}

func TestOAuthJWKSTimeoutIsUnavailable(t *testing.T) {
	fi := newFakeIssuer(t)
	o := oauthConfig(fi.URL())
	o.VerifyTimeout = 200 * time.Millisecond
	a := newTestOAuth(t, o)
	fi.setHangJWKS(true)

	p, err := a.Authenticate(t.Context(), fi.sign(t, nil))
	assert.Nil(t, p)
	require.ErrorIs(t, err, core.ErrAuthUnavailable)
	assert.NotErrorIs(t, err, core.ErrInvalidToken)
}

func TestOAuthJWKSErrorIsUnavailable(t *testing.T) {
	fi := newFakeIssuer(t)
	a := newTestOAuth(t, oauthConfig(fi.URL()))
	fi.setFailJWKS(true)

	p, err := a.Authenticate(t.Context(), fi.sign(t, nil))
	assert.Nil(t, p)
	require.ErrorIs(t, err, core.ErrAuthUnavailable)
	assert.NotErrorIs(t, err, core.ErrInvalidToken)
}

func TestOAuthRequiredClaimsCaseAndScalars(t *testing.T) {
	fi := newFakeIssuer(t)
	o := oauthConfig(fi.URL())
	// Viper lowercases YAML map keys; booleans and numbers arrive as strings.
	o.RequiredClaims = map[string]string{"tokenuse": "access", "email_verified": "true", "ver": "2"}
	a := newTestOAuth(t, o)

	_, err := a.Authenticate(t.Context(), fi.sign(t, map[string]any{
		"tokenUse": "access", "email_verified": true, "ver": 2,
	}))
	require.NoError(t, err)

	_, err = a.Authenticate(t.Context(), fi.sign(t, map[string]any{
		"tokenUse": "access", "email_verified": false, "ver": 2,
	}))
	require.ErrorIs(t, err, core.ErrInvalidToken)
}

func TestOAuthCanceledRequestIsInvalid(t *testing.T) {
	fi := newFakeIssuer(t)
	a := newTestOAuth(t, oauthConfig(fi.URL()))
	fi.setHangJWKS(true)

	// The caller's own context is gone: not an IdP problem, so not 503.
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	_, err := a.Authenticate(ctx, fi.sign(t, nil))
	require.ErrorIs(t, err, core.ErrInvalidToken)
}

func TestOAuthOfflineAfterJWKSCached(t *testing.T) {
	fi := newFakeIssuer(t)
	a := newTestOAuth(t, oauthConfig(fi.URL()))
	tok := fi.sign(t, nil)

	_, err := a.Authenticate(t.Context(), tok)
	require.NoError(t, err)

	// The JWKS is cached: a hanging IdP does not affect known keys.
	fi.setHangJWKS(true)
	_, err = a.Authenticate(t.Context(), tok)
	require.NoError(t, err)
}

func TestOAuthConcurrent(t *testing.T) {
	fi := newFakeIssuer(t)
	a := newTestOAuth(t, oauthConfig(fi.URL()))
	good := fi.sign(t, nil)
	bad := fi.sign(t, map[string]any{"type": "refresh"})

	var wg sync.WaitGroup
	var failures atomic.Int64
	for i := range 32 {
		wg.Go(func() {
			tok, wantOK := good, true
			if i%2 == 1 {
				tok, wantOK = bad, false
			}
			_, err := a.Authenticate(context.Background(), tok)
			if (err == nil) != wantOK {
				failures.Add(1)
			}
		})
	}
	wg.Wait()
	assert.Zero(t, failures.Load())
}

// countingAuth records calls so tests can prove the chain order.
type countingAuth struct {
	calls atomic.Int64
	p     *core.Principal
	err   error
}

func (c *countingAuth) Enabled() bool { return true }

func (c *countingAuth) Authenticate(context.Context, string) (*core.Principal, error) {
	c.calls.Add(1)
	return c.p, c.err
}

func TestChain(t *testing.T) {
	oauth := &countingAuth{p: &core.Principal{Subject: "jwt-sub"}}
	c := NewChain(core.NewTokenAuth([]string{"legacy-static"}), oauth)
	assert.True(t, c.Enabled())

	p, err := c.Authenticate(t.Context(), "legacy-static")
	require.NoError(t, err)
	assert.True(t, p.AllScopes)
	assert.Equal(t, core.StaticSubject, p.Subject)
	assert.Zero(t, oauth.calls.Load(), "static match must not reach OAuth")

	p, err = c.Authenticate(t.Context(), "some.jwt.value")
	require.NoError(t, err)
	assert.Equal(t, "jwt-sub", p.Subject)
	assert.Equal(t, int64(1), oauth.calls.Load())
}

func TestChainReturnsOAuthErrorClass(t *testing.T) {
	for _, want := range []error{core.ErrInvalidToken, core.ErrAuthUnavailable} {
		c := NewChain(core.NewTokenAuth([]string{"legacy-static"}), &countingAuth{err: want})
		_, err := c.Authenticate(t.Context(), "x")
		require.ErrorIs(t, err, want)
	}
}

func TestChainWithoutOAuth(t *testing.T) {
	c := NewChain(core.NewTokenAuth(nil), nil)
	assert.False(t, c.Enabled())
	_, err := c.Authenticate(t.Context(), "x")
	require.ErrorIs(t, err, core.ErrInvalidToken)

	// OAuth only: static disabled, OAuth enabled.
	oauth := &countingAuth{p: &core.Principal{Subject: "s"}}
	c = NewChain(core.NewTokenAuth([]string{""}), oauth)
	assert.True(t, c.Enabled())
	_, err = c.Authenticate(t.Context(), "x")
	require.NoError(t, err)
}

func TestNewOAuthDisabledIsStaticOnly(t *testing.T) {
	cfg := &config.ConfYaml{}
	cfg.API.Auth.Tokens = []string{"legacy-static"}

	a, err := New(t.Context(), cfg)
	require.NoError(t, err)
	_, isStatic := a.(*core.TokenAuth)
	assert.True(t, isStatic, "OAuth disabled must yield the static authenticator")
	assert.True(t, a.Enabled())

	cfg.API.Auth.Tokens = nil
	a, err = New(t.Context(), cfg)
	require.NoError(t, err)
	assert.False(t, a.Enabled())
}

func TestNewOAuthEnabled(t *testing.T) {
	fi := newFakeIssuer(t)
	cfg := &config.ConfYaml{}
	cfg.API.Auth.Tokens = []string{"legacy-static"}
	cfg.API.Auth.OAuth = oauthConfig(fi.URL())

	a, err := New(t.Context(), cfg)
	require.NoError(t, err)
	assert.True(t, a.Enabled())

	p, err := a.Authenticate(t.Context(), "legacy-static")
	require.NoError(t, err)
	assert.True(t, p.AllScopes)

	p, err = a.Authenticate(t.Context(), fi.sign(t, nil))
	require.NoError(t, err)
	assert.Equal(t, testClientID, p.ClientID)

	_, err = a.Authenticate(t.Context(), "wrong")
	require.ErrorIs(t, err, core.ErrInvalidToken)
}

func TestNewDiscoveryFailure(t *testing.T) {
	// A server that is already closed: discovery cannot connect.
	srv := httptest.NewServer(nil)
	url := srv.URL
	srv.Close()

	cfg := &config.ConfYaml{}
	cfg.API.Auth.OAuth = oauthConfig(url)

	a, err := New(t.Context(), cfg)
	assert.Nil(t, a)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "issuer discovery failed")
	assert.Contains(t, err.Error(), url)
}

func TestNewIssuerMismatch(t *testing.T) {
	fi := newFakeIssuer(t)
	cfg := &config.ConfYaml{}
	// Trailing slash: discovery reports the issuer without it.
	cfg.API.Auth.OAuth = oauthConfig(fi.URL() + "/")

	_, err := New(t.Context(), cfg)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "issuer discovery failed")
}

func TestNewInvalidConfig(t *testing.T) {
	cfg := &config.ConfYaml{}
	cfg.API.Auth.OAuth = config.SectionAPIAuthOAuth{Enabled: true}
	_, err := New(t.Context(), cfg)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "issuer")
}
