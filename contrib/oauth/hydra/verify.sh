#!/usr/bin/env bash
# End-to-end check of docs/oauth/hydra.md and docs/oauth/client-examples.md.
#
# Usage: ./verify.sh [--keep]
#
# Starts its own copy of this stack under the compose project
# "gorush-oauth-verify" (your .env and your own stack are not used), runs
# every step of the guide plus the error, rotation and troubleshooting cases,
# runs the Go / Python / Node.js samples extracted from client-examples.md,
# prints PASS / FAIL / SKIP per check, and removes the stack and its data at
# the end (--keep leaves it running).
#
# Needs: docker with docker-compose or the compose plugin, curl, jq, openssl.
# Optional (checks are skipped without them): grpcurl, go, python3, node.
# Needs network access for images, Go modules and pip. Ports 4444, 8088 and
# 9000 must be free. Takes about 3 minutes.
set -uo pipefail

cd "$(dirname "$0")" || exit 1
HERE="$(pwd)"
ROOT="$(cd ../../.. && pwd)"
EXAMPLES="$ROOT/docs/oauth/client-examples.md"
KEEP=false
[ "${1:-}" = "--keep" ] && KEEP=true

export COMPOSE_PROJECT_NAME=gorush-oauth-verify
SECRETS_SYSTEM="$(openssl rand -hex 32)"
export SECRETS_SYSTEM
export GORUSH_IMAGE="${GORUSH_IMAGE:-appleboy/gorush:latest}"
export GORUSH_STATIC_TOKEN=legacy-static
export GORUSH_ALLOWED_CLIENT_IDS=""
NET="${COMPOSE_PROJECT_NAME}_default"
AUD=https://gorush.local
TOKEN_ENDPOINT=http://localhost:4444/oauth2/token
PUSH_BODY='{"notifications":[{"tokens":["x"],"platform":2,"message":"hi"}]}'
WORK="$(mktemp -d)"

if docker compose version >/dev/null 2>&1; then
  COMPOSE_CMD=(docker compose)
else
  COMPOSE_CMD=(docker-compose)
fi
COMPOSE=("${COMPOSE_CMD[@]}" -f "$HERE/docker-compose.yml")
compose() { "${COMPOSE[@]}" "$@"; }
# compose with an extra override file for the hydra service
compose_with() { "${COMPOSE[@]}" -f "$1" "${@:2}"; }

PASS=0 FAIL=0 SKIP=0
ok() { PASS=$((PASS + 1)); echo "PASS  $1"; }
bad() { FAIL=$((FAIL + 1)); echo "FAIL  $1: $2"; }
skip() { SKIP=$((SKIP + 1)); echo "SKIP  $1: $2"; }
check() { if [ "$2" = "$3" ]; then ok "$1"; else bad "$1" "expected [$2], got [$3]"; fi; }
check_has() { if grep -qF -- "$2" <<<"$3"; then ok "$1"; else bad "$1" "missing [$2] in [$3]"; fi; }
section() { echo; echo "=== $*"; }
show() { sed 's/^/    | /'; }
have() { command -v "$1" >/dev/null 2>&1; }
# like check, but prints the program output (file $4) on failure
check_out() { if [ "$2" = "$3" ]; then ok "$1"; else bad "$1" "expected [$2], got [$3]"; show <"$4"; fi; }

cleanup() {
  if $KEEP; then
    echo "stack left running (--keep): COMPOSE_PROJECT_NAME=$COMPOSE_PROJECT_NAME, work dir $WORK"
  else
    compose down -v >/dev/null 2>&1
    rm -rf "$WORK"
  fi
}

