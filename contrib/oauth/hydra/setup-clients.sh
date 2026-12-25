#!/usr/bin/env bash
# Create one Hydra OAuth 2.0 client for one caller service.
#
# Usage: ./setup-clients.sh <client-name> <scope> [<scope> ...]
# Example: ./setup-clients.sh billing-svc push:send
#
# Prints CLIENT_ID=... and CLIENT_SECRET=... on stdout (everything else goes
# to stderr), so you can save them straight to a file:
#   ./setup-clients.sh billing-svc push:send > billing-svc.env
# Hydra shows the secret only once. Store it in your secret manager.
#
# Uses Hydra's admin API inside the container (port 4445 is not published).
# Guide: docs/oauth/hydra.md
set -euo pipefail

AUDIENCE="${AUDIENCE:-https://gorush.local}"

if [ "$#" -lt 2 ]; then
  echo "usage: $0 <client-name> <scope> [<scope> ...]" >&2
  exit 2
fi

name="$1"
shift

compose_file="$(cd "$(dirname "$0")" && pwd)/docker-compose.yml"
if docker compose version >/dev/null 2>&1; then
  compose=(docker compose -f "$compose_file")
else
  compose=(docker-compose -f "$compose_file")
fi

scope_args=()
for s in "$@"; do
  scope_args+=(--scope "$s")
done

out="$("${compose[@]}" exec -T hydra hydra create oauth2-client \
  --endpoint http://127.0.0.1:4445 \
  --name "$name" \
  --grant-type client_credentials \
  "${scope_args[@]}" \
  --audience "$AUDIENCE" \
  --token-endpoint-auth-method client_secret_post \
  --format json)"

client_id="$(printf '%s' "$out" | jq -r .client_id)"
client_secret="$(printf '%s' "$out" | jq -r .client_secret)"

echo "created client \"$name\" (scopes: $*, audience: $AUDIENCE)" >&2
echo "CLIENT_ID=$client_id"
echo "CLIENT_SECRET=$client_secret"
