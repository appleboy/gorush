# FAQ

Answers to common issues, plus performance tips and security best practices.

Back to [README](../README.md).

## Common Issues

### Q: How do I get FCM credentials?

A: Go to [Firebase Console](https://console.firebase.google.com/) → Project Settings → Service Accounts → Generate New Private Key. Download the JSON file.

### Q: iOS notifications not working in production?

A: Make sure you:

1. Use production APNS certificates (`production: true`)
2. Set correct bundle ID in certificate
3. Test with production app build

### Q: Getting "certificate verify failed" error?

A: This usually means:

- Wrong certificate format (use `.pem` or `.p12`)
- Certificate expired
- Wrong environment (dev vs production)

### Q: How to handle large notification volumes?

A: Configure workers and queue settings:

```yaml
core:
  worker_num: 8 # Increase workers
  queue_num: 16384 # Increase queue size
queue:
  engine: "redis" # Use external queue
```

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

A: Enable sync mode or feedback webhook:

```yaml
core:
  sync: true # Get immediate response
  feedback_hook_url: "https://your-api" # Async webhook
```

### Q: What's the difference between platforms?

A: Platform codes: `1` = iOS (APNS), `2` = Android (FCM), `3` = Huawei (HMS)

## Performance Tips

- Use Redis for queue and stats storage in production
- Enable gRPC for better performance
- Set appropriate worker numbers based on CPU cores
- Use connection pooling for high-volume scenarios

## Security Best Practices

- Enable [API Authentication](authentication.md) (`api.auth.tokens`) and never expose gorush to untrusted networks without it
- Store credentials as files, not in config
- Use environment variables for sensitive data
- Enable SSL/TLS in production
- Rotate certificates before expiration
- Monitor failed notifications for security issues