wait_url() { # url seconds
  for _ in $(seq 1 "$2"); do curl -sf -o /dev/null "$1" && return 0; sleep 1; done
  return 1
}
wait_hydra() { wait_url http://localhost:4444/health/ready 60; }
wait_gorush() { sleep 1; wait_url http://localhost:8088/healthz 60; }
status_of() { curl -s -o /dev/null -w '%{http_code}' "$@"; }
push_status() { status_of -X POST localhost:8088/api/push -H "Authorization: Bearer $1" -H 'Content-Type: application/json' -d "$PUSH_BODY"; }
token_json() { # client_id secret audience scope
  local args=(-s -X POST "$TOKEN_ENDPOINT" -d grant_type=client_credentials -d "client_id=$1" -d "client_secret=$2" -d "scope=$4")
  [ -n "$3" ] && args+=(-d "audience=$3")
  curl "${args[@]}"
}
token() { token_json "$@" | jq -r .access_token; }
jwt_part() { jq -R "split(\".\")[$1] | @base64d | fromjson"; }
env_val() { grep "^$1=" "$2" | cut -d= -f2-; }
recreate_gorush() { compose up -d gorush >/dev/null 2>&1; wait_gorush; }
restore_hydra() { compose up -d hydra >/dev/null 2>&1; wait_hydra; }
hydra_override() { # name yaml-env-lines...
  local f="$WORK/$1.yml"
  printf 'services:\n  hydra:\n    environment:\n' >"$f"
  shift
  for l in "$@"; do printf '      %s\n' "$l" >>"$f"; done
  echo "$f"
}

# ---------------------------------------------------------------- preflight
section "Preflight"
for t in docker curl jq openssl; do
  have "$t" || { echo "missing required tool: $t"; exit 2; }
done
for p in 4444 8088 9000; do
  if (echo >"/dev/tcp/127.0.0.1/$p") 2>/dev/null; then
    echo "port $p is in use; stop the other stack first (docker-compose down in contrib/oauth/hydra)"
    exit 2
  fi
done
trap cleanup EXIT
{
  echo "date:     $(date -u +%Y-%m-%dT%H:%M:%SZ)"
  echo "docker:   $(docker version --format '{{.Server.Version}}' 2>/dev/null)"
  echo "compose:  ${COMPOSE_CMD[*]} $("${COMPOSE_CMD[@]}" version --short 2>/dev/null)"
  echo "image:    $GORUSH_IMAGE"
  have go && echo "go:       $(go env GOVERSION)"
  have python3 && echo "python3:  $(python3 -V 2>&1)"
  have node && echo "node:     $(node --version)"
  have grpcurl && echo "grpcurl:  $(grpcurl -version 2>&1)"
} | show

# Extract the samples from client-examples.md so the docs are what runs.
extract() { # section-heading fence-lang
  awk -v h="$1" -v l="$2" '
    $0 == h { s = 1; next }
    s && $0 == "```" l { c = 1; next }
    c && $0 == "```" { exit }
    c { print }' "$EXAMPLES"
}
extract "## Go" go >"$WORK/main.go"
extract "## Python" python >"$WORK/gorush_caller.py"
extract "## Node.js" javascript >"$WORK/gorush-caller.mjs"
for f in main.go gorush_caller.py gorush-caller.mjs; do
  if [ -s "$WORK/$f" ]; then ok "extract $f from client-examples.md"; else bad "extract $f" "empty"; fi
done
# Node library form: the sample without its two-line demo at the bottom.
grep -v -E '^const msg = |^for \(const i of \[1, 2\]\)' "$WORK/gorush-caller.mjs" >"$WORK/lib.mjs"

HAVE_GO=false HAVE_PY=false HAVE_NODE=false
if have go; then
  mkdir -p "$WORK/go" && cp "$WORK/main.go" "$WORK/go/"
  if (cd "$WORK/go" && go mod init example.com/gorush-caller >/dev/null 2>&1 &&
    go get golang.org/x/oauth2@v0.38.0 >/dev/null 2>&1 && go mod tidy >/dev/null 2>&1 && go vet . 2>&1); then
    HAVE_GO=true && ok "go sample builds and vets (golang.org/x/oauth2 v0.38.0)"
  else
    bad "go sample build" "go vet failed"
  fi
fi
if have python3 && python3 -m venv "$WORK/venv" >/dev/null 2>&1 &&
  "$WORK/venv/bin/pip" install -q requests >/dev/null 2>&1; then
  HAVE_PY=true
fi
have node && HAVE_NODE=true

# ---------------------------------------------------------------- Step 1
section "Step 1: run Hydra"
compose down -v >/dev/null 2>&1
compose up -d 2>&1 | tail -1 | show
wait_hydra || bad "hydra ready" "timeout"
wait_gorush || bad "gorush ready" "timeout"
check "hydra version" "$(grep -o 'oryd/hydra:v[0-9.]*' docker-compose.yml | head -1 | cut -d: -f2)" \
  "$(compose exec -T hydra hydra version 2>/dev/null | awk '/^Version:/ {print $2}')"
check "discovery issuer" "http://hydra:4444" "$(curl -s localhost:4444/.well-known/openid-configuration | jq -r .issuer)"
check_has "gorush log: HTTPD ready" "HTTPD server is running on 8088 port." "$(compose logs gorush 2>&1)"
check_has "gorush log: required_claims WARN" "required_claims is empty" "$(compose logs gorush 2>&1)"
check "token-less POST /api/push" "401" "$(status_of -X POST localhost:8088/api/push)"

# ---------------------------------------------------------------- Step 2
section "Step 2: JWT access tokens"
D="$(curl -s localhost:4444/.well-known/openid-configuration)"
echo "$D" | jq '{issuer,jwks_uri,token_endpoint}' | show
check "jwks_uri" "http://hydra:4444/.well-known/jwks.json" "$(echo "$D" | jq -r .jwks_uri)"
check "token_endpoint" "http://hydra:4444/oauth2/token" "$(echo "$D" | jq -r .token_endpoint)"

# ---------------------------------------------------------------- Step 4
section "Step 4: clients"
./setup-clients.sh demo-svc push:send stats:read >"$WORK/demo-svc.env" 2>"$WORK/err" && show <"$WORK/err"
./setup-clients.sh billing-svc push:send >"$WORK/billing-svc.env" 2>/dev/null
./setup-clients.sh stats-svc stats:read >"$WORK/stats-svc.env" 2>/dev/null
CID="$(env_val CLIENT_ID "$WORK/demo-svc.env")" CSECRET="$(env_val CLIENT_SECRET "$WORK/demo-svc.env")"
BID="$(env_val CLIENT_ID "$WORK/billing-svc.env")" BSECRET="$(env_val CLIENT_SECRET "$WORK/billing-svc.env")"
SID="$(env_val CLIENT_ID "$WORK/stats-svc.env")" SSECRET="$(env_val CLIENT_SECRET "$WORK/stats-svc.env")"
for c in "demo-svc:$CID" "billing-svc:$BID" "stats-svc:$SID"; do
  if [ -n "${c#*:}" ] && [ "${c#*:}" != null ]; then ok "setup-clients.sh ${c%%:*}"; else bad "setup-clients.sh ${c%%:*}" "no CLIENT_ID"; fi
done
check "setup-clients.sh usage error exit code" "2" "$(./setup-clients.sh onlyname >/dev/null 2>&1; echo $?)"

# ---------------------------------------------------------------- Step 5
section "Step 5: allowlist"
export GORUSH_ALLOWED_CLIENT_IDS="$CID $SID"
recreate_gorush
check "gorush env allowlist" "GORUSH_API_AUTH_OAUTH_ALLOWED_CLIENT_IDS=$CID $SID" \
  "$(compose exec -T gorush env | grep ALLOWED)"
BT="$(token "$BID" "$BSECRET" "$AUD" push:send)"
check "client not in allowlist -> push" "401" "$(push_status "$BT")"
check_has "client not in allowlist -> WWW-Authenticate" 'error="invalid_token"' \
  "$(curl -si -X POST localhost:8088/api/push -H "Authorization: Bearer $BT")"

# ---------------------------------------------------------------- Step 6
section "Step 6: token by hand"
R="$(token_json "$CID" "$CSECRET" "$AUD" push:send)"
echo "$R" | jq '.access_token |= .[0:20] + "..."' | show
PUSH_TOKEN="$(echo "$R" | jq -r .access_token)"
READ_TOKEN="$(token "$CID" "$CSECRET" "$AUD" stats:read)"
P="$(echo "$PUSH_TOKEN" | jwt_part 1)"
echo "$P" | show
check "header alg" "RS256" "$(echo "$PUSH_TOKEN" | jwt_part 0 | jq -r .alg)"
check "iss" "http://hydra:4444" "$(echo "$P" | jq -r .iss)"
check "aud" "[\"$AUD\"]" "$(echo "$P" | jq -c .aud)"
check "scope is a string" "push:send" "$(echo "$P" | jq -r .scope)"
check "client_id" "$CID" "$(echo "$P" | jq -r .client_id)"
check "token_type" "bearer" "$(echo "$R" | jq -r .token_type)"
NOAUD="$(token "$CID" "$CSECRET" "" push:send)"
check "no audience -> aud" "[]" "$(echo "$NOAUD" | jwt_part 1 | jq -c .aud)"
check "no audience -> push" "401" "$(push_status "$NOAUD")"
check_has "wrong audience -> Hydra error" "has not been whitelisted" \
  "$(token_json "$CID" "$CSECRET" https://other.local push:send | jq -r .error_description)"

# ---------------------------------------------------------------- Step 7
section "Step 7: call gorush"
OUT="$(curl -s -X POST localhost:8088/api/push -H "Authorization: Bearer $PUSH_TOKEN" -H 'Content-Type: application/json' -d "$PUSH_BODY")"
check "push token -> push" '{"counts":0,"logs":[],"success":"ok"}' "$OUT"
check "read token -> stats" "200" "$(status_of localhost:8088/api/stat/app -H "Authorization: Bearer $READ_TOKEN")"
check "static token -> stats" "200" "$(status_of localhost:8088/api/stat/app -H 'Authorization: Bearer legacy-static')"
H="$(curl -si localhost:8088/api/stat/app -H "Authorization: Bearer $PUSH_TOKEN")"
check_has "push token -> stats 403" "HTTP/1.1 403" "$H"
check_has "push token -> stats scope" 'error="insufficient_scope", scope="stats:read"' "$H"
H="$(curl -si -X POST localhost:8088/api/push -H "Authorization: Bearer $READ_TOKEN" -H 'Content-Type: application/json' -d "$PUSH_BODY")"
check_has "read token -> push 403" "HTTP/1.1 403" "$H"
check_has "read token -> push scope" 'error="insufficient_scope", scope="push:send"' "$H"
if have grpcurl; then
  G() { grpcurl -plaintext -H "authorization: Bearer $1" -d '{"platform":2,"tokens":["x"],"message":"hi"}' localhost:9000 proto.Gorush/Send 2>&1; }
  check "gRPC Send push token" "true" "$(G "$PUSH_TOKEN" | jq -r .success 2>/dev/null)"
  check_has "gRPC Send read token" "PermissionDenied" "$(G "$READ_TOKEN")"
  check_has "gRPC Send invalid token" "Unauthenticated" "$(G bogus)"
  check "gRPC Health/Check" "SERVING" "$(grpcurl -plaintext -d '{}' localhost:9000 proto.Health/Check | jq -r .status)"
else
  skip "gRPC checks" "grpcurl not installed"
fi

# ---------------------------------------------------------------- Step 8
section "Step 8: client examples"
export TOKEN_URL="$TOKEN_ENDPOINT" GORUSH_URL=http://localhost:8088 CLIENT_ID="$CID" CLIENT_SECRET="$CSECRET"
export TOKEN_PARAMS="audience=$AUD&scope=push:send"

cat >"$WORK/go/harness_test.go" <<'EOF'
package main

import (
	"os"
	"sync"
	"testing"
	"time"

	"golang.org/x/oauth2"
)

var body = []byte(`{"notifications":[{"tokens":["x"],"platform":2,"message":"hi"}]}`)

func TestRetry401(t *testing.T) {
	c, _ := newGorushClient()
	c.ts = oauth2.StaticTokenSource(&oauth2.Token{AccessToken: "stale", TokenType: "Bearer"})
	if _, err := c.push(body); err != nil {
		t.Fatal(err)
	}
}

func TestConcurrent(t *testing.T) {
	c, _ := newGorushClient()
	var wg sync.WaitGroup
	for range 10 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := c.push(body); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
}

func TestRefresh(t *testing.T) {
	if os.Getenv("REFRESH_SLEEP") == "" {
		t.Skip()
	}
	d, _ := time.ParseDuration(os.Getenv("REFRESH_SLEEP"))
	c, _ := newGorushClient()
	for i := range 2 {
		if i > 0 {
			time.Sleep(d)
		}
		if _, err := c.push(body); err != nil {
			t.Fatal(err)
		}
	}
}
EOF
cat >"$WORK/harness.py" <<'EOF'
import os, sys, threading, time
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import gorush_caller as g
msg = [{"tokens": ["x"], "platform": 2, "message": "hi"}]
mode = sys.argv[1]
if mode == "retry":
    g.tokens._token, g.tokens._refresh_at = "stale", time.time() + 3600
    g.push(msg)
elif mode == "concurrent":
    errs = []
    def run():
        try:
            g.push(msg)
        except Exception as e:
            errs.append(e)
    ts = [threading.Thread(target=run) for _ in range(10)]
    [t.start() for t in ts]; [t.join() for t in ts]
    if errs: raise errs[0]
elif mode == "refresh":
    g.push(msg); time.sleep(float(os.environ["REFRESH_SLEEP_S"])); g.push(msg)
print("ok")
EOF
cat >"$WORK/harness.mjs" <<'EOF'
const mode = process.argv[2];
const msg = [{ tokens: ["x"], platform: 2, message: "hi" }];
if (mode === "retry") {
  const real = globalThis.fetch;
  let first = true;
  globalThis.fetch = (u, o) => {
    if (first && String(u).endsWith("/api/push")) { first = false; o.headers.Authorization = "Bearer stale"; }
    return real(u, o);
  };
}
const { push } = await import("./lib.mjs");
if (mode === "retry") await push(msg);
if (mode === "concurrent") await Promise.all(Array.from({ length: 10 }, () => push(msg)));
if (mode === "refresh") {
  await push(msg);
  await new Promise((r) => setTimeout(r, Number(process.env.REFRESH_SLEEP_S) * 1000));
  await push(msg);
}
console.log("ok");
EOF

fetches() { grep -c "token fetched" "$1"; }
run_go() { (cd "$WORK/go" && go run . >"$1" 2>&1); }
run_py() { "$WORK/venv/bin/python" "$WORK/gorush_caller.py" >"$1" 2>&1; }
run_node() { node "$WORK/gorush-caller.mjs" >"$1" 2>&1; }
harness_go() { (cd "$WORK/go" && go test -count=1 -v -run "$2" . >"$1" 2>&1); }
harness_py() { "$WORK/venv/bin/python" "$WORK/harness.py" "$2" >"$1" 2>&1; }
harness_node() { (cd "$WORK" && node harness.mjs "$2" >"$1" 2>&1); }

for lang in go py node; do
  case $lang in
    go) $HAVE_GO || { skip "go samples" "go not available"; continue; } ;;
    py) $HAVE_PY || { skip "python samples" "python3 + requests not available"; continue; } ;;
    node) $HAVE_NODE || { skip "node samples" "node not installed"; continue; } ;;
  esac
  f="$WORK/$lang.happy"
  "run_$lang" "$f"; rc=$?
  show <"$f"
  check "$lang sample: exit code" "0" "$rc"
  check_out "$lang sample: two pushes, one token fetch" "1" "$(fetches "$f")" "$f"
  check "$lang sample: two 200 pushes" "2" "$(grep -c -E 'push [12]: .*(200|ok)' "$f")"
  # Go and Python start with a stale token already cached (1 fetch: the
  # retry). The Node harness swaps in a stale token after the first fetch,
  # so it expects 2 (the first token, then the retry).
  f="$WORK/$lang.retry"
  if [ "$lang" = go ]; then harness_go "$f" TestRetry401; else "harness_$lang" "$f" retry; fi
  rc=$?
  want=1
  [ "$lang" = node ] && want=2
  check_out "$lang sample: stale token -> 401 -> new token -> success" "0:$want" "$rc:$(fetches "$f")" "$f"
  f="$WORK/$lang.concurrent"
  if [ "$lang" = go ]; then harness_go "$f" TestConcurrent; else "harness_$lang" "$f" concurrent; fi
  rc=$?
  check_out "$lang sample: 10 concurrent pushes share one token fetch" "0:1" "$rc:$(fetches "$f")" "$f"
