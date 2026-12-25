package core

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTokenAuthAuthenticate(t *testing.T) {
	a := NewTokenAuth([]string{"s3cret", "other"})

	for _, tok := range []string{"s3cret", "other"} {
		p, err := a.Authenticate(context.Background(), tok)
		require.NoError(t, err)
		assert.Equal(t, StaticSubject, p.Subject)
		assert.Empty(t, p.ClientID)
		assert.True(t, p.AllScopes)
		assert.True(t, p.HasScope("push:send"))
		assert.True(t, p.HasScope("anything"))
	}

	for _, tok := range []string{"", "wrong", "s3cre", "s3cret "} {
		p, err := a.Authenticate(context.Background(), tok)
		assert.Nil(t, p)
		require.ErrorIs(t, err, ErrInvalidToken)
		assert.NotContains(t, err.Error(), "s3cret")
	}
}

func TestTokenAuthAuthenticateDisabled(t *testing.T) {
	for _, a := range []*TokenAuth{nil, NewTokenAuth(nil), NewTokenAuth([]string{""})} {
		assert.False(t, a.Enabled())
		p, err := a.Authenticate(context.Background(), "")
		assert.Nil(t, p)
		require.ErrorIs(t, err, ErrInvalidToken)
	}
}

func TestPrincipalHasScope(t *testing.T) {
	p := &Principal{Scopes: []string{"push:send", "stats:read"}}
	assert.True(t, p.HasScope(""))
	assert.True(t, p.HasScope("push:send"))
	assert.True(t, p.HasScope("stats:read"))
	assert.False(t, p.HasScope("push"))
	assert.False(t, p.HasScope("admin"))

	var nilP *Principal
	assert.True(t, nilP.HasScope(""))
	assert.False(t, nilP.HasScope("push:send"))

	assert.True(t, (&Principal{AllScopes: true}).HasScope("x"))
}

func TestPrincipalContext(t *testing.T) {
	_, ok := PrincipalFromContext(context.Background())
	assert.False(t, ok)

	want := &Principal{Subject: "svc"}
	got, ok := PrincipalFromContext(WithPrincipal(context.Background(), want))
	require.True(t, ok)
	assert.Same(t, want, got)

	_, ok = PrincipalFromContext(WithPrincipal(context.Background(), nil))
	assert.False(t, ok)
}
