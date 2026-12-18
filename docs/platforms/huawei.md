# Huawei Example

Example `POST /api/push` request bodies for Huawei (HMS). See the [request parameters](../api.md#request-parameters) for every field.

Back to [README](../../README.md).

## Basic Notification

```json
{
  "notifications": [
    {
      "tokens": ["token_a", "token_b"],
      "platform": 3,
      "message": "Hello World Huawei!",
      "title": "You've got a message"
    }
  ]
}
```

## Notification Payload

`huawei_notification` maps to the HMS `message.android.notification` object.

```json
{
  "notifications": [
    {
      "tokens": ["token_a", "token_b"],
      "platform": 3,
      "message": "Hello World Huawei!",
      "title": "You've got a message",
      "huawei_notification": {
        "icon": "myicon",
        "color": "#112244"
      }
    }
  ]
}
```

## Custom Data

Send your own data with `huawei_data`. It must be a JSON object encoded as a string, so escape the inner double quotes.

```json
{
  "notifications": [
    {
      "tokens": ["token_a", "token_b"],
      "platform": 3,
      "huawei_data": "{\"title\":\"Mario\",\"message\":\"great match!\",\"Room\":\"PortugalVSDenmark\"}"
    }
  ]
}
```

## Topic Message

```json
{
  "notifications": [
    {
      "topic": "foo-bar",
      "platform": 3,
      "message": "This is a Huawei Mobile Services Topic Message",
      "title": "You've got a message"
    }
  ]
}
```