done

# ---------------------------------------------------------------- Scenario 2
section "Scenario 2: wrong scope"
ST="$(token "$SID" "$SSECRET" "$AUD" stats:read)"
H="$(curl -si -X POST localhost:8088/api/push -H "Authorization: Bearer $ST" -H 'Content-Type: application/json' -d "$PUSH_BODY")"
echo "$H" | grep -v -E '^(Date|X-Gorush|Content)' | show
check_has "stats:read token -> push 403" "HTTP/1.1 403" "$H"
check_has "stats:read token -> scope" 'error="insufficient_scope", scope="push:send"' "$H"
check "stats-svc asks push:send -> Hydra" "invalid_scope" "$(token_json "$SID" "$SSECRET" "$AUD" push:send | jq -r .error)"
export TOKEN_PARAMS="audience=$AUD&scope=stats:read"
for lang in go py node; do
  case $lang in go) $HAVE_GO || continue ;; py) $HAVE_PY || continue ;; node) $HAVE_NODE || continue ;; esac
  f="$WORK/$lang.403"
  "run_$lang" "$f"
  rc=$?
  tail -2 "$f" | show
  if [ "$rc" -ne 0 ]; then ok "$lang sample: 403 is an error"; else bad "$lang sample: 403" "exit 0"; fi
  check "$lang sample: 403 not retried (one token fetch)" "1" "$(fetches "$f")"
  check_has "$lang sample: 403 error text" "Forbidden" "$(cat "$f")"
