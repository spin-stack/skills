#!/usr/bin/env bash
# wait_for.sh [-i seconds] [-t minutes] <command...>: return when the command succeeds.
#
# For what pr_watch.sh does not watch: a release that appears, the version an installation
# reports, a secret somebody has to add.
#   wait_for.sh gh release view v1.4.0 -R owner/repo
#   wait_for.sh sh -c 'curl -fsS https://host/version | grep -q 1.4.0'
# For a run that can also fail, use what ends either way: gh run watch <id> --exit-status.
# Exit 0 when it succeeded, with its output. Exit 2 when the time ran out (-t, default 60 minutes),
# with the output of the last try.
set -euo pipefail

every=30 minutes=60
while getopts i:t: o; do case $o in i) every=$OPTARG ;; t) minutes=$OPTARG ;; *) exit 64 ;; esac; done
shift $((OPTIND - 1))
[ $# -gt 0 ] || { sed -n '2,/^set -e/p' "$0" | sed '$d; s/^# \{0,1\}//' >&2; exit 64; }

end=$((SECONDS + minutes * 60))
until out=$("$@" 2>&1); do
  [ "$SECONDS" -lt "$end" ] || { printf '%s\n' "$out"; echo "wait_for: not yet after $minutes minutes" >&2; exit 2; }
  sleep "$every"
done
printf '%s\n' "$out"
