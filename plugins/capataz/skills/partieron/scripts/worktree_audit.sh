#!/usr/bin/env bash
# worktree_audit.sh [-b base-ref] [repo]: what each git worktree holds and whether it looks safe to
# remove. It deletes nothing. The base is origin/HEAD, or origin/main, unless -b names another.
#
# UNSAVED counts changed tracked files and untracked files. ELSEWHERE says whether the head commit
# is on some remote branch. USED is the day of the newest Claude Code transcript that names the path.
# Needs git; gh and jq for the PR column.
set -euo pipefail

base=
while getopts b: o; do case $o in b) base=$OPTARG ;; *) exit 64 ;; esac; done
shift $((OPTIND - 1))
cd "${1:-.}"
main=$(git worktree list --porcelain | sed -n '1s/^worktree //p')
if [ -z "$base" ]; then
  base=$(git symbolic-ref --short refs/remotes/origin/HEAD 2>/dev/null || echo origin/main)
fi
git rev-parse --verify --quiet "$base^{commit}" >/dev/null || { echo "no such base: $base (use -b)" >&2; exit 1; }

prs=$(gh pr list --state all --limit 1000 --json number,state,headRefName 2>/dev/null || true)
if [ -z "$prs" ]; then echo "warning: no pull requests read, the PR column is empty" >&2; prs='[]'; fi
chats="$HOME/.claude/projects/$(printf '%s' "$main" | tr -c 'A-Za-z0-9' '-')"

row() {
  local wt=$1 size head branch changed new unsaved elsewhere merged pr used=- verdict f
  [ -d "$wt" ] || { printf -- '-\t-\t-\t-\t-\t-\tgone: git worktree prune\t%s\n' "$wt"; return; }
  size=$(du -sh "$wt" 2>/dev/null | cut -f1)
  head=$(git -C "$wt" rev-parse HEAD)
  branch=$(git -C "$wt" branch --show-current)
  changed=$(git -C "$wt" status --porcelain | grep -vc '^??' || true)
  new=$(git -C "$wt" status --porcelain | grep -c '^??' || true)
  unsaved="$changed+$new"
  [ -n "$(git branch -r --contains "$head" 2>/dev/null)" ] && elsewhere=yes || elsewhere=no
  git merge-base --is-ancestor "$head" "$base" && merged=yes || merged=no
  pr=$(jq -r --arg b "$branch" '[.[] | select($b != "" and .headRefName == $b)][0] | if . then "#\(.number) \(.state)" else "-" end' <<<"$prs")
  if [ -d "$chats" ]; then
    f=$(grep -rlF --include='*.jsonl' -e "$wt/" -e "$wt\"" "$chats" 2>/dev/null | tr '\n' '\0' | xargs -0r ls -t 2>/dev/null | head -1 || true)
    [ -z "$f" ] || used=$(date -r "$f" +%F)
  fi
  if [ "$unsaved" != 0+0 ]; then verdict="keep: unsaved files"
  elif [[ $pr == *OPEN ]]; then verdict="keep: open PR"
  elif [ "$merged" = yes ] || [[ $pr == *MERGED ]]; then verdict="merged: check nobody uses it"
  elif [ "$elsewhere" = no ]; then verdict="keep: commits only here"
  else verdict="look: not merged"; fi
  printf '%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\n' "$size" "$unsaved" "$elsewhere" "$merged" "$pr" "$used" "$verdict" "$wt"
}
export -f row; export base prs chats

printf 'SIZE\tUNSAVED\tELSEWHERE\tMERGED\tPR\tUSED\tVERDICT\tWORKTREE\n'
git worktree list --porcelain | sed -n 's/^worktree //p' | tail -n +2 | tr '\n' '\0' |
  xargs -0r -P 4 -I{} bash -c 'row "$1"' _ {} | sort -rh