done
export TOKEN_PARAMS="audience=$AUD&scope=push:send"

# ---------------------------------------------------------------- Scenario 3
section "Scenario 3: persistence and key rotation"
kid() { jwt_part 0 | jq -r .kid; }
T0="$(token "$CID" "$CSECRET" "$AUD" push:send)"
OLD="$(echo "$T0" | kid)"
compose restart hydra >/dev/null 2>&1
wait_hydra
T1="$(token "$CID" "$CSECRET" "$AUD" push:send)"
check "client survives Hydra restart (token issued)" "$OLD" "$(echo "$T1" | kid)"
check "push after Hydra restart" "200" "$(push_status "$T1")"
compose exec -T hydra hydra create jwks hydra.jwt.access-token --alg RS256 --endpoint http://127.0.0.1:4445 2>&1 | show
T2="$(token "$CID" "$CSECRET" "$AUD" push:send)"
NEW="$(echo "$T2" | kid)"
if [ -n "$NEW" ] && [ "$NEW" != "$OLD" ]; then ok "rotation: new kid ($OLD -> $NEW)"; else bad "rotation: new kid" "kid unchanged"; fi
check "rotation: new-kid token accepted without gorush restart" "200" "$(push_status "$T2")"
check "rotation: old-kid token still accepted" "200" "$(push_status "$T0")"
check "retire old key via admin API" "204" \
  "$(docker run --rm --network "$NET" curlimages/curl -s -o /dev/null -w '%{http_code}' -X DELETE "http://hydra:4445/admin/keys/hydra.jwt.access-token/$OLD")"
