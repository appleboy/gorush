# OAuth 2.0 Resource-Server Mode

gorush can accept OAuth 2.0 JWT access tokens from your identity provider (IdP)
on its HTTP API and gRPC `Send` call. This guide covers how it works, every
option, links to step-by-step provider guides, notes for other IdPs,
migration from static tokens, and troubleshooting.

- [1. Overview](#1-overview)
- [2. Concepts](#2-concepts)
- [3. Configuration reference](#3-configuration-reference)
- [4. Provider guides](#4-provider-guides)
- [5. Other IdPs](#5-other-idps)
- [6. Migration from static tokens](#6-migration-from-static-tokens)
- [7. Deployment snippets](#7-deployment-snippets)
- [8. Errors and troubleshooting](#8-errors-and-troubleshooting)
- [9. Security notes](#9-security-notes)

## 1. Overview

With `api.auth.oauth.enabled: true`, gorush acts as an OAuth 2.0 resource
server:

- At startup it runs OIDC discovery against your issuer
  (`<issuer>/.well-known/openid-configuration`). If that fails, gorush exits.
- Per request it verifies the JWT **offline**: signature against the issuer's
  JWKS (fetched once and cached), `iss`, `aud`, `exp` and `nbf`. It then applies
  gorush's own policy (`required_claims`, `allowed_client_ids`) and the route's
  scope. There is no call to the IdP per request. The JWKS is fetched again
  only when a token carries an unknown key ID (`kid`).
- It works alongside the static tokens from
  [API Authentication](authentication.md). Static tokens are
  checked first, then OAuth, so you can migrate callers gradually.

Not supported yet:

- Opaque tokens and RFC 7662 token introspection.
- Provider-specific opaque API keys or personal access tokens.
- Scopes in an `scp` array claim (Okta, Azure AD, and Ory Hydra by default).
  gorush reads the space-separated `scope` string claim only.
- A fixed `jwks_url`. The JWKS location always comes from OIDC discovery.
- Symmetric (HS256) issuers. The issuer must sign with an asymmetric key
  (RS256 or ES256) and publish it as a JWKS.

```mermaid
sequenceDiagram
    autonumber
    participant C as Caller service
    participant I as OIDC IdP
    participant G as gorush
    Note over G,I: Startup: OIDC discovery (gorush exits if it fails)
    G->>I: GET /.well-known/openid-configuration
    C->>I: POST token endpoint (client_credentials, scope, audience/resource)
    I-->>C: JWT access token (aud = gorush audience)
    C->>G: POST /api/push, Authorization: Bearer JWT
    opt First token, or unknown kid
        G->>I: GET JWKS
        I-->>G: public keys (cached)
    end
    G->>G: verify signature, iss, aud, exp/nbf, claims, scope
    G-->>C: 200 accepted (or 401 / 403 / 503)
```

## 2. Concepts

**Issuer.** The `iss` claim of every token. gorush compares it with
`api.auth.oauth.issuer` byte for byte, so `https://idp.example.com` and
`https://idp.example.com/` are different issuers. Use exactly the `issuer` value
from the IdP's discovery document.

**Audience and RFC 8707 `resource`.** The `aud` claim says which API a token is
for. gorush rejects tokens whose `aud` doesn't contain `api.auth.oauth.audience`,
so a token minted for another API can't be replayed against gorush. How a
caller asks for that `aud` depends on the IdP: with RFC 8707 resource
indicators it sends `resource=<gorush audience>` in the token request; Ory
Hydra and Auth0 use an `audience` parameter; Keycloak uses an audience mapper. Pick a stable URL that identifies your gorush
deployment, for example `https://gorush.example.com`.

**Scopes.** gorush has two route groups:

| Scope option  | Protects                                                                     |
| ------------- | ---------------------------------------------------------------------------- |
| `scopes.push` | `POST /api/push`, gRPC `proto.Gorush/Send`                                   |
| `scopes.read` | `GET /api/stat/go`, `/api/stat/app`, `/api/config`, `/sys/stats`, `/metrics` |

An empty scope disables the check for that group: any valid token is enough.
Static-token callers pass every scope check. Scopes only restrict OAuth tokens.

**Why `required_claims` matters.** Many IdPs sign refresh tokens (and ID
tokens) with the same key as access tokens. gorush checks the signature, `iss`,
`aud` and expiry, so a refresh token whose `aud` matches would be accepted as
if it were an access token. Use `required_claims` to demand a claim that only
access tokens carry, for example `{typ: Bearer}` (Keycloak). gorush logs a `WARN` at startup when OAuth is enabled and `required_claims` is
empty.

**Chain order.** For each request gorush first compares the bearer value with
the static tokens (constant time, no network). If none matches and OAuth is
enabled, it verifies the value as a JWT. The OAuth result decides the response.

**Public endpoints.** These never require a token: `GET`/`HEAD` on the health
URI (`/healthz` by default), `/version`, `/`, and the gRPC
`proto.Health/Check`.

## 3. Configuration reference

```yaml
api:
  auth:
    tokens: [] # existing static tokens (unchanged)
    oauth:
      enabled: false
      issuer: "" # OIDC issuer; discovery at <issuer>/.well-known/openid-configuration
      audience: "" # required `aud` (often the RFC 8707 `resource` value)
      skip_audience: false # explicit opt-out of the `aud` check
      required_claims: {} # exact-match claims only access tokens carry, e.g. {type: access}
      allowed_client_ids: [] # optional client_id allowlist
      verify_timeout: 5s # per-request verification timeout
      scopes:
        push: "" # e.g. "push:send"; empty = no scope check
        read: "" # e.g. "stats:read"; empty = no scope check
```

### Fields

| Field                | Type / default           | Meaning                                                                                                                                                                                                                                                                                                                                                                                                            |
| -------------------- | ------------------------ | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `enabled`            | bool / `false`           | Master switch. When true, OIDC discovery runs at startup and a failure exits the process. gorush never falls back to static-only.                                                                                                                                                                                                                                                                                  |
| `issuer`             | string / `""`            | Must equal the token `iss` byte for byte; copy it from the IdP's discovery document. Examples: Keycloak `https://kc.example.com/realms/<realm>`, Auth0 `https://<tenant>.auth0.com/`, Ory Hydra its `urls.self.issuer`. Required when enabled.                                                                                                                                                                     |
| `audience`           | string / `""`            | The token `aud` must contain it, for example the RFC 8707 `resource` value or Auth0 API identifier the caller requests. Required unless `skip_audience` is true.                                                                                                                                                                                                                                                   |
| `skip_audience`      | bool / `false`           | Explicit opt-out for IdPs that emit no `aud`. Can't be combined with `audience`.                                                                                                                                                                                                                                                                                                                                   |
| `required_claims`    | map[string]string / `{}` | Every pair must match a claim in the token exactly, otherwise `401`. String, boolean (`true`/`false`) and numeric claims are compared by their string form. Set it whenever the IdP signs refresh or ID tokens with the same key, e.g. `typ: Bearer` (Keycloak). YAML keys are lower-cased by the config loader, so a claim name that has no exact match is matched case-insensitively.                            |
| `allowed_client_ids` | []string / `[]`          | When non-empty, the token `client_id` claim must be in the list, otherwise `401`.                                                                                                                                                                                                                                                                                                                                  |
| `verify_timeout`     | duration / `5s`          | Upper bound for verifying one token, including a JWKS refresh. A timeout while the caller is still connected returns `503`. Must be at least `1ms`; always give a unit (`5` would mean 5 nanoseconds).                                                                                                                                                                                                             |
| `scopes.push`        | string / `""`            | Scope required by `POST /api/push` and gRPC `Send`. Empty means a valid token is enough.                                                                                                                                                                                                                                                                                                                           |
| `scopes.read`        | string / `""`            | Scope required by the stat, config, sys stats and metrics endpoints. Empty means a valid token is enough.                                                                                                                                                                                                                                                                                                          |

### Environment variables

Every field can be set with a `GORUSH_` environment variable (`.` becomes `_`).
Environment variables override the YAML file.

| Env                                        | Example                      | Format                            |
| ------------------------------------------ | ---------------------------- | --------------------------------- |
| `GORUSH_API_AUTH_OAUTH_ENABLED`            | `true`                       | bool                              |
| `GORUSH_API_AUTH_OAUTH_ISSUER`             | `https://idp.example.com`    | string                            |
| `GORUSH_API_AUTH_OAUTH_AUDIENCE`           | `https://gorush.example.com` | string                            |
| `GORUSH_API_AUTH_OAUTH_SKIP_AUDIENCE`      | `false`                      | bool                              |
| `GORUSH_API_AUTH_OAUTH_REQUIRED_CLAIMS`    | `"type=access tier=prod"`    | space-separated `key=value` pairs |
| `GORUSH_API_AUTH_OAUTH_ALLOWED_CLIENT_IDS` | `"billing-svc notify-svc"`   | space-separated list              |
| `GORUSH_API_AUTH_OAUTH_VERIFY_TIMEOUT`     | `5s`                         | Go duration                       |
| `GORUSH_API_AUTH_OAUTH_SCOPES_PUSH`        | `push:send`                  | string                            |
| `GORUSH_API_AUTH_OAUTH_SCOPES_READ`        | `stats:read`                 | string                            |

`GORUSH_API_AUTH_OAUTH_REQUIRED_CLAIMS` is split on whitespace. Each item must
be `key=value` with a non-empty key and value; the first `=` separates them, so
`k=a=b` means key `k`, value `a=b`. An empty value means no required claims. A
malformed item such as `type` or `=x` stops gorush at startup with an error
that names the item. Claim names keep their case in the env form.

### Startup validation

gorush refuses to start, with an error naming the option, when:

1. `enabled` is true and `issuer` is empty.
2. `enabled` is true, `audience` is empty and `skip_audience` is false.
3. `audience` is set and `skip_audience` is true.
4. `verify_timeout` is below `1ms` (zero, negative, or a bare number without a
   unit).
5. `GORUSH_API_AUTH_OAUTH_REQUIRED_CLAIMS` is malformed.
6. OIDC discovery fails: the issuer is unreachable, or the discovery document
   reports a different `issuer`.

`/api/config` shows the `oauth` section as configured (it holds no secrets).
Static `tokens` stay `[REDACTED]`.

## 4. Provider guides

> The Ory Hydra quick start moved to [docs/oauth/hydra.md](oauth/hydra.md).

Step-by-step guides for specific IdPs live in [docs/oauth/](oauth/README.md).
Each one goes from an empty machine to a caller service that sends pushes,
with a production checklist and IdP-specific troubleshooting.

| Provider  | Guide                                 | Verified with |
| --------- | ------------------------------------- | ------------- |
| Ory Hydra | [docs/oauth/hydra.md](oauth/hydra.md) | `v26.2.0`     |

<!-- TODO(release): the guides use appleboy/gorush:latest; pin the first tagged release that includes OAuth. -->
OAuth requires `appleboy/gorush:latest` until the first tagged release with
OAuth; then pin that tag.

The shape is always the same, whatever the IdP:

1. Make the IdP issue JWT access tokens with a space-separated `scope` claim.
2. Pick a stable audience for gorush and let each caller's client request it.
3. Create one client-credentials client per caller service, with only the scopes it needs.
4. Set gorush's `issuer`, `audience`, `scopes` and (if needed) `required_claims` and `allowed_client_ids` ([section 3](#3-configuration-reference)).
5. Callers fetch, cache and refresh tokens with the [client examples](oauth/client-examples.md).

## 5. Other IdPs

> These are configuration examples, **not tested in CI**. Check the claims of a
> real token from your IdP (decode it as in the
> [Hydra guide, Step 6](oauth/hydra.md#step-6-get-and-decode-a-token-by-hand))
> before relying on them. Each of these IdPs will get a full step-by-step guide
> under [docs/oauth/](oauth/README.md).

gorush works with any OIDC issuer that signs access tokens as JWTs with an
asymmetric key, publishes a JWKS through discovery, and puts scopes in a
space-separated `scope` claim.

### Keycloak

```yaml
api:
  auth:
    oauth:
      enabled: true
      issuer: "https://kc.example.com/realms/myrealm"
      audience: "gorush"
      scopes: { push: "push:send", read: "stats:read" }
```

- Issuer: `https://<host>/realms/<realm>` (no trailing slash).
- Audience: Keycloak adds the client's own ID to `aud` only for some flows.
  Add an **Audience** protocol mapper (Client scopes → your scope → Mappers →
  By configuration → Audience) with "Included Custom Audience" = `gorush`.
- Scopes: create client scopes `push:send` and `stats:read` and assign them to
  the calling client as default or optional scopes. They appear in `scope`.
- `required_claims`: Keycloak access tokens carry `typ: Bearer`, so
  `required_claims: {typ: Bearer}` keeps ID and refresh tokens out.
- `allowed_client_ids` matches the `client_id` claim. Recent Keycloak versions
  emit it for client-credentials tokens; older ones only emit `azp`.

### Auth0

```yaml
api:
  auth:
    oauth:
      enabled: true
      issuer: "https://your-tenant.us.auth0.com/"
      audience: "https://gorush.example.com"
      scopes: { push: "push:send", read: "stats:read" }
```

- Issuer: `https://<tenant>.<region>.auth0.com/`, **with** the trailing slash
  (that's what Auth0's discovery document reports).
- Audience: create an API in Auth0 with identifier
  `https://gorush.example.com`. Callers pass it as `audience` in the token
  request.
- Scopes: define `push:send` and `stats:read` as permissions on that API and
  grant them to the machine-to-machine application.
- Auth0 puts the client in `azp`, not `client_id`, so `allowed_client_ids`
  doesn't work with Auth0 tokens. Limit access with the API's application
  grants instead.

### Okta and Azure AD

Both put scopes in an `scp` array, which gorush doesn't read yet. Tokens verify,
but every scope check fails, so they only work with empty `scopes.push` and
`scopes.read`.

## 6. Migration from static tokens

1. **Enable OAuth and keep the static tokens.** Add the `oauth` section next to
   your existing `tokens` and restart. Every existing caller keeps working,
   because static tokens are checked first.
2. **Move callers one by one.** Register a client for each caller service in
   your IdP and switch it to OAuth tokens. Watch the gorush access log for
   `401` and `403` responses after each switch. With `log.access_level: debug`
   gorush also logs why a token was rejected (never the token itself).
3. **Remove the static tokens.** When no caller uses them any more, delete
   `tokens` (or unset `GORUSH_API_AUTH_TOKENS`) and restart.
4. **Prometheus**: give the scraper an OAuth token with the `read` scope, or
   keep one static token for it.

**Rollback.** Set `api.auth.oauth.enabled: false` (or
`GORUSH_API_AUTH_OAUTH_ENABLED=false`) and restart. Static tokens keep working;
nothing is stored, so there is nothing to migrate back.

## 7. Deployment snippets

The Helm chart and the Kubernetes manifests in this repository don't expose the
OAuth options yet; set them with the environment variables from
[section 3](#environment-variables). These snippets are examples and were not
run as part of acceptance testing.

Docker:

```bash
docker run --rm -p 8088:8088 -p 9000:9000 \
  -e GORUSH_API_AUTH_OAUTH_ENABLED=true \
  -e GORUSH_API_AUTH_OAUTH_ISSUER=https://idp.example.com \
  -e GORUSH_API_AUTH_OAUTH_AUDIENCE=https://gorush.example.com \
  -e GORUSH_API_AUTH_OAUTH_REQUIRED_CLAIMS="type=access" \
  -e GORUSH_API_AUTH_OAUTH_SCOPES_PUSH=push:send \
  -e GORUSH_API_AUTH_OAUTH_SCOPES_READ=stats:read \
  appleboy/gorush
```

docker-compose:

```yaml
services:
  gorush:
    image: appleboy/gorush
    ports:
      - "8088:8088"
    environment:
      GORUSH_API_AUTH_OAUTH_ENABLED: "true"
      GORUSH_API_AUTH_OAUTH_ISSUER: "https://idp.example.com"
      GORUSH_API_AUTH_OAUTH_AUDIENCE: "https://gorush.example.com"
      GORUSH_API_AUTH_OAUTH_REQUIRED_CLAIMS: "type=access"
      GORUSH_API_AUTH_OAUTH_SCOPES_PUSH: "push:send"
      GORUSH_API_AUTH_OAUTH_SCOPES_READ: "stats:read"
```

Kubernetes (the OAuth settings hold no secrets, so a ConfigMap is enough; keep
static tokens in a Secret):

```yaml
apiVersion: v1
kind: ConfigMap
metadata:
  name: gorush-oauth
data:
  GORUSH_API_AUTH_OAUTH_ENABLED: "true"
  GORUSH_API_AUTH_OAUTH_ISSUER: "https://idp.example.com"
  GORUSH_API_AUTH_OAUTH_AUDIENCE: "https://gorush.example.com"
  GORUSH_API_AUTH_OAUTH_REQUIRED_CLAIMS: "type=access"
  GORUSH_API_AUTH_OAUTH_SCOPES_PUSH: "push:send"
  GORUSH_API_AUTH_OAUTH_SCOPES_READ: "stats:read"
---
apiVersion: v1
kind: Secret
metadata:
  name: gorush-static-tokens
stringData:
  GORUSH_API_AUTH_TOKENS: "replace-with-a-long-random-token"
```

Reference both from the gorush container:

```yaml
envFrom:
  - configMapRef:
      name: gorush-oauth
  - secretRef:
      name: gorush-static-tokens
```

## 8. Errors and troubleshooting

### Responses

| Situation                                                                                                                  | HTTP  | `WWW-Authenticate`                                                   | gRPC               | Caller action                                 |
| -------------------------------------------------------------------------------------------------------------------------- | ----- | -------------------------------------------------------------------- | ------------------ | --------------------------------------------- |
| No `Authorization` header, or a non-Bearer scheme such as `Basic`                                                          | `401` | `Bearer realm="gorush"`                                              | `Unauthenticated`  | Send a Bearer token.                          |
| Malformed Bearer header (`Bearer` with no token, extra values, double space)                                               | `401` | `Bearer realm="gorush", error="invalid_request"`                     | `Unauthenticated`  | Send exactly `Authorization: Bearer <token>`. |
| Invalid, expired, wrong `iss`/`aud`, failed `required_claims` or `allowed_client_ids`                                      | `401` | `Bearer realm="gorush", error="invalid_token"`                       | `Unauthenticated`  | Get a new token; check the IdP config.        |
| Valid token without the route's scope                                                                                      | `403` | `Bearer realm="gorush", error="insufficient_scope", scope="<scope>"` | `PermissionDenied` | Request a token with that scope.              |
| The issuer's keys couldn't be fetched: the JWKS fetch timed out (`verify_timeout`), was refused, or returned an HTTP error | `503` | none                                                                 | `Unavailable`      | Retry with backoff; the token may be fine.    |

The HTTP body is always `{"code": <status>, "message": "..."}`. Responses and
logs never contain the token.

### Common mistakes

| Symptom                                                                                         | Cause                                                                                 | Fix                                                                                                       |
| ----------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------- |
| gorush exits: `issuer discovery failed ... connection refused`                                  | IdP not reachable at startup                                                          | Start the IdP first or fix `issuer`. gorush won't start without it.                                       |
| gorush exits: `issuer discovery failed ... did not match the issuer URL returned by provider`   | `issuer` differs from the discovery document, often a trailing slash                  | Copy `issuer` from `<issuer>/.well-known/openid-configuration`.                                           |
| Every token gets `401`; discovery lists only `HS256` in `id_token_signing_alg_values_supported` | The IdP signs with a shared secret and publishes no usable JWKS                       | Switch the IdP to an asymmetric key (RS256 / ES256).                                                      |
| Token request fails with `invalid_target` or an audience error                                  | The IdP doesn't allow this client to request that `resource` / `audience`             | Allow the exact value for the client. See your [provider guide](oauth/README.md)'s troubleshooting.       |
| `401` with a fresh token                                                                        | `aud` doesn't contain `audience` (wrong `resource` / `audience` in the token request) | Request the token for gorush's audience; decode it to check `aud`.                                        |
| `403 insufficient_scope`                                                                        | The token lacks `scopes.push` / `scopes.read`                                         | Grant the scope to the client in the IdP and request it.                                                  |
| `403 insufficient_scope` although the client has the scope                                      | The IdP puts scopes in an `scp` array, not a `scope` string                           | Make the IdP emit a `scope` string; e.g. [Hydra troubleshooting](oauth/hydra.md#step-10-troubleshooting). |
| A refresh token is accepted                                                                     | `required_claims` is empty                                                            | Require a claim only access tokens carry, e.g. `{typ: Bearer}` (Keycloak).                                |
| `401` right after the token was issued                                                          | Clock skew between IdP and gorush makes `nbf`/`exp` fail                              | Sync clocks with NTP.                                                                                     |
| gorush exits: `invalid api.auth.oauth.required_claims item "type": want key=value`              | Malformed `GORUSH_API_AUTH_OAUTH_REQUIRED_CLAIMS`                                     | Use `key=value` pairs separated by spaces.                                                                |

## 9. Security notes

- **Fail closed.** With OAuth enabled, gorush won't start if discovery fails,
  and it never silently drops back to static-only or open mode.
- **Revocation.** Verification is offline, so a revoked token keeps working
  until it expires. Configure short access-token lifetimes in your IdP (for
  example 5–15 minutes) for callers that can send pushes.
- **No token logging.** Tokens never appear in logs, error messages or
  `/api/config`. Rejection reasons are logged at debug level without the token.
- **Use TLS** between callers and gorush (`core.ssl`, `core.auto_tls`, or a
  TLS-terminating proxy). A bearer token is as good as a password while it's
  valid.
- **Set `required_claims`** for any IdP that signs refresh or ID tokens with the
  same key as access tokens.
- **Issuer outages return `503`, not `401`.** gorush only contacts the JWKS
  endpoint when it needs keys (first request, or a new `kid` after key
  rotation). If that fetch times out, is refused, or gets an HTTP error, gorush
  returns `503` so callers retry instead of discarding a good token. The
  underlying OIDC library reports these failures as plain text, so gorush
  recognizes them by its `fetching keys` message; a library upgrade that
  changes that text would turn them back into `401`.
