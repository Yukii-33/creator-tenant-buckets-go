#!/bin/sh
set -eu

base_url="${SERVICE_URL:-http://localhost:8080}"
tenant_id="${TENANT_ID:-violet-studio}"

curl --fail-with-body --request POST "${base_url}/tenants/provision" \
  --header 'Content-Type: application/json' \
  --data "{\"tenant_id\":\"${tenant_id}\"}"
