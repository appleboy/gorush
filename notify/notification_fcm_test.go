package notify

import (
	"errors"
	"os"
	"reflect"
	"testing"

	"firebase.google.com/go/v4/messaging"
	"github.com/appleboy/gorush/config"
	"github.com/appleboy/gorush/core"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMissingAndroidCredential(t *testing.T) {
	cfg, _ := config.LoadConf()

	cfg.Android.Enabled = true
	cfg.Android.Credential = ""

	err := CheckPushConf(cfg)

	require.Error(t, err)
	assert.Equal(t, "missing fcm credential data", err.Error())
}

func TestMissingKeyForInitFCMClient(t *testing.T) {
	cfg, _ := config.LoadConf()
	cfg.Android.Credential = ""
	cfg.Android.KeyPath = ""
	client, err := InitFCMClient(t.Context(), cfg)

	assert.Nil(t, client)
	require.Error(t, err)
	assert.Equal(t, "missing fcm credential data", err.Error())
}

func TestPushToAndroidWrongToken(t *testing.T) {
	cfg, _ := config.LoadConf()

	cfg.Android.Enabled = true
	cfg.Android.Credential = os.Getenv("FCM_CREDENTIAL")

	req := &PushNotification{
		Tokens:   []string{"aaaaaa", "bbbbb"},
		Platform: core.PlatFormAndroid,
		Message:  "Welcome",
	}

	// Android Success count: 0, Failure count: 2
	resp, err := PushToAndroid(t.Context(), req, cfg)
	require.NoError(t, err)
	assert.Len(t, resp.Logs, 2)
}

// assertPushToAndroidTestToken pushes to FCM_TEST_TOKEN using the given log
// format. The test token is a well-formed but unregistered FCM token (the
// router tests rely on this too), so FCM accepts the request and reports one
// per-token failure, which must be returned as a single failed-push log.
func assertPushToAndroidTestToken(t *testing.T, logFormat string) {
	t.Helper()

	cfg, _ := config.LoadConf()

	cfg.Android.Enabled = true
	cfg.Android.Credential = os.Getenv("FCM_CREDENTIAL")
	cfg.Log.Format = logFormat

	req := &PushNotification{
		Tokens:   []string{os.Getenv("FCM_TEST_TOKEN")},
		Platform: core.PlatFormAndroid,
		Message:  "Welcome",
	}

	resp, err := PushToAndroid(t.Context(), req, cfg)
	require.NoError(t, err)
	require.Len(t, resp.Logs, 1)
	assert.Equal(t, core.FailedPush, resp.Logs[0].Type)
	assert.Equal(t, "android", resp.Logs[0].Platform)
	assert.Equal(t, "Welcome", resp.Logs[0].Message)
	assert.NotEmpty(t, resp.Logs[0].Error)
}

func TestPushToAndroidRightTokenForJSONLog(t *testing.T) {
	assertPushToAndroidTestToken(t, "json")
}

func TestPushToAndroidRightTokenForStringLog(t *testing.T) {
	assertPushToAndroidTestToken(t, "string")
}

func TestFCMMessage(t *testing.T) {
	var err error

	// the message must specify at least one registration ID
	req := &PushNotification{
		Message: "Test",
		Tokens:  []string{},
	}

	err = CheckMessage(req)
	require.Error(t, err)

	// ignore check token length if send topic message
	req = &PushNotification{
		Message:  "Test",
		Platform: core.PlatFormAndroid,
		Topic:    "/topics/foo-bar",
	}

	err = CheckMessage(req)
	require.NoError(t, err)

	// "condition": "'dogs' in topics || 'cats' in topics",
	req = &PushNotification{
		Message:   "Test",
		Platform:  core.PlatFormAndroid,
		Condition: "'dogs' in topics || 'cats' in topics",
	}

	err = CheckMessage(req)
	require.NoError(t, err)

	// the message may specify at most 1000 registration IDs
	req = &PushNotification{
		Message:  "Test",
		Platform: core.PlatFormAndroid,
		Tokens:   testTokens(501),
	}

	err = CheckMessage(req)
	require.EqualError(t, err,
		"you can specify up to 500 device registration tokens per invocation")

	// Pass
	req = &PushNotification{
		Message:  "Test",
		Platform: core.PlatFormAndroid,
		Tokens:   []string{"XXXXXXXXX"},
	}

	err = CheckMessage(req)
	require.NoError(t, err)
}

func TestAndroidNotificationStructure(t *testing.T) {
	test := "test"
	req := &PushNotification{
		Tokens:         []string{"a", "b"},
		Message:        "Welcome",
		To:             test,
		Priority:       HIGH,
		MutableContent: true,
		Title:          test,
		Sound:          test,
		Data: D{
			"a": "1",
			"b": 2,
			"json": map[string]any{
				"c": "3",
				"d": 4,
			},
		},
		Notification: &messaging.Notification{
			Title: test,
			Body:  "",
		},
	}

	messages := GetAndroidNotification(req)

	assert.Equal(t, test, messages[0].Notification.Title)
	assert.Equal(t, "Welcome", messages[0].Notification.Body)
	assert.Equal(t, "1", messages[0].Data["a"])
	assert.Equal(t, "2", messages[0].Data["b"])
	assert.JSONEq(t, `{"c":"3","d":4}`, messages[0].Data["json"])
	assert.NotNil(t, messages[0].APNS)
	assert.Equal(t, req.Sound, messages[0].APNS.Payload.Aps.Sound)
	assert.Equal(t, req.MutableContent, messages[0].APNS.Payload.Aps.MutableContent)

	// test empty body
	req = &PushNotification{
		Tokens: []string{"a", "b"},
		To:     test,
		Notification: &messaging.Notification{
			Body: "",
		},
	}
	messages = GetAndroidNotification(req)

	assert.Empty(t, messages[0].Notification.Body)
}

func TestAndroidBackgroundNotificationStructure(t *testing.T) {
	data := map[string]any{
		"a": "1",
		"b": 2,
		"json": map[string]any{
			"c": "3",
			"d": 4,
		},
	}
	req := &PushNotification{
		Tokens:           []string{"a", "b"},
		Priority:         HIGH,
		ContentAvailable: true,
		Data:             data,
	}

	messages := GetAndroidNotification(req)

	assert.Equal(t, "1", messages[0].Data["a"])
	assert.Equal(t, "2", messages[0].Data["b"])
	assert.JSONEq(t, `{"c":"3","d":4}`, messages[0].Data["json"])
	assert.NotNil(t, messages[0].APNS)
	assert.Equal(t, req.ContentAvailable, messages[0].APNS.Payload.Aps.ContentAvailable)
	assert.True(t, reflect.DeepEqual(data, messages[0].APNS.Payload.Aps.CustomData))
}

// Tests for refactored helper functions

func TestSetupFCMNotification(t *testing.T) {
	tests := []struct {
		name        string
		req         *PushNotification
		wantTitle   string
		wantBody    string
		wantImage   string
		wantMutable bool
	}{
		{
			name: "title message and image",
			req: &PushNotification{
				Tokens:  []string{"token"},
				Title:   "Test Title",
				Message: "Test Message",
				Image:   "https://example.com/image.png",
			},
			wantTitle: "Test Title",
			wantBody:  "Test Message",
			wantImage: "https://example.com/image.png",
		},
		{
			name: "mutable content",
			req: &PushNotification{
				Tokens:         []string{"token"},
				Title:          "Title",
				MutableContent: true,
			},
			wantTitle:   "Title",
			wantMutable: true,
		},
		{
			name: "empty notification fields",
			req: &PushNotification{
				Tokens: []string{"token"},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			messages := GetAndroidNotification(tt.req)
			if len(messages) > 0 {
				msg := messages[0]
				if tt.wantTitle != "" {
					assert.Equal(t, tt.wantTitle, msg.Notification.Title)
				}
				if tt.wantBody != "" {
					assert.Equal(t, tt.wantBody, msg.Notification.Body)
				}
				if tt.wantImage != "" {
					assert.Equal(t, tt.wantImage, msg.Notification.ImageURL)
				}
				if tt.wantMutable {
					assert.NotNil(t, msg.APNS)
					assert.True(t, msg.APNS.Payload.Aps.MutableContent)
				}
			}
		})
	}
}

func TestSetupFCMContentAvailable(t *testing.T) {
	data := D{"key": "value"}
	req := &PushNotification{
		Tokens:           []string{"token"},
		ContentAvailable: true,
		Data:             data,
	}

	messages := GetAndroidNotification(req)
	assert.Len(t, messages, 1)
	msg := messages[0]

	assert.NotNil(t, msg.APNS)
	assert.Equal(t, "5", msg.APNS.Headers["apns-priority"])
	assert.True(t, msg.APNS.Payload.Aps.ContentAvailable)
	assert.Equal(t, data, D(msg.APNS.Payload.Aps.CustomData))
}

func TestSetAPNSSound(t *testing.T) {
	tests := []struct {
		name      string
		req       *PushNotification
		wantSound string
	}{
		{
			name: "sound with no existing APNS",
			req: &PushNotification{
				Tokens: []string{"token"},
				Sound:  "default",
			},
			wantSound: "default",
		},
		{
			name: "sound with existing APNS from mutable content",
			req: &PushNotification{
				Tokens:         []string{"token"},
				Title:          "Title",
				MutableContent: true,
				Sound:          "custom.aiff",
			},
			wantSound: "custom.aiff",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			messages := GetAndroidNotification(tt.req)
			if len(messages) > 0 {
				msg := messages[0]
				assert.NotNil(t, msg.APNS)
				assert.Equal(t, tt.wantSound, msg.APNS.Payload.Aps.Sound)
			}
		})
	}
}

