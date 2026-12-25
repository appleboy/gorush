# iOS Example

Example `POST /api/push` request bodies for iOS (APNS). See the [request parameters](../api.md#request-parameters) for every field.

Back to [README](../../README.md).

## Basic Notification

```json
{
  "notifications": [
    {
      "tokens": ["token_a", "token_b"],
      "platform": 1,
      "message": "Hello World iOS!"
    }
  ]
}
```

## Alert with an Action Button

The following payload asks the system to display an alert with a Close button and a single action button. The `title` and `body` keys provide the contents of the alert. The `PLAY` string is used to retrieve a localized string from the app's `Localizable.strings` file, and the result becomes the title of the action button. This payload also badges the app's icon with the number 5.

```json
{
  "notifications": [
    {
      "tokens": ["token_a", "token_b"],
      "platform": 1,
      "badge": 5,
      "alert": {
        "title": "Game Request",
        "body": "Bob wants to play poker",
        "action-loc-key": "PLAY"
      }
    }
  ]
}
```

## Sound and Badge

The following payload asks the device to display an alert message, play a sound, and badge the app's icon.

```json
{
  "notifications": [
    {
      "tokens": ["token_a", "token_b"],
      "platform": 1,
      "message": "You've got new emails.",
      "badge": 9,
      "sound": {
        "critical": 1,
        "name": "default",
        "volume": 1.0
      }
    }
  ]
}
```

## Custom Data

Send your own key/value pairs to the app with the `data` field.

```json
{
  "notifications": [
    {
      "tokens": ["token_a", "token_b"],
      "platform": 1,
      "message": "Hello World iOS!",
      "data": {
        "key1": "welcome",
        "key2": 2
      }
    }
  ]
}
```

## Production and Sandbox per Notification

Override `ios.production` for a single notification with `"production": true` or `"development": true`, for example to reach both App Store and development builds from one server. See [issue #246](https://github.com/appleboy/gorush/issues/246) for background.

```diff
{
  "notifications": [
    {
      "tokens": ["token_a", "token_b"],
      "platform": 1,
+     "production": true,
      "message": "Hello World iOS Production!"
    },
    {
      "tokens": ["token_a", "token_b"],
      "platform": 1,
+     "development": true,
      "message": "Hello World iOS Sandbox!"
    }
  ]
}
```

## Live Activity

Send a Live Activity push-to-start notification. It needs a push-to-start token, `push_type: liveactivity`, and the `<bundle ID>.push-type.liveactivity` topic:

```json
{
  "notifications": [
    {
      "tokens": ["push_to_start_token"],
      "platform": 1,
      "push_type": "liveactivity",
      "topic": "com.example.app.push-type.liveactivity",
      "event": "start",
      "timestamp": 1685952000,
      "content-state": {
        "homeScore": 0,
        "awayScore": 0,
        "minute": 1,
        "period": "1H"
      },
      "attributes-type": "FootballMatchAttributes",
      "attributes": {
        "homeTeam": "Team 1",
        "awayTeam": "Team 2",
        "league": "Premier League"
      },
      "alert": {
        "title": "Team 1 vs Team 2",
        "body": "Kick-off! The match has started."
      }
    }
  ]
}
```
