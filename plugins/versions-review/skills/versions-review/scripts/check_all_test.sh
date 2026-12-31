#!/usr/bin/env bash
# Tests check_all.sh against made-up repositories: `gh` and `go` are fakes, so nothing here reaches
# the network. Run it from anywhere:
#
#   check_all_test.sh
#
# github/<owner>/<repo>/ is what GitHub serves at a default branch, and checkouts/<folder> is what is
# on disk. A made-up versions.yaml holds the very table that `versions check` would print of it.
set -uo pipefail

script=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)/check_all.sh
cache=${XDG_CACHE_HOME:-$HOME/.cache}/versions-review
mkdir -p "$cache"
work=$(mktemp -d "$cache/test.XXXXXX")
trap 'rm -rf "$work"' EXIT
mkdir -p "$work/bin"
export XDG_CACHE_HOME="$work/cache" FAKE_GITHUB="$work/github" FAKE_LOG="$work/log" FAKE_BIN="$work/bin"
export PATH="$work/bin:$PATH" GH_TOKEN=fake

cat >"$work/bin/gh" <<'FAKE'
#!/usr/bin/env bash
# gh, over the folder FAKE_GITHUB. --jq is the real jq, so the script's own filters run.
args=("$@") filter=. slug=
for i in "${!args[@]}"; do
  case ${args[i]} in --jq) filter=${args[i + 1]} ;; -R) slug=${args[i + 1]} ;; esac
done
lost() { echo '{"message":"Not Found"}'; echo "gh: Not Found (HTTP 404)" >&2; exit 1; }
case "$1 $2" in
"auth token") echo fake ;;
"repo list")
  [ -d "$FAKE_GITHUB" ] || { echo "error connecting to api.github.com" >&2; exit 1; }
  (cd "$FAKE_GITHUB" && ls -d "$3"/*) | jq -R '{nameWithOwner: ., isEmpty: false}' | jq -s . | jq -r "$filter" ;;
"pr list") cat "$FAKE_GITHUB/$slug/.prs" 2>/dev/null | jq -s . | jq -r "$filter" ;;
"api repos/"*)
  path=${2#repos/}
  case $path in
  */git/trees/*)
    repo=$FAKE_GITHUB/${path%%/git/trees/*}
    [ -d "$repo" ] || lost
    cut=false; [ ! -e "$repo/.truncated" ] || cut=true
    (cd "$repo" && find . -type f ! -name '.*') | sed 's#^\./##' | jq -R '{path: .}' |
      jq -s --argjson cut "$cut" '{truncated: $cut, tree: .}' | jq -r "$filter" ;;
  */contents/*) cat "$FAKE_GITHUB/${path%%/contents/*}/${path#*/contents/}" 2>/dev/null || lost ;;
  esac ;;
*) echo "the fake gh does not know: $*" >&2; exit 1 ;;
esac
FAKE

cat >"$work/bin/fake-versions" <<'FAKE'
#!/usr/bin/env bash
# versions check -file F: 1 when a row is behind or the file is refused, 2 when a row was not read.
echo "${TMPDIR:-unset}" >>"$FAKE_LOG"
file=${*: -1}
if grep -q '^refused' "$file"; then echo "versions: field refused not found" >&2; exit 1; fi
cat "$file"
grep -q 'not read:' "$file" && { echo "versions: 1 not read" >&2; exit 2; }
grep -q '  behind' "$file" && { echo "versions: behind; versions bump <name> moves one" >&2; exit 1; }
exit 0
FAKE

cat >"$work/bin/go" <<'FAKE'
#!/usr/bin/env bash
# go install puts the fake versions in GOBIN. go run turns every failure into 1, as the real one does.
case $1 in
install) mkdir -p "$GOBIN" && cp "$FAKE_BIN/fake-versions" "$GOBIN/versions" ;;
version) printf '%s: go1.27.4\n\tmod\tgithub.com/spin-stack/go-tools\tv0.20261230.1\th1:x=\n' "$3" ;;
run) shift 2; "$FAKE_BIN/fake-versions" "$@" || { echo "exit status $?" >&2; exit 1; } ;;
*) exit 1 ;;
esac
FAKE
chmod +x "$work/bin/"*

