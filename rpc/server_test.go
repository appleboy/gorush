package rpc

import (
	"context"
	"math"
	"testing"

	"github.com/appleboy/gorush/core"
	"github.com/appleboy/gorush/rpc/proto"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

const sendMethod = "/proto.Gorush/Send"

func TestAuthUnaryInterceptor(t *testing.T) {
	tokens := []string{"s3cret", "other"}

	ctxWith := func(kv ...string) context.Context {
		return metadata.NewIncomingContext(context.Background(), metadata.Pairs(kv...))
	}

	tests := []struct {
		name     string
		tokens   []string
		method   string
		ctx      context.Context
		wantCode codes.Code
	}{
		{"no metadata", tokens, sendMethod, context.Background(), codes.Unauthenticated},
		{
			"no authorization key",
			tokens,
			sendMethod,
			ctxWith("x-other", "v"),
			codes.Unauthenticated,
		},
		{
			"wrong token",
			tokens,
			sendMethod,
			ctxWith("authorization", "Bearer wrong"),
			codes.Unauthenticated,
		},
		{
			"basic scheme",
			tokens,
			sendMethod,
			ctxWith("authorization", "Basic s3cret"),
			codes.Unauthenticated,
		},
		{
			"raw token",
			tokens,
			sendMethod,
			ctxWith("authorization", "s3cret"),
			codes.Unauthenticated,
		},
		{
			"extra token",
			tokens,
			sendMethod,
			ctxWith("authorization", "Bearer s3cret x"),
			codes.Unauthenticated,
		},
		{
			"multiple authorization values", tokens, sendMethod,
			ctxWith("authorization", "Bearer wrong", "authorization", "Bearer s3cret"),
			codes.Unauthenticated,
		},
		{"valid token", tokens, sendMethod, ctxWith("authorization", "Bearer s3cret"), codes.OK},
		{
			"valid second token lowercase scheme",
			tokens,
			sendMethod,
			ctxWith("authorization", "bearer other"),
			codes.OK,
		},
		{
			"health check without metadata",
			tokens,
			healthCheckMethod,
			context.Background(),
			codes.OK,
		},
		{"auth disabled nil", nil, sendMethod, context.Background(), codes.OK},
		{"auth disabled blank", []string{""}, sendMethod, context.Background(), codes.OK},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			called := false
			handler := func(ctx context.Context, req any) (any, error) {
				called = true
				return "ok", nil
			}

			resp, err := authUnaryInterceptor(core.NewTokenAuth(tt.tokens), "")(
				tt.ctx, nil, &grpc.UnaryServerInfo{FullMethod: tt.method}, handler,
			)

			if tt.wantCode == codes.OK {
				require.NoError(t, err)
				assert.True(t, called)
				assert.Equal(t, "ok", resp)
				return
			}

			assert.False(t, called, "handler must not run for rejected calls")
			assert.Nil(t, resp)
			assert.Equal(t, tt.wantCode, status.Code(err))
			assert.NotContains(t, err.Error(), "s3cret")
		})
	}
}

