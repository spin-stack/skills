#!/usr/bin/env bash
# pr_watch.sh [-R owner/repo] [-i seconds] [-t minutes] [--once] <number>...
#
# Prints a line each time a pull request changes, and returns when one needs you:
#   0  each one is merged, or green with nothing left to wait for
#   1  one failed, conflicts, or was closed without merging
#   2  the time ran out (-t, default 120 minutes), or --once and some still wait
#   3  gh failed five times in a row
# Reads only the newest run of each check on the current head, so an old failure is never reported.
# Needs gh and jq.
set -euo pipefail

repo=() every=45 minutes=120 once=
while [ $# -gt 0 ]; do
  case $1 in
    -R) repo=(-R "$2"); shift 2 ;;
    -i) every=$2; shift 2 ;;
    -t) minutes=$2; shift 2 ;;
    --once) once=1; shift ;;
    -*) echo "unknown option $1" >&2; exit 64 ;;
    *) break ;;
  esac
done
[ $# -gt 0 ] || { echo "usage: pr_watch.sh [-R owner/repo] [-i seconds] [-t minutes] [--once] <number>..." >&2; exit 64; }

# A check run has a name, a status and a conclusion; a commit status has a context and a state.
read -r -d '' state <<'JQ' || true
def outcome: if .state then .state elif .status != "COMPLETED" then "PENDING" else .conclusion end;
(.statusCheckRollup // []
  | group_by([.workflowName, .name, .context])
  | map(max_by(.startedAt // "") | {name: (.name // .context), outcome: outcome})) as $checks
| ($checks | map(select(.outcome | IN("SUCCESS", "NEUTRAL", "SKIPPED", "PENDING", "EXPECTED") | not) | .name)) as $bad
| ($checks | map(select(.outcome | IN("PENDING", "EXPECTED"))) | length) as $left
| if .state == "MERGED" then "MERGED"
  elif .state == "CLOSED" then "CLOSED"
  elif ($bad | length) > 0 then "FAILED " + ($bad | join(", "))
  elif .mergeable == "CONFLICTING" then "CONFLICT"
  elif $left > 0 then "WAITING \($left) of \($checks | length) checks"
  elif .mergeable == "UNKNOWN" then "WAITING for the merge check"
  elif ($checks | length) == 0 then "WAITING no checks yet"
  elif .autoMergeRequest then "WAITING green, auto-merge armed"
  elif .reviewDecision | IN("REVIEW_REQUIRED", "CHANGES_REQUESTED") then "GREEN, review: \(.reviewDecision)"
  else "GREEN" end
JQ

declare -A last=()
err=$(mktemp); trap 'rm -f "$err"' EXIT
errors=0 end=$((SECONDS + minutes * 60))
while :; do
  waiting=0 stop=0
  for pr in "$@"; do
    if ! now=$(gh pr view "$pr" "${repo[@]}" --json state,mergeable,reviewDecision,autoMergeRequest,statusCheckRollup 2>"$err" | jq -r "$state"); then
      errors=$((errors + 1)) waiting=1
      cat "$err" >&2
      [ "$errors" -lt 5 ] || { echo "gh failed $errors times in a row" >&2; exit 3; }
      continue
    fi
    errors=0
    [ "${last[$pr]:-}" = "$now" ] || echo "$(date +%H:%M) #$pr $now"
    last[$pr]=$now
    case $now in FAILED* | CONFLICT | CLOSED) stop=1 ;; WAITING*) waiting=1 ;; esac
  done
  [ "$stop" = 0 ] || exit 1
  [ "$waiting" = 1 ] || exit 0
  [ -z "$once" ] && [ "$SECONDS" -lt "$end" ] || exit 2
  sleep "$every"
done