# serve <owner/repo> <path>: what GitHub has there at the default branch, from stdin.
serve() { mkdir -p "$(dirname "$FAKE_GITHUB/$1/$2")" && cat >"$FAKE_GITHUB/$1/$2"; }
# checkout <folder> <remote URL>: a checkout on disk, whose versions.yaml comes from stdin.
checkout() {
  git init -q -b main "$work/checkouts/$1"
  git -C "$work/checkouts/$1" remote add origin "$2"
  cat >"$work/checkouts/$1/versions.yaml"
}
reset() { rm -rf "$FAKE_GITHUB" "$work/checkouts" "$FAKE_LOG"; mkdir -p "$FAKE_GITHUB" "$work/checkouts"; }
run() { out=$("$script" "${@:-$work/checkouts}" 2>&1); status=$?; }

failed=0
is() { # <what must hold> <command...>
  local what=$1; shift
  if "$@"; then printf 'ok    %s\n' "$what"; return; fi
  failed=1
  printf 'FAIL  %s\n' "$what"
  printf '      exit %s\n' "$status"
  sed 's/^/      | /' <<<"$out"
}
says() { grep -qE -- "$1" <<<"$out"; }
silent() { ! says "$1"; }
exits() { [ "$status" -eq "$1" ]; }
times() { [ "$(grep -cE -- "$2" <<<"$out")" -eq "$1" ]; }

current='NAME  PINNED  NEWEST\nlint  v1.2.0  v1.2.0  '
behind='NAME  PINNED  NEWEST\nlint  v1.2.0  v1.3.0  behind '

# --- the set of repositories ---
reset
printf "$behind" | serve spin-stack/api versions.yaml
printf "$behind" | serve spin-stack/not-cloned versions.yaml
printf "$behind" | serve spin-stack/fork versions.yaml
printf "$behind" | serve someone/journal versions.yaml
echo 'module x' | serve spin-stack/no-pins go.mod
printf "$behind" | checkout api https://github.com/spin-stack/api/
printf "$behind" | checkout api-second-clone git@github.com:spin-stack/api.git
printf "$behind" | checkout journal https://github.com/someone/journal.git
mkdir -p "$work/checkouts/a-copy" && printf "$behind" >"$work/checkouts/a-copy/versions.yaml"
run
is "a repository whose go.mod has no go-tools is checked" says '^=== spin-stack/fork .*1 behind'
is "a repository of the organization with no checkout is checked" says '^=== spin-stack/not-cloned .*1 behind'
is "a repository elsewhere, with a checkout beside the others, is checked" says '^=== someone/journal .*1 behind'
is "two checkouts of one repository are one block, whatever their remotes' spelling" times 1 '^=== .*api'
is "a repository with no versions.yaml is no block" silent '^=== spin-stack/no-pins'
is "a folder that is no checkout is named, not checked" says 'not a GitHub checkout.*a-copy'
is "the count is of repositories and entries" says '^4 repositories, 0 .*4 entries behind'
is "something behind is exit 1" exits 1

# --- which file is read ---
reset
printf "$current" | serve spin-stack/api versions.yaml
printf "$behind" | checkout api https://github.com/spin-stack/api
run
is "a pin that the default branch has already moved is not behind, whatever the checkout says" silent 'v1\.3\.0'
is "nothing behind is exit 0" exits 0

reset
printf "$current" | serve spin-stack/tools versions.yaml
printf "$behind" | serve spin-stack/tools cmd/one/versions.yaml
printf "$behind" | serve spin-stack/tools lib/testdata/versions.yaml
printf "$current" | checkout tools https://github.com/spin-stack/tools
run
is "a second file of pins is checked" says 'cmd/one/versions\.yaml'
is "a test's file is not" silent testdata

# --- what could not be read ---
reset
printf "$current" | serve spin-stack/api versions.yaml
printf "$current" | checkout api https://github.com/spin-stack/api
printf "$current" | checkout secret https://github.com/spin-stack/secret
run
is "a repository GitHub does not show is a row that says so" says '^=== spin-stack/secret .*NOT READ.*404'
is "a repository not read is exit 2" exits 2

reset
printf "$current" | serve spin-stack/huge versions.yaml
: | serve spin-stack/huge .truncated
printf "$current" | checkout huge https://github.com/spin-stack/huge
run
is "a repository whose files GitHub cuts short is a row that says so" says '^=== spin-stack/huge .*NOT READ.*too many files'

