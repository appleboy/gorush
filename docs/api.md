# Web API

The gorush REST API: endpoints, request examples, statistics, the full request parameter reference, and response formats. Per-platform payload examples live in [iOS](platforms/ios.md), [Android](platforms/android.md) and [Huawei](platforms/huawei.md).

Back to [README](../README.md).

## Contents

- [Endpoints](#endpoints)
- [Quick Examples](#quick-examples)
- [Send Notifications - `POST /api/push`](#send-notifications---post-apipush)
- [Statistics APIs](#statistics-apis)
- [Request Parameters](#request-parameters)
- [iOS alert payload](#ios-alert-payload)
- [iOS sound payload](#ios-sound-payload)
- [Android notification payload](#android-notification-payload)
- [Huawei fields](#huawei-fields)
- [Response body](#response-body)
  - [Signed feedback webhooks](#signed-feedback-webhooks)

## Endpoints

| Endpoint        | Method | Description                |
| --------------- | ------ | -------------------------- |
| `/api/push`     | POST   | Send push notifications    |
| `/api/stat/app` | GET    | Application statistics     |
| `/api/stat/go`  | GET    | Go runtime statistics      |
| `/sys/stats`    | GET    | System performance metrics |
| `/metrics`      | GET    | Prometheus metrics         |
| `/api/config`   | GET    | Current configuration      |
| `/healthz`      | GET    | Health check               |
| `/version`      | GET    | gorush version             |
| `/`             | GET    | Welcome message            |

The paths of the first seven endpoints can be changed under `api:` in the [configuration](configuration.md). When [API Authentication](authentication.md) is enabled, every endpoint except `/healthz`, `/version` and `/` requires `Authorization: Bearer <token>`.

## Quick Examples

### Health Check

```bash
curl http://localhost:8088/healthz
```

### Send Notifications

Drop the `Authorization` header if authentication is disabled.

```bash
curl -X POST http://localhost:8088/api/push \
  -H "Authorization: Bearer $GORUSH_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "notifications": [{
      "tokens": ["device_token_1", "device_token_2"],
      "platform": 2,
      "title": "Hello World",
      "message": "This is a test notification"
    }]
  }'
```

### Get Statistics

```bash
# Application stats
curl -H "Authorization: Bearer $GORUSH_TOKEN" http://localhost:8088/api/stat/app

# Go runtime stats
curl -H "Authorization: Bearer $GORUSH_TOKEN" http://localhost:8088/api/stat/go

# System stats
curl -H "Authorization: Bearer $GORUSH_TOKEN" http://localhost:8088/sys/stats

# Prometheus metrics
curl -H "Authorization: Bearer $GORUSH_TOKEN" http://localhost:8088/metrics
```

## Send Notifications - `POST /api/push`

### Basic Examples

#### iOS (APNS) API

```json
{
  "notifications": [
    {
      "tokens": ["ios_device_token"],
      "platform": 1,
      "title": "Hello iOS",
      "message": "Hello World iOS!"
    }
  ]
}
```

#### Android (FCM) API

Target devices by Firebase Installation ID (recommended for new integrations):

```json
{
  "notifications": [
    {
      "fids": ["firebase_installation_id"],
      "platform": 2,
      "title": "Hello Android",
      "message": "Hello World Android!"
    }
  ]
}
```

Target devices by FCM registration token (existing integrations; Firebase has deprecated `token` in favor of `fid`, see [Android FID Example](platforms/android.md#android-fid-example)):

```json
{
  "notifications": [
    {
      "tokens": ["android_device_token"],
      "platform": 2,
      "title": "Hello Android",
      "message": "Hello World Android!"
    }
  ]
}
```

#### Huawei (HMS) API

```json
{
  "notifications": [
    {
      "tokens": ["huawei_device_token"],
      "platform": 3,
      "title": "Hello Huawei",
      "message": "Hello World Huawei!"
    }
  ]
}
```

### Advanced Examples

#### iOS with Custom Sound

```json
{
  "notifications": [
    {
      "tokens": ["ios_device_token"],
      "platform": 1,
      "title": "Important Alert",
      "message": "Critical notification",
      "sound": {
        "name": "custom.wav",
        "critical": 1,
        "volume": 0.8
      }
    }
  ]
}
```

#### Multiple Platforms

Each entry in `notifications` is sent independently, so one request can target several platforms:

```json
{
  "notifications": [
    {
      "tokens": ["ios_token"],
      "platform": 1,
      "message": "Hello iOS!"
    },
    {
      "fids": ["firebase_installation_id"],
      "platform": 2,
      "message": "Hello Android!"
    }
  ]
}
```

## Statistics APIs

### Application Stats - `GET /api/stat/app`

```json
{
  "version": "v1.23.0",
  "busy_workers": 0,
  "success_tasks": 150,
  "failure_tasks": 5,
  "submitted_tasks": 155,
  "total_count": 155,
  "ios": {
    "push_success": 80,
    "push_error": 2
  },
  "android": {
    "push_success": 65,
    "push_error": 3
  },
  "huawei": {
    "push_success": 5,
    "push_error": 0
  }
}
```

### System Performance - `GET /sys/stats`

Abbreviated example:

```json
{
  "pid": 12345,
  "uptime": "2h30m15s",
  "total_response_time": "45.2ms",
  "average_response_time": "1.2ms",
  "total_status_code_count": {
    "200": 1450,
    "400": 12,
    "500": 3
  }
}
```

## Request Parameters

<details>
<summary>Complete API request parameters</summary>

### Request body

The request body must contain a `notifications` array. Each notification accepts the fields below. Required: `o` = always, `-` = optional.

#### Common fields

| name              | type             | description                                                                            | required | note                                                               |
| ----------------- | ---------------- | -------------------------------------------------------------------------------------- | -------- | ------------------------------------------------------------------ |
| platform          | int              | target platform                                                                        | o        | 1=iOS (APNS), 2=Android (FCM), 3=Huawei (HMS)                      |
| tokens            | string array     | device tokens. Android: FCM registration tokens, deprecated by Firebase; prefer `fids` | o        | required unless `fids`, `topic` or `condition` is set              |
| notif_id          | string           | a unique string that identifies the notification in async feedback                     | -        |                                                                    |
| message           | string           | notification body                                                                      | -        |                                                                    |
| title             | string           | notification title                                                                     | -        |                                                                    |
| priority          | string           | message priority                                                                       | -        | `normal` or `high`                                                 |
| content_available | bool             | send a background (silent) notification that wakes the app                             | -        | iOS and Android                                                    |
| sound             | string or object | notification sound                                                                     | -        | iOS: string or [sound payload](#ios-sound-payload); Android: string, see [custom sound](platforms/android.md#custom-sound); Huawei: string |
| data              | object           | custom key/value data delivered to the app                                             | -        | iOS and Android                                                    |
| retry             | int              | retry count for failed sends                                                           | -        | only used when smaller than the platform `max_retry` config        |
| topic             | string           | Android/Huawei: topic to send to. iOS: the APNs topic (usually the bundle ID)          | -        |                                                                    |
| image             | string           | image URL shown in the notification                                                    | -        | Android and Huawei                                                 |

#### Android (FCM) fields

| name         | type         | description                                                                                                 | required | note                                                      |
| ------------ | ------------ | ----------------------------------------------------------------------------------------------------------- | -------- | --------------------------------------------------------- |
| fids         | string array | Firebase Installation IDs, not registration tokens; see [detail](platforms/android.md#android-fid-example)  | -        | up to 500 `tokens` + `fids` combined                      |
| condition    | string       | topic condition, e.g. `'stocks' in topics && 'news' in topics`                                              | -        | also supported for Huawei                                 |
| to           | string       | legacy single target; appended to `tokens`                                                                  | -        | prefer `tokens` / `fids`                                  |
| notification | object       | FCM notification: `title`, `body`, `image`                                                                  | -        | see [detail](#android-notification-payload)               |
| android      | object       | FCM [AndroidConfig](https://firebase.google.com/docs/reference/fcm/rest/v1/projects.messages#androidconfig) | -        | `icon`, `color`, `channel_id`, `ttl`, `collapse_key`, ... |
| apns         | object       | FCM [ApnsConfig](https://firebase.google.com/docs/reference/fcm/rest/v1/projects.messages#apnsconfig)       | -        | for iOS apps that receive pushes through FCM              |
| webpush      | object       | FCM [WebpushConfig](https://firebase.google.com/docs/reference/fcm/rest/v1/projects.messages#webpushconfig) | -        |                                                           |
| fcm_options  | object       | FCM options, e.g. `{"analytics_label": "example"}`                                                          | -        |                                                           |

#### Huawei (HMS) fields

| name                | type   | description                                                | required | note                         |
| ------------------- | ------ | ---------------------------------------------------------- | -------- | ---------------------------- |
| huawei_notification | object | HMS Android notification payload                           | -        | see [detail](#huawei-fields) |
| huawei_data         | string | custom data, as a JSON object encoded in a string          | -        | see [detail](#huawei-fields) |
| huawei_collapse_key | int    | collapse key for notifications                             | -        | see [detail](#huawei-fields) |
| huawei_ttl          | string | how long HMS keeps an undelivered message, e.g. `"86400s"` | -        | see [detail](#huawei-fields) |
| bi_tag              | string | tag that groups messages in a batch for delivery reports   | -        | see [detail](#huawei-fields) |
| fast_app_target     | int    | quick app environment: `1` = development, `2` = production | -        | see [detail](#huawei-fields) |

#### iOS (APNS) fields

| name               | type         | description                                                                   | required | note                                   |
| ------------------ | ------------ | ----------------------------------------------------------------------------- | -------- | -------------------------------------- |
| alert              | object       | alert payload                                                                 | -        | see [detail](#ios-alert-payload)       |
| badge              | int          | badge count                                                                   | -        |                                        |
| category           | string       | notification category identifier (`UNNotificationCategory`)                   | -        |                                        |
| thread-id          | string       | identifier for grouping notifications                                         | -        |                                        |
| url-args           | string array | values for the Safari push URL format string                                  | -        | Safari only                            |
| mutable_content    | bool         | let a Notification Service Extension modify the notification                  | -        | iOS 10.0+                              |
| name               | string       | sound name on the aps sound dictionary                                        | -        | alternative to `sound`                 |
| volume             | float32      | sound volume (0.0 to 1.0) on the aps sound dictionary                         | -        | alternative to `sound`                 |
| interruption_level | string       | `passive`, `active`, `time-sensitive` or `critical`                           | -        | iOS 15.0+                              |
| expiration         | int          | UNIX time after which APNs stops trying to deliver                            | -        |                                        |
| apns_id            | string       | canonical UUID that identifies the notification                               | -        |                                        |
| collapse_id        | string       | identifier that coalesces multiple notifications into one for the user        | -        |                                        |
| push_type          | string       | APNs push type header (e.g. `alert`, `background`, `liveactivity`)            | -        | use `liveactivity` for Live Activities |
| production         | bool         | send this notification through the production APNs server                     | -        | overrides `ios.production`             |
| development        | bool         | send this notification through the sandbox APNs server                        | -        | overrides `ios.production`             |
| content-state      | object       | dynamic content of a Live Activity                                            | -        | iOS 16.1+                              |
| timestamp          | int          | UNIX time when the push that starts, updates or ends a Live Activity was sent | -        | iOS 16.1+                              |
| event              | string       | `start`, `update` or `end` for a Live Activity                                | -        | iOS 16.1+; `start` requires iOS 17.2+  |
| stale-date         | int          | UNIX time when a Live Activity becomes stale                                  | -        | iOS 16.1+                              |
| dismissal-date     | int          | UNIX time when an ended Live Activity is removed                              | -        | iOS 16.1+                              |
| attributes-type    | string       | `ActivityAttributes` type name used to start a Live Activity                  | -        | iOS 17.2+; required for `event: start` |
| attributes         | object       | fixed `ActivityAttributes` content used to start a Live Activity              | -        | iOS 17.2+; required for `event: start` |
| relevance-score    | float        | orders Live Activities and picks the Dynamic Island presentation              | -        | iOS 16.1+                              |

## iOS alert payload

| name           | type             | description                                                                                      | required | note |
| -------------- | ---------------- | ------------------------------------------------------------------------------------------------ | -------- | ---- |
| title          | string           | The title of the notification.                                                                   | -        |      |
| body           | string           | The text of the alert message.                                                                   | -        |      |
| subtitle       | string           | Additional information that explains the purpose of the notification.                            | -        |      |
| action         | string           | The label of the action button. Required for Safari push notifications.                          | -        |      |
| action-loc-key | string           | If a string is specified, the system displays an alert that includes the Close and View buttons. | -        |      |
| launch-image   | string           | The filename of an image file in the app bundle, with or without the filename extension.         | -        |      |
| loc-args       | array of strings | Variable string values to appear in place of the format specifiers in loc-key.                   | -        |      |
| loc-key        | string           | A key to an alert-message string in a Localizable.strings file for the current localization.     | -        |      |
| title-loc-args | array of strings | Variable string values to appear in place of the format specifiers in title-loc-key.             | -        |      |
| title-loc-key  | string           | The key to a title string in the Localizable.strings file for the current localization.          | -        |      |

See Apple's [Generating a remote notification](https://developer.apple.com/documentation/usernotifications/generating-a-remote-notification) for the full payload reference.

## iOS sound payload

| name     | type    | description                                           | required | note |
| -------- | ------- | ----------------------------------------------------- | -------- | ---- |
| name     | string  | name of a sound file in the app bundle, or `default`  | -        |      |
| volume   | float32 | volume for a critical alert, from 0.0 (silent) to 1.0 | -        |      |
| critical | int     | `1` plays the sound as a critical alert               | -        |      |

Request format:

```json
{
  "sound": {
    "critical": 1,
    "name": "default",
    "volume": 1.0
  }
}
```

## Android notification payload

The top-level `notification` object is the FCM [Notification](https://firebase.google.com/docs/reference/fcm/rest/v1/projects.messages#notification), shared by every platform FCM delivers to. When the top-level `title`, `message` or `image` is set, gorush copies it into `notification.title`, `body` or `image`, overriding the value here.

| name  | type   | description                 | required | note |
| ----- | ------ | --------------------------- | -------- | ---- |
| title | string | The notification title.     | -        |      |
| body  | string | The notification body text. | -        |      |
| image | string | URL of an image to show.    | -        |      |

Android-only display options such as `icon`, `color`, `tag`, `click_action`, `channel_id` and the localization keys go in `android.notification` instead (see the [AndroidNotification reference](https://firebase.google.com/docs/reference/fcm/rest/v1/projects.messages#androidnotification)):

```json
{
  "notifications": [
    {
      "fids": ["firebase_installation_id"],
      "platform": 2,
      "title": "You've got a message",
      "message": "Hello World Android!",
      "android": {
        "notification": {
          "icon": "myicon",
          "color": "#112244",
          "click_action": "OPEN_CHAT"
        }
      }
    }
  ]
}
```

## Huawei fields

The `huawei_*` fields map to the HMS Push Kit message:

| gorush field          | HMS field                         | description                                                 |
| --------------------- | --------------------------------- | ----------------------------------------------------------- |
| `huawei_notification` | `message.android.notification`    | notification payload: `title`, `body`, `icon`, `color`, ... |
| `huawei_data`         | `message.data`                    | custom data, a JSON object encoded as a string              |
| `huawei_ttl`          | `message.android.ttl`             | how long HMS keeps an undelivered message                   |
| `huawei_collapse_key` | `message.android.collapse_key`    | collapse key                                                |
| `bi_tag`              | `message.android.bi_tag`          | tag for batch delivery reports                              |
| `fast_app_target`     | `message.android.fast_app_target` | quick app environment: `1` = development, `2` = production  |

The app ID and secret always come from the `huawei.appid` and `huawei.appsecret` config. See the [HMS Push Kit server API reference](https://developer.huawei.com/consumer/en/doc/HMSCore-References/https-send-api-0000001050986197) for every field.

</details>

## Response body

Error responses:

| status code | message                                                          |
| ----------- | ---------------------------------------------------------------- |
| 400         | Missing notifications field.                                     |
| 400         | Notifications field is empty.                                    |
| 400         | Number of notifications(150) over limit(100)                     |
| 401         | Missing or invalid bearer token (when authentication is enabled) |
| 403         | Token lacks the required OAuth scope (when OAuth is enabled)     |

The limit is `core.max_notification` (default `100`).

Success response:

```json
{
  "counts": 60,
  "logs": [],
  "success": "ok"
}
```

By default gorush queues the notifications and returns right away, so `logs` is empty. To find out which pushes failed, either set a `feedback_hook_url` (and optionally `feedback_header` for custom headers): gorush then sends each failure log to your API as a `POST` request, asynchronously.

```diff
core:
  port: "8088" # ignore this port number if auto_tls is enabled (listen 443).
  worker_num: 0 # default worker number is runtime.NumCPU()
  queue_num: 0 # default queue number is 8192
  max_notification: 100
  sync: false
- feedback_hook_url: ""
+ feedback_hook_url: "https://example.com/api/hook"
+ feedback_header:
+   - x-gorush-token:4e989115e09680f44a645519fed6a976
```

Or switch to **sync** mode by setting `sync: true`. gorush then waits for the pushes to finish and returns the failures in `logs`. Sync mode only works with the `local` queue engine.

```diff
core:
  port: "8088" # ignore this port number if auto_tls is enabled (listen 443).
  worker_num: 0 # default worker number is runtime.NumCPU()
  queue_num: 0 # default queue number is 8192
  max_notification: 100
- sync: false
+ sync: true
```

Failure log format:

```json
{
  "counts": 60,
  "logs": [
    {
      "type": "failed-push",
      "platform": "android",
      "token": "*******",
      "message": "Hello World Android!",
      "error": "InvalidRegistration"
    },
    {
      "type": "failed-push",
      "platform": "ios",
      "token": "*****",
      "message": "Hello World iOS!",
      "error": "Post https://api.push.apple.com/3/device/bbbbb: remote error: tls: revoked certificate"
    }
  ],
  "success": "ok"
}
```

### Signed feedback webhooks

A static `feedback_header` never changes, so anyone who sees it once can replay it, and it does not tie the body to the sender. To let your receiver verify each request, set `feedback_secret` (or `GORUSH_CORE_FEEDBACK_SECRET`). Gorush then signs every feedback request per the [Standard Webhooks](https://www.standardwebhooks.com/) spec:

```diff
core:
  feedback_hook_url: "https://example.com/api/hook"
+ feedback_secret: "whsec_MfKQ9r8GKYqrTwjUPD8ILPZIo2LaLaSw"
```

The secret must be base64, optionally prefixed with `whsec_`. Generate one with:

```bash
echo "whsec_$(openssl rand -base64 32)"
```

Gorush refuses to start if the secret is not valid base64. The secret is shown as `[REDACTED]` in `/api/config`. Leave it empty to send unsigned requests, exactly as before.

Each signed request carries three headers:

| Header              | Value                                                                    |
| ------------------- | ------------------------------------------------------------------------ |
| `webhook-id`        | Unique message ID (`msg_<uuid>`); use it to drop duplicates               |
| `webhook-timestamp` | Unix timestamp (seconds) when the request was signed                     |
| `webhook-signature` | `v1,` + base64(HMAC-SHA256(key, `<webhook-id>.<webhook-timestamp>.<body>`)) |

`key` is the base64-decoded secret (without the `whsec_` prefix). On the receiver:

- Verify against the **raw** request body, not re-serialized JSON.
- Reject timestamps more than 5 minutes from your clock (both directions).
- Compare signatures in constant time.
- Dedupe on `webhook-id` to drop replays inside the 5-minute window.

Go receiver example using [`go-httpclient`](https://github.com/appleboy/go-httpclient):

```go
import "github.com/appleboy/go-httpclient"

var auth = httpclient.NewAuthConfig(
    httpclient.AuthModeStandardWebhooks,
    os.Getenv("GORUSH_FEEDBACK_SECRET"), // same value as core.feedback_secret
)

func feedbackHandler(w http.ResponseWriter, r *http.Request) {
    // Checks the signature against the raw body and the 5-minute window.
    if err := auth.Verify(r); err != nil {
        http.Error(w, "invalid signature", http.StatusUnauthorized)
        return
    }
    // Body is still readable after Verify.
    body, _ := io.ReadAll(r.Body)
    // ... dedupe on r.Header.Get("webhook-id"), then handle body
    _ = body
    w.WriteHeader(http.StatusOK)
}
```

For other languages, use the official [Standard Webhooks libraries](https://github.com/standard-webhooks/standard-webhooks/tree/main/libraries) (Python, JavaScript/TypeScript, Java, Ruby, PHP, Rust, C#, and more) with the same secret.
