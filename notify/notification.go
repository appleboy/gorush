package notify

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"os"
	"slices"

	"github.com/appleboy/gorush/config"
	"github.com/appleboy/gorush/core"
	"github.com/appleboy/gorush/logx"

	"firebase.google.com/go/v4/messaging"
	"github.com/appleboy/go-hms-push/push/model"
	qcore "github.com/golang-queue/queue/core"
	jsoniter "github.com/json-iterator/go"
)

var json = jsoniter.ConfigCompatibleWithStandardLibrary

// D provide string array
type D map[string]any

const (
	// ApnsPriorityLow will tell APNs to send the push message at a time that takes
	// into account power considerations for the device. Notifications with this
	// priority might be grouped and delivered in bursts. They are throttled, and
	// in some cases are not delivered.
	ApnsPriorityLow = 5

	// ApnsPriorityHigh will tell APNs to send the push message immediately.
	// Notifications with this priority must trigger an alert, sound, or badge on
	// the target device. It is an error to use this priority for a push
	// notification that contains only the content-available key.
	ApnsPriorityHigh = 10
)

// Alert is APNs payload
type Alert struct {
	Action          string   `json:"action,omitempty"`
	ActionLocKey    string   `json:"action-loc-key,omitempty"`
	Body            string   `json:"body,omitempty"`
	LaunchImage     string   `json:"launch-image,omitempty"`
	LocArgs         []string `json:"loc-args,omitempty"`
	LocKey          string   `json:"loc-key,omitempty"`
	Title           string   `json:"title,omitempty"`
	Subtitle        string   `json:"subtitle,omitempty"`
	TitleLocArgs    []string `json:"title-loc-args,omitempty"`
	TitleLocKey     string   `json:"title-loc-key,omitempty"`
	SummaryArg      string   `json:"summary-arg,omitempty"`
	SummaryArgCount int      `json:"summary-arg-count,omitzero"`
}

// RequestPush support multiple notification request.
type RequestPush struct {
	Notifications []PushNotification `json:"notifications" binding:"required"`
}

// ResponsePush response of notification request.
type ResponsePush struct {
	Logs []logx.LogPushEntry `json:"logs"`
}

// PushNotification is single notification request
type PushNotification struct {
	// Common
	ID               string   `json:"notif_id,omitempty"`
	To               string   `json:"to,omitempty"`
	Topic            string   `json:"topic,omitempty"` // FCM and iOS only
	Tokens           []string `json:"tokens"`
	Platform         int      `json:"platform"                   binding:"required"`
	Message          string   `json:"message,omitempty"`
	Title            string   `json:"title,omitempty"`
	Image            string   `json:"image,omitempty"`
	Priority         string   `json:"priority,omitempty"`
	ContentAvailable bool     `json:"content_available,omitzero"`
	MutableContent   bool     `json:"mutable_content,omitzero"`
	Sound            any      `json:"sound,omitempty"`
	Data             D        `json:"data,omitempty"`
	Retry            int      `json:"retry,omitzero"`

	// Android
	Notification *messaging.Notification  `json:"notification,omitempty"`
	Android      *messaging.AndroidConfig `json:"android,omitempty"`
	Webpush      *messaging.WebpushConfig `json:"webpush,omitempty"`
	APNS         *messaging.APNSConfig    `json:"apns,omitempty"`
	FCMOptions   *messaging.FCMOptions    `json:"fcm_options,omitempty"`
	Condition    string                   `json:"condition,omitempty"`
	// Fids are Firebase Installation IDs. They are a different identifier from
	// FCM registration tokens and are only supported for Android (FCM).
	Fids []string `json:"fids,omitempty"`

	// Huawei
	AppID              string                     `json:"app_id,omitempty"`
	AppSecret          string                     `json:"app_secret,omitempty"`
	HuaweiNotification *model.AndroidNotification `json:"huawei_notification,omitempty"`
	HuaweiData         string                     `json:"huawei_data,omitempty"`
	HuaweiCollapseKey  int                        `json:"huawei_collapse_key,omitzero"`
	HuaweiTTL          string                     `json:"huawei_ttl,omitempty"`
	BiTag              string                     `json:"bi_tag,omitempty"`
	FastAppTarget      int                        `json:"fast_app_target,omitzero"`

	// iOS
	Expiration  *int64   `json:"expiration,omitempty"`
	ApnsID      string   `json:"apns_id,omitempty"`
	CollapseID  string   `json:"collapse_id,omitempty"`
	PushType    string   `json:"push_type,omitempty"`
	Badge       *int     `json:"badge,omitempty"`
	Category    string   `json:"category,omitempty"`
	ThreadID    string   `json:"thread-id,omitempty"`
	URLArgs     []string `json:"url-args,omitempty"`
	Alert       Alert    `json:"alert,omitzero"`
	Production  bool     `json:"production,omitzero"`
	Development bool     `json:"development,omitzero"`
	SoundName   string   `json:"name,omitempty"`
	SoundVolume float32  `json:"volume,omitzero"`

	// ref: https://github.com/sideshow/apns2/blob/54928d6193dfe300b6b88dad72b7e2ae138d4f0a/payload/builder.go#L7-L24
	InterruptionLevel string `json:"interruption_level,omitempty"`

	// live-activity support
	// ref: https://apple.co/3MLe2DB
	ContentState   D        `json:"content-state,omitempty"`
	StaleDate      int64    `json:"stale-date,omitzero"`
	DismissalDate  int64    `json:"dismissal-date"`
	Event          string   `json:"event,omitempty"`
	Timestamp      int64    `json:"timestamp,omitzero"`
	AttributesType string   `json:"attributes-type,omitempty"`
	Attributes     D        `json:"attributes,omitempty"`
	RelevanceScore *float64 `json:"relevance-score,omitempty"`
}