func TestSetupFCMSound(t *testing.T) {
	req := &PushNotification{
		Tokens:   []string{"token"},
		Sound:    "test.aiff",
		Priority: HIGH,
	}

	messages := GetAndroidNotification(req)
	assert.Len(t, messages, 1)
	msg := messages[0]

	// Check APNS sound is set
	assert.NotNil(t, msg.APNS)
	assert.Equal(t, "test.aiff", msg.APNS.Payload.Aps.Sound)

	// Check Android config is set with sound
	assert.NotNil(t, msg.Android)
	assert.Equal(t, "test.aiff", msg.Android.Notification.Sound)
	assert.Equal(t, HIGH, msg.Android.Priority)
}

func TestSetupFCMSoundWithAndroidConfig(t *testing.T) {
	tests := []struct {
		name      string
		android   *messaging.AndroidConfig
		wantSound string
	}{
		{
			name:      "android config without notification",
			android:   &messaging.AndroidConfig{CollapseKey: "key"},
			wantSound: "alert",
		},
		{
			name: "android notification without sound",
			android: &messaging.AndroidConfig{
				Notification: &messaging.AndroidNotification{ChannelID: "alerts"},
			},
			wantSound: "alert",
		},
		{
			name: "explicit android sound is kept",
			android: &messaging.AndroidConfig{
				Notification: &messaging.AndroidNotification{Sound: "chime"},
			},
			wantSound: "chime",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := &PushNotification{
				Tokens:  []string{"token"},
				Sound:   "alert",
				Android: tt.android,
			}

			messages := GetAndroidNotification(req)
			assert.Len(t, messages, 1)
			msg := messages[0]
			assert.NotNil(t, msg.Android)
			assert.NotNil(t, msg.Android.Notification)
			assert.Equal(t, tt.wantSound, msg.Android.Notification.Sound)
			assert.Equal(t, "alert", msg.APNS.Payload.Aps.Sound)
		})
	}
}

