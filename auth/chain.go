package auth

import (
	"context"

	"github.com/appleboy/gorush/core"
)

// Chain tries static tokens first (constant time, no network) and falls back
// to OAuth. It lets operators run both while migrating callers.
type Chain struct {
	static *core.TokenAuth
	oauth  core.Authenticator
}

var _ core.Authenticator = (*Chain)(nil)

// NewChain returns a Chain. Either member may be nil or disabled.
func NewChain(static *core.TokenAuth, oauth core.Authenticator) *Chain {
	return &Chain{static: static, oauth: oauth}
}

func (c *Chain) oauthEnabled() bool {
	return c.oauth != nil && c.oauth.Enabled()
}

// Enabled reports whether any member requires authentication.
func (c *Chain) Enabled() bool {
	return c.static.Enabled() || c.oauthEnabled()
}

// Authenticate returns the static principal when the token matches a static
// token. Otherwise it returns the OAuth result, including its error class.
func (c *Chain) Authenticate(ctx context.Context, bearerToken string) (*core.Principal, error) {
	if c.static.Enabled() {
		if p, err := c.static.Authenticate(ctx, bearerToken); err == nil {
			return p, nil
		}
	}
	if c.oauthEnabled() {
		return c.oauth.Authenticate(ctx, bearerToken)
	}
	return nil, core.ErrInvalidToken
}
