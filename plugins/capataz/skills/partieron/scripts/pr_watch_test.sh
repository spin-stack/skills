#!/usr/bin/env bash
# Runs pr_watch.sh against a gh that answers from files: a line for each call, the last one repeated.
# A line starting with "!" goes to stderr and exits 1. A call with no file is an error.
# sleep only moves the clock that date reads, so the waits run at their real length in no time.
set -euo pipefail
here=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)
dir=$(mktemp -d); trap 'rm -rf "$dir"' EXIT
mkdir "$dir/bin"
cat > "$dir/bin/gh" <<'G'
#!/usr/bin/env bash
file=$ANSWERS/$2-$3 # pr checks <number>, pr view <number>
[ -f "$file" ] || { echo "no answer for: gh $*" >&2; exit 1; }
line=$(head -n 1 "$file")
[ "$(wc -l < "$file")" = 1 ] || sed -i 1d "$file"
case $line in "!"*) echo "${line#!}" >&2; exit 1 ;; *) echo "$line" ;; esac
G
cat > "$dir/bin/date" <<'D'
#!/usr/bin/env bash
if [ "$1" = +%s ]; then cat "$ANSWERS/clock"; else echo 12:34; fi
D
cat > "$dir/bin/sleep" <<'S'
#!/usr/bin/env bash
echo $(($(cat "$ANSWERS/clock") + $1)) > "$ANSWERS/clock"
S
chmod +x "$dir/bin/"*

