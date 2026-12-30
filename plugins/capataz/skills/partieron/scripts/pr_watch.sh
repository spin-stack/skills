#!/usr/bin/env bash
# pr_watch.sh [-R owner/repo] [-i seconds] [-t minutes] [--once] [--mine] [--branch name]... [number]...
#
# Prints a line each time a pull request changes, and returns when the first one needs its owner:
#   0  one is GREEN, or every one is MERGED
#   1  one is FAILED (a cancelled check counts), CONFLICT, BEHIND, CLOSED or CHANGES REQUESTED
#   2  the time ran out (-t, default 120 minutes), or --once and some still wait or could not be read
#   3  gh failed five times in a row
# Act on it, then start this again with the ones that remain. Leave out a pull request that is being
# fixed: while it is red every call returns at once, and nobody watches the others.
#   --mine         your open pull requests, read again on each round. It cannot leave one out: pass the
#                  numbers while one is being fixed.
#   --branch name  the newest run of each workflow on that branch, scheduled ones too, among its last
#                  300 runs. A red one returns 1, except a run started by hand that somebody cancelled.
#                  A branch that passes is watched until the time ends.
# With auto-merge armed, a green pull request waits for MERGED. One with no checks for two minutes is
# green. GitHub says BEHIND only where the base requires an up-to-date branch. Needs gh and jq.
set -euo pipefail

usage() { sed -n '2,/^set/s/^# \{0,1\}//p' "$0" >&2; exit 64; }
repo=() every=45 minutes=120 once='' mine='' branches=() prs=()
while [ $# -gt 0 ]; do
  case $1 in
    -R) repo=(-R "$2"); shift 2 ;;
    -i) every=$2; shift 2 ;;
    -t) minutes=$2; shift 2 ;;
    --once) once=1; shift ;;
    --mine) mine=1; shift ;;
    --branch) branches+=("$2"); shift 2 ;;
    -*) echo "unknown option $1" >&2; usage ;;
    *) prs+=("$1"); shift ;;
  esac
done
[ -n "$mine${prs[*]}${branches[*]}" ] || usage

# Input: the checks, then the pull request. $quiet: seconds without a check.
pr_state='.[0] as $checks | .[1]
  | [$checks[] | select(.bucket | IN("fail", "cancel")).name] as $bad
  | [$checks[] | select(.bucket == "pending")] as $left
  | if .state != "OPEN" then .state
    elif $bad != [] then "FAILED " + ($bad | unique | join(", "))
    elif .mergeable == "CONFLICTING" then "CONFLICT"
    elif .mergeStateStatus == "BEHIND" then "BEHIND"
    elif .reviewDecision == "CHANGES_REQUESTED" then "CHANGES REQUESTED"
    elif $left != [] then "WAITING \($left | length) of \($checks | length) checks"
    elif .autoMergeRequest then "WAITING green, auto-merge armed"
    elif $checks == [] and $quiet < 120 then "WAITING no checks yet"
    elif .mergeable == "UNKNOWN" then "WAITING for the merge check"
    else ["GREEN", (select($checks == []) | "no checks"),
      (select(.reviewDecision == "REVIEW_REQUIRED") | "review required"),
      (select(.mergeStateStatus == "BLOCKED") | "merge blocked")] | join(", ") end'
# The runs of a fork whose own branch has this name are listed too, all of them as pull_request events.
branch_state='map(select(.event | startswith("pull_request") | not))
  | group_by(.workflowName) | map(max_by(.createdAt))
  | map(select(.status != "completed")) as $left
  | map(select(.status == "completed" and (.conclusion | IN("success", "skipped", "neutral") | not)
      and (.event == "workflow_dispatch" and .conclusion == "cancelled" | not))) as $bad
  | if $bad != [] then $bad[] | "FAILED \(.workflowName) \(.url)"
    elif . == [] then "WAITING no runs"
    elif $left != [] then "WAITING \($left | length) of \(length) workflows"
    else "PASSING" end'

declare -A last=() checked=()
err=$(mktemp); trap 'rm -f "$err"' EXIT
errors=0 end=$(($(date +%s) + minutes * 60))

ask() { gh "$@" "${repo[@]}" 2>"$err"; }
checks() { # with no checks gh exits 1, as it does for an error
  ask pr checks "$1" --json name,workflow,event,bucket || { grep -q '^no checks reported' "$err" && echo '[]'; }
}
failed() { cat "$err" >&2; failed=1; }
saw() { # label, state: prints a change and notes what it asks for
  local line
  if [ "${last[$1]:-}" != "$2" ]; then
    while read -r line; do echo "$(date +%H:%M) $1 $line"; done <<<"$2"
  fi
  last[$1]=$2
  case $2 in
    GREEN*) green=1 ;;
    WAITING*) waiting=1 ;;
    MERGED | PASSING) ;;
    *) red=1 ;;
  esac
}

while :; do
  green='' red='' waiting='' failed='' open=() clock=$(date +%s)
  if [ -n "$mine" ]; then
    list=$(ask pr list --author @me --state open -L 100 --json number | jq '.[].number') || failed
    for pr in $list; do [[ " ${prs[*]} " == *" $pr "* ]] || prs+=("$pr"); done
  fi
  for pr in "${prs[@]}"; do
    if checks=$(checks "$pr") &&
      view=$(ask pr view "$pr" --json state,mergeable,mergeStateStatus,reviewDecision,autoMergeRequest); then
      [ "$checks" = '[]' ] && [ -n "${checked[$pr]:-}" ] || checked[$pr]=$clock
      now=$(jq -rs --argjson quiet $((clock - checked[$pr])) "$pr_state" <<<"$checks $view")
      saw "#$pr" "$now"
    else failed; now=; fi
    [ "$now" = MERGED ] || open+=("$pr")
  done
  for branch in "${branches[@]}"; do
    if runs=$(ask run list --branch "$branch" -L 300 --json workflowName,status,conclusion,event,url,createdAt); then
      now=$(jq -r "$branch_state" <<<"$runs")
      saw "$branch" "$now"
    else failed; fi
  done
  [ -z "$red" ] || exit 1
  [ -z "$green" ] || exit 0
  [ "${#prs[@]}" = 0 ] || [ "${#open[@]}" -gt 0 ] || exit 0
  errors=$((failed ? errors + 1 : 0))
  [ "$errors" -lt 5 ] || { echo "gh failed $errors times in a row" >&2; exit 3; }
  [ -z "$once" ] || [ -n "$waiting$failed" ] || exit 0
  [ -z "$once" ] && [ "$clock" -lt "$end" ] || exit 2
  prs=("${open[@]}")
  sleep "$every"
done
