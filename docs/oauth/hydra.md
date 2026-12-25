# OAuth 2.0 with Ory Hydra: step-by-step guide

This guide takes you from nothing to callers that send pushes to gorush with
[Ory Hydra](https://github.com/ory/hydra) access tokens. It uses the runnable
stack in [`contrib/oauth/hydra/`](../../contrib/oauth/hydra/).

Back to [OAuth provider guides](README.md) ·
[OAuth 2.0 reference](../oauth.md).

- [Step 0: What you'll build and prerequisites](#step-0-what-youll-build-and-prerequisites)
- [Step 1: Run Hydra](#step-1-run-hydra)
- [Step 2: Make Hydra issue JWT access tokens](#step-2-make-hydra-issue-jwt-access-tokens)
- [Step 3: Register gorush as an audience](#step-3-register-gorush-as-an-audience)
- [Step 4: Create a client per caller service](#step-4-create-a-client-per-caller-service)
- [Step 5: Configure gorush](#step-5-configure-gorush)
- [Step 6: Get and decode a token by hand](#step-6-get-and-decode-a-token-by-hand)
- [Step 7: Call gorush](#step-7-call-gorush)
- [Step 8: Integrate in your service](#step-8-integrate-in-your-service)
- [Step 9: Production checklist](#step-9-production-checklist)
- [Step 10: Troubleshooting](#step-10-troubleshooting)
- [Step 11: Cleanup](#step-11-cleanup)
- [Checking this guide automatically](#checking-this-guide-automatically)

## Step 0: What you'll build and prerequisites

Verified with **Ory Hydra `v26.2.0`**, PostgreSQL 17 and
`appleboy/gorush:latest`.

> OAuth requires `appleboy/gorush:latest` until the first tagged release with
> OAuth; then pin that tag. Released images up to `appleboy/gorush:1.23.0`
> predate API authentication: they ignore the `GORUSH_API_AUTH_*` variables
> and start **without** any token check. Step 1's "ready when" check catches
> this.
<!-- TODO(release): replace "latest" with the first tagged release that includes OAuth. -->

You'll run a docker-compose stack with PostgreSQL, Hydra and gorush, create
one OAuth client per caller service, and call gorush over HTTP and gRPC with
Hydra access tokens.

```mermaid
flowchart TD
    subgraph compose["contrib/oauth/hydra/docker-compose.yml"]
        PG[(postgres)]
        MIG[hydra-migrate<br/>migrate sql -e --yes]
        HY[hydra serve all<br/>:4444 public, :4445 admin<br/>issuer http://hydra:4444]
        GR[gorush :8088 / :9000<br/>GORUSH_API_AUTH_OAUTH_*]
        MIG --> PG
        HY --> PG
        GR -- "startup: OIDC discovery<br/>first use / new kid: JWKS" --> HY
    end
    SETUP[setup-clients.sh<br/>docker-compose exec hydra<br/>hydra create oauth2-client] --> HY
    SETUP --> CRED[CLIENT_ID / CLIENT_SECRET]
    CRED --> CALLER[your service<br/>client-examples.md]
    CALLER -- "POST localhost:4444/oauth2/token<br/>client_credentials + audience" --> HY
    CALLER -- "Authorization: Bearer JWT" --> GR
```

| Service         | Port on the host | Purpose                                                                                      |
| --------------- | ---------------- | -------------------------------------------------------------------------------------------- |
| `postgres`      | none             | Stores Hydra's clients and signing keys, so they survive restarts.                           |
| `hydra-migrate` | none             | Creates Hydra's tables, then exits.                                                          |
| `hydra`         | `4444` (public)  | Discovery, JWKS and token endpoint. The admin API (`4445`) stays inside the compose network. |
| `gorush`        | `8088` / `9000`  | HTTP API and gRPC, with OAuth enabled.                                                       |

You need Docker 24+ with Compose v2 (`docker-compose`, or `docker compose`
with the Compose plugin; both work), `curl`, `jq`, `openssl` and, for the
gRPC step, [`grpcurl`](https://github.com/fullstorydev/grpcurl). Run every
command from `contrib/oauth/hydra/`.

**One name for the issuer.** Hydra's issuer is `http://hydra:4444`, the name
gorush uses to reach Hydra inside the compose network. Your shell and your
services on the host request tokens from `localhost:4444`, but the token's
`iss` is still `http://hydra:4444`, so it matches gorush's `issuer` byte for
byte. Callers never need to resolve the name `hydra`. If you set the issuer to
`http://localhost:4444` instead, gorush's discovery fails at startup (inside
its container, `localhost` is gorush itself). This is the most common reason
a compose setup fails; see [Step 10](#step-10-troubleshooting).

## Step 1: Run Hydra

Create `.env` from the example and set a real system secret:

```bash
cd contrib/oauth/hydra
cp .env.example .env
openssl rand -hex 32   # paste the output as SECRETS_SYSTEM in .env
```

`.env` holds:

| Variable                    | Meaning                                                                                               |
| --------------------------- | ----------------------------------------------------------------------------------------------------- |
| `SECRETS_SYSTEM`            | Hydra's encryption secret (16+ characters). Keep it stable: changing it makes stored keys unreadable. |
| `GORUSH_IMAGE`              | `appleboy/gorush:latest` (see Step 0).                                                                |
| `GORUSH_STATIC_TOKEN`       | Optional static bearer token accepted next to OAuth (`legacy-static`; empty = none).                  |
| `GORUSH_ALLOWED_CLIENT_IDS` | Client IDs gorush accepts, filled in at [Step 5](#step-5-configure-gorush).                           |

Start the stack:

```bash
docker-compose up -d
```

Compose starts PostgreSQL, runs the migrations, waits for Hydra's
`/health/ready`, and only then starts gorush, because gorush runs OIDC
discovery at startup and exits if the issuer can't be reached.

The stack is ready when all three checks pass:

```bash
curl -s localhost:4444/.well-known/openid-configuration | jq -r .issuer
```

```text
http://hydra:4444
```

```bash
docker-compose logs gorush | grep 'HTTPD server'
```

```text
hydra-gorush-1  | {"level":"info","msg":"HTTPD server is running on 8088 port.","time":"2026-12-21T06:01:05Z"}
```

```bash
curl -si -X POST localhost:8088/api/push | head -1
```

```text
HTTP/1.1 401 Unauthorized
```

The `401` shows OAuth is on. Any other status means gorush is running
without authentication: check `GORUSH_IMAGE` (Step 0).

gorush also logs a `WARN` that `required_claims` is empty;
[Step 5](#step-5-configure-gorush) explains why that is safe with Hydra.

## Step 2: Make Hydra issue JWT access tokens

By default Hydra issues opaque access tokens and puts scopes in an `scp` array.
gorush needs JWTs with a space-separated `scope` string, so the compose file
sets both strategies on the `hydra` service:

```yaml
URLS_SELF_ISSUER: http://hydra:4444
STRATEGIES_ACCESS_TOKEN: jwt
STRATEGIES_JWT_SCOPE_CLAIM: string
```

- `URLS_SELF_ISSUER` becomes the token `iss`, and so gorush's `issuer`.
- `STRATEGIES_ACCESS_TOKEN=jwt` makes access tokens RS256-signed JWTs whose
  keys Hydra publishes at `/.well-known/jwks.json`. Without it tokens look like
  `ory_at_...` and gorush rejects them with `401`.
- `STRATEGIES_JWT_SCOPE_CLAIM=string` writes scopes to `scope` instead of
  `scp`. Without it every scope check fails with `403`.

Check the signing algorithm and key location:

```bash
curl -s localhost:4444/.well-known/openid-configuration | jq '{issuer,jwks_uri,token_endpoint}'
```

```json
{
  "issuer": "http://hydra:4444",
  "jwks_uri": "http://hydra:4444/.well-known/jwks.json",
  "token_endpoint": "http://hydra:4444/oauth2/token"
}
```

The URLs use the issuer's host name. gorush fetches them from inside the
network; from the host, use `localhost:4444` with the same path.

## Step 3: Register gorush as an audience

Hydra has no separate "API" object. The audience is a string that each client
is allowed to request, and that the token carries in `aud`. This guide uses
`https://gorush.local`; pick a stable URL that names your gorush deployment.

- gorush side: `GORUSH_API_AUTH_OAUTH_AUDIENCE: https://gorush.local` in the
  compose file.
- Hydra side: every client gets `--audience https://gorush.local`
  ([Step 4](#step-4-create-a-client-per-caller-service)). `--audience` is an
  allowlist: Hydra rejects a token request for any other audience.
- Caller side: every token request sends `audience=https://gorush.local`.

Enter it exactly the same in all three places (no trailing slash).

## Step 4: Create a client per caller service

Give each service that calls gorush its own client, with only the scopes it
needs. Then you can revoke one service without touching the others, and
gorush's `allowed_client_ids` can name each one.

`setup-clients.sh <client-name> <scope>...` creates a client through Hydra's
admin API inside the container:

```bash
./setup-clients.sh demo-svc push:send stats:read > demo-svc.env
```

```text
created client "demo-svc" (scopes: push:send stats:read, audience: https://gorush.local)
```

`demo-svc.env` now holds `CLIENT_ID=...` and `CLIENT_SECRET=...`. The secret
is only shown once; in a real deployment move it to your secret manager and
delete the file.

The script runs:

```bash
docker-compose exec -T hydra hydra create oauth2-client \
  --endpoint http://127.0.0.1:4445 \
  --name demo-svc \
  --grant-type client_credentials \
  --scope push:send --scope stats:read \
  --audience https://gorush.local \
  --token-endpoint-auth-method client_secret_post \
  --format json
```

- `--grant-type client_credentials`: service-to-service, no user involved.
- `--scope`: the scopes the client may request. gorush uses `push:send` for
  `POST /api/push` and gRPC `Send`, and `stats:read` for the stat, config and
  metrics endpoints ([reference](../oauth.md#2-concepts)).
- `--audience`: the audience allowlist from [Step 3](#step-3-register-gorush-as-an-audience).
- `--token-endpoint-auth-method client_secret_post`: the client sends its
  secret in the form body, as the [client examples](client-examples.md) do.

A service that only sends pushes needs only `push:send`:

```bash
./setup-clients.sh billing-svc push:send > billing-svc.env
```

## Step 5: Configure gorush

The compose file configures gorush with environment variables (see the
[configuration reference](../oauth.md#3-configuration-reference) for every
field):

| Setting              | Value                          | Why                                                                                                                                                                                                                                                                  |
| -------------------- | ------------------------------ | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `issuer`             | `http://hydra:4444`            | Hydra's `URLS_SELF_ISSUER`, exactly, no trailing slash. Copy it from the discovery document.                                                                                                                                                                         |
| `audience`           | `https://gorush.local`         | Must be in each client's `--audience` list and in the token request.                                                                                                                                                                                                 |
| `required_claims`    | empty                          | Hydra access tokens carry no claim that marks them as access tokens, but in this setup that is safe: Hydra's refresh tokens are opaque, not JWTs, and its ID tokens carry the client ID as `aud`, so they fail gorush's audience check. gorush logs a `WARN` anyway. |
| `allowed_client_ids` | the `CLIENT_ID` of each caller | Limits access to the clients you created for gorush, even if other Hydra clients may request the same audience.                                                                                                                                                      |
| `scopes.push`        | `push:send`                    | Scope for `POST /api/push` and gRPC `Send`.                                                                                                                                                                                                                          |
| `scopes.read`        | `stats:read`                   | Scope for the stat, config and metrics endpoints.                                                                                                                                                                                                                    |

Add the client ID to the allowlist. Print it:

```bash
grep CLIENT_ID demo-svc.env
```

```text
CLIENT_ID=eb21e3ec-2f8f-4f2f-8f57-e77c001dd3f5
```

Put it in `.env` (separate several IDs with spaces):

```bash
GORUSH_ALLOWED_CLIENT_IDS=eb21e3ec-2f8f-4f2f-8f57-e77c001dd3f5
```

Recreate gorush so it reads the new value (`docker-compose restart` would keep
the old environment):

```bash
docker-compose up -d gorush
```

Check it:

```bash
docker-compose exec gorush env | grep ALLOWED
```

```text
GORUSH_API_AUTH_OAUTH_ALLOWED_CLIENT_IDS=eb21e3ec-2f8f-4f2f-8f57-e77c001dd3f5
```

A token from a client that isn't in the list now gets `401` with
`error="invalid_token"`. `billing-svc` from Step 4, for example, is rejected
until you add its ID too.

## Step 6: Get and decode a token by hand

Load the client credentials and define a helper. The `audience` parameter
becomes the token's `aud`:

```bash
set -a; . ./demo-svc.env; set +a
tok() { curl -s -X POST http://localhost:4444/oauth2/token \
    -d grant_type=client_credentials -d client_id="$CLIENT_ID" -d client_secret="$CLIENT_SECRET" \
    -d audience=https://gorush.local -d scope="$1" | jq -r .access_token; }
PUSH_TOKEN=$(tok "push:send"); READ_TOKEN=$(tok "stats:read")
```

The raw token response (access token shortened) looks like this:

```json
{
  "access_token": "eyJhbGciOiJSUzI1NiIs...",
  "expires_in": 3599,
  "scope": "push:send",
  "token_type": "bearer"
}
```

Decode the header and payload:

```bash
echo "$PUSH_TOKEN" | jq -R 'split(".")[0] | @base64d | fromjson'
echo "$PUSH_TOKEN" | jq -R 'split(".")[1] | @base64d | fromjson'
```

```json
{
  "alg": "RS256",
  "kid": "5e563fbc-de77-49b3-b690-69ae4a46798e",
  "typ": "JWT"
}
{
  "aud": [
    "https://gorush.local"
  ],
  "client_id": "eb21e3ec-2f8f-4f2f-8f57-e77c001dd3f5",
  "exp": 1797836474,
  "ext": {},
  "iat": 1797832874,
  "iss": "http://hydra:4444",
  "jti": "0beba922-8eda-45ac-9a02-afb6076b1657",
  "nbf": 1797832874,
  "scope": "push:send",
  "sub": "eb21e3ec-2f8f-4f2f-8f57-e77c001dd3f5"
}
```

Check that `iss` is `http://hydra:4444`, `aud` contains
`https://gorush.local`, `scope` is a string, and `client_id` is in the
allowlist. `kid` names the signing key; it changes when you rotate keys
([Step 9](#step-9-production-checklist)).

A token requested without `audience` has an empty `aud`, and gorush rejects it
with `401`.

## Step 7: Call gorush

Send a push with the push token:

```bash
curl -i -X POST localhost:8088/api/push -H "Authorization: Bearer $PUSH_TOKEN" -H 'Content-Type: application/json' -d '{"notifications":[{"tokens":["x"],"platform":2,"message":"hi"}]}'
```

```text
HTTP/1.1 200 OK

{"counts":0,"logs":[],"success":"ok"}
```

(`counts` is 0 here because Android is disabled in the stack. It enables a
placeholder Huawei platform only so gorush can start without push
credentials.)

Read stats with the read token, and with the static token:

```bash
curl -i localhost:8088/api/stat/app -H "Authorization: Bearer $READ_TOKEN"
curl -i localhost:8088/api/stat/app -H "Authorization: Bearer legacy-static"
```

Both return `200`. The push token can't read stats:

```bash
curl -i localhost:8088/api/stat/app -H "Authorization: Bearer $PUSH_TOKEN"
```

```text
HTTP/1.1 403 Forbidden
Www-Authenticate: Bearer realm="gorush", error="insufficient_scope", scope="stats:read"

{"code":403,"message":"Forbidden: token lacks required scope stats:read."}
```

And the read token can't send pushes:

```bash
curl -i -X POST localhost:8088/api/push -H "Authorization: Bearer $READ_TOKEN" -H 'Content-Type: application/json' -d '{"notifications":[{"tokens":["x"],"platform":2,"message":"hi"}]}'
```

```text
HTTP/1.1 403 Forbidden
Www-Authenticate: Bearer realm="gorush", error="insufficient_scope", scope="push:send"

{"code":403,"message":"Forbidden: token lacks required scope push:send."}
```

gRPC `Send` takes the token in the `authorization` metadata:

```bash
grpcurl -plaintext -H "authorization: Bearer $PUSH_TOKEN" -d '{"platform":2,"tokens":["x"],"message":"hi"}' localhost:9000 proto.Gorush/Send
```

```json
{
  "success": true,
  "counts": 1
}
```

With `$READ_TOKEN` the call fails with `PermissionDenied`, and with an invalid
token with `Unauthenticated`:

```text
ERROR:
  Code: PermissionDenied
  Message: token lacks required scope push:send
```

The health check needs no token:

```bash
grpcurl -plaintext -d '{}' localhost:9000 proto.Health/Check
```

```json
{
  "status": "SERVING"
}
```

## Step 8: Integrate in your service

Use the code in [client examples](client-examples.md) (Go, Python, Node.js)
with these values:

| Input           | Value                                                                                                                            |
| --------------- | -------------------------------------------------------------------------------------------------------------------------------- |
| `TOKEN_URL`     | `http://localhost:4444/oauth2/token` in this stack; in production `<issuer>/oauth2/token` (the `token_endpoint` from discovery). |
| `CLIENT_ID`     | From `setup-clients.sh` (Step 4).                                                                                                |
| `CLIENT_SECRET` | From `setup-clients.sh`, loaded from your secret manager.                                                                        |
| `TOKEN_PARAMS`  | `audience=https://gorush.local&scope=push:send` (add `stats:read`, space-separated, only if the service reads stats).            |
| `GORUSH_URL`    | `http://localhost:8088` in this stack.                                                                                           |
| Client auth     | `client_secret_post` (credentials in the form body), as registered by `setup-clients.sh`.                                        |

Hydra-specific notes:

- `audience` is required. Without it the token's `aud` is empty and gorush
  returns `401`.
- Ask only for the scopes the client is registered with. Asking for another
  one fails at Hydra with `invalid_scope`, before gorush is involved.
- The client-credentials grant issues no refresh token. When the access token
  is about to expire, the caller requests a new one, which the samples do.

## Step 9: Production checklist

The stack is for development. Before production:

- [ ] **Secrets.** Generate `SECRETS_SYSTEM` with `openssl rand -hex 32` and
  keep it in a secret manager; it encrypts the signing keys stored in the
  database, so losing or changing it makes them unreadable (see
  Hydra's [secret rotation docs](https://www.ory.sh/docs/hydra/self-hosted/secrets-key-rotation)).
  Replace the fixed PostgreSQL password and use TLS to the database
  (`sslmode=verify-full` in `DSN`). Store each client secret in the
  calling service's secret store, never in source or logs.
- [ ] **TLS everywhere, no `--dev`.** `--dev` allows plain HTTP. In
  production, serve Hydra's public port over HTTPS (for example behind a
  TLS-terminating proxy), set `URLS_SELF_ISSUER` to that `https://` URL,
  and use the same URL as gorush's `issuer`. Once the issuer has one
  public name that both gorush and callers resolve, the compose-network
  name trick from Step 0 is no longer needed. Put gorush behind TLS too
  (`core.ssl`, `core.auto_tls`, or a proxy).
- [ ] **Admin API stays private.** Never publish port `4445`; it can create
  clients and keys without authentication. The compose file doesn't publish
  it.
- [ ] **Short token lifespan.** gorush verifies tokens offline, so a token
  stays valid until it expires. Hydra's default is 1 hour. Set
  `TTL_ACCESS_TOKEN` on the `hydra` service, for example `15m`; the token
  response then reports `"expires_in": 899`. The [client examples](client-examples.md)
  refresh on their own, so nothing changes for callers.
- [ ] **Rotate signing keys.** Add a new key to Hydra's access-token key set.
  Hydra signs new tokens with it right away and keeps publishing the old
  key, so tokens already issued keep working:

  ```bash
  docker-compose exec hydra hydra create jwks hydra.jwt.access-token --alg RS256 --endpoint http://127.0.0.1:4445
  ```

  ```text
  SET ID			KEY ID					ALGORITHM	USE
  hydra.jwt.access-token	f8bbe006-12b3-4f52-bc54-d174a600e88a	RS256		sig
  ```

  New tokens carry the new `kid`. gorush doesn't need a restart: it
  fetches the JWKS again when it sees an unknown `kid`, and the new token
  gets `200`. After the longest token lifetime has passed, retire the old
  key through the admin API (the `hydra` CLI can only delete whole key
  sets). This runs `curl` on the compose network, whose name is
  `<directory>_default`:

  ```bash
  docker run --rm --network hydra_default curlimages/curl -s -o /dev/null -w '%{http_code}\n' \
    -X DELETE http://hydra:4445/admin/keys/hydra.jwt.access-token/<old kid>
  ```

  It prints `204`, and the old `kid` disappears from
  `/.well-known/jwks.json`.
- [ ] **Know how to revoke access.** For one caller service, do both:
  1. Remove its client ID from `GORUSH_ALLOWED_CLIENT_IDS` and recreate
     gorush. Its tokens get `401` from then on.
  2. Delete the client in Hydra, so it can't get new tokens:

     ```bash
     docker-compose exec hydra hydra delete oauth2-client <client id> --endpoint http://127.0.0.1:4445
     ```

     A token request then fails with `invalid_client`. Deleting the
     client alone isn't enough: tokens it already holds keep working at
     gorush until they expire.
- [ ] **Pin versions.** Keep Hydra pinned (`oryd/hydra:v26.2.0` here) and
  re-test this guide before upgrading. Pin gorush to the first tagged
  release with OAuth once it exists (Step 0).
- [ ] **Sync clocks** (NTP) on the Hydra and gorush hosts. Clock skew makes
  the `nbf` and `exp` checks fail.

## Step 10: Troubleshooting

Generic errors (wrong `aud`, missing scope, `503`) are in the
[reference](../oauth.md#8-errors-and-troubleshooting). Hydra-specific ones:

| Symptom                                                                                                                                                                   | Cause                                                                                                    | Fix                                                                                                                  |
| ------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------- |
| gorush keeps restarting; its log shows `issuer discovery failed for "http://hydra:4444": ... did not match the issuer URL returned by provider ("http://localhost:4444")` | Hydra's `URLS_SELF_ISSUER` differs from gorush's `issuer`                                                | Use the same value in both (`http://hydra:4444` in this stack). See "One name for the issuer" in Step 0.             |
| gorush keeps restarting; its log shows `issuer discovery failed for "http://hydra:4444": ... dial tcp: lookup hydra on 127.0.0.11:53: server misbehaving`                 | Hydra isn't running (stopped or crashed), so its name doesn't resolve on the compose network             | Start Hydra (`docker-compose up -d hydra`) and check the `hydra` logs. gorush restarts on its own once Hydra is up.  |
| Token request fails: `invalid_request`, "Requested audience 'https://other.local' has not been whitelisted by the OAuth 2.0 Client."                                      | The client's `--audience` list doesn't contain the requested audience                                    | Request exactly `https://gorush.local`, or create the client with that audience.                                     |
| Token request fails: `invalid_scope`, "The OAuth 2.0 Client is not allowed to request scope 'push:send'."                                                                 | The client wasn't created with that scope                                                                | Create a client with the scope (`setup-clients.sh <name> push:send`).                                                |
| Token request fails: `invalid_client`, "Client authentication failed ..."                                                                                                 | Wrong or deleted client, wrong secret, or the secret sent as HTTP Basic to a `client_secret_post` client | Check the credentials; send them in the form body, or create the client with the auth method your code uses.         |
| The access token starts with `ory_at_` and gorush returns `401`                                                                                                           | Hydra issues opaque tokens (`STRATEGIES_ACCESS_TOKEN` not `jwt`)                                         | Set `STRATEGIES_ACCESS_TOKEN=jwt`.                                                                                   |
| `403 insufficient_scope` although the client has the scope; the decoded token has `"scp": ["push:send"]` and no `scope`                                                   | Hydra writes scopes as an `scp` array (its default)                                                      | Set `STRATEGIES_JWT_SCOPE_CLAIM=string`.                                                                             |
| `401 invalid_token` with a fresh token whose `aud` is `[]`                                                                                                                | The token request had no `audience` parameter                                                            | Send `audience=https://gorush.local`.                                                                                |
| `401 invalid_token` with a fresh, correct-looking token                                                                                                                   | The `client_id` isn't in `GORUSH_ALLOWED_CLIENT_IDS`, or gorush wasn't recreated after editing `.env`    | Add the ID and run `docker-compose up -d gorush`; check with `docker-compose exec gorush env`.                       |
| `curl: (6) Could not resolve host: hydra` on the host                                                                                                                     | You used a URL from the discovery document (`http://hydra:4444/...`) from the host                       | From the host, use `localhost:4444` with the same path. Only gorush uses the `hydra` name.                           |

To see why gorush rejected a token, read its log. With the default
`log.access_level` (`debug`) it logs the reason, never the token:

```bash
docker-compose logs gorush | grep 'bearer token rejected'
```

```text
hydra-gorush-1  | {"level":"debug","msg":"bearer token rejected: invalid token: oidc: malformed jwt: go-jose/go-jose: compact JWS format must have three parts","time":"2026-12-21T06:02:07Z"}
```

## Step 11: Cleanup

Stop the stack and delete its data (clients and keys in PostgreSQL):

```bash
docker-compose down -v
rm -f .env ./*-svc.env
```

Leave out `-v` to keep the database for next time.

## Checking this guide automatically

`contrib/oauth/hydra/verify.sh` runs every step above, the error, rotation
and troubleshooting cases, and the [client examples](client-examples.md)
(extracted from that page, in Go, Python and Node.js, including Python 3.9
and Node.js 18 in containers). It uses its own compose project, so it doesn't
touch your `.env` or a stack you started yourself, and removes everything
when it's done:

```bash
./verify.sh          # about 3 minutes; prints PASS / FAIL / SKIP per check
./verify.sh --keep   # leave the stack and work files for debugging
```

Run it after changing the guide, the compose file, or the Hydra or gorush
version. It exits non-zero if any check fails.
