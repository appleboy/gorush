package app

import (
	"context"

	"github.com/appleboy/gorush/config"
	"github.com/appleboy/gorush/core"
	"github.com/appleboy/gorush/logx"
	"github.com/appleboy/gorush/notify"
	"github.com/appleboy/gorush/status"
)

// CLISendOptions contains options for sending notifications via CLI.
type CLISendOptions struct {
	Token   string
	Fid     string // Firebase Installation ID, Android only
	Message string
	Title   string
	Topic   string
	Retry   int
}

// applyRetry applies the CLI --retry value to the request and the platform's
// max retry config. The push functions only honor req.Retry when it is lower
// than the configured max_retry, so the config limit is set as well to let the
// CLI flag raise it above the config default (0).
func applyRetry(req *notify.PushNotification, maxRetry *int, retry int) {
	if retry <= 0 {
		return
	}
	req.Retry = retry
	*maxRetry = retry
}

// newAndroidRequest builds the Android push request from CLI options.
func newAndroidRequest(opts CLISendOptions) *notify.PushNotification {
	req := &notify.PushNotification{
		Platform: core.PlatFormAndroid,
		Message:  opts.Message,
		Title:    opts.Title,
	}

	if opts.Token != "" {
		req.To = opts.Token
	}

	if opts.Fid != "" {
		req.Fids = []string{opts.Fid}
	}

	if opts.Topic != "" {
		req.Topic = opts.Topic
	}

	return req
}

// SendAndroidNotification sends an Android notification via CLI.
func SendAndroidNotification(ctx context.Context, cfg *config.ConfYaml, opts CLISendOptions) error {
	cfg.Android.Enabled = true

	req := newAndroidRequest(opts)

	applyRetry(req, &cfg.Android.MaxRetry, opts.Retry)

	if err := status.InitAppStatus(cfg); err != nil {
		return err
	}

	if _, err := notify.PushToAndroid(ctx, req, cfg); err != nil {
		return err
	}

	return nil
}

// SendHuaweiNotification sends a Huawei notification via CLI.
func SendHuaweiNotification(ctx context.Context, cfg *config.ConfYaml, opts CLISendOptions) error {
	cfg.Huawei.Enabled = true

	req := &notify.PushNotification{
		Platform: core.PlatFormHuawei,
		Message:  opts.Message,
		Title:    opts.Title,
	}

	if opts.Token != "" {
		req.Tokens = []string{opts.Token}
	}

	// FIDs are Android-only; set them so CheckMessage rejects --fid here.
	if opts.Fid != "" {
		req.Fids = []string{opts.Fid}
	}

	if opts.Topic != "" {
		req.To = opts.Topic
	}

	applyRetry(req, &cfg.Huawei.MaxRetry, opts.Retry)

	if err := notify.CheckMessage(req); err != nil {
		return err
	}

	if err := status.InitAppStatus(cfg); err != nil {
		return err
	}

	if _, err := notify.PushToHuawei(ctx, req, cfg); err != nil {
		return err
	}

	return nil
}

// SendIOSNotification sends an iOS notification via CLI.
func SendIOSNotification(ctx context.Context, cfg *config.ConfYaml, opts CLISendOptions) error {
	cfg.Ios.Enabled = true

	req := &notify.PushNotification{
		Platform: core.PlatFormIos,
		Message:  opts.Message,
		Title:    opts.Title,
	}

	if opts.Token != "" {
		req.Tokens = []string{opts.Token}
	}

	// FIDs are Android-only; set them so CheckMessage rejects --fid here.
	if opts.Fid != "" {
		req.Fids = []string{opts.Fid}
	}

	if opts.Topic != "" {
		req.Topic = opts.Topic
	}

	applyRetry(req, &cfg.Ios.MaxRetry, opts.Retry)

	if err := notify.CheckMessage(req); err != nil {
		return err
	}

	if err := status.InitAppStatus(cfg); err != nil {
		return err
	}

	if err := notify.InitAPNSClient(ctx, cfg); err != nil {
		return err
	}

	if _, err := notify.PushToIOS(ctx, req, cfg); err != nil {
		return err
	}

	return nil
}

// SendNotification sends a notification based on platform type.
func SendNotification(
	ctx context.Context,
	platform int,
	cfg *config.ConfYaml,
	opts CLISendOptions,
) error {
	switch platform {
	case core.PlatFormAndroid:
		return SendAndroidNotification(ctx, cfg, opts)
	case core.PlatFormHuawei:
		return SendHuaweiNotification(ctx, cfg, opts)
	case core.PlatFormIos:
		return SendIOSNotification(ctx, cfg, opts)
	default:
		logx.LogError.Fatalf("unsupported platform: %d", platform)
		return nil
	}
}
