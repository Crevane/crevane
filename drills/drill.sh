#!/usr/bin/env bash
# Incident drill runner.
#   drill.sh list                  list scenarios
#   drill.sh start                 BLIND: pick a random fault, inject it, hide which one. You investigate with Grafana/Prometheus/Tempo/Loki.
#   drill.sh reveal                show what was injected, what the telemetry should have shown, then REVERT it
#   drill.sh show <name>           read a scenario's write-up without injecting anything
#   drill.sh run <name>            NOT blind: inject a specific scenario and print the write-up (for learning the signal shapes)
#   drill.sh fix                   revert whatever is active, without the reveal
# Faults use only the mock LLM and in-cluster chaos hooks: safe for the local cluster, costs $0, never calls the real model.
set -uo pipefail
DIR=$(cd "$(dirname "$0")" && pwd)
STATE="$DIR/.state"; mkdir -p "$STATE"
source "$DIR/lib.sh"
LOAD_PIDFILE="$STATE/load.pids"

names() { ls "$DIR/scenarios" | sed 's/\.sh$//'; }
load() { # shellcheck disable=SC1090
  [ -f "$DIR/scenarios/$1.sh" ] || { echo "unknown scenario: $1"; exit 2; }
  source "$DIR/scenarios/$1.sh"
}
show() {
  load "$1"
  printf '\n== %s (%s)\n\nSymptom a user/pager sees:\n  %s\n\nInjected fault:\n  %s\n\nWhat the telemetry shows:\n  %s\n\nHow to find it:\n  %s\n\nRoot cause:\n  %s\n\nMitigation / prevention:\n  %s\n\nRunbook: %s\n\n' \
    "$TITLE" "$1" "$SYMPTOM" "$INJECT_DESC" "$SIGNALS" "$FIND" "$ROOT_CAUSE" "$MITIGATION" "$RUNBOOK"
}
leads_load() { # the notify path is only exercised by new-lead events, which the generic mix does not create
  local t; t=$(curl -s -X POST localhost:18080/api/v1/auth/login -H 'content-type: application/json' -d '{"email":"demo@example.com","password":"demo-password"}' | python3 -c "import sys,json;print(json.load(sys.stdin)['token'])")
  ( while true; do curl -s -o /dev/null -X POST localhost:18080/api/v1/leads -H "Authorization: Bearer $t" -H 'content-type: application/json' -d "{\"name\":\"Drill $RANDOM\",\"email\":\"d$RANDOM@example.com\",\"company\":\"Acme\",\"source\":\"drill\"}"; sleep 1; done ) >/dev/null 2>&1 &
  echo $! >> "$LOAD_PIDFILE"
}
start_load() { # steady, modest background traffic so there is something to observe (and burn budget with)
  cd "$DIR/.." || exit 1 # cd FIRST: "cd && cmd &" backgrounds the whole list, so $! would be a subshell and the real k6 would be orphaned
  leads_load
  k6 run -q -e RPS=15 -e DURATION=30m loadtest/soak.js >/dev/null 2>&1 &
  echo $! >> "$LOAD_PIDFILE"
  k6 run -q -e RPS=1 -e DURATION=30m loadtest/ai.js >/dev/null 2>&1 &
  echo $! >> "$LOAD_PIDFILE"
}
stop_load() { [ -f "$LOAD_PIDFILE" ] && while read -r p; do kill "$p" 2>/dev/null; done < "$LOAD_PIDFILE"; rm -f "$LOAD_PIDFILE"; }

case "${1:-}" in
  list) for n in $(names); do load "$n"; printf '  %-20s %s\n' "$n" "$TITLE"; done ;;
  show) show "${2:?scenario name}" ;;
  start)
    [ -f "$STATE/active" ] && { echo "A drill is already active. Run 'reveal' or 'fix' first."; exit 1; }
    pick=$(names | sort -R | head -1)
    load "$pick"; echo "$pick" > "$STATE/active"; date +%s > "$STATE/started"
    "$DIR/../scripts/pf.sh" crevane gateway 18080:80 >/dev/null 2>&1
    start_load; sleep 5; inject
    cat <<MSG

A drill has started at $(date +%T). Background traffic is running (~15 rps + 1 AI rps, 30 min).
You do NOT know what broke. Work it like a real page:
  1. What is the user-visible impact?  (SLO / burn-rate dashboards, Alertmanager at :19093, alert sink)
  2. Scope it: which service, which signal, since when? (RED, then USE)
  3. Pivot metric -> trace -> log. Name the root cause and the mitigation.
When you are ready:  make drill-reveal
MSG
    ;;
  run)
    [ -f "$STATE/active" ] && { echo "A drill is already active. Run 'fix' first."; exit 1; }
    load "${2:?scenario name}"; echo "$2" > "$STATE/active"; date +%s > "$STATE/started"
    "$DIR/../scripts/pf.sh" crevane gateway 18080:80 >/dev/null 2>&1
    start_load; sleep 5; inject; show "$2"; echo "Injected. Revert with: make drill-fix"
    ;;
  reveal)
    [ -f "$STATE/active" ] || { echo "No active drill."; exit 1; }
    pick=$(cat "$STATE/active"); mins=$(( ($(date +%s) - $(cat "$STATE/started")) / 60 ))
    show "$pick"; echo "Elapsed since injection: ${mins} min"
    echo "Self-check: could you state (a) impact, (b) the service, (c) the signal that proved it, (d) root cause, (e) a mitigation? One point each."
    load "$pick"; fix; stop_load; rm -f "$STATE/active" "$STATE/started"
    echo "Reverted. Allow ~10 min for alerts to resolve and SLO burn to recover."
    ;;
  fix)
    if [ -f "$STATE/active" ]; then load "$(cat "$STATE/active")"; fix; rm -f "$STATE/active" "$STATE/started"; fi
    stop_load; echo "reverted"
    ;;
  *) sed -n 2,9p "$0"; exit 1 ;;
esac
