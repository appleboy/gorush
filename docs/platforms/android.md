# Android Example

Example `POST /api/push` request bodies for Android (FCM), including Firebase Installation ID (FID) targeting. See the [request parameters](../api.md#request-parameters) for every field.

Back to [README](../../README.md).

The examples target devices by Firebase Installation ID (`fids`), which Firebase recommends. Existing integrations can use `tokens` (FCM registration tokens) in the same places; see [Android FID Example](#android-fid-example).

## Basic Notification

```json
{
  "notifications": [
    {
      "fids": ["fid_a", "fid_b"],
      "platform": 2,
      "message": "Hello World Android!",
      "title": "You've got a message"
    }
  ]
}
```

## Analytics Label

Label associated with the message's analytics data.

```json
{
  "notifications": [
    {
      "fids": ["fid_a", "fid_b"],
      "platform": 2,
      "message": "Hello World Android!",
      "title": "You've got a message",
      "fcm_options": {
        "analytics_label": "example"
      }
    }
  ]
}
```

## Icon and Color

Android display options go in `android.notification` (the FCM [AndroidNotification](https://firebase.google.com/docs/reference/fcm/rest/v1/projects.messages#androidnotification)). The top-level `notification` object only carries `title`, `body` and `image`.

```json
{
  "notifications": [
    {
      "fids": ["fid_a", "fid_b"],
      "platform": 2,
      "message": "Hello World Android!",
      "title": "You've got a message",
      "android": {
        "notification": {
          "icon": "myicon",
          "color": "#112244"
        }
      }
    }
  ]
}
```

## Custom Sound

On Android 8.0 (API 26) and later, the **notification channel** decides the sound, not the message. FCM ignores `sound` on these devices. To play a custom sound:

1. Add the sound file to the app as `res/raw/alert.mp3` (Flutter: `android/app/src/main/res/raw/`). Release builds may strip unused resources, so keep it with a `res/raw/keep.xml` (`tools:keep="@raw/alert"`).
2. In the app, create a channel that uses that sound before the first notification arrives. Flutter: `flutter_local_notifications` with `AndroidNotificationChannel(..., sound: RawResourceAndroidNotificationSound('alert'))`. Android only lets you set a channel's sound when you create it. To change the sound, create a channel with a new ID, or uninstall the app.
3. Send the channel ID in `android.notification.channel_id`. Also set `sound` (file name without extension) for devices older than Android 8.0.

```json
{
  "notifications": [
    {
      "fids": ["fid_a", "fid_b"],
      "platform": 2,
      "message": "Hello World Android!",
      "title": "You've got a message",
      "sound": "alert",
      "android": {
        "notification": {
          "channel_id": "alerts"
        }
      }
    }
  ]
}
```

The top-level `sound` fills in `android.notification.sound` unless you set that field yourself. Android only shows the notification (and plays the sound) when the app is in the background. When the app is in the foreground, FCM hands the message to the app instead, and the app must show it itself (Flutter: `FirebaseMessaging.onMessage` plus `flutter_local_notifications`).

## Custom Data

Send your own key/value pairs to the app with the `data` field.

```json
{
  "notifications": [
    {
      "fids": ["fid_a", "fid_b"],
      "platform": 2,
      "message": "Hello World Android!",
      "title": "You've got a message",
      "data": {
        "Nick": "Mario",
        "body": "great match!",
        "Room": "PortugalVSDenmark"
      }
    }
  ]
}
```

## Topic Message

```json
{
  "notifications": [
    {
      "topic": "highScores",
      "platform": 2,
      "message": "This is a Firebase Cloud Messaging Topic Message"
    }
  ]
}
```

## Android FID Example

> **Deprecation notice (Android only):** Firebase has deprecated the `token` field of the FCM HTTP v1 message in favor of `fid` (Firebase Installation ID). Sending Android notifications through `tokens` still works today, but expect it to be removed once Google publishes a removal date. New Android integrations should use `fids`. The `tokens` field itself stays: it is still the only way to target iOS (APNS) and Huawei (HMS) devices.

An FID is **not** an FCM registration token: get it on the device with `FirebaseInstallations.getInstance().getId()`. gorush never converts one into the other, so a registration token placed in `fids` (or an FID placed in `tokens`) will fail.

Use `fids` to target devices by FID. Each FID is sent as its own FCM message, and failed FIDs are retried and logged like failed tokens (masked by `log.hide_token` too). `fids` works only with `"platform": 2` (Android); iOS and Huawei requests that include `fids` are rejected with `fids is only supported for Android (FCM)`, and empty FIDs are rejected with `the fid cannot be empty`. You can mix `tokens`, `fids` and `topic`/`condition` in one notification, with up to 500 `tokens` + `fids` combined (a `topic`/`condition` counts as one more message toward that limit).

```json
{
  "notifications": [
    {
      "fids": ["fid_a", "fid_b"],
      "platform": 2,
      "message": "Hello World Android!",
      "title": "You've got a message"
    }
  ]
}
```

From the command line, use `--fid`:

```bash
gorush -android -m "Hello Android!" --fcm-key "path/to/fcm-key.json" --fid "firebase_installation_id"
```

From gRPC, set `fids` on `NotificationRequest` (`counts` in the reply includes them):

```bash
grpcurl -plaintext \
  -d '{"platform":2,"fids":["firebase_installation_id"],"message":"Hello gRPC!"}' \
  localhost:9000 proto.Gorush/Send
```

### Migrating Android devices from `tokens` to `fids`

1. Update your Android app to report its FID (`FirebaseInstallations.getInstance().getId()`) to your backend, alongside or instead of the registration token.
2. In your backend, send each Android device **either** by FID **or** by token, never both. Putting the same device in `tokens` and `fids` delivers the notification twice.
3. Mixed requests are fine while devices migrate: put migrated devices in `fids` and the rest in `tokens` in the same notification.
4. Once every Android device reports an FID, stop sending Android registration tokens. Keep using `tokens` for iOS and Huawei.
