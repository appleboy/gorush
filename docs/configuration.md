# Configuration

How to configure gorush with a YAML file, from a minimal setup to every available option.

Back to [README](../README.md).

Gorush reads a YAML file. Pass it with `-c config.yml`; without `-c`, gorush looks for `config.yml` in `/etc/gorush/`, `$HOME/.gorush/` and the current directory. Any option can also be set with an [environment variable](#environment-variables).

## Basic Configuration

```yaml
core:
  port: "8088" # HTTP server port
  worker_num: 0 # Workers (0 = CPU cores)
  queue_num: 8192 # Queue size (0 = 8192)
  mode: "release" # or "debug"

# Enable the platforms you need
android:
  enabled: true # enabled by default; set to false if you don't use FCM
  key_path: "fcm-key.json" # FCM service account key

ios:
  enabled: true
  key_path: "apns-key.pem" # APNS certificate (.pem or .p12)
  production: true # Use production APNS

huawei:
  enabled: false
  appid: "YOUR_APP_ID"
  appsecret: "YOUR_APP_SECRET"
```

### iOS with a `.p8` auth key

Token-based authentication uses a `.p8` key from your Apple developer account instead of a certificate, and doesn't expire every year:

```yaml
ios:
  enabled: true
  key_path: "AuthKey_ABC123DEFG.p8" # the file extension selects the key type
  key_id: "ABC123DEFG" # Certificates, Identifiers & Profiles -> Keys
  team_id: "DEF123GHIJ" # View Account -> Membership
  production: true
```

When you load the key with `key_base64` instead of `key_path`, also set `key_type: "p8"`. From the command line, use `-i AuthKey_ABC123DEFG.p8 --key-id ABC123DEFG --team-id DEF123GHIJ`.

## Environment Variables

Every option can be set with an environment variable: add the `GORUSH_` prefix, upper-case the key, and replace `.` with `_`. Environment variables override the YAML file.

| YAML key               | Environment variable          |
| ---------------------- | ----------------------------- |
| `core.port`            | `GORUSH_CORE_PORT`            |
| `core.worker_num`      | `GORUSH_CORE_WORKER_NUM`      |
| `core.feedback_secret` | `GORUSH_CORE_FEEDBACK_SECRET` |
| `android.key_path`     | `GORUSH_ANDROID_KEY_PATH`     |
| `ios.enabled`          | `GORUSH_IOS_ENABLED`          |
| `queue.engine`         | `GORUSH_QUEUE_ENGINE`         |
| `api.auth.tokens`      | `GORUSH_API_AUTH_TOKENS`      |

List values such as `api.auth.tokens` are space-separated. For FCM you can also set `GOOGLE_APPLICATION_CREDENTIALS` to the path of the service account key.

## Advanced Configuration

<details>
<summary>Click to expand full configuration options</summary>

```yaml
core:
  enabled: true
  address: ""
  shutdown_timeout: 30
  port: "8088"
  worker_num: 0
  queue_num: 0
  max_notification: 100
  sync: false
  feedback_hook_url: ""
  feedback_timeout: 10
  feedback_header:
  feedback_secret: "" # optional Standard Webhooks signing secret ("whsec_" + base64), see docs/api.md
  mode: "release"
  ssl: false
  cert_path: "cert.pem"
  key_path: "key.pem"
  cert_base64: ""
  key_base64: ""
  http_proxy: ""
  pid:
    enabled: false
    path: "gorush.pid"
    override: true
  auto_tls:
    enabled: false
    folder: ".cache"
    host: ""

grpc:
  enabled: false
  port: 9000

api:
  push_uri: "/api/push"
  stat_go_uri: "/api/stat/go"
  stat_app_uri: "/api/stat/app"
  config_uri: "/api/config"
  sys_stat_uri: "/sys/stats"
  metric_uri: "/metrics"
  health_uri: "/healthz"
  auth:
    tokens: [] # optional bearer tokens, see API Authentication
    oauth: # optional OAuth 2.0 JWT access tokens, see the OAuth 2.0 Guide
      enabled: false
      issuer: ""
      audience: ""
      skip_audience: false
      required_claims: {}
      allowed_client_ids: []
      verify_timeout: 5s
      scopes:
        push: ""
        read: ""

android:
  enabled: true
  key_path: ""
  credential: ""
  max_retry: 0

huawei:
  enabled: false
  appsecret: "YOUR_APP_SECRET"
  appid: "YOUR_APP_ID"
  max_retry: 0

queue:
  engine: "local"
  nsq:
    addr: 127.0.0.1:4150
    topic: gorush
    channel: gorush
  nats:
    addr: 127.0.0.1:4222
    subj: gorush
    queue: gorush
  redis:
    addr: 127.0.0.1:6379
    group: gorush
    consumer: gorush
    stream_name: gorush
    with_tls: false
    username: ""
    password: ""
    db: 0

ios:
  enabled: false
  key_path: ""
  key_base64: ""
  key_type: "pem" # pem, p12 or p8; only used with key_base64
  password: ""
  production: false
  max_concurrent_pushes: 100
  max_retry: 0
  key_id: ""
  team_id: ""

log:
  format: "string"
  access_log: "stdout"
  access_level: "debug"
  error_log: "stderr"
  error_level: "error"
  hide_token: true
  hide_messages: false

stat:
  engine: "memory"
  redis:
    cluster: false
    addr: "localhost:6379"
    username: ""
    password: ""
    db: 0
  boltdb:
    path: "bolt.db"
    bucket: "gorush"
  buntdb:
    path: "bunt.db"
  leveldb:
    path: "level.db"
  badgerdb:
    path: "badger.db"
```

See the complete [example config file](../config/testdata/config.yml) for a comment on every option, [API Authentication](authentication.md) for `api.auth.tokens`, and the [OAuth 2.0 Guide](oauth.md) for `api.auth.oauth`.

</details>
