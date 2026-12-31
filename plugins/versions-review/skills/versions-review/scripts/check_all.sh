#!/usr/bin/env bash
# usage: check_all.sh [ROOT]
#
# Says what every versions.yaml of the spin-stack organization pins behind its upstream, one block
# for each repository. It reads each file from GitHub, at the repository's default branch: a
# checkout on disk may be old or on another branch, and is only asked for its remote.
#
# ROOT is the folder that holds the checkouts side by side, by default the one the current
# repository is in. A repository there that lives outside the organization is checked too.
#
# Exit status: 0 nothing is behind, 1 something is, 2 something could not be read, which may be.
# It writes only under ${XDG_CACHE_HOME:-$HOME/.cache}/versions-review.
set -uo pipefail

org=spin-stack

die() { echo "check_all.sh: $*" >&2; exit 2; }

case ${1:-} in
-h | --help) sed -n '2,/^set /{/^set /d;s/^# \{0,1\}//;p}' "$0"; exit 0 ;;
esac

if [ $# -gt 0 ]; then
  root=$1
elif common=$(git rev-parse --path-format=absolute --git-common-dir 2>/dev/null); then
  root=$(dirname "$(dirname "$common")") # of the main checkout, when this is a worktree of it
else
  root=$PWD
fi

# --- the repositories ---

slugs=() strays=()
for dir in "$root"/*/; do
  slug=
  [ ! -e "$dir.git" ] || slug=$(git -C "$dir" remote get-url origin 2>/dev/null |
    sed -nE 's#^.*github\.com[:/]+([^/]+/[^/]+)/*$#\1#p' | sed 's/\.git$//')
  if [ -n "$slug" ]; then slugs+=("$slug")
  elif [ -f "$dir/versions.yaml" ]; then strays+=("$(basename "$dir")")
  fi
done
[[ " ${slugs[*]-}" == *" $org/"* ]] ||
  die "$root holds no checkout of a github.com/$org repository, and this is only for those"

listed=$(gh repo list "$org" --no-archived --limit 1000 --json nameWithOwner,isEmpty \
  --jq '.[] | select(.isEmpty | not) | .nameWithOwner') || die "could not list the repositories of $org: is gh logged in?"
mapfile -t slugs < <(printf '%s\n' "${slugs[@]}" "$listed" | sort -fu)

# --- the command, once, as a binary: `go run` turns its exit 2 into 1 ---

cache=${XDG_CACHE_HOME:-$HOME/.cache}/versions-review
mkdir -p "$cache"
find "$cache" -maxdepth 1 -name 'run.*' -mtime +2 -exec rm -rf {} +
run=$(mktemp -d "$cache/run.XXXXXX")
export TMPDIR=$run # go builds here, and not in a /tmp that may be memory
(cd "$run" && GOBIN=$run/bin go install "github.com/$org/go-tools/cmd/versions@latest") ||
  die "could not install go-tools' versions"
versions=$run/bin/versions
latest=$(go version -m "$versions" | awk '$1 == "mod" { print $3 }')
[ -n "${GITHUB_TOKEN:-}${GH_TOKEN:-}" ] || GH_TOKEN=$(gh auth token) || die "gh has no token"
export GH_TOKEN=${GH_TOKEN:-$GITHUB_TOKEN}

# --- one repository ---

# Reads a check's table: "<behind> <not read>" on the first line, then a line for each entry behind
# whose newest is older than its pin. The command does not order dates, and an entry `with` another
# follows it either way, so those go back unless somebody looks. Only numbers are compared: a
# commit and a digest have no order.
read_table='
function numbers(v) {
  sub(/^v/, "", v)
  if (length(v) == 40 && v !~ /[^0-9a-f]/) return ""
  return match(v, /^[0-9]+([.T][0-9]+)*/) ? substr(v, 1, RLENGTH) : ""
}
function older(newest, pin,   a, b, n, m, i) {
  n = split(numbers(newest), a, /[.T]/)
  m = split(numbers(pin), b, /[.T]/)
  for (i = 1; i <= n && i <= m; i++) if (a[i] + 0 != b[i] + 0) return a[i] + 0 < b[i] + 0
  return n > 0 && n < m
}
$4 == "behind" {
  behind++
  if (older($3, $2)) flags = flags sprintf("OLDER  %s: its newest, %s, is before its pin, %s\n", $1, $3, $2)
}
($3 == "not" && $4 == "read:") || ($4 == "not" && $5 == "read:") { unread++ }
END { printf "%d %d\n%s", behind, unread, flags }'

