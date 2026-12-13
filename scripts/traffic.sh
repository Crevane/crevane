#!/usr/bin/env bash
# Generates realistic CRM traffic through the gateway. Usage: scripts/traffic.sh [seconds] [base_url]
set -euo pipefail
DUR=${1:-60}; B=${2:-http://localhost:18080}; END=$((SECONDS+DUR))
j() { python3 -c "import sys,json;print(json.load(sys.stdin)$1)"; }
TOKEN=$(curl -sf -X POST $B/api/v1/auth/login -d '{"email":"demo@example.com","password":"demo-password"}' | j "['token']")
H="Authorization: Bearer $TOKEN"
PROD=$(curl -s -H "$H" -X POST $B/api/v1/products -d "{\"sku\":\"T-$RANDOM\",\"name\":\"Traffic product\",\"price_cents\":4900}" | j "['id']")
n=0
while [ $SECONDS -lt $END ]; do
  n=$((n+1))
  ACC=$(curl -s -H "$H" -X POST $B/api/v1/accounts -d "{\"name\":\"Acct $RANDOM-$n\",\"industry\":\"saas\",\"size\":$((RANDOM%900+10))}" | j "['id']" 2>/dev/null || true)
  [ -z "$ACC" ] && continue
  DEAL=$(curl -s -H "$H" -X POST $B/api/v1/deals -d "{\"account_id\":\"$ACC\",\"name\":\"Deal $n\",\"amount_cents\":$((RANDOM*100))}" | j "['id']" 2>/dev/null || true)
  for _ in 1 2 3; do curl -s -o /dev/null -H "$H" $B/api/v1/products/$PROD; done
  curl -s -o /dev/null -H "$H" "$B/api/v1/accounts?limit=10"
  curl -s -o /dev/null -H "$H" $B/api/v1/pipeline/summary
  curl -s -o /dev/null -H "$H" $B/api/v1/accounts/00000000-0000-0000-0000-000000000000   # deliberate 404
  if [ -n "$DEAL" ] && [ $((n%3)) -eq 0 ]; then
    curl -s -o /dev/null -H "$H" -X PUT $B/api/v1/deals/$DEAL/stage -d '{"stage":"qualification"}'
    [ $((n%2)) -eq 0 ] && curl -s -o /dev/null -H "$H" -X PUT $B/api/v1/deals/$DEAL/stage -d '{"stage":"won"}'
  fi
done
echo "done: $n iterations"
