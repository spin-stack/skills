#!/usr/bin/env bash
# preflight.sh [repo]: what a run should know before it starts. It only reads, and a part that
# cannot be read says so and does not stop the rest.
#
# Prints the user's standing orders, the logins, the room on this machine, what the host lets an
# agent do without asking, the state of the repository, and the other sessions at work on it.
# Needs git; gh and jq for the parts about the forge and the host.
set -uo pipefail

cd "${1:-.}"
root=$(git rev-parse --show-toplevel 2>/dev/null) || { echo "not a git repository: $PWD" >&2; exit 1; }
main=$(git worktree list --porcelain | sed -n '1s/^worktree //p')
part() { printf '\n== %s\n' "$1"; }

part "standing orders"
orders=${XDG_CONFIG_HOME:-$HOME/.config}/capataz/orders.md
if [ -s "$orders" ]; then cat "$orders"; else echo "none: $orders does not exist"; fi
for f in AGENTS.md CLAUDE.md; do [ -f "$root/$f" ] && echo "repository rules: $root/$f"; done

part "logins"
gh auth status 2>&1 | grep -E 'Logged in|not logged|Token scopes|expired' | sed 's/^ *//' || echo "gh: not logged in, or missing"
if command -v aws >/dev/null && [ -n "${AWS_PROFILE:-}${AWS_ACCESS_KEY_ID:-}" ]; then
  aws sts get-caller-identity --query Arn --output text 2>&1 | tail -n 1
fi

part "machine"
if [ -r /proc/meminfo ]; then awk '/^MemAvailable/ {printf "memory free: %d GiB\n", $2 / 1048576}' /proc/meminfo; fi
df -h "$root" "${TMPDIR:-/tmp}" 2>/dev/null | awk 'NR > 1 {print "disk free: " $4 " on " $6}' | sort -u
if [ "$(df -P "${TMPDIR:-/tmp}" 2>/dev/null | awk 'NR == 2 {print $1}')" = tmpfs ]; then
  echo "${TMPDIR:-/tmp} is memory: put temporary files elsewhere, such as /var/tmp"
fi
for c in docker podman; do
  if command -v $c >/dev/null; then echo "$c containers running: $($c ps -q 2>/dev/null | wc -l)"; fi
done

part "what the host allows without asking (Claude Code)"
found=
for f in "$HOME/.claude/settings.json" "$main/.claude/settings.json" "$main/.claude/settings.local.json"; do
  [ -f "$f" ] || continue
  found=1
  jq -r --arg f "$f" '"\($f): mode \(.permissions.defaultMode // "default")",
    ((.permissions.allow // [])[] | select(test("gh pr merge|git push|gh release|gh workflow")) | "  allow \(.)"),
    ((.permissions.deny // [])[] | select(test("gh |git push")) | "  deny \(.)")' "$f" 2>/dev/null || echo "$f: not read"
done
[ -n "$found" ] || echo "no settings found: ask the user what this host lets you merge and push"

part "repository"
git fetch --quiet origin 2>/dev/null || echo "fetch failed: what follows may be old"
git status --short --branch | head -n 1
echo "worktrees: $(git worktree list | wc -l), branches on origin: $(git branch -r | grep -vc HEAD)"
gh pr list --state open --limit 100 --json number,title,author,isDraft,updatedAt \
  --jq '"open pull requests: \(length)", (.[] | "  #\(.number) \(.author.login) \(.updatedAt[:10]) \(.title[:70])")' 2>/dev/null ||
  echo "pull requests: not read"
base=$(git symbolic-ref --short refs/remotes/origin/HEAD 2>/dev/null | sed 's|^origin/||')
gh run list --branch "${base:-main}" --limit 20 --json workflowName,status,conclusion,createdAt \
  --jq '"newest runs on the base branch:", (group_by(.workflowName)[] | max_by(.createdAt) | "  \(.workflowName): \(if .status == "completed" then .conclusion else .status end)")' 2>/dev/null ||
  echo "runs on the base branch: not read"

part "other sessions (Claude Code transcripts of this repository changed in the last hour)"
chats="$HOME/.claude/projects/$(printf '%s' "$main" | tr -c 'A-Za-z0-9' '-')"
if [ -d "$chats" ]; then
  n=$(find "$chats"* -maxdepth 1 -name '*.jsonl' -mmin -60 2>/dev/null | wc -l)
  echo "$n live, this one included if it runs under Claude Code"
else
  echo "none found"
fi