wanted='if .truncated then error("too many files to list") else .tree[].path
  | select(test("(^|/)versions\\.yaml$") and (test("(^|/)testdata/") | not) or . == "go.mod") end'
proposals='.[] | select((.headRefName | test("^(refresh|versions|sync)/")) or (.title | test("go-tools")))
  | "open: \(.url) \(.headRefName): \(.title)"'

# report <repository> <count file>: prints the repository's block, and writes "<behind> <older>
# <not read>" in the file. A repository that pins nothing prints nothing and writes no file.
report() {
  local slug=$1 dir=$run/files/$1 paths path table code b u flags pinned
  local behind=0 older=0 unread=0 holes='' body=''
  mkdir -p "$dir"
  if ! paths=$(gh api "repos/$slug/git/trees/HEAD?recursive=1" --jq "$wanted" 2>"$dir/error"); then
    echo "=== $slug  NOT READ: $(tail -n 1 "$dir/error")"
    echo "0 0 1" >"$2"
    return
  fi
  grep -q 'versions\.yaml$' <<<"$paths" || return
  while IFS= read -r path; do
    mkdir -p "$(dirname "$dir/$path")"
    if ! gh api "repos/$slug/contents/$path" -H 'Accept: application/vnd.github.raw' >"$dir/$path" 2>"$dir/error"; then
      holes+="  NOT READ: $path: $(tail -n 1 "$dir/error")" unread=$((unread + 1))
      continue
    fi
    if [ "$path" = go.mod ]; then
      pinned=$(awk '{ sub(/^require /, "") } $1 == "github.com/spin-stack/go-tools" { print $2; exit }' "$dir/$path")
      [ -z "$pinned" ] || [ "$pinned" = "$latest" ] || body+="go.mod: go-tools $pinned, and the latest is $latest"$'\n'
      continue
    fi
    table=$("$versions" check -file "$dir/$path" 2>&1)
    code=$?
    { read -r b u; mapfile -t flags; } < <(awk "$read_table" <<<"$table")
    # The command exits 1 for a file it refuses too. A failure that no row explains is one.
    if ((code > 0 && b + u == 0)); then
      holes+="  NOT READ: $path: $(tail -n 1 <<<"$table")" unread=$((unread + 1))
      continue
    fi
    behind=$((behind + b)) older=$((older + ${#flags[@]})) unread=$((unread + u))
    body+="file: $dir/$path"$'\n'"$table"$'\n'
    [ ${#flags[@]} -eq 0 ] || body+=$(printf '%s\n' "${flags[@]}")$'\n'
  done <<<"$paths"
  echo "=== $slug  $behind behind, $unread not read$holes"
  printf '%s' "$body"
  gh pr list -R "$slug" --state open --limit 200 --json url,headRefName,title --jq "$proposals" 2>"$dir/error" ||
    echo "open: could not list its pull requests: $(tail -n 1 "$dir/error")"
  echo "$behind $older $unread" >"$2"
}

mkdir -p "$run/out"
for i in "${!slugs[@]}"; do
  report "${slugs[i]}" "$run/out/$i.count" >"$run/out/$i.txt" 2>&1 &
done
wait

echo "versions: $versions ($latest)"
echo
for i in "${!slugs[@]}"; do
  [ ! -s "$run/out/$i.txt" ] || { cat "$run/out/$i.txt"; echo; }
done
[ ${#strays[@]} -eq 0 ] || echo "not a GitHub checkout, so not read: ${strays[*]}"
cat "$run"/out/*.count | awk '
  { repositories++; behind += $1; older += $2; unread += $3; if ($3) holed++ }
  END {
    printf "%d repositories, %d with something not read. %d entries behind, %d with a newest older than the pin.\n", repositories, holed, behind, older
    exit unread || !repositories ? 2 : behind ? 1 : 0
  }'