func TestSafeIntToInt32(t *testing.T) {
	tests := []struct {
		name    string
		input   int
		want    int32
		wantErr bool
	}{
		{"Valid int32", 123, 123, false},
		{"Max int32", math.MaxInt32, math.MaxInt32, false},
		{"Min int32", math.MinInt32, math.MinInt32, false},
		{"Overflow int32", math.MaxInt32 + 1, 0, true},
		{"Underflow int32", math.MinInt32 - 1, 0, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := safeIntToInt32(tt.input)
			if (err != nil) != tt.wantErr {
				t.Errorf("safeIntToInt32() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if got != tt.want {
				t.Errorf("safeIntToInt32() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestNewPushNotificationMapsFids(t *testing.T) {
	in := &proto.NotificationRequest{
		Platform: core.PlatFormAndroid,
		Tokens:   []string{"token1"},
		Fids:     []string{"fid1", "fid2"},
		Message:  "hello",
	}

	n := newPushNotification(in)
	assert.Equal(t, core.PlatFormAndroid, n.Platform)
	assert.Equal(t, []string{"token1"}, n.Tokens)
	assert.Equal(t, []string{"fid1", "fid2"}, n.Fids)
	assert.Equal(t, "hello", n.Message)
}

func TestNewPushNotificationWithoutFids(t *testing.T) {
	n := newPushNotification(&proto.NotificationRequest{
		Platform: core.PlatFormAndroid,
		Tokens:   []string{"token1"},
	})
	assert.Empty(t, n.Fids)
}

func TestSendCountsIncludeFids(t *testing.T) {
	// Send counts with TargetCount before starting the push goroutine; test
	// that count directly so no real push outlives the test.
	n := newPushNotification(&proto.NotificationRequest{
		Platform: core.PlatFormAndroid,
		Tokens:   []string{"token1"},
		Fids:     []string{"fid1", "fid2"},
		Topic:    "news",
		Message:  "hello",
	})
	assert.Equal(t, 4, n.TargetCount())
}

// const gRPCAddr = "localhost:9000"

// func initTest() *config.ConfYaml {
// 	cfg, _ := config.LoadConf()
// 	cfg.Core.Mode = "test"
// 	return cfg
// }

// func TestGracefulShutDownGRPCServer(t *testing.T) {
// 	cfg := initTest()
// 	cfg.GRPC.Enabled = true
// 	cfg.GRPC.Port = "9000"
// 	cfg.Log.Format = "json"

// 	// Run gRPC server
// 	ctx, gRPCContextCancel := context.WithCancel(context.Background())
// 	go func() {
// 		if err := RunGRPCServer(ctx, cfg); err != nil {
// 			panic(err)
// 		}
// 	}()

// 	// gRPC client conn
// 	conn, err := grpc.Dial(
// 		gRPCAddr,
// 		grpc.WithTransportCredentials(insecure.NewCredentials()),
// 		grpc.WithDefaultCallOptions(grpc.WaitForReady(true)),
// 	) // wait for server ready
// 	if err != nil {
// 		t.Error(err)
// 	}

// 	// Stop gRPC server
// 	go gRPCContextCancel()

// 	// wait for client connection would be closed
// 	for conn.GetState() != connectivity.TransientFailure {
// 	}
// 	conn.Close()
// }

// stubAuth maps bearer tokens to principals or errors so the gRPC layer's
// status mapping can be tested without a real issuer.
type stubAuth map[string]stubResult

type stubResult struct {
	p   *core.Principal
	err error
}

func (s stubAuth) Enabled() bool { return true }

func (s stubAuth) Authenticate(_ context.Context, token string) (*core.Principal, error) {
	if r, ok := s[token]; ok {
		return r.p, r.err
	}
	return nil, core.ErrInvalidToken
}

func TestAuthUnaryInterceptorOAuth(t *testing.T) {
	auth := stubAuth{
		"push-token":   {p: &core.Principal{Subject: "svc", Scopes: []string{"push:send"}}},
		"read-token":   {p: &core.Principal{Subject: "svc", Scopes: []string{"stats:read"}}},
		"static-token": {p: &core.Principal{Subject: core.StaticSubject, AllScopes: true}},
		"slow-token":   {err: core.ErrAuthUnavailable},
	}
	ctxWith := func(kv ...string) context.Context {
		return metadata.NewIncomingContext(context.Background(), metadata.Pairs(kv...))
	}

	tests := []struct {
		name      string
		pushScope string
		method    string
		ctx       context.Context
		wantCode  codes.Code
	}{
		{
			"push token",
			"push:send",
			sendMethod,
			ctxWith("authorization", "Bearer push-token"),
			codes.OK,
		},
		{
			"static token has all scopes", "push:send", sendMethod,
			ctxWith("authorization", "Bearer static-token"), codes.OK,
		},
		{
			"read-only token", "push:send", sendMethod,
			ctxWith("authorization", "Bearer read-token"), codes.PermissionDenied,
		},
		{
			"empty push scope disables check", "", sendMethod,
			ctxWith("authorization", "Bearer read-token"), codes.OK,
		},
		{
			"garbage token", "push:send", sendMethod,
			ctxWith("authorization", "Bearer garbage"), codes.Unauthenticated,
		},
		{
			"verifier unavailable", "push:send", sendMethod,
			ctxWith("authorization", "Bearer slow-token"), codes.Unavailable,
		},
		{"no metadata", "push:send", sendMethod, context.Background(), codes.Unauthenticated},
		{
			"health check without metadata", "push:send", healthCheckMethod,
			context.Background(), codes.OK,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got *core.Principal
			handler := func(ctx context.Context, req any) (any, error) {
				got, _ = core.PrincipalFromContext(ctx)
				return "ok", nil
			}

			resp, err := authUnaryInterceptor(auth, tt.pushScope)(
				tt.ctx, nil, &grpc.UnaryServerInfo{FullMethod: tt.method}, handler,
			)

			if tt.wantCode == codes.OK {
				require.NoError(t, err)
				assert.Equal(t, "ok", resp)
				if tt.method == sendMethod {
					require.NotNil(t, got, "principal must reach the handler")
				}
				return
			}

			assert.Nil(t, resp)
			assert.Nil(t, got, "handler must not run for rejected calls")
			assert.Equal(t, tt.wantCode, status.Code(err))
			assert.NotContains(t, err.Error(), "-token")
		})
	}
}

func TestAuthUnaryInterceptorNilAuth(t *testing.T) {
	called := false
	_, err := authUnaryInterceptor(nil, "push:send")(
		context.Background(), nil, &grpc.UnaryServerInfo{FullMethod: sendMethod},
		func(context.Context, any) (any, error) { called = true; return "ok", nil },
	)
	require.NoError(t, err)
	assert.True(t, called)
}