func TestConvertDataToStringMap(t *testing.T) {
	tests := []struct {
		name string
		data D
		want map[string]string
	}{
		{
			name: "empty data",
			data: D{},
			want: nil,
		},
		{
			name: "string values",
			data: D{"key1": "value1", "key2": "value2"},
			want: map[string]string{"key1": "value1", "key2": "value2"},
		},
		{
			name: "mixed values",
			data: D{"str": "text", "num": 42, "bool": true},
			want: map[string]string{"str": "text", "num": "42", "bool": "true"},
		},
		{
			name: "nested object",
			data: D{"nested": map[string]any{"a": 1}},
			want: map[string]string{"nested": `{"a":1}`},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := convertDataToStringMap(tt.data)
			if tt.want == nil {
				assert.Nil(t, got)
			} else {
				assert.Equal(t, tt.want, got)
			}
		})
	}
}

func TestBuildFCMMessage(t *testing.T) {
	req := &PushNotification{
		Tokens: []string{"token"},
		Title:  "Title",
		Notification: &messaging.Notification{
			Title: "Notification Title",
			Body:  "Notification Body",
		},
		Android: &messaging.AndroidConfig{
			Priority: HIGH,
		},
		Webpush: &messaging.WebpushConfig{
			Headers: map[string]string{"TTL": "3600"},
		},
		FCMOptions: &messaging.FCMOptions{
			AnalyticsLabel: "test-label",
		},
	}

	data := map[string]string{"key": "value"}
	msg := buildFCMMessage(req, data)

	assert.Equal(t, req.Notification, msg.Notification)
	assert.Equal(t, req.Android, msg.Android)
	assert.Equal(t, req.Webpush, msg.Webpush)
	assert.Equal(t, req.FCMOptions, msg.FCMOptions)
	assert.Equal(t, data, msg.Data)
}

