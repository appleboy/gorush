package notify

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/appleboy/gorush/config"
	"github.com/appleboy/gorush/logx"

	"github.com/appleboy/go-httpclient"
)

// InitFeedbackClient configures the HTTP client used by DispatchFeedback.
//
// When cfg.Core.FeedbackSecret is set, every feedback request is signed per the
// Standard Webhooks spec (https://www.standardwebhooks.com/) with the
// webhook-id, webhook-timestamp and webhook-signature headers. The secret must
// be base64, optionally prefixed with "whsec_". When the secret is empty, a
// plain client is used and requests are unchanged.
func InitFeedbackClient(cfg *config.ConfYaml) error {
	if cfg.Core.FeedbackSecret == "" {
		feedbackClient = &http.Client{Transport: transport}
		return nil
	}

	client, err := httpclient.NewAuthClient(
		httpclient.AuthModeStandardWebhooks,
		cfg.Core.FeedbackSecret,
		httpclient.WithTransport(transport),
	)
	if err != nil {
		return fmt.Errorf(
			"invalid core.feedback_secret (expected base64, optionally prefixed with \"whsec_\"): %w",
			err,
		)
	}

	feedbackClient = client
	return nil
}

// extractHeaders converts a slice of strings to a map of strings.
func extractHeaders(headers []string) map[string]string {
	result := make(map[string]string)
	for _, header := range headers {
		parts := strings.SplitN(header, ":", 2)
		if len(parts) == 2 {
			result[parts[0]] = parts[1]
		}
	}
	return result
}

// DispatchFeedback sends a feedback log entry to a specified URL via an HTTP POST request.
//
// Parameters:
//   - ctx: The context for the HTTP request.
//   - log: The log entry to be sent as feedback.
//   - url: The destination URL for the feedback.
//   - timeout: The timeout duration for the HTTP request in seconds.
//   - header: A slice of strings representing additional headers to be included in the request.
//
// Returns:
//   - error: An error if the request fails or the response status is not OK.
func DispatchFeedback(
	ctx context.Context,
	log logx.LogPushEntry,
	url string,
	timeout int64,
	header []string,
) error {
	if url == "" {
		return errors.New("url can't be empty")
	}

	payload, err := json.Marshal(log)
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(ctx, time.Duration(timeout)*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewBuffer(payload))
	if err != nil {
		return err
	}

	headers := extractHeaders(header)
	for k, v := range headers {
		req.Header.Set(k, strings.TrimSpace(v))
	}

	req.Header.Set("Content-Type", "application/json; charset=utf-8")

	// The context timeout above bounds the request; feedbackClient is shared
	// across workers and must not be mutated here.
	resp, err := feedbackClient.Do(req)

	if resp != nil {
		defer resp.Body.Close()
	}

	if err != nil {
		return err
	}

	if resp.StatusCode != http.StatusOK {
		return errors.New("failed to send feedback")
	}

	return nil
}
