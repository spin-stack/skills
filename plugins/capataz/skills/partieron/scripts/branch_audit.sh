#!/usr/bin/env bash
# branch_audit.sh [-b base-ref] [repo]: what each branch of origin holds and whether it looks safe
# to delete. It deletes nothing, and fetches origin first so that the list is current. The base is
# origin/HEAD, or origin/main, unless -b names another.
# Needs git; gh and jq for the PR column.
set -euo pipefail

base=
while getopts b: o; do case $o in b) base=$OPTARG ;; *) exit 64 ;; esac; done
shift $((OPTIND - 1))
cd "${1:-.}"
git fetch --prune --quiet origin
if [ -z "$base" ]; then
  base=$(git symbolic-ref --short refs/remotes/origin/HEAD 2>/dev/null || echo origin/main)
fi
git rev-parse --verify --quiet "$base^{commit}" >/dev/null || { echo "no such base: $base (use -b)" >&2; exit 1; }

prs=$(gh pr list --state all --limit 1000 --json number,state,headRefName 2>/dev/null || true)
if [ -z "$prs" ]; then echo "warning: no pull requests read, the PR column is empty" >&2; prs='[]'; fi

printf 'LAST\tAUTHOR\tPR\tVERDICT\tBRANCH\n'
git for-each-ref refs/remotes/origin --format='%(refname:short)%09%(committerdate:short)%09%(authorname)' |
  while IFS=$'\t' read -r ref day author; do
    branch=${ref#origin/}
    case $ref in origin | origin/HEAD | "$base") continue ;; esac
    pr=$(jq -r --arg b "$branch" '[.[] | select(.headRefName == $b)][0] | if . then "#\(.number) \(.state)" else "-" end' <<<"$prs")
    if [[ $pr == *OPEN ]]; then verdict="keep: open PR"
    elif git merge-base --is-ancestor "$ref" "$base" || [[ $pr == *MERGED ]]; then verdict="delete: merged"
    elif [[ $pr == *CLOSED ]]; then verdict="look: PR closed, not merged"
    else verdict="look: no PR"; fi
    printf '%s\t%s\t%s\t%s\t%s\n' "$day" "$author" "$pr" "$verdict" "$branch"
  done | sort
