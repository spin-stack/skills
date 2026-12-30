#!/usr/bin/env bash
# heavy.sh <command...>: run a build, a suite or a container in its turn, inside a memory limit.
#
# All agents of this user share the turns. With a systemd user session the command gets its own
# scope, so when it passes the limit the kernel ends it alone, and not the terminal or the user's
# programs. Where flock or that session is missing, it runs with what the machine has and says so.
# It does not hold what a daemon starts for it: give a container its own --memory. A heavy.sh
# started by a command that is already inside one runs at once.
#
# HEAVY_MEM    limit in GiB, and what must be free to start (default 8)
# HEAVY_SLOTS  how many may run at the same time (default 1)
# HEAVY_WAIT   seconds to wait for a turn (default 1500)
# Exit 75: not started, because of the wait or the free memory. Otherwise the command's own status.
set -euo pipefail

[ $# -gt 0 ] || { sed -n '2,/^set -e/p' "$0" | sed '$d; s/^# \{0,1\}//' >&2; exit 64; }
[ -z "${HEAVY_HELD:-}" ] || exec "$@"
export HEAVY_HELD=1
mem=${HEAVY_MEM:-8}
say() { echo "heavy: $*" >&2; }

if command -v flock >/dev/null; then
  dir=${XDG_RUNTIME_DIR:-/run/user/$(id -u)}
  [ -d "$dir" ] && [ -w "$dir" ] || dir=${TMPDIR:-/tmp}
  # Not flock -w: BusyBox has no such option.
  end=$((SECONDS + ${HEAVY_WAIT:-1500})) turn=
  while :; do
    for n in $(seq 1 "${HEAVY_SLOTS:-1}"); do
      exec 9>"$dir/heavy.$n.lock"
      if flock -n 9; then turn=$n; break 2; fi
    done
    [ "$SECONDS" -lt "$end" ] || { say "every turn is still taken"; exit 75; }
    sleep 1
  done
else
  say "flock is missing, running without a turn"
fi
if [ -r /proc/meminfo ]; then
  free=$(awk '/^MemAvailable/ {print int($2 / 1048576)}' /proc/meminfo)
  [ "$free" -ge "$mem" ] || { say "$free GiB free, it needs $mem: not started"; exit 75; }
fi

run=(nice -n 19)
if command -v systemd-run >/dev/null && systemd-run --user --scope --quiet --collect -- true 2>/dev/null; then
  run=(systemd-run --user --scope --quiet --collect -p "MemoryMax=${mem}G" -p MemorySwapMax=0 -- nice -n 19)
else
  say "no systemd user session, running without the memory limit"
fi
# The child does not get the lock's descriptor: a process it leaves behind must not hold the turn.
"${run[@]}" "$@" 9>&-
