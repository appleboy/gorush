package rpc

import (
	"context"
	"math"
	"testing"

	"github.com/appleboy/gorush/config"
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

			resp, err := authUnaryInterceptor(tt.tokens)(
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
	cfg, _ := config.LoadConf()

	s := NewServer(cfg)
	reply, err := s.Send(t.Context(), &proto.NotificationRequest{
		Platform: core.PlatFormAndroid,
		Tokens:   []string{"token1"},
		Fids:     []string{"fid1", "fid2"},
		Message:  "hello",
	})
	require.NoError(t, err)
	assert.True(t, reply.Success)
	assert.Equal(t, int32(3), reply.Counts)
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