// Bytes for queue message
func (p *PushNotification) Bytes() []byte {
	b, err := json.Marshal(p)
	if err != nil {
		panic(err)
	}
	return b
}

// Payload for queue message
func (p *PushNotification) Payload() []byte {
	return nil
}

// IsTopic check if message format is topic for FCM
// ref: https://firebase.google.com/docs/cloud-messaging/send-message#topic-http-post-request
func (p *PushNotification) IsTopic() bool {
	return (p.Platform == core.PlatFormHuawei || p.Platform == core.PlatFormAndroid) &&
		(p.Topic != "" || p.Condition != "")
}

// effectiveMaxRetry clamps the configured retry count by the per-request Retry
// override when the request asks for fewer retries.
func effectiveMaxRetry(reqRetry, cfgMax int) int {
	if reqRetry > 0 && reqRetry < cfgMax {
		return reqRetry
	}
	return cfgMax
}

// HasTarget reports whether the notification names anything to send to:
// device tokens, FIDs, a legacy "to" token, or an FCM/HMS topic or condition.
func (p *PushNotification) HasTarget() bool {
	return len(p.Tokens) > 0 || len(p.Fids) > 0 || p.To != "" || p.IsTopic()
}

// TargetCount returns how many messages the notification fans out to:
// one per token, one per FID (Android only; other platforms reject FIDs),
// and one for a topic or condition on FCM/HMS. On iOS the topic is the
// apns-topic header, not an extra target.
func (p *PushNotification) TargetCount() int {
	count := len(p.Tokens)
	if p.Platform == core.PlatFormAndroid {
		count += len(p.Fids)
	}
	if p.IsTopic() {
		count++
	}
	return count
}

// errFidsAndroidOnly is returned when a non-Android request carries FIDs.
var errFidsAndroidOnly = errors.New("fids is only supported for Android (FCM)")

// CheckMessage for check request message
func CheckMessage(req *PushNotification) error {
	var msg string

	if req.To != "" {
		req.Tokens = append(req.Tokens, req.To)
	}

	// Firebase Installation IDs only exist for FCM.
	if len(req.Fids) > 0 && req.Platform != core.PlatFormAndroid {
		logx.LogAccess.Debug(errFidsAndroidOnly.Error())
		return errFidsAndroidOnly
	}

	// An empty FID or token makes FCM reject the whole batch, valid targets
	// included.
	if slices.Contains(req.Fids, "") {
		msg = "the fid cannot be empty"
		logx.LogAccess.Debug(msg)
		return errors.New(msg)
	}
	if req.Platform == core.PlatFormAndroid && slices.Contains(req.Tokens, "") {
		msg = "the device token cannot be empty"
		logx.LogAccess.Debug(msg)
		return errors.New(msg)
	}

	// if the message is a topic, the tokens and fids fields are not required
	if !req.IsTopic() && len(req.Tokens)+len(req.Fids) == 0 {
		return errors.New("please provide at least one device token")
	}

	switch req.Platform {
	case core.PlatFormIos:
		if len(req.Tokens) == 1 && req.Tokens[0] == "" {
			msg = "the device token cannot be empty"
			logx.LogAccess.Debug(msg)
			return errors.New(msg)
		}
	case
		core.PlatFormAndroid,
		core.PlatFormHuawei:
		// tokens, fids and the topic message share the same FCM batch limit
		total := len(req.Tokens) + len(req.Fids)
		if req.Platform == core.PlatFormAndroid && req.IsTopic() {
			total++
		}
		if total > 500 {
			// https://firebase.google.com/docs/cloud-messaging/send-message#send-messages-to-multiple-devices
			msg = "you can specify up to 500 device registration tokens per invocation"
			logx.LogAccess.Debug(msg)
			return errors.New(msg)
		}
	default:
	}

	return nil
}