check "old kid gone from JWKS" "0" "$(curl -s localhost:4444/.well-known/jwks.json | jq --arg k "$OLD" '[.keys[] | select(.kid == $k)] | length')"

# ---------------------------------------------------------------- Step 9: revoke
section "Step 9: revoke access"
export GORUSH_ALLOWED_CLIENT_IDS="$CID"
recreate_gorush
check "removed from allowlist -> its token" "401" "$(status_of localhost:8088/api/stat/app -H "Authorization: Bearer $ST")"
export GORUSH_ALLOWED_CLIENT_IDS="$CID $SID"
recreate_gorush
ST="$(token "$SID" "$SSECRET" "$AUD" stats:read)"
compose exec -T hydra hydra delete oauth2-client "$SID" --endpoint http://127.0.0.1:4445 >/dev/null 2>&1
check "deleted client -> token request" "invalid_client" "$(token_json "$SID" "$SSECRET" "$AUD" stats:read | jq -r .error)"
check "deleted client -> already-issued token still accepted" "200" "$(status_of localhost:8088/api/stat/app -H "Authorization: Bearer $ST")"

# ---------------------------------------------------------------- Step 9: TTL + refresh
section "Step 9: token lifespan and refresh before expiry"
compose_with "$(hydra_override ttl15m 'TTL_ACCESS_TOKEN: 15m')" up -d hydra >/dev/null 2>&1
wait_hydra
check "TTL_ACCESS_TOKEN=15m -> expires_in" "899" "$(token_json "$CID" "$CSECRET" "$AUD" push:send | jq -r .expires_in)"
# 30 s tokens: Python/Node refresh at expires_in/2 (about 15 s), Go 10 s before expiry (about 20 s).
compose_with "$(hydra_override ttl30s 'TTL_ACCESS_TOKEN: 30s')" up -d hydra >/dev/null 2>&1
wait_hydra
export REFRESH_SLEEP=23s REFRESH_SLEEP_S=23
pids=()
$HAVE_GO && { harness_go "$WORK/go.refresh" TestRefresh & pids+=($!); }
$HAVE_PY && { harness_py "$WORK/py.refresh" refresh & pids+=($!); }
$HAVE_NODE && { harness_node "$WORK/node.refresh" refresh & pids+=($!); }
for p in "${pids[@]}"; do wait "$p"; done
for lang in go py node; do
  [ -f "$WORK/$lang.refresh" ] || continue
  check_out "$lang sample: 30 s token, 23 s later -> refreshed (two fetches, both pushes ok)" "2:1" \
    "$(fetches "$WORK/$lang.refresh"):$(grep -c -E '^ok$|^--- PASS' "$WORK/$lang.refresh")" "$WORK/$lang.refresh"
