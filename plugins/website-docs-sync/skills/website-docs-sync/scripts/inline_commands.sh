#!/usr/bin/env bash
# usage: inline_commands.sh <website checkout> [spin binary]
#
# Checks every `spin ...` command that a hand-written page quotes in its prose against the
# commands of the release the site documents. refgen checks the ones in bash blocks.
#
# With no binary it takes the CLI of the release that the checkout's versions.yaml pins, from the
# release itself, into ${XDG_CACHE_HOME:-$HOME/.cache}/website-docs-sync/<release>/. The spin
# installed on this machine is never used and never changed. A binary given is refused when it is
# of another release.
#
# Prints the binary it used, and one MISSING line for each command the release does not have, with
# the pages that say it. Exit status: 0 none is missing, 1 some are, 2 it could not check.
set -euo pipefail

die() { echo "inline_commands.sh: $*" >&2; exit 2; }

case ${1:-} in
-h | --help) sed -n '2,/^set /{/^set /d;s/^# \{0,1\}//;p}' "$0"; exit 0 ;;
'') die "name the website checkout (--help)" ;;
esac
site=$1

release=$(awk '/^- name: / { here = $3 == "spin" } here && $1 == "version:" { print $2; exit }' "$site/versions.yaml" 2>/dev/null) || true
[ -n "$release" ] || die "$site/versions.yaml pins no spin: is $site a checkout of the website?"
dir=${XDG_CACHE_HOME:-$HOME/.cache}/website-docs-sync/$release
mkdir -p "$dir/home"

# take puts the release's CLI in the cache, only as the bytes its checksums name.
take() {
  local os arch name part
  os=$(uname -s | tr '[:upper:]' '[:lower:]')
  case $(uname -m) in x86_64) arch=amd64 ;; *) arch=arm64 ;; esac
  name=spin-$os-$arch
  part=$(mktemp -d "$dir/part.XXXXXX")
  trap 'rm -rf "$part"' RETURN
  gh release download "$release" -R spin-stack/spin -p "$name" -p checksums.txt -D "$part" || return 1
  (cd "$part" && grep " $name\$" checksums.txt | sha256sum -c --quiet -) ||
    { echo "$name is not what the release's checksums say" >&2; return 1; }
  chmod +x "$part/$name"
  mv "$part/$name" "$dir/spin"
}

spin=${2:-$dir/spin}
[ -n "${2:-}" ] || [ -x "$spin" ] || take || die "could not take spin $release from its release"

# No profile of this machine reaches the CLI, which replaces itself with an installation's release.
run() { HOME=$dir/home "$spin" "$@" </dev/null 2>&1; }

is=$(run version | awk 'NR == 1 { print $NF }')
[ "$is" = "$release" ] || die "$spin is of $is, and the site documents $release: leave the binary out to take that release's"
echo "spin: $spin ($release)"

# A subcommand list, from --help. Cobra answers an unknown subcommand with the help above it and
# exit 0, so the exit status proves nothing: read the list instead.
subs() { run "$@" --help | awk '/\[command\]/ { c = 1 } c && /^  [a-z][a-z-]* +[A-Z]/ { print $1 }'; }

# The path to the first word of a command that is no subcommand where one is expected; nothing when
# all are, or once a flag or a command that takes arguments is reached.
missing() {
  local -a words=($1) path=()
  local w list
  for w in "${words[@]:1}"; do
    [[ $w != -* ]] || return 0
    list=$(subs "${path[@]}")
    [ -n "$list" ] || return 0
    grep -qx -- "$w" <<<"$list" || { echo "spin ${path[*]:+${path[*]} }$w"; return 0; }
    path+=("$w")
  done
}

[ -n "$(missing "spin no-such-command-xyz")" ] || die "self-check failed: a command no spin has was taken for one"

quoted=$(cd "$site" && git ls-files -co --exclude-standard 'src/content/docs/*.md' 'src/content/docs/*.mdx' |
  grep -v '/reference/' | xargs grep -HnoE '`spin [a-z][a-z -]*' | sed -E 's/ +$//') || true
[ -n "$quoted" ] || die "no \`spin ...\` command found in $site/src/content/docs: nothing was checked"

status=0
while IFS= read -r command; do
  m=$(missing "$command")
  [ -n "$m" ] || continue
  status=1
  echo "MISSING: $m  ($(grep -F ":\`$m" <<<"$quoted" | cut -d: -f1,2 | paste -sd' ' -))"
done < <(cut -d'`' -f2 <<<"$quoted" | sort -u)
exit $status
