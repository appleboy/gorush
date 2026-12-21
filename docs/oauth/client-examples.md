# Calling gorush with OAuth 2.0: client examples

Caller code for services that send pushes to gorush with an OAuth 2.0
access token from the client-credentials grant. The code works with any
IdP: each [provider guide](README.md) lists the token URL and the extra
token request parameters to plug in.

Back to [OAuth provider guides](README.md) ·
[OAuth 2.0 reference](../oauth.md).

- [Inputs](#inputs)
- [Rules for every caller](#rules-for-every-caller)
- [Go](#go)
- [Python](#python)
- [Node.js](#nodejs)
- [Checking the behavior](#checking-the-behavior)

Every sample does the same thing:

1. Fetch a token from the IdP's token endpoint with `client_credentials`.
2. Cache it and reuse it for every request until shortly before it expires.
3. Call `POST /api/push` with `Authorization: Bearer <token>`.
4. On `401`, drop the cached token, fetch a new one and retry **once**.
5. On `403`, stop: the client lacks the scope, so retrying can't help.
6. On `503`, report a retryable error: gorush couldn't fetch the IdP's keys.

## Inputs

All samples read the same environment variables:

| Variable        | Example                                         | Meaning                                                                 |
| --------------- | ----------------------------------------------- | ----------------------------------------------------------------------- |
| `TOKEN_URL`     | `http://localhost:4444/oauth2/token`            | The IdP's token endpoint (`token_endpoint` in its discovery document).  |
| `CLIENT_ID`     | `b7608f6f-b55f-42b0-b6a3-8a4320cb0bce`          | This caller's client ID.                                                |
| `CLIENT_SECRET` | (from your secret manager)                      | This caller's client secret.                                            |
| `TOKEN_PARAMS`  | `audience=https://gorush.local&scope=push:send` | Extra token request parameters, URL-encoded. Provider guides list them. |
| `GORUSH_URL`    | `http://localhost:8088`                         | gorush base URL, no trailing slash.                                     |

The samples send the client credentials in the form body
(`client_secret_post`). If your IdP expects HTTP Basic authentication
(`client_secret_basic`), change the one line marked in each sample.

The push body in the samples uses `"platform": 2` (Android) and a placeholder
device token. Use your real notification payload, see the [Web API](../api.md).

## Rules for every caller

- **Don't fetch a token per request.** Keep one token cache per process and
  share it. A token is valid for minutes to hours (`expires_in`), and the
  token endpoint is often rate-limited.
- **Refresh before expiry.** The Python and Node.js samples fetch a new token
  60 seconds before `expires_in` runs out (or halfway, for very short
  lifetimes). Go's `golang.org/x/oauth2` refreshes 10 seconds before.
- **Retry `401` once, with a new token.** A cached token can become invalid
  before it expires, for example after the IdP retires its signing key. Retry
  only once: a second `401` means a configuration problem (wrong audience,
  client not in `allowed_client_ids`), and looping would hammer the IdP.
- **Treat `403` as a configuration error.** The token is valid but lacks the
  route's scope. Fix the client's scopes in the IdP or the scope you request;
  don't retry.
- **Treat `503` as retryable.** gorush couldn't reach the IdP's JWKS. The token
  may be fine; retry with backoff.
- **Keep secrets out of source and logs.** Load `CLIENT_SECRET` from a secret
  manager or an environment variable injected at deploy time. Never log the
  secret or the access token. The samples log only that a token was fetched.
- **Use TLS** for both the token endpoint and gorush in production. A bearer
  token is as good as a password while it is valid. The `http://` URLs here
  are for the local [Hydra stack](hydra.md) only.

## Go

Uses [`golang.org/x/oauth2/clientcredentials`](https://pkg.go.dev/golang.org/x/oauth2/clientcredentials)
(verified with `v0.38.0`). `cfg.TokenSource` caches the token and fetches a
new one before it expires; the extra token parameters go into
`EndpointParams`. The `logFetches` transport is only there so you can see
when a token is fetched.

```bash
go mod init example.com/gorush-caller
go get golang.org/x/oauth2
# save the code below as main.go
go run .
```

```go
// Command gorush-caller sends push notifications to gorush with an OAuth 2.0
// client-credentials access token.
package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"time"

	"golang.org/x/oauth2"
	"golang.org/x/oauth2/clientcredentials"
)

// logFetches logs every request to the token endpoint, so you can see that
// the token is cached between pushes.
type logFetches struct{ next http.RoundTripper }

func (l logFetches) RoundTrip(r *http.Request) (*http.Response, error) {
	log.Printf("token fetched from %s", r.URL)
	return l.next.RoundTrip(r)
}

type gorushClient struct {
	cfg *clientcredentials.Config
	ctx context.Context // carries the HTTP client used for token requests
	url string
	ts  oauth2.TokenSource
}

func newGorushClient() (*gorushClient, error) {
	params, err := url.ParseQuery(os.Getenv("TOKEN_PARAMS")) // e.g. audience=...&scope=push:send
	if err != nil {
		return nil, fmt.Errorf("TOKEN_PARAMS: %w", err)
	}
	cfg := &clientcredentials.Config{
		ClientID:       os.Getenv("CLIENT_ID"),
		ClientSecret:   os.Getenv("CLIENT_SECRET"),
		TokenURL:       os.Getenv("TOKEN_URL"),
		EndpointParams: params,
		// Send the credentials in the form body (client_secret_post). Use
		// oauth2.AuthStyleInHeader if your IdP expects client_secret_basic.
		AuthStyle: oauth2.AuthStyleInParams,
	}
	tokenHTTP := &http.Client{Timeout: 10 * time.Second, Transport: logFetches{http.DefaultTransport}}
	ctx := context.WithValue(context.Background(), oauth2.HTTPClient, tokenHTTP)
	// cfg.TokenSource caches the token and fetches a new one shortly before
	// it expires. Keep one gorushClient for the life of the process.
	return &gorushClient{cfg: cfg, ctx: ctx, url: os.Getenv("GORUSH_URL"), ts: cfg.TokenSource(ctx)}, nil
}

var errForbidden = errors.New("403 forbidden: the client lacks the scope; fix the IdP or gorush config, don't retry")

func (c *gorushClient) push(body []byte) (string, error) {
	for attempt := 1; ; attempt++ {
		tok, err := c.ts.Token()
		if err != nil {
			return "", fmt.Errorf("get token: %w", err)
		}
		req, err := http.NewRequest(http.MethodPost, c.url+"/api/push", bytes.NewReader(body))
		if err != nil {
			return "", err
		}
		req.Header.Set("Content-Type", "application/json")
		tok.SetAuthHeader(req)

		resp, err := (&http.Client{Timeout: 10 * time.Second}).Do(req)
		if err != nil {
			return "", err
		}
		respBody, _ := io.ReadAll(resp.Body)
		resp.Body.Close()

		switch {
		case resp.StatusCode == http.StatusOK:
			return string(respBody), nil
		case resp.StatusCode == http.StatusUnauthorized && attempt == 1:
			// The cached token was rejected (for example the IdP rotated its
			// keys or gorush restarted with a new config): drop it, retry once.
			c.ts = c.cfg.TokenSource(c.ctx)
			continue
		case resp.StatusCode == http.StatusForbidden:
			return "", fmt.Errorf("%w: %s", errForbidden, respBody)
		case resp.StatusCode == http.StatusServiceUnavailable:
			return "", fmt.Errorf("503, gorush can't reach the IdP keys; retry with backoff: %s", respBody)
		default:
			return "", fmt.Errorf("unexpected %d: %s", resp.StatusCode, respBody)
		}
	}
}

func main() {
	c, err := newGorushClient()
	if err != nil {
		log.Fatal(err)
	}
	body := []byte(`{"notifications":[{"tokens":["device-token"],"platform":2,"message":"hello"}]}`)
	for i := 1; i <= 2; i++ {
		out, err := c.push(body)
		if err != nil {
			log.Fatalf("push %d: %v", i, err)
		}
		log.Printf("push %d: 200 %s", i, out)
	}
}
```

## Python

Python 3.9+ with [`requests`](https://pypi.org/project/requests/) (verified
with `2.34.2`; `pip install requests`). Save as `gorush_caller.py` and run
`python gorush_caller.py`.

```python
"""Send push notifications to gorush with an OAuth 2.0 client-credentials token."""

import os
import threading
import time
from urllib.parse import parse_qsl

import requests

TOKEN_URL = os.environ["TOKEN_URL"]
CLIENT_ID = os.environ["CLIENT_ID"]
CLIENT_SECRET = os.environ["CLIENT_SECRET"]
TOKEN_PARAMS = dict(parse_qsl(os.environ.get("TOKEN_PARAMS", "")))
GORUSH_URL = os.environ["GORUSH_URL"]


class TokenCache:
    """Caches one access token and fetches a new one 60 s before it expires."""

    def __init__(self):
        self._lock = threading.Lock()
        self._token = None
        self._refresh_at = 0.0

    def get(self):
        with self._lock:
            if self._token is None or time.time() >= self._refresh_at:
                self._fetch()
            return self._token

    def invalidate(self):
        with self._lock:
            self._token = None

    def _fetch(self):
        data = {
            "grant_type": "client_credentials",
            # client_secret_post; use auth=(CLIENT_ID, CLIENT_SECRET) instead
            # if your IdP expects client_secret_basic.
            "client_id": CLIENT_ID,
            "client_secret": CLIENT_SECRET,
            **TOKEN_PARAMS,
        }
        resp = requests.post(TOKEN_URL, data=data, timeout=10)
        resp.raise_for_status()
        body = resp.json()
        expires_in = int(body.get("expires_in", 300))
        self._token = body["access_token"]
        self._refresh_at = time.time() + expires_in - min(60, expires_in // 2)
        print(f"token fetched, expires_in={expires_in}")


class ForbiddenError(Exception):
    """403: the token lacks the scope. A config problem, don't retry."""


class UnavailableError(Exception):
    """503: gorush can't reach the IdP keys. Retry with backoff."""


tokens = TokenCache()  # one per process, shared by all requests


def push(notifications):
    for attempt in (1, 2):
        resp = requests.post(
            f"{GORUSH_URL}/api/push",
            json={"notifications": notifications},
            headers={"Authorization": f"Bearer {tokens.get()}"},
            timeout=10,
        )
        if resp.status_code == 401 and attempt == 1:
            tokens.invalidate()  # cached token rejected: fetch a new one, retry once
            continue
        break
    if resp.status_code == 403:
        raise ForbiddenError(resp.text)
    if resp.status_code == 503:
        raise UnavailableError(resp.text)
    resp.raise_for_status()
    return resp.json()


if __name__ == "__main__":
    msg = [{"tokens": ["device-token"], "platform": 2, "message": "hello"}]
    for i in (1, 2):
        print(f"push {i}:", push(msg))
```

## Node.js

Node.js 18+ (built-in `fetch`; verified with Node.js 24). No dependencies.
Save as `gorush-caller.mjs` and run `node gorush-caller.mjs`.

```javascript
// Send push notifications to gorush with an OAuth 2.0 client-credentials token.
// Node.js 18+ (built-in fetch).
const { TOKEN_URL, CLIENT_ID, CLIENT_SECRET, TOKEN_PARAMS = "", GORUSH_URL } = process.env;

// Caches one access token and fetches a new one 60 s before it expires.
// Concurrent callers share one in-flight token request.
class TokenCache {
  #token = null;
  #refreshAt = 0;
  #pending = null;

  async get() {
    if (this.#token && Date.now() < this.#refreshAt) return this.#token;
    this.#pending ??= this.#fetch().finally(() => (this.#pending = null));
    return this.#pending;
  }

  invalidate() {
    this.#token = null;
  }

  async #fetch() {
    const body = new URLSearchParams({
      grant_type: "client_credentials",
      // client_secret_post; send an "Authorization: Basic ..." header instead
      // if your IdP expects client_secret_basic.
      client_id: CLIENT_ID,
      client_secret: CLIENT_SECRET,
      ...Object.fromEntries(new URLSearchParams(TOKEN_PARAMS)),
    });
    const resp = await fetch(TOKEN_URL, { method: "POST", body, signal: AbortSignal.timeout(10_000) });
    if (!resp.ok) throw new Error(`token request failed: ${resp.status} ${await resp.text()}`);
    const { access_token, expires_in = 300 } = await resp.json();
    this.#token = access_token;
    this.#refreshAt = Date.now() + (expires_in - Math.min(60, Math.floor(expires_in / 2))) * 1000;
    console.log(`token fetched, expires_in=${expires_in}`);
    return access_token;
  }
}

class ForbiddenError extends Error {} // 403: missing scope, a config problem; don't retry
class UnavailableError extends Error {} // 503: gorush can't reach the IdP keys; retry with backoff

const tokens = new TokenCache(); // one per process, shared by all requests

export async function push(notifications) {
  let resp;
  for (const attempt of [1, 2]) {
    resp = await fetch(`${GORUSH_URL}/api/push`, {
      method: "POST",
      headers: { Authorization: `Bearer ${await tokens.get()}`, "Content-Type": "application/json" },
      body: JSON.stringify({ notifications }),
      signal: AbortSignal.timeout(10_000),
    });
    if (resp.status === 401 && attempt === 1) {
      tokens.invalidate(); // cached token rejected: fetch a new one, retry once
      continue;
    }
    break;
  }
  if (resp.status === 403) throw new ForbiddenError(await resp.text());
  if (resp.status === 503) throw new UnavailableError(await resp.text());
  if (!resp.ok) throw new Error(`unexpected ${resp.status}: ${await resp.text()}`);
  return resp.json();
}

const msg = [{ tokens: ["device-token"], platform: 2, message: "hello" }];
for (const i of [1, 2]) console.log(`push ${i}:`, await push(msg));
```

## Checking the behavior

Run against the [Hydra stack](hydra.md) with the client from its
[Step 4](hydra.md#step-4-create-a-client-per-caller-service) (values from
[Step 8](hydra.md#step-8-integrate-in-your-service)):

```bash
export TOKEN_URL=http://localhost:4444/oauth2/token
export TOKEN_PARAMS="audience=https://gorush.local&scope=push:send"
export GORUSH_URL=http://localhost:8088
export CLIENT_ID=... CLIENT_SECRET=...
```

Each sample sends two pushes and fetches the token only once:

```text
$ go run .
2026/12/21 12:02:54 token fetched from http://localhost:4444/oauth2/token
2026/12/21 12:02:54 push 1: 200 {"counts":0,"logs":[],"success":"ok"}
2026/12/21 12:02:54 push 2: 200 {"counts":0,"logs":[],"success":"ok"}

$ python gorush_caller.py
token fetched, expires_in=3599
push 1: {'counts': 0, 'logs': [], 'success': 'ok'}
push 2: {'counts': 0, 'logs': [], 'success': 'ok'}

$ node gorush-caller.mjs
token fetched, expires_in=3599
push 1: { counts: 0, logs: [], success: 'ok' }
push 2: { counts: 0, logs: [], success: 'ok' }
```

(`counts` is 0 because Android is disabled in the Hydra stack.)

Request a token without the push scope
(`TOKEN_PARAMS="audience=https://gorush.local&scope=stats:read"`) and the
sample stops at the first `403` without retrying:

```text
$ go run .
2026/12/21 12:03:22 token fetched from http://localhost:4444/oauth2/token
2026/12/21 12:03:22 push 1: 403 forbidden: the client lacks the scope; fix the IdP or gorush config, don't retry: {"code":403,"message":"Forbidden: token lacks required scope push:send."}
exit status 1
```

The Python and Node.js samples raise `ForbiddenError` with the same body.
When the cached token is rejected with `401` (simulated by sending a stale
token first), each sample fetches one new token and the retry succeeds.