func TestGetAndroidNotificationWithTopic(t *testing.T) {
	req := &PushNotification{
		Platform:  core.PlatFormAndroid,
		Topic:     "test-topic",
		Condition: "'dogs' in topics",
		Message:   "Topic message",
	}

	messages := GetAndroidNotification(req)
	assert.Len(t, messages, 1)
	assert.Equal(t, "test-topic", messages[0].Topic)
	assert.Equal(t, "'dogs' in topics", messages[0].Condition)
}

func TestGetAndroidNotificationWithTokens(t *testing.T) {
	req := &PushNotification{
		Tokens:  []string{"token1", "token2", "token3"},
		Message: "Multi token message",
	}

	messages := GetAndroidNotification(req)
	assert.Len(t, messages, 3)
	assert.Equal(t, "token1", messages[0].Token)
	assert.Equal(t, "token2", messages[1].Token)
	assert.Equal(t, "token3", messages[2].Token)
}

func TestGetAndroidNotificationWithTopicAndTokens(t *testing.T) {
	req := &PushNotification{
		Platform: core.PlatFormAndroid,
		Topic:    "test-topic",
		Tokens:   []string{"token1", "token2"},
		Message:  "Combined message",
	}

	messages := GetAndroidNotification(req)
	// 1 for topic + 2 for tokens = 3 messages
	assert.Len(t, messages, 3)
	assert.Equal(t, "test-topic", messages[0].Topic)
	assert.Equal(t, "token1", messages[1].Token)
	assert.Equal(t, "token2", messages[2].Token)
}

func TestFCMDataOnlyMessageKeepsHighPriority(t *testing.T) {
	req := &PushNotification{
		Tokens:   []string{"test-token"},
		Platform: core.PlatFormAndroid,
		Priority: "high",
		Data: map[string]any{
			"type":    "xcall",
			"room_id": "t_47189",
		},
	}

	messages := GetAndroidNotification(req)

	assert.Len(t, messages, 1)
	assert.NotNil(t, messages[0].Android)
	assert.Equal(t, "high", messages[0].Android.Priority)
}

func TestGetAndroidNotificationWithFids(t *testing.T) {
	req := &PushNotification{
		Platform: core.PlatFormAndroid,
		Fids:     []string{"fid1", "fid2"},
		Message:  "FID message",
	}

	messages := GetAndroidNotification(req)
	require.Len(t, messages, 2)
	for i, want := range []string{"fid1", "fid2"} {
		assert.Equal(t, want, messages[i].Fid)
		assert.Empty(t, messages[i].Token)
		assert.Empty(t, messages[i].Topic)
		require.NotNil(t, messages[i].Notification)
		assert.Equal(t, "FID message", messages[i].Notification.Body)
	}

	m, err := json.Marshal(messages[0])
	require.NoError(t, err)
	assert.Contains(t, string(m), `"fid":"fid1"`)
	assert.NotContains(t, string(m), `"token"`)
}

func TestGetAndroidNotificationWithTopicTokensAndFids(t *testing.T) {
	req := &PushNotification{
		Platform: core.PlatFormAndroid,
		Topic:    "test-topic",
		Tokens:   []string{"token1", "token2"},
		Fids:     []string{"fid1"},
		Message:  "Combined message",
	}

	messages := GetAndroidNotification(req)
	// topic → tokens → fids
	require.Len(t, messages, 4)
	assert.Equal(t, "test-topic", messages[0].Topic)
	assert.Empty(t, messages[0].Fid)
	assert.Equal(t, "token1", messages[1].Token)
	assert.Empty(t, messages[1].Fid)
	assert.Equal(t, "token2", messages[2].Token)
	assert.Empty(t, messages[2].Fid)
	assert.Equal(t, "fid1", messages[3].Fid)
	assert.Empty(t, messages[3].Token)
}