done
unset REFRESH_SLEEP REFRESH_SLEEP_S

# ---------------------------------------------------------------- Step 10
section "Step 10: troubleshooting cases"
compose_with "$(hydra_override opaque 'STRATEGIES_ACCESS_TOKEN: opaque')" up -d hydra >/dev/null 2>&1
wait_hydra
T="$(token "$CID" "$CSECRET" "$AUD" push:send)"
check "opaque strategy -> token prefix" "ory_at_" "${T:0:7}"
check "opaque token -> push" "401" "$(push_status "$T")"
compose_with "$(hydra_override scp 'STRATEGIES_JWT_SCOPE_CLAIM: list')" up -d hydra >/dev/null 2>&1
wait_hydra
T="$(token "$CID" "$CSECRET" "$AUD" push:send)"
check "scope_claim=list -> scp array, no scope" '{"scope":null,"scp":["push:send"]}' "$(echo "$T" | jwt_part 1 | jq -c '{scope,scp}')"
check "scp token -> push" "403" "$(push_status "$T")"
compose_with "$(hydra_override iss 'URLS_SELF_ISSUER: http://localhost:4444')" up -d hydra >/dev/null 2>&1
wait_hydra
compose restart gorush >/dev/null 2>&1
sleep 5
L="$(compose logs --tail 3 gorush 2>&1)"
echo "$L" | grep fatal | tail -1 | show
check_has "issuer mismatch -> gorush exits" 'did not match the issuer URL returned by provider (\"http://localhost:4444\")' "$L"
restore_hydra
compose stop hydra >/dev/null 2>&1
compose restart gorush >/dev/null 2>&1
sleep 5
L="$(compose logs --tail 3 gorush 2>&1)"
echo "$L" | grep fatal | tail -1 | show
check_has "Hydra down -> gorush exits with discovery error" 'issuer discovery failed for \"http://hydra:4444\"' "$L"
compose start hydra >/dev/null 2>&1
wait_hydra
# no manual restart: the restart policy brings gorush back once Hydra is up
if wait_url http://localhost:8088/healthz 120; then ok "gorush recovers by itself once Hydra is up"; else bad "gorush recovery" "not healthy after 120 s"; fi
check "push after recovery" "200" "$(push_status "$(token "$CID" "$CSECRET" "$AUD" push:send)")"
curl -s -o /dev/null -X POST localhost:8088/api/push -H "Authorization: Bearer bogus"
check_has "rejection reason logged (no token)" "bearer token rejected: invalid token" "$(compose logs gorush 2>&1)"
check_has "host can't resolve hydra" "Could not resolve host" "$(curl -sS http://hydra:4444/ 2>&1)"

