package notify

import (
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/appleboy/gorush/config"
	"github.com/appleboy/gorush/logx"

	"github.com/appleboy/go-httpclient"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEmptyFeedbackURL(t *testing.T) {
	cfg, _ := config.LoadConf()
	logEntry := logx.LogPushEntry{
		ID:       "",
		Type:     "",
		Platform: "",
		Token:    "",
		Message:  "",
		Error:    "",
	}

	err := DispatchFeedback(
		t.Context(),
		logEntry,
		cfg.Core.FeedbackURL,
		cfg.Core.FeedbackTimeout,
		cfg.Core.FeedbackHeader,
	)
	require.Error(t, err)
}

func TestHTTPErrorInFeedbackCall(t *testing.T) {
	cfg, _ := config.LoadConf()
	cfg.Core.FeedbackURL = "http://test.example.com/api/"
	logEntry := logx.LogPushEntry{
		ID:       "",
		Type:     "",
		Platform: "",
		Token:    "",
		Message:  "",
		Error:    "",
	}

	err := DispatchFeedback(
		t.Context(),
		logEntry,
		cfg.Core.FeedbackURL,
		cfg.Core.FeedbackTimeout,
		cfg.Core.FeedbackHeader,
	)
	require.Error(t, err)
}

func TestSuccessfulFeedbackCall(t *testing.T) {
	// Mock http server
	httpMock := httptest.NewServer(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/dispatch" {
				// check http header
				if r.Header.Get("x-gorush-token") != "1234" {
					panic("x-gorush-token header is not set")
				}

				w.Header().Add("Content-Type", "application/json")
				_, err := w.Write([]byte(`{}`))
				if err != nil {
					log.Println(err)
					panic(err)
				}
			}
		}),
	)
	defer httpMock.Close()

	cfg, _ := config.LoadConf()
	cfg.Core.FeedbackURL = httpMock.URL + "/dispatch"
	cfg.Core.FeedbackHeader = []string{
		"x-gorush-token: 1234",
	}
	logEntry := logx.LogPushEntry{
		ID:       "",
		Type:     "",
		Platform: "",
		Token:    "",
		Message:  "",
		Error:    "",
	}

	err := DispatchFeedback(
		t.Context(),
		logEntry,
		cfg.Core.FeedbackURL,
		cfg.Core.FeedbackTimeout,
		cfg.Core.FeedbackHeader,
	)
	require.NoError(t, err)
}

const testFeedbackSecret = "whsec_MfKQ9r8GKYqrTwjUPD8ILPZIo2LaLaSw"

// useFeedbackSecret initializes feedbackClient with secret and restores the
// previous client when the test ends.
func useFeedbackSecret(t *testing.T, secret string) *config.ConfYaml {
	t.Helper()
	prev := feedbackClient
	t.Cleanup(func() { feedbackClient = prev })

	cfg, err := config.LoadConf()
	require.NoError(t, err)
	cfg.Core.FeedbackSecret = secret
	require.NoError(t, InitFeedbackClient(cfg))
	return cfg
}

type capturedFeedback struct {
	header    http.Header
	body      []byte
	verifyErr error
}

// newFeedbackReceiver starts a mock receiver that verifies requests with
// verifySecret (when non-empty) and records what it saw.
func newFeedbackReceiver(t *testing.T, verifySecret string) (*httptest.Server, *capturedFeedback) {
	t.Helper()
	got := &capturedFeedback{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got.header = r.Header.Clone()
		if verifySecret != "" {
			got.verifyErr = httpclient.NewAuthConfig(
				httpclient.AuthModeStandardWebhooks, verifySecret,
			).Verify(r)
		}
		got.body, _ = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(srv.Close)
	return srv, got
}

func TestFeedbackSignedWithSecret(t *testing.T) {
	cfg := useFeedbackSecret(t, testFeedbackSecret)
	srv, got := newFeedbackReceiver(t, testFeedbackSecret)

	entry := logx.LogPushEntry{Token: "abc", Error: "bad token"}
	err := DispatchFeedback(
		t.Context(),
		entry,
		srv.URL,
		cfg.Core.FeedbackTimeout,
		[]string{"x-gorush-token:1234"},
	)
	require.NoError(t, err)

	require.NoError(t, got.verifyErr)
	assert.True(t, strings.HasPrefix(got.header.Get("webhook-id"), "msg_"))
	assert.True(t, strings.HasPrefix(got.header.Get("webhook-signature"), "v1,"))
	ts, err := strconv.ParseInt(got.header.Get("webhook-timestamp"), 10, 64)
	require.NoError(t, err)
	assert.InDelta(t, time.Now().Unix(), ts, 5)
	assert.Equal(t, "1234", got.header.Get("x-gorush-token"))

	want, err := json.Marshal(entry)
	require.NoError(t, err)
	assert.Equal(t, want, got.body)
}

func TestFeedbackWrongSecretFailsVerification(t *testing.T) {
	cfg := useFeedbackSecret(t, testFeedbackSecret)
	srv, got := newFeedbackReceiver(t, "whsec_dGhpcyBpcyBhIGRpZmZlcmVudCBzZWNyZXQ=")

	err := DispatchFeedback(
		t.Context(),
		logx.LogPushEntry{Token: "abc"},
		srv.URL,
		cfg.Core.FeedbackTimeout,
		nil,
	)
	require.NoError(t, err)
	require.Error(t, got.verifyErr)
}

func TestFeedbackUnsignedWithoutSecret(t *testing.T) {
	cfg := useFeedbackSecret(t, "")
	srv, got := newFeedbackReceiver(t, "")

	err := DispatchFeedback(
		t.Context(),
		logx.LogPushEntry{Token: "abc"},
		srv.URL,
		cfg.Core.FeedbackTimeout,
		[]string{"x-gorush-token:1234"},
	)
	require.NoError(t, err)

	assert.Equal(t, "1234", got.header.Get("x-gorush-token"))
	assert.Empty(t, got.header.Get("webhook-id"))
	assert.Empty(t, got.header.Get("webhook-timestamp"))
	assert.Empty(t, got.header.Get("webhook-signature"))
}

func TestInitFeedbackClientInvalidSecret(t *testing.T) {
	prev := feedbackClient
	t.Cleanup(func() { feedbackClient = prev })

	cfg, err := config.LoadConf()
	require.NoError(t, err)
	cfg.Core.FeedbackSecret = "not base64!"

	err = InitFeedbackClient(cfg)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "core.feedback_secret")
	assert.NotContains(t, err.Error(), "not base64!")
	assert.Same(t, prev, feedbackClient)
}
