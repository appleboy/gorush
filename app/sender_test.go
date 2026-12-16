package app

import (
	"testing"

	"github.com/appleboy/gorush/core"
	"github.com/appleboy/gorush/notify"

	"github.com/stretchr/testify/assert"
)

func TestCLISendOptions(t *testing.T) {
	opts := CLISendOptions{
		Token:   "test-token",
		Message: "test-message",
		Title:   "test-title",
		Topic:   "test-topic",
		Retry:   2,
	}

	assert.Equal(t, "test-token", opts.Token)
	assert.Equal(t, "test-message", opts.Message)
	assert.Equal(t, "test-title", opts.Title)
	assert.Equal(t, "test-topic", opts.Topic)
	assert.Equal(t, 2, opts.Retry)
}

func TestNewAndroidRequest(t *testing.T) {
	tests := []struct {
		name       string
		opts       CLISendOptions
		wantTo     string
		wantFids   []string
		wantTopic  string
		wantTokens []string
	}{
		{
			name:     "fid only",
			opts:     CLISendOptions{Fid: "test-fid", Message: "hello"},
			wantFids: []string{"test-fid"},
		},
		{
			name:   "token only keeps existing behavior",
			opts:   CLISendOptions{Token: "test-token", Message: "hello"},
			wantTo: "test-token",
		},
		{
			name:      "token, fid and topic",
			opts:      CLISendOptions{Token: "test-token", Fid: "test-fid", Topic: "news"},
			wantTo:    "test-token",
			wantFids:  []string{"test-fid"},
			wantTopic: "news",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := newAndroidRequest(tt.opts)

			assert.Equal(t, core.PlatFormAndroid, req.Platform)
			assert.Equal(t, tt.opts.Message, req.Message)
			assert.Equal(t, tt.wantTo, req.To)
			assert.Equal(t, tt.wantFids, req.Fids)
			assert.Equal(t, tt.wantTopic, req.Topic)
			assert.Equal(t, tt.wantTokens, req.Tokens)
		})
	}
}

func TestApplyRetry(t *testing.T) {
	tests := []struct {
		name         string
		configMax    int
		retry        int
		wantReqRetry int
		wantMax      int
	}{
		{
			name:         "raises config default of zero",
			configMax:    0,
			retry:        3,
			wantReqRetry: 3,
			wantMax:      3,
		},
		{name: "lowers higher config value", configMax: 5, retry: 2, wantReqRetry: 2, wantMax: 2},
		{name: "zero keeps config value", configMax: 4, retry: 0, wantReqRetry: 0, wantMax: 4},
		{name: "negative keeps config value", configMax: 4, retry: -1, wantReqRetry: 0, wantMax: 4},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := &notify.PushNotification{}
			maxRetry := tt.configMax

			applyRetry(req, &maxRetry, tt.retry)

			assert.Equal(t, tt.wantReqRetry, req.Retry)
			assert.Equal(t, tt.wantMax, maxRetry)
		})
	}
}

func TestSendNotification_UnsupportedPlatform(t *testing.T) {
	// Test that unsupported platform is handled
	// Note: This would call logx.LogError.Fatalf in production,
	// so we can't easily test it without mocking.
	// This test mainly documents the expected behavior.
	assert.Equal(t, 1, core.PlatFormIos)
	assert.Equal(t, 2, core.PlatFormAndroid)
	assert.Equal(t, 3, core.PlatFormHuawei)
}
