#!/usr/bin/env bash
# Timestamp every step of a real-time test run (docs/REALTIME-TEST.md):
# findings opening and resolving, fixes changing phase, kubectl approvals,
# the model's memory limit, and load errors. Leave it running in its own
# terminal; Ctrl+C stops it. The log is saved under .lab/.
#
#   SOPHRON_NS=sophron bash lab/scripts/realtime.sh
set -euo pipefail
NS=${SOPHRON_NS:-sophron}
SVC=${SOPHRON_SVC:-sophron}
MODEL_NS=${MODEL_NS:-llm}
MODEL=${MODEL:-llm-server}
PORT=${PORT:-18082}
mkdir -p .lab
LOG=".lab/realtime-$(date +%Y%m%d-%H%M%S).log"

pw=$(kubectl -n "$NS" get secret "$SVC-admin" -o jsonpath='{.data.password}' | base64 -d)
kubectl -n "$NS" port-forward "svc/$SVC" "$PORT:8080" --address 127.0.0.1 >/dev/null 2>&1 &
pf=$!
trap 'kill $pf 2>/dev/null || true; rm -f "$LOG.state"; echo; echo "saved: $LOG"' EXIT
for _ in $(seq 1 40); do curl -fs "http://127.0.0.1:$PORT/healthz" >/dev/null 2>&1 && break; sleep 0.25; done
api() { curl -fsS -u "admin:$pw" -H "X-Sophron: 1" "http://127.0.0.1:$PORT/api/v1/$1"; }

say() { printf '%s  %s\n' "$(date +%H:%M:%S)" "$*" | tee -a "$LOG"; }
declare -A seen
: > "$LOG.state"
say "watching $NS (Sophron) and $MODEL_NS/$MODEL (model); log: $LOG"
open_before=""
mem_before=""
fail_before=""
while true; do
  open=$(api 'findings?status=open' | jq -r '.[] | "\(.id)|\(.detector)|\(.title)"' 2>/dev/null || true)
  while IFS='|' read -r id det title; do
    [ -z "$id" ] && continue
    [ -z "${seen[f$id]:-}" ] && { seen[f$id]=1; say "FINDING OPENED   #$id $det: $title"; }
  done <<<"$open"
  for id in $(comm -23 <(cut -d'|' -f1 <<<"$open_before" | sort) <(cut -d'|' -f1 <<<"$open" | sort)); do
    [ -n "$id" ] && say "FINDING RESOLVED #$id"
  done
  open_before=$open

  while IFS='|' read -r name phase act by result; do
    [ -z "$name" ] && continue
    grep -qx "R:$name:$phase" "$LOG.state" 2>/dev/null && continue
    echo "R:$name:$phase" >> "$LOG.state"
    say "FIX $name → $phase   ($act${by:+, by $by}${result:+: $result})"
  done < <(kubectl -n "$NS" get remediations -o json 2>/dev/null | jq -r '.items[] | "\(.metadata.name)|\(.status.phase // "-")|\(.spec.action.kind) \(.spec.action.value // "")|\(.status.decidedBy // "")|\(.status.result // "" | .[0:80])"')
  while IFS='|' read -r name phase msg; do
    [ -z "$name" ] || [ -z "$phase" ] && continue
    grep -qx "A:$name:$phase" "$LOG.state" 2>/dev/null && continue
    echo "A:$name:$phase" >> "$LOG.state"
    say "KUBECTL $name → $phase: $msg"
  done < <(kubectl -n "$NS" get remediationapprovals -o json 2>/dev/null | jq -r '.items[] | "\(.metadata.name)|\(.status.phase // "")|\(.status.message // "")"')

  mem=$(kubectl -n "$MODEL_NS" get deploy "$MODEL" -o jsonpath='{.spec.template.spec.containers[0].resources.limits.memory}' 2>/dev/null || true)
  [ "$mem" != "$mem_before" ] && { say "MODEL memory limit: ${mem_before:-?} → $mem"; mem_before=$mem; }
  failed=$(kubectl -n "$MODEL_NS" get job loadgen -o jsonpath='{.status.failed}' 2>/dev/null || true)
  [ "$failed" != "$fail_before" ] && { say "LOAD failed pods: ${failed:-0}"; fail_before=$failed; }
  sleep 5
done