// SetProxy only working for FCM server.
func SetProxy(proxy string) error {
	proxyURL, err := url.ParseRequestURI(proxy)
	if err != nil {
		return err
	}

	http.DefaultTransport = &http.Transport{Proxy: http.ProxyURL(proxyURL)}
	logx.LogAccess.Debug("Set http proxy as " + proxy)

	return nil
}

// checkIOSConf validates iOS configuration.
func checkIOSConf(cfg *config.ConfYaml) error {
	if !cfg.Ios.Enabled {
		return nil
	}
	if cfg.Ios.KeyPath == "" && cfg.Ios.KeyBase64 == "" {
		return errors.New("missing iOS certificate key")
	}
	if cfg.Ios.KeyPath != "" {
		if _, err := os.Stat(cfg.Ios.KeyPath); os.IsNotExist(err) {
			return errors.New("certificate file does not exist")
		}
	}
	return nil
}

// checkAndroidConf validates Android/FCM configuration.
func checkAndroidConf(cfg *config.ConfYaml) error {
	if !cfg.Android.Enabled {
		return nil
	}
	credential := os.Getenv("GOOGLE_APPLICATION_CREDENTIALS")
	if cfg.Android.Credential == "" && cfg.Android.KeyPath == "" && credential == "" {
		return errors.New("missing fcm credential data")
	}
	return nil
}

// checkHuaweiConf validates Huawei/HMS configuration.
func checkHuaweiConf(cfg *config.ConfYaml) error {
	if !cfg.Huawei.Enabled {
		return nil
	}
	if cfg.Huawei.AppSecret == "" {
		return errors.New("missing huawei app secret")
	}
	if cfg.Huawei.AppID == "" {
		return errors.New("missing huawei app id")
	}
	return nil
}

// CheckPushConf provide check your yml config.
func CheckPushConf(cfg *config.ConfYaml) error {
	if !cfg.Ios.Enabled && !cfg.Android.Enabled && !cfg.Huawei.Enabled {
		return errors.New("please enable iOS, Android or Huawei config in yml config")
	}

	if err := checkIOSConf(cfg); err != nil {
		return err
	}
	if err := checkAndroidConf(cfg); err != nil {
		return err
	}
	return checkHuaweiConf(cfg)
}

// SendNotification provide send notification.
func SendNotification(
	ctx context.Context,
	req qcore.TaskMessage,
	cfg *config.ConfYaml,
) (resp *ResponsePush, err error) {
	v, ok := req.(*PushNotification)
	if !ok {
		if err = json.Unmarshal(req.Payload(), &v); err != nil {
			return nil, err
		}
	}

	switch {
	// PushToIOS does not run CheckMessage, so reject FIDs here for every
	// non-Android platform before anything is sent.
	case len(v.Fids) > 0 && v.Platform != core.PlatFormAndroid:
		err = errFidsAndroidOnly
		logx.LogError.Error("request error: " + err.Error())
		resp = &ResponsePush{Logs: makeErrorLogs(cfg, v, err)}
	case v.Platform == core.PlatFormIos:
		resp, err = PushToIOS(ctx, v, cfg)
	case v.Platform == core.PlatFormAndroid:
		resp, err = PushToAndroid(ctx, v, cfg)
	case v.Platform == core.PlatFormHuawei:
		resp, err = PushToHuawei(ctx, v, cfg)
	}

	if cfg.Core.FeedbackURL != "" {
		var logs []logx.LogPushEntry

		if resp != nil {
			logs = resp.Logs
		} else {
			logs = makeErrorLogs(cfg, v, err)
		}

		for _, l := range logs {
			err := DispatchFeedback(
				ctx,
				l,
				cfg.Core.FeedbackURL,
				cfg.Core.FeedbackTimeout,
				cfg.Core.FeedbackHeader,
			)
			if err != nil {
				logx.LogError.Error(err)
			}
		}
	}

	return resp, err
}

// makeErrorLogs creates a list of LogPushEntries for each token in notification
// in case when logs are not returned from PushToXYZ() and error err is not nil
func makeErrorLogs(
	cfg *config.ConfYaml,
	notification *PushNotification,
	err error,
) []logx.LogPushEntry {
	if err == nil {
		return []logx.LogPushEntry{}
	}

	logs := make([]logx.LogPushEntry, 0, len(notification.Tokens)+len(notification.Fids))

	for _, token := range notification.Tokens {
		log := logPush(cfg, core.FailedPush, token, notification, err)

		logs = append(logs, log)
	}

	for _, fid := range notification.Fids {
		logs = append(logs, logPush(cfg, core.FailedPush, fid, notification, err))
	}

	return logs
}

// Run send notification
var Run = func(cfg *config.ConfYaml) func(ctx context.Context, msg qcore.TaskMessage) error {
	return func(ctx context.Context, msg qcore.TaskMessage) error {
		_, err := SendNotification(ctx, msg, cfg)
		return err
	}
}
