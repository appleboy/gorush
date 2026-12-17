// Package auth builds the core.Authenticator used by the HTTP and gRPC
// servers: static bearer tokens, optionally chained with OAuth 2.0 JWT access
// tokens verified against an OIDC issuer's JWKS.
package auth

import (
	"context"

	"github.com/appleboy/gorush/config"
	"github.com/appleboy/gorush/core"
	"github.com/appleboy/gorush/logx"
)

// New builds the authenticator for cfg. With OAuth disabled it returns the
// static-token authenticator unchanged. With OAuth enabled it runs OIDC
// discovery against the issuer (network I/O bounded by ctx) and fails if the
// issuer cannot be reached, so gorush never starts in a weaker mode than
// configured.
func New(ctx context.Context, cfg *config.ConfYaml) (core.Authenticator, error) {
	static := core.NewTokenAuth(cfg.API.Auth.Tokens)
	o := &cfg.API.Auth.OAuth
	if !o.Enabled {
		return static, nil
	}

	if err := config.ValidateOAuth(o); err != nil {
		return nil, err
	}
	if len(o.RequiredClaims) == 0 {
		logx.LogAccess.Warn(
			"api.auth.oauth.required_claims is empty: any token signed by the issuer " +
				"with a matching iss/aud is accepted, including refresh or ID tokens if " +
				"the issuer signs them with the same key. Set required_claims to a claim " +
				"only access tokens carry, for example {type: access} or {typ: Bearer}.",
		)
	}

	oauth, err := NewOAuthAuthenticator(ctx, o)
	if err != nil {
		return nil, err
	}
	return NewChain(static, oauth), nil
}
