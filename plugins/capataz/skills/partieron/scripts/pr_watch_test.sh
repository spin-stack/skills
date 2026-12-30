#!/usr/bin/env bash
# Runs pr_watch.sh against a gh that answers from files, one answer for each call.
set -euo pipefail
here=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)
dir=$(mktemp -d); trap 'rm -rf "$dir"' EXIT
mkdir "$dir/bin"
cat > "$dir/bin/gh" <<'G'
#!/usr/bin/env bash
n=$(cat "$ANSWERS/n" 2>/dev/null || echo 0); n=$((n + 1)); echo "$n" > "$ANSWERS/n"
[ -f "$ANSWERS/$n" ] || n=last
[ -s "$ANSWERS/$n" ] || exit 1
cat "$ANSWERS/$n"
G
chmod +x "$dir/bin/gh"

run() { # name, wanted status, wanted text, answers...
  local name=$1 want=$2 text=$3 i=0 got=0 out; shift 3
  export ANSWERS="$dir/$name"; mkdir "$ANSWERS"
  for a in "$@"; do i=$((i + 1)); printf '%s' "$a" > "$ANSWERS/$i"; cp "$ANSWERS/$i" "$ANSWERS/last"; done
  out=$(PATH="$dir/bin:$PATH" "$here/pr_watch.sh" -i 0 7 2>&1) || got=$?
  if [ "$got" != "$want" ] || [[ $out != *"$text"* ]]; then
    printf 'FAIL %s: status %s, wanted %s and "%s":\n%s\n' "$name" "$got" "$want" "$text" "$out"; exit 1
  fi
}
check() { printf '{"name":"%s","status":"%s","conclusion":"%s","startedAt":"%s"}' "$@"; }
pr() { printf '{"state":"%s","mergeable":"%s","autoMergeRequest":%s,"reviewDecision":"","statusCheckRollup":[%s]}' "$@"; }
ok=$(check test COMPLETED SUCCESS 2026-01-01T02:00:00Z)
bad=$(check test COMPLETED FAILURE 2026-01-01T01:00:00Z)
going=$(check test IN_PROGRESS "" 2026-01-01T02:00:00Z)

run green 0 "#7 GREEN" "$(pr OPEN MERGEABLE null "$ok")"
run fails 1 "#7 FAILED test" "$(pr OPEN MERGEABLE null "$going")" "$(pr OPEN MERGEABLE null "$bad")"
run old-failure-then-pass 0 GREEN "$(pr OPEN MERGEABLE null "$bad,$ok")"
run old-failure-then-running 0 GREEN "$(pr OPEN MERGEABLE null "$bad,$going")" "$(pr OPEN MERGEABLE null "$bad,$ok")"
run auto-merge-waits 0 MERGED "$(pr OPEN MERGEABLE '{}' "$ok")" "$(pr MERGED UNKNOWN null "$ok")"
run conflict 1 CONFLICT "$(pr OPEN CONFLICTING null "$ok")"
run closed 1 CLOSED "$(pr CLOSED UNKNOWN null "$ok")"
run no-checks-yet 0 GREEN "$(pr OPEN MERGEABLE null "")" "$(pr OPEN MERGEABLE null "$ok")"
run commit-status 1 "FAILED lint" "$(pr OPEN MERGEABLE null '{"context":"lint","state":"FAILURE"}')"
run one-gh-error 0 GREEN "" "$(pr OPEN MERGEABLE null "$ok")"
run gh-down 3 "5 times" ""
echo OK
