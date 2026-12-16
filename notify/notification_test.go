package notify

import (
	"errors"
	"fmt"
	"testing"

	"github.com/appleboy/gorush/config"
	"github.com/appleboy/gorush/core"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	testHuaweiAppID     = "app-id"
	testHuaweiAppSecret = "app-secret"
)

func TestCorrectConf(t *testing.T) {
	cfg, _ := config.LoadConf()

	cfg.Android.Enabled = true
	cfg.Android.Credential = "xxxxx"

	cfg.Ios.Enabled = true
	cfg.Ios.KeyPath = testKeyPath

	err := CheckPushConf(cfg)

	require.NoError(t, err)
}

func TestSetProxyURL(t *testing.T) {
	err := SetProxy("87.236.233.92:8080")
	require.Error(t, err)
	assert.Equal(t, "parse \"87.236.233.92:8080\": invalid URI for request", err.Error())

	err = SetProxy("a.html")
	require.Error(t, err)

	err = SetProxy("http://87.236.233.92:8080")
	require.NoError(t, err)
}

// Tests for refactored helper functions

func TestCheckIOSConf(t *testing.T) {
	cfg, _ := config.LoadConf()

	// iOS disabled - should pass
	cfg.Ios.Enabled = false
	err := checkIOSConf(cfg)
	require.NoError(t, err)

	// iOS enabled but missing key path and base64
	cfg.Ios.Enabled = true
	cfg.Ios.KeyPath = ""
	cfg.Ios.KeyBase64 = ""
	err = checkIOSConf(cfg)
	require.Error(t, err)
	assert.Equal(t, "missing iOS certificate key", err.Error())

	// iOS enabled with valid key path
	cfg.Ios.KeyPath = testKeyPath
	err = checkIOSConf(cfg)
	require.NoError(t, err)

	// iOS enabled with key base64 (no key path)
	cfg.Ios.KeyPath = ""
	cfg.Ios.KeyBase64 = "some-base64-data"
	err = checkIOSConf(cfg)
	require.NoError(t, err)

	// iOS enabled with non-existent file
	cfg.Ios.KeyPath = "non-existent-file.pem"
	cfg.Ios.KeyBase64 = ""
	err = checkIOSConf(cfg)
	require.Error(t, err)
	assert.Equal(t, "certificate file does not exist", err.Error())
}

func TestCheckAndroidConf(t *testing.T) {
	cfg, _ := config.LoadConf()

	// Android disabled - should pass
	cfg.Android.Enabled = false
	err := checkAndroidConf(cfg)
	require.NoError(t, err)

	// Android enabled but no credentials
	cfg.Android.Enabled = true
	cfg.Android.Credential = ""
	cfg.Android.KeyPath = ""
	// Clear environment variable for this test
	t.Setenv("GOOGLE_APPLICATION_CREDENTIALS", "")
	err = checkAndroidConf(cfg)
	require.Error(t, err)
	assert.Equal(t, "missing fcm credential data", err.Error())

	// Android enabled with credential
	cfg.Android.Credential = "some-credential"
	err = checkAndroidConf(cfg)
	require.NoError(t, err)

	// Android enabled with key path
	cfg.Android.Credential = ""
	cfg.Android.KeyPath = "/path/to/key.json"
	err = checkAndroidConf(cfg)
	require.NoError(t, err)
}

func TestCheckHuaweiConf(t *testing.T) {
	cfg, _ := config.LoadConf()

	// Huawei disabled - should pass
	cfg.Huawei.Enabled = false
	err := checkHuaweiConf(cfg)
	require.NoError(t, err)

	// Huawei enabled but missing app secret
	cfg.Huawei.Enabled = true
	cfg.Huawei.AppSecret = ""
	cfg.Huawei.AppID = testHuaweiAppID
	err = checkHuaweiConf(cfg)
	require.Error(t, err)
	assert.Equal(t, "missing huawei app secret", err.Error())

	// Huawei enabled but missing app id
	cfg.Huawei.AppSecret = testHuaweiAppSecret
	cfg.Huawei.AppID = ""
	err = checkHuaweiConf(cfg)
	require.Error(t, err)
	assert.Equal(t, "missing huawei app id", err.Error())

	// Huawei enabled with all credentials
	cfg.Huawei.AppSecret = testHuaweiAppSecret
	cfg.Huawei.AppID = testHuaweiAppID
	err = checkHuaweiConf(cfg)
	require.NoError(t, err)
}

func TestCheckPushConfNoPlatformEnabled(t *testing.T) {
	cfg, _ := config.LoadConf()

	cfg.Ios.Enabled = false
	cfg.Android.Enabled = false
	cfg.Huawei.Enabled = false

	err := CheckPushConf(cfg)
	require.Error(t, err)
	assert.Equal(t, "please enable iOS, Android or Huawei config in yml config", err.Error())
}

func TestCheckPushConfAllPlatformsValid(t *testing.T) {
	cfg, _ := config.LoadConf()

	cfg.Ios.Enabled = true
	cfg.Ios.KeyPath = testKeyPath

	cfg.Android.Enabled = true
	cfg.Android.Credential = "some-credential"

	cfg.Huawei.Enabled = true
	cfg.Huawei.AppSecret = testHuaweiAppSecret
	cfg.Huawei.AppID = testHuaweiAppID

	err := CheckPushConf(cfg)
	require.NoError(t, err)
}

func testFids(n int) []string {
	return testTargets("fid", n)
}

func testTokens(n int) []string {
	return testTargets("token", n)
}