// TestGetAndroidNotificationTokensOnlyUnchanged guards backward compatibility:
// a tokens-only request must serialize to exactly the same FCM message as
// before FID support was added (still "token", never "fid").
func TestGetAndroidNotificationTokensOnlyUnchanged(t *testing.T) {
	req := &PushNotification{
		Platform: core.PlatFormAndroid,
		Tokens:   []string{"reg-token"},
		Title:    "Title",
		Message:  "Body",
		Data:     map[string]any{"k": "v"},
	}

	messages := GetAndroidNotification(req)
	require.Len(t, messages, 1)

	m, err := json.Marshal(messages[0])
	require.NoError(t, err)
	//nolint:testifylint // byte-for-byte equality is the point of this test
	assert.Equal(
		t,
		`{"data":{"k":"v"},"notification":{"title":"Title","body":"Body"},"token":"reg-token"}`,
		string(m),
	)
}

func TestHandleTokenResponsesMapsTokensAndFids(t *testing.T) {
	cfg, _ := config.LoadConf()
	cfg.Log.HideToken = false // log the raw identifiers so attribution can be asserted
	sendErr := errors.New("send failed")

	tests := []struct {
		name       string
		tokens     []string
		fids       []string
		failed     []int // indexes into the combined tokens+fids responses
		wantTokens []string
		wantFids   []string
	}{
		{
			name:   "all succeed",
			tokens: []string{"t1", "t2"},
			fids:   []string{"f1"},
		},
		{
			name:       "tokens only, one fails",
			tokens:     []string{"t1", "t2", "t3"},
			failed:     []int{1},
			wantTokens: []string{"t2"},
		},
		{
			name:     "fids only, mixed failures",
			fids:     []string{"f1", "f2", "f3"},
			failed:   []int{0, 2},
			wantFids: []string{"f1", "f3"},
		},
		{
			name:       "mixed, failures on both sides of the boundary",
			tokens:     []string{"t1", "t2"},
			fids:       []string{"f1", "f2", "f3"},
			failed:     []int{1, 2, 4},
			wantTokens: []string{"t2"},
			wantFids:   []string{"f1", "f3"},
		},
		{
			name:       "mixed, everything fails",
			tokens:     []string{"t1"},
			fids:       []string{"f1"},
			failed:     []int{0, 1},
			wantTokens: []string{"t1"},
			wantFids:   []string{"f1"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := &PushNotification{
				Platform: core.PlatFormAndroid,
				Tokens:   tt.tokens,
				Fids:     tt.fids,
			}

			res := &messaging.BatchResponse{
				Responses: make([]*messaging.SendResponse, len(tt.tokens)+len(tt.fids)),
			}
			for i := range res.Responses {
				res.Responses[i] = &messaging.SendResponse{Success: true}
			}
			for _, i := range tt.failed {
				res.Responses[i] = &messaging.SendResponse{Error: sendErr}
			}

			resp := &ResponsePush{}
			gotTokens, gotFids := handleTokenResponses(cfg, req, res, resp)

			assert.Equal(t, tt.wantTokens, gotTokens)
			assert.Equal(t, tt.wantFids, gotFids)

			// failure logs are attributed to the right identifier, in order
			wantLogged := append(append([]string{}, tt.wantTokens...), tt.wantFids...)
			require.Len(t, resp.Logs, len(wantLogged))
			for i, l := range resp.Logs {
				assert.Equal(t, core.FailedPush, l.Type)
				assert.Equal(t, wantLogged[i], l.Token)
			}
		})
	}
}

func TestHandleTopicThenTokenAndFidResponses(t *testing.T) {
	cfg, _ := config.LoadConf()
	cfg.Log.HideToken = false

	req := &PushNotification{
		Platform: core.PlatFormAndroid,
		Topic:    "news",
		Tokens:   []string{"t1"},
		Fids:     []string{"f1", "f2"},
	}
	// responses follow GetAndroidNotification order: topic, t1, f1, f2
	res := &messaging.BatchResponse{
		Responses: []*messaging.SendResponse{
			{Success: true},
			{Success: true},
			{Error: errors.New("send failed")},
			{Success: true},
		},
	}

	resp := &ResponsePush{}
	assert.False(t, handleTopicResponse(cfg, req, res, resp))

	gotTokens, gotFids := handleTokenResponses(cfg, req, res, resp)
	assert.Empty(t, gotTokens)
	assert.Equal(t, []string{"f1"}, gotFids)
	require.Len(t, resp.Logs, 1)
	assert.Equal(t, "f1", resp.Logs[0].Token)
}