# ---------------------------------------------------------------- runtime floors
section "Documented minimum runtimes (Python 3.9, Node.js 18)"
# The sample goes in on stdin (no bind mount, so this works with any Docker
# setup). The requests install reuses the host's pip index settings, if any.
PIP_INDEX_URL="${PIP_INDEX_URL:-$(python3 -m pip config get global.index-url 2>/dev/null || true)}"
PIP_TRUSTED_HOST="${PIP_TRUSTED_HOST:-$(python3 -m pip config get install.trusted-host 2>/dev/null || true)}"
floor() { # name image cmd < sample
  docker pull -q "$2" >/dev/null 2>&1
  docker run --rm -i --network "$NET" \
    -e TOKEN_URL=http://hydra:4444/oauth2/token -e GORUSH_URL=http://gorush:8088 \
    -e CLIENT_ID="$CID" -e CLIENT_SECRET="$CSECRET" -e TOKEN_PARAMS="audience=$AUD&scope=push:send" \
    -e PIP_INDEX_URL="$PIP_INDEX_URL" -e PIP_TRUSTED_HOST="$PIP_TRUSTED_HOST" \
    "$2" sh -c "$3" >"$WORK/$1.floor" 2>&1
}
floor py39 python:3.9-slim \
  'cat >/tmp/s.py && pip install -q --root-user-action=ignore --disable-pip-version-check requests && python -V && python /tmp/s.py' \
  <"$WORK/gorush_caller.py"