reset
printf 'NAME  PINNED  NEWEST\ndb  v1  not read: 404\nlint  v1.2.0  v1.3.0  behind ' | serve spin-stack/api versions.yaml
printf "$current" | checkout api https://github.com/spin-stack/api
run
is "an entry not read is counted apart from the ones behind" says '^=== spin-stack/api .*1 behind.*1 not read'
is "an entry not read is exit 2, not 1" exits 2

reset
echo 'refused: yes' | serve spin-stack/api versions.yaml
printf "$current" | checkout api https://github.com/spin-stack/api
run
is "a file the command refuses is not read, though the command exits 1 as for one behind" says '^=== spin-stack/api .*NOT READ.*field refused'
is "a file the command refuses is exit 2" exits 2

# --- a newest that is older than the pin ---
reset
serve spin-stack/api versions.yaml <<'TABLE'
NAME      PINNED                NEWEST
archive   20261230T094748Z      20261228T000000Z      behind
mirror    20261227T000000Z      20261228T000000Z      behind
grafana   v13.10.0              v13.9.2               behind
kernel    7.3-rc5               7.3                   behind
base      trixie                trixie                behind trixie is now sha256:0a
file      402c0c59d62424ff110bad8f14682deec7d4c780  102c0c59d62424ff110bad8f14682deec7d4c780  behind
TABLE
printf "$current" | checkout api https://github.com/spin-stack/api
run
is "a snapshot whose newest is older than the pin is flagged" says '^OLDER +archive: '
is "a version whose newest is older is flagged, by number and not by letter" says '^OLDER +grafana: '
is "a newer snapshot, a release after its candidate, a digest and a commit are not flagged" times 2 '^OLDER'
is "the count says how many are older" says '6 entries behind.*2 .*older'

# --- what is already proposed, and go-tools as a library ---
reset
printf "$behind" | serve spin-stack/api versions.yaml
printf 'module x\nrequire (\n\tgithub.com/spin-stack/go-tools v0.20261201.1\n)\n' | serve spin-stack/api go.mod
serve spin-stack/api .prs <<'PRS'
{"url":"https://github.com/spin-stack/api/pull/7","headRefName":"refresh/versions-0a1b","title":"versions: lint v1.3.0"}
{"url":"https://github.com/spin-stack/api/pull/8","headRefName":"fix/other","title":"a fix"}
{"url":"https://github.com/spin-stack/api/pull/9","headRefName":"dependabot/go_modules/x","title":"go: bump github.com/spin-stack/go-tools from 1 to 2"}
PRS
printf "$current" | serve spin-stack/fresh versions.yaml
echo 'require github.com/spin-stack/go-tools v0.20261230.1' | serve spin-stack/fresh go.mod
printf "$current" | checkout api https://github.com/spin-stack/api
run
is "an open refresh is shown with its link" says '^open: .*pull/7 .*lint v1\.3\.0'
is "an open bump of go-tools is shown" says '^open: .*pull/9 '
is "another pull request is not" silent 'pull/8'
is "a go.mod behind go-tools is said with both versions" says '^go\.mod: go-tools v0\.20261201\.1.*v0\.20261230\.1'
is "a go.mod at the latest go-tools is not" times 1 '^go\.mod:'

# --- where it runs ---
is "the run's temporary files are under its own cache folder" \
  bash -c '[ -s "$1" ] && ! grep -v "^$2/versions-review/" "$1"' _ "$FAKE_LOG" "$XDG_CACHE_HOME"
file=$(sed -n '/^file: /{s///p;q}' <<<"$out")
is "the file that was checked is left for the notes to be read" test -s "$file"

out=$(cd "$work/checkouts/api" && "$script" 2>&1); status=$?
is "with no argument it takes the folder beside the current repository" says '^=== spin-stack/api '

reset
printf "$behind" | checkout journal https://github.com/someone/journal
run
is "a folder with no spin-stack checkout is refused in one sentence" says 'no checkout of a github\.com/spin-stack repository'
is "a folder with no spin-stack checkout is exit 2" exits 2
run --help
is "--help prints the usage" says '^usage: check_all\.sh'
is "--help is exit 0" exits 0

printf "$current" | checkout api https://github.com/spin-stack/api
rm -rf "$FAKE_GITHUB"
run
is "an organization that could not be listed is an error, not an empty report" exits 2

exit $failed
