# API Authentication

How to protect the gorush HTTP and gRPC APIs with static bearer tokens or OAuth 2.0 JWT access tokens.

Back to [README](../README.md).

By default gorush does **not** authenticate requests: anyone who can reach the
HTTP port (8088) or the gRPC port (9000) can send pushes with your FCM/APNS/HMS
credentials and read stats and configuration. On startup gorush logs a `WARN`
when authentication is disabled.

To require a static bearer token, configure one or more tokens:

```yaml
api:
  auth:
    tokens:
      - "replace-with-a-long-random-token"
      - "second-token-for-rotation" # optional, any listed token is accepted
```

Or with an environment variable (space-separated for multiple tokens):

```bash
GORUSH_API_AUTH_TOKENS="token-one token-two" gorush -c config.yml
```

When at least one non-empty token is configured:

- Every HTTP endpoint except the health check (`/healthz`), `/version` and `/`
  requires the header `Authorization: Bearer <token>`. That covers `/api/push`,
  `/api/config`, `/api/stat/app`, `/api/stat/go`, `/sys/stats` and `/metrics`.
  A missing or invalid token returns `401` with
  `{"code":401,"message":"..."}`, and nothing is queued.
- The gRPC `Send` call requires the metadata `authorization: Bearer <token>`.
  It returns `Unauthenticated` otherwise. The gRPC health `Check` stays open.
- The `Bearer` scheme is case-insensitive. Empty strings in the list are
  ignored. Token values are never logged, and `/api/config` shows them as
  `[REDACTED]`.

Generate a token with, for example, `openssl rand -hex 32`. Always use TLS
(`core.ssl`, `core.auto_tls`, or a TLS-terminating proxy) so tokens are not
sent in clear text.

**Prometheus**: `/metrics` is protected too. Add the token to your scrape
config:

```yaml
scrape_configs:
  - job_name: gorush
    static_configs:
      - targets: ["gorush:8088"]
    authorization:
      type: Bearer
      credentials: "replace-with-a-long-random-token"
```

## OAuth 2.0 (JWT access tokens)

If you already run an OAuth 2.0 / OIDC identity provider (for example
Keycloak, Auth0 or [Ory Hydra](https://github.com/ory/hydra)), gorush can
accept its JWT access tokens instead of, or alongside, the static tokens.
gorush verifies each token offline against the issuer's JWKS (signature, `iss`,
`aud`, `exp`/`nbf`), then checks the scope the route needs. Static tokens are
checked first, so you can move callers over one at a time.

```yaml
api:
  auth:
    tokens: ["legacy-static"] # optional, keeps working during migration
    oauth:
      enabled: true
      issuer: "https://idp.example.com" # must equal the token "iss"
      audience: "https://gorush.example.com" # required "aud"
      required_claims: { type: access } # a claim only access tokens carry
      scopes: { push: "push:send", read: "stats:read" }
```

`scopes.push` guards `POST /api/push` and gRPC `Send`. `scopes.read` guards
`/api/stat/go`, `/api/stat/app`, `/api/config`, `/sys/stats` and `/metrics`.
An empty scope means any valid token is enough, and static tokens pass every
scope check. When OAuth is enabled, gorush runs OIDC discovery at startup and
exits if the issuer can't be reached.

| Result                   | HTTP                                                                                            | gRPC               |
| ------------------------ | ----------------------------------------------------------------------------------------------- | ------------------ |
| Missing or invalid token | `401`, `WWW-Authenticate: Bearer realm="gorush", error="invalid_token"`                         | `Unauthenticated`  |
| Valid token, no scope    | `403`, `WWW-Authenticate: Bearer realm="gorush", error="insufficient_scope", scope="push:send"` | `PermissionDenied` |
| Issuer keys unavailable  | `503`, retry later                                                                              | `Unavailable`      |

See [docs/oauth.md](oauth.md) for the full guide: every option and
environment variable, Keycloak and Auth0 examples, migration steps, and
troubleshooting. For an end-to-end quick start with a specific IdP, see the
[provider guides](oauth/README.md) (Ory Hydra so far).