show <"$WORK/py39.floor"
check "python:3.9 sample: one fetch, two pushes" "1:2" "$(fetches "$WORK/py39.floor"):$(grep -c "^push [12]: {'counts'" "$WORK/py39.floor")"
floor node18 node:18-alpine 'cat >/tmp/s.mjs && node --version && node /tmp/s.mjs' <"$WORK/gorush-caller.mjs"
show <"$WORK/node18.floor"
check "node:18 sample: one fetch, two pushes" "1:2" "$(fetches "$WORK/node18.floor"):$(grep -c '^push [12]: { counts' "$WORK/node18.floor")"

# ---------------------------------------------------------------- old gorush
section "Step 0/1: a gorush tag without OAuth starts with no auth"
OLD_IMAGE=appleboy/gorush:1.23.0
if docker pull -q "$OLD_IMAGE" >/dev/null 2>&1; then
  GORUSH_IMAGE="$OLD_IMAGE" compose up -d gorush >/dev/null 2>&1
  wait_gorush
  check "gorush container runs $OLD_IMAGE" "$OLD_IMAGE" "$(docker inspect --format '{{.Config.Image}}' "$(compose ps -q gorush)")"
  S="$(status_of -X POST localhost:8088/api/push)"
  if [ "$S" != 401 ]; then
    ok "$OLD_IMAGE token-less POST /api/push -> $S (not 401, so the Step 1 check catches it)"
  else
    bad "$OLD_IMAGE token-less push" "got 401"
  fi
  recreate_gorush
else
  skip "$OLD_IMAGE check" "image pull failed"
fi

# ---------------------------------------------------------------- Step 11
section "Step 11: cleanup"
if ! $KEEP; then
  compose down -v >/dev/null 2>&1
  check "no containers left" "0" "$(docker ps -aq --filter "label=com.docker.compose.project=$COMPOSE_PROJECT_NAME" | wc -l | tr -d ' ')"
  check "no volume left" "0" "$(docker volume ls -q --filter "label=com.docker.compose.project=$COMPOSE_PROJECT_NAME" | wc -l | tr -d ' ')"
fi

section "Summary"
echo "PASS $PASS  FAIL $FAIL  SKIP $SKIP"
[ "$FAIL" -eq 0 ]