gh_says() { mkdir -p "$dir/answers"; printf '%s\n' "${@:2}" > "$dir/answers/$1"; } # key, a line for each call
expect() { # name, wanted status, wanted output without the times, arguments; ends the case
  local name=$1 want=$2 text=$3 got=0 out; shift 3
  gh_says clock 1000
  out=$(ANSWERS="$dir/answers" PATH="$dir/bin:$PATH" timeout 60 "$here/pr_watch.sh" "$@" 2>&1) || got=$?
  out=${out//12:34 /}
  if [ "$got" != "$want" ] || [ "$out" != "$text" ]; then
    printf 'FAIL %s: status %s, wanted %s. Wanted output:\n%s\nOutput:\n%s\n' "$name" "$got" "$want" "$text" "$out"; exit 1
  fi
  rm -rf "$dir/answers"
}
checks() { jq -nc '$ARGS.positional | map(split(":") | {name: .[0], bucket: .[1], event: (.[2] // "pull_request"), workflow: "CI"})' --args "$@"; }
pr() { # state, mergeable, mergeStateStatus, reviewDecision, autoMergeRequest
  printf '{"state":"%s","mergeable":"%s","mergeStateStatus":"%s","reviewDecision":"%s","autoMergeRequest":%s}' "$1" "$2" "$3" "${4:-}" "${5:-null}"
}
pass=$(checks test:pass lint:skipping) going=$(checks test:pending lint:pass) red=$(checks test:fail lint:pass)
none="!no checks reported on the 'topic' branch"
clean=$(pr OPEN MERGEABLE CLEAN) merged=$(pr MERGED UNKNOWN UNKNOWN)

# One pull request, each state.
gh_says checks-7 "$going" "$pass"; gh_says view-7 "$clean"
expect green 0 $'#7 WAITING 1 of 2 checks\n#7 GREEN' 7
gh_says checks-7 "$going" "$red"; gh_says view-7 "$clean"
expect fails 1 $'#7 WAITING 1 of 2 checks\n#7 FAILED test' 7
gh_says checks-7 "$(checks test:cancel lint:fail slow:pending)"; gh_says view-7 "$clean"
expect cancelled-and-failed 1 '#7 FAILED lint, test' 7
gh_says checks-7 "$(checks test:fail:push test:pass:pull_request)"; gh_says view-7 "$clean"
expect same-job-on-two-events 1 '#7 FAILED test' 7
gh_says checks-7 "$pass"; gh_says view-7 "$(pr OPEN CONFLICTING DIRTY)"
expect conflict 1 '#7 CONFLICT' 7
gh_says checks-7 "$going"; gh_says view-7 "$(pr OPEN MERGEABLE BEHIND)"
expect behind 1 '#7 BEHIND' 7
gh_says checks-7 "$pass"; gh_says view-7 "$(pr OPEN MERGEABLE BLOCKED CHANGES_REQUESTED)"
expect changes-requested 1 '#7 CHANGES REQUESTED' 7
gh_says checks-7 "$pass"; gh_says view-7 "$(pr CLOSED UNKNOWN UNKNOWN)"
expect closed 1 '#7 CLOSED' 7
gh_says checks-7 "$pass"; gh_says view-7 "$(pr OPEN UNKNOWN UNKNOWN)" "$(pr OPEN MERGEABLE BLOCKED REVIEW_REQUIRED)"
expect blocked-on-review 0 $'#7 WAITING for the merge check\n#7 GREEN, review required, merge blocked' 7
gh_says checks-7 "$pass"; gh_says view-7 "$(pr OPEN MERGEABLE CLEAN '' '{}')" "$merged"
expect auto-merge-waits 0 $'#7 WAITING green, auto-merge armed\n#7 MERGED' 7
gh_says checks-7 "$none" "$pass"; gh_says view-7 "$clean"
expect checks-appear-late 0 $'#7 WAITING no checks yet\n#7 GREEN' 7
gh_says checks-7 "$none"; gh_says view-7 "$clean"
expect no-checks-at-all 0 $'#7 WAITING no checks yet\n#7 GREEN, no checks' 7
gh_says checks-7 "$none"; gh_says view-7 "$clean"
expect no-checks-for-less-than-two-minutes 2 '#7 WAITING no checks yet' -i 59 -t 1 7
gh_says checks-7 "$going" "$going" "$none" "$pass"; gh_says view-7 "$clean"
expect a-push-clears-the-checks 0 $'#7 WAITING 1 of 2 checks\n#7 WAITING no checks yet\n#7 GREEN' -i 100 7

# Several pull requests: the first that needs its owner ends the wait.
gh_says checks-7 "$pass"; gh_says view-7 "$clean"; gh_says checks-8 "$going"; gh_says view-8 "$clean"
expect one-green-one-running 0 $'#7 GREEN\n#8 WAITING 1 of 2 checks' 7 8
gh_says checks-7 "$pass"; gh_says view-7 "$clean"; gh_says checks-8 "$red"; gh_says view-8 "$clean"
expect one-green-one-red 1 $'#7 GREEN\n#8 FAILED test' 7 8
gh_says checks-7 "$pass"; gh_says view-7 "$merged" '!merged is not read again'
gh_says checks-8 "$going" "$going" "$pass"; gh_says view-8 "$clean"
expect merged-is-dropped 0 $'#7 MERGED\n#8 WAITING 1 of 2 checks\n#8 GREEN' 7 8

# The time and the errors.
gh_says checks-7 "$going"; gh_says view-7 "$clean"
expect once 2 '#7 WAITING 1 of 2 checks' --once 7
gh_says checks-7 "$going"; gh_says view-7 "$clean"
expect time-runs-out 2 '#7 WAITING 1 of 2 checks' -i 1800 7
gh_says checks-7 "$going" "$going" "$pass"; gh_says view-7 "$clean"
expect two-hours-by-default 0 $'#7 WAITING 1 of 2 checks\n#7 GREEN' -i 3599 7
e='!HTTP 504'
gh_says checks-7 "$e" "$e" "$e" "$e" "$going" "$e" "$pass"; gh_says view-7 "$clean"
expect errors-not-in-a-row 0 $'HTTP 504\nHTTP 504\nHTTP 504\nHTTP 504\n#7 WAITING 1 of 2 checks\nHTTP 504\n#7 GREEN' 7
gh_says checks-7 "$pass"; gh_says view-7 '!HTTP 504'
expect gh-down 3 $'HTTP 504\nHTTP 504\nHTTP 504\nHTTP 504\nHTTP 504\ngh failed 5 times in a row' 7

echo OK