func testTargets(prefix string, n int) []string {
	targets := make([]string, n)
	for i := range targets {
		targets[i] = fmt.Sprintf("%s%d", prefix, i)
	}
	return targets
}

func TestCheckMessageFids(t *testing.T) {
	tests := []struct {
		name    string
		req     *PushNotification
		wantErr string
	}{
		{
			name: "android fids only",
			req: &PushNotification{
				Platform: core.PlatFormAndroid,
				Fids:     []string{"fid1"},
			},
		},
		{
			name: "android tokens and fids",
			req: &PushNotification{
				Platform: core.PlatFormAndroid,
				Tokens:   []string{"token1"},
				Fids:     []string{"fid1"},
			},
		},
		{
			name: "android topic and fids",
			req: &PushNotification{
				Platform: core.PlatFormAndroid,
				Topic:    "news",
				Fids:     []string{"fid1"},
			},
		},
		{
			name: "android combined 500 is allowed",
			req: &PushNotification{
				Platform: core.PlatFormAndroid,
				Tokens:   testTokens(250),
				Fids:     testFids(250),
			},
		},
		{
			name: "android combined over 500 is rejected",
			req: &PushNotification{
				Platform: core.PlatFormAndroid,
				Tokens:   testTokens(300),
				Fids:     testFids(201),
			},
			wantErr: "you can specify up to 500 device registration tokens per invocation",
		},
		{
			name: "android fids over 500 is rejected",
			req: &PushNotification{
				Platform: core.PlatFormAndroid,
				Fids:     testFids(501),
			},
			wantErr: "you can specify up to 500 device registration tokens per invocation",
		},
		{
			name: "android topic plus 500 targets is rejected",
			req: &PushNotification{
				Platform: core.PlatFormAndroid,
				Topic:    "news",
				Fids:     testFids(500),
			},
			wantErr: "you can specify up to 500 device registration tokens per invocation",
		},
		{
			name: "android empty fid is rejected",
			req: &PushNotification{
				Platform: core.PlatFormAndroid,
				Tokens:   []string{"token1"},
				Fids:     []string{"fid1", ""},
			},
			wantErr: "the fid cannot be empty",
		},
		{
			name: "android empty token among valid ones is rejected",
			req: &PushNotification{
				Platform: core.PlatFormAndroid,
				Tokens:   []string{"token1", ""},
			},
			wantErr: "the device token cannot be empty",
		},
		{
			name: "ios with fids is rejected",
			req: &PushNotification{
				Platform: core.PlatFormIos,
				Tokens:   []string{"x"},
				Fids:     []string{"abc"},
			},
			wantErr: "fids is only supported for Android (FCM)",
		},
		{
			name: "huawei with fids is rejected",
			req: &PushNotification{
				Platform: core.PlatFormHuawei,
				Tokens:   []string{"x"},
				Fids:     []string{"abc"},
			},
			wantErr: "fids is only supported for Android (FCM)",
		},
		{
			name: "android with no tokens, fids or topic is rejected",
			req: &PushNotification{
				Platform: core.PlatFormAndroid,
			},
			wantErr: "please provide at least one device token",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := CheckMessage(tt.req)
			if tt.wantErr == "" {
				require.NoError(t, err)
				return
			}
			require.EqualError(t, err, tt.wantErr)
		})
	}
}

func TestMakeErrorLogsIncludesFids(t *testing.T) {
	cfg, _ := config.LoadConf()
	cfg.Log.HideToken = false

	req := &PushNotification{
		Platform: core.PlatFormAndroid,
		Tokens:   []string{"t1"},
		Fids:     []string{"f1", "f2"},
		Message:  "hello",
	}

	logs := makeErrorLogs(cfg, req, errors.New("boom"))
	require.Len(t, logs, 3)
	for i, want := range []string{"t1", "f1", "f2"} {
		assert.Equal(t, core.FailedPush, logs[i].Type)
		assert.Equal(t, want, logs[i].Token)
	}
}

func TestSendNotificationRejectsFidsOnNonAndroid(t *testing.T) {
	for _, platform := range []int{core.PlatFormIos, core.PlatFormHuawei} {
		cfg, _ := config.LoadConf()
		cfg.Log.HideToken = false
		// enabled with no credentials: reaching the platform push would fail
		// differently, so the error below proves the guard ran first
		cfg.Ios.Enabled = true
		cfg.Huawei.Enabled = true

		req := &PushNotification{
			Platform: platform,
			Tokens:   []string{"x"},
			Fids:     []string{"abc"},
			Message:  "hi",
		}

		resp, err := SendNotification(t.Context(), req, cfg)
		require.EqualError(t, err, "fids is only supported for Android (FCM)")
		require.NotNil(t, resp)
		require.Len(t, resp.Logs, 2)
		assert.Equal(t, "x", resp.Logs[0].Token)
		assert.Equal(t, "abc", resp.Logs[1].Token)
		for _, l := range resp.Logs {
			assert.Equal(t, core.FailedPush, l.Type)
			assert.Equal(t, "fids is only supported for Android (FCM)", l.Error)
		}
	}
}

func TestMakeErrorLogsHidesFids(t *testing.T) {
	cfg, _ := config.LoadConf()
	cfg.Log.HideToken = true

	req := &PushNotification{
		Platform: core.PlatFormAndroid,
		Fids:     []string{"secret-installation-id"},
	}

	logs := makeErrorLogs(cfg, req, errors.New("boom"))
	require.Len(t, logs, 1)
	assert.NotEqual(t, "secret-installation-id", logs[0].Token)
	assert.NotContains(t, logs[0].Token, "installation")
}
