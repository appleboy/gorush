# Command Line Usage

How to start the gorush server and send notifications from the command line, plus the full list of CLI options.

Back to [README](../README.md).

## Starting the Server

```bash
# Use the default config (port 8088). Android (FCM) is enabled by default,
# so provide an FCM key or gorush exits on startup.
GOOGLE_APPLICATION_CREDENTIALS="path/to/fcm-key.json" ./gorush

# Use custom config file
./gorush -c config.yml

# Set specific options
./gorush -p 9000 -c config.yml
```

## Command Line Notifications

Flags accept one or two dashes (`-android` and `--android` are the same).

### Android (FCM) Command Line

**Prerequisites**: Generate FCM service account key from [Firebase Console](https://console.firebase.google.com/project/_/settings/serviceaccounts/adminsdk) → Settings → Service Accounts → Generate New Private Key.

```bash
# Android: Target a Firebase Installation ID (recommended)
gorush -android -m "Hello Android!" --fcm-key "path/to/fcm-key.json" --fid "firebase_installation_id"

# Android: Single notification by FCM registration token (deprecated by Firebase, still supported)
gorush -android -m "Hello Android!" --fcm-key "path/to/fcm-key.json" -t "device_token"

# Android: Read the key from an environment variable instead of --fcm-key
export GOOGLE_APPLICATION_CREDENTIALS="path/to/fcm-key.json"
gorush -android -m "Hello Android!" --fid "firebase_installation_id"

# Android: Topic message
gorush -android -topic "news" -m "Breaking News!" --fcm-key "path/to/fcm-key.json"

# Android: Retry failed sends up to 3 times (overrides android.max_retry)
gorush -android -m "Hello Android!" --fcm-key "path/to/fcm-key.json" --fid "firebase_installation_id" --retry 3
```

> `--retry` works for all platforms (`-android`, `-ios`, `-huawei`). It overrides the platform `max_retry` config; `0` (default) keeps the config value, and negative values are rejected.

### iOS (APNS) Command Line

```bash
# iOS: Development environment
gorush -ios -m "Hello iOS!" -i "cert.pem" -t "device_token" --topic "com.example.app"

# iOS: Production environment
gorush -ios -m "Hello iOS!" -i "cert.pem" -t "device_token" --topic "com.example.app" -production

# iOS: With a password-protected certificate
gorush -ios -m "Hello iOS!" -i "cert.p12" -P "cert_password" -t "device_token" --topic "com.example.app"

# iOS: With a .p8 auth key (token-based authentication)
gorush -ios -m "Hello iOS!" -i "AuthKey_ABC123DEFG.p8" --key-id "ABC123DEFG" --team-id "DEF123GHIJ" -t "device_token" --topic "com.example.app"
```

### Huawei (HMS) Command Line

```bash
# Huawei: Single notification
gorush -huawei -title "Hello" -m "Hello Huawei!" -hk "APP_SECRET" -hid "APP_ID" -t "device_token"

# Huawei: Topic message
gorush -huawei -topic "updates" -title "Update" -m "New version available" -hk "APP_SECRET" -hid "APP_ID"
```

## CLI Options Reference

<details>
<summary>Click to expand all CLI options</summary>

```bash
Server Options:
    -A, --address <address>          Address to bind (default: any)
    -p, --port <port>                Use port for clients (default: 8088)
    -c, --config <file>              Configuration file path
    -m, --message <message>          Notification message
    -t, --token <token>              Notification token
    -e, --engine <engine>            Storage engine (memory, redis ...)
    --title <title>                  Notification title
    --proxy <proxy>                  Proxy URL
    --pid <pid path>                 Process identifier path
    --redis-addr <redis addr>        Redis addr (default: localhost:6379)
    --ping                           Health check command for containers

iOS Options:
    -i, --key <file>                 Certificate or auth key file path (.pem, .p12 or .p8)
    -P, --password <password>        Certificate key password
    --key-id <key id>                Key ID for a .p8 auth key
    --team-id <team id>              Team ID for a .p8 auth key
    --ios                            Enable iOS (default: false)
    --production                     iOS production mode (default: false)

Android Options:
    --fcm-key <fcm_key_path>         FCM Credentials Key Path
    --android                        Enable Android (default: false)
    --fid <fid>                      Firebase Installation ID (Android only, not a registration token)

Huawei Options:
    -hk, --hmskey <hms_key>          HMS App Secret
    -hid, --hmsid <hms_id>           HMS App ID
    --huawei                         Enable Huawei (default: false)

Common Options:
    --topic <topic>                  iOS, Android or Huawei topic message
    --retry <count>                  Retry count for failed sends (overrides max_retry config)
    -h, --help                       Show this message
    -V, --version                    Show version
```

</details>
