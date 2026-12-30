#!/usr/bin/env bash
# heavy.sh <command...>: run a build, a suite or a container one at a time, inside a memory limit.
#
# All agents of this user share one lock. The command gets its own systemd scope, so when it passes
# the limit the kernel ends it alone, and not the terminal or the user's programs. It does not hold
# what a daemon starts for it: give a container its own --memory.
#
# HEAVY_MEM   limit in GiB, and what must be free to start (default 8)
# HEAVY_WAIT  seconds to wait for the turn (default 1500)
# Exit 75: not started, because of the wait or the free memory. Otherwise the command's own status.
set -euo pipefail

[ $# -gt 0 ] || { sed -n '2,/^set -e/p' "$0" | sed '$d; s/^# \{0,1\}//' >&2; exit 64; }
mem=${HEAVY_MEM:-8}
say() { echo "heavy: $*" >&2; }

for tool in flock systemd-run; do
  command -v "$tool" >/dev/null || { say "$tool is missing, running without the lock and the limit"; exec nice -n 19 "$@"; }
done

exec 9>"${XDG_RUNTIME_DIR:-/run/user/$(id -u)}/heavy.lock"
# Not flock -w: BusyBox has no such option.
end=$((SECONDS + ${HEAVY_WAIT:-1500}))
until flock -n 9; do
  [ "$SECONDS" -lt "$end" ] || { say "another heavy command still runs"; exit 75; }
  sleep 1
done
free=$(awk '/^MemAvailable/ {print int($2 / 1048576)}' /proc/meminfo)
[ "$free" -ge "$mem" ] || { say "$free GiB free, it needs $mem: not started"; exit 75; }

# The child does not get the lock's descriptor: a process it leaves behind must not hold the turn.
systemd-run --user --scope --quiet --collect -p "MemoryMax=${mem}G" -p MemorySwapMax=0 \
  -- nice -n 19 "$@" 9>&-
