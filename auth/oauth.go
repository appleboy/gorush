package auth

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/appleboy/gorush/config"
	"github.com/appleboy/gorush/core"

	"github.com/go-signet/sdk-go/jwksauth"
)

// OAuthAuthenticator verifies JWT access tokens offline against an OIDC
// issuer's JWKS (signature, iss, aud, exp, nbf) and then applies gorush's own
// policy: required claims and an optional client_id allowlist.
type OAuthAuthenticator struct {
	verifier         jwksauth.TokenVerifier
	timeout          time.Duration
	requiredClaims   map[string]string
	allowedClientIDs []string
}

var _ core.Authenticator = (*OAuthAuthenticator)(nil)

// NewOAuthAuthenticator runs OIDC discovery for o.Issuer and returns an
// authenticator. The JWKS itself is fetched lazily on first use and cached.
func NewOAuthAuthenticator(
	ctx context.Context,
	o *config.SectionAPIAuthOAuth,
) (*OAuthAuthenticator, error) {
	opts := []jwksauth.Option{jwksauth.WithVerifyTimeout(o.VerifyTimeout)}

	var (
		v   *jwksauth.Verifier
		err error
	)
	if o.SkipAudience {
		v, err = jwksauth.NewVerifierSkipAudience(ctx, o.Issuer, opts...)
	} else {
		v, err = jwksauth.NewVerifier(ctx, o.Issuer, o.Audience, opts...)
	}
	if err != nil {
		return nil, fmt.Errorf("oauth: issuer discovery failed for %q: %w", o.Issuer, err)
	}
	return newOAuthAuthenticator(v, o), nil
}

func newOAuthAuthenticator(
	v jwksauth.TokenVerifier,
	o *config.SectionAPIAuthOAuth,
) *OAuthAuthenticator {
	timeout := o.VerifyTimeout
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	return &OAuthAuthenticator{
		verifier:         v,
		timeout:          timeout,
		requiredClaims:   maps.Clone(o.RequiredClaims),
		allowedClientIDs: slices.Clone(o.AllowedClientIDs),
	}
}

// Enabled always reports true: an OAuthAuthenticator only exists when OAuth
// is configured.
func (a *OAuthAuthenticator) Enabled() bool { return true }

// Authenticate verifies the token and applies policy. Errors wrap
// core.ErrInvalidToken or core.ErrAuthUnavailable and never include the
// token.
func (a *OAuthAuthenticator) Authenticate(
	ctx context.Context,
	bearerToken string,
) (*core.Principal, error) {
	if bearerToken == "" {
		return nil, core.ErrInvalidToken
	}

	// Bound verification with our own deadline so a timeout can be detected
	// from the context state: go-oidc formats the JWKS fetch error with %v,
	// which drops context.DeadlineExceeded from the error chain.
	verifyCtx, cancel := context.WithTimeout(ctx, a.timeout)
	defer cancel()

	info, err := a.verifier.Verify(verifyCtx, bearerToken)
	if err != nil {
		if isTransient(ctx, verifyCtx, err) {
			return nil, fmt.Errorf("%w: %v", core.ErrAuthUnavailable, err)
		}
		return nil, fmt.Errorf("%w: %v", core.ErrInvalidToken, err)
	}
	if info == nil || info.IDToken == nil {
		return nil, fmt.Errorf("%w: verifier returned no token info", core.ErrInvalidToken)
	}

	if err := a.checkPolicy(info); err != nil {
		return nil, fmt.Errorf("%w: %v", core.ErrInvalidToken, err)
	}

	return &core.Principal{
		Subject:  info.Subject,
		ClientID: info.Claims.ClientID,
		Scopes:   slices.Clone(info.Scopes),
	}, nil
}

func (a *OAuthAuthenticator) checkPolicy(info *jwksauth.TokenInfo) error {
	if len(a.requiredClaims) > 0 {
		var payload map[string]any
		// TokenInfo.Claims (the parsed claims struct) shadows IDToken.Claims (the
		// raw payload decoder), so call the embedded method explicitly.
		if err := info.IDToken.Claims(&payload); err != nil {
			return fmt.Errorf("decode claims: %w", err)
		}
		for key, want := range a.requiredClaims {
			got, ok := claimString(lookupClaim(payload, key))
			if !ok || got != want {
				return fmt.Errorf("required claim %q does not match", key)
			}
		}
	}
	if len(a.allowedClientIDs) > 0 && !slices.Contains(a.allowedClientIDs, info.Claims.ClientID) {
		return errors.New("client_id is not in api.auth.oauth.allowed_client_ids")
	}
	return nil
}

// lookupClaim returns payload[key], falling back to a case-insensitive match.
// Viper lowercases YAML map keys, so a configured "tokenUse" arrives here as
// "tokenuse" and an exact lookup alone would never match.
func lookupClaim(payload map[string]any, key string) any {
	if v, ok := payload[key]; ok {
		return v
	}
	for k, v := range payload {
		if strings.EqualFold(k, key) {
			return v
		}
	}
	return nil
}

// claimString renders a scalar claim value as the string form used in
// api.auth.oauth.required_claims (which only holds strings), so boolean and
// numeric claims such as email_verified: true can be required too.
func claimString(v any) (string, bool) {
	switch val := v.(type) {
	case string:
		return val, true
	case bool:
		return strconv.FormatBool(val), true
	case float64:
		return strconv.FormatFloat(val, 'f', -1, 64), true
	default:
		return "", false
	}
}

// isTransient reports whether err means verification could not complete
// (rather than the token being bad): the verify deadline expired, or the
// error wraps a context error, or the JWKS could not be fetched, while the
// caller's own context is still alive.
// It extends sdk-go's unexported isTransientVerifyError with the verifyCtx
// check, because go-oidc does not keep context errors in the chain.
func isTransient(reqCtx, verifyCtx context.Context, err error) bool {
	if reqCtx.Err() != nil {
		return false
	}
	return verifyCtx.Err() != nil ||
		errors.Is(err, context.DeadlineExceeded) ||
		errors.Is(err, context.Canceled) ||
		// go-oidc reports a failed JWKS refresh (connection refused, HTTP
		// 5xx, undecodable key set) as "fetching keys ...", formatted with
		// %v so no typed error survives. That is an issuer outage, not a bad
		// token.
		strings.Contains(err.Error(), "fetching keys")
}
