# FAQ

Answers to common issues, plus performance tips and security best practices.

Back to [README](../README.md).

## Common Issues

### Q: How do I get FCM credentials?

A: Go to [Firebase Console](https://console.firebase.google.com/) → Project Settings → Service Accounts → Generate New Private Key. Download the JSON file.

### Q: iOS notifications not working in production?

A: Make sure you:

1. Set `ios.production: true` (or `"production": true` in the request) and use a production certificate or a `.p8` key
2. Send with the app's bundle ID as the `topic`, matching the certificate
3. Test with a production (TestFlight or App Store) build; development builds get sandbox tokens

### Q: Getting "certificate verify failed" error?

A: This usually means:

- Wrong key format or extension (gorush accepts `.pem`, `.p12` and `.p8`)
- Wrong or missing password for a `.p12` certificate (`ios.password`)
- Certificate expired or revoked
- Wrong environment (development vs production)

### Q: How to handle large notification volumes?

A: Configure workers and queue settings:

```yaml
core:
  worker_num: 8 # Increase workers
  queue_num: 16384 # Increase queue size
queue:
  engine: "redis" # Use an external queue (also nsq or nats)
  redis:
    addr: "redis:6379"
```

For iOS, `ios.max_concurrent_pushes` caps parallel APNs requests per notification.

### Q: Can I send to multiple platforms at once?

A: Yes, include multiple notification objects in the request:

```json
{
  "notifications": [
    { "platform": 1, "tokens": ["ios_token"], "message": "iOS" },
    { "platform": 2, "tokens": ["android_token"], "message": "Android" }
  ]
}
```

### Q: How to monitor notification failures?

A: Enable sync mode or a feedback webhook:

```yaml
core:
  sync: true # Return failed pushes in the response (local queue only)
  feedback_hook_url: "https://your-api/hook" # Or POST failures to your API asynchronously
```

See [Response body](api.md#response-body) for the log format. Failure counts are also available from `/api/stat/app` and `/metrics`.

### Q: What do the platform codes mean?

A: `1` = iOS (APNS), `2` = Android (FCM), `3` = Huawei (HMS).

## Performance Tips

- Use an external queue (Redis, NSQ or NATS) and a persistent stats store (Redis, BoltDB, BuntDB, LevelDB or BadgerDB) in production, so queued pushes and counts survive a restart
- Batch tokens: one notification can carry many tokens, which is cheaper than many single-token notifications
- Tune `core.worker_num` (default: number of CPU cores) and `core.queue_num` to your traffic
- Raise `core.max_notification` only if callers send more than 100 notifications per request

## Security Best Practices

- Enable [API Authentication](authentication.md) (`api.auth.tokens`) and never expose gorush to untrusted networks without it
- Keep credentials out of version control: mount key files (`key_path`) or pass secrets through environment variables or `key_base64` from a secret store
- Enable TLS in production (`core.ssl`, `core.auto_tls`, or a TLS-terminating proxy)
- Rotate certificates before expiration
- Monitor failed notifications for security issues
