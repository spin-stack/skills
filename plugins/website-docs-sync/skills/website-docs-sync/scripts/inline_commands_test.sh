#!/usr/bin/env bash
# Tests inline_commands.sh on a made-up site, with a made-up `spin` and a `gh` that serves its
# releases from a folder, so nothing here reaches the network. Run it from anywhere:
#
#   inline_commands_test.sh
set -uo pipefail

script=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)/inline_commands.sh
cache=${XDG_CACHE_HOME:-$HOME/.cache}/website-docs-sync
mkdir -p "$cache"
work=$(mktemp -d "$cache/test.XXXXXX")
trap 'rm -rf "$work"' EXIT
export XDG_CACHE_HOME="$work/cache" FAKE_RELEASES="$work/releases" FAKE_HOMES="$work/homes"
mkdir -p "$work/bin" "$FAKE_RELEASES"
export PATH="$work/bin:$PATH"

# spin_of <file> <release>: a spin whose commands are `workspace create|stop`, `ssh` and `admin
# hosts`. As the real one, it answers an unknown command with the help above it, and exit 0.
spin_of() {
  cat >"$1" <<FAKE
#!/usr/bin/env bash
echo "\$HOME" >>"\$FAKE_HOMES"
[ "\$1" != version ] || { echo "spin version $2"; echo "  commit: 0a"; exit 0; }
FAKE
  cat >>"$1" <<'FAKE'
case "$1 $2" in
"workspace create" | "workspace stop" | "ssh "* | "admin hosts") printf 'Usage:\n  spin %s\n' "$1" ;;
workspace*) printf 'Usage:\n  spin workspace [command]\n\nCommands:\n  create      Make one\n  stop        Stop one\n' ;;
admin*) printf 'Usage:\n  spin admin [command]\n\nCommands:\n  hosts       The hosts\n' ;;
*) printf 'Usage:\n  spin [command]\n\nWork:\n  workspace   Workspaces\n  ssh         A shell\n  admin       The installation\n' ;;
esac
FAKE
  chmod +x "$1"
}

cat >"$work/bin/gh" <<'FAKE'
#!/usr/bin/env bash
# gh release download <tag> ... -D <folder>
[ "$1 $2" = "release download" ] || { echo "the fake gh does not know: $*" >&2; exit 1; }
tag=$3
[ -d "$FAKE_RELEASES/$tag" ] || { echo "release not found" >&2; exit 1; }
while [ "$1" != -D ]; do shift; done
mkdir -p "$2" && cp "$FAKE_RELEASES/$tag"/* "$2"
FAKE
chmod +x "$work/bin/gh"

# release <tag>: publishes a spin of that release, for every machine, with its checksums.
release() {
  mkdir -p "$FAKE_RELEASES/$1"
  local machine
  for machine in linux-amd64 linux-arm64 darwin-amd64 darwin-arm64; do spin_of "$FAKE_RELEASES/$1/spin-$machine" "$1"; done
  (cd "$FAKE_RELEASES/$1" && sha256sum spin-* >checksums.txt)
}

# site <release>: a checkout of the site that documents it. page <path> adds a page from stdin.
site() {
  rm -rf "$work/site" && git init -q "$work/site"
  printf -- '- name: other\n  version: v1\n\n- name: spin\n  kind: git\n  version: %s\n  pin: 0a\n' "$1" >"$work/site/versions.yaml"
}
page() {
  mkdir -p "$(dirname "$work/site/src/content/docs/$1")"
  cat >"$work/site/src/content/docs/$1"
  git -C "$work/site" add -A
}
run() { out=$("$script" "$@" 2>&1); status=$?; }

failed=0
is() { # <what must hold> <command...>
  local what=$1; shift
  if "$@"; then printf 'ok    %s\n' "$what"; return; fi
  failed=1
  printf 'FAIL  %s\n      exit %s\n' "$what" "$status"
  sed 's/^/      | /' <<<"$out"
}
says() { grep -qE -- "$1" <<<"$out"; }
silent() { ! says "$1"; }
exits() { [ "$status" -eq "$1" ]; }

release v20261230.04
spin_of "$work/bin/spin" v20261230.02 # the one installed: another release
good=$FAKE_RELEASES/v20261230.04/spin-linux-amd64

# --- the pages ---
site v20261230.04
page use/a.md <<<'Run `spin workspace create demo`, then `spin ssh demo`. See `spin admin --help`.'
page reference/cli/x.md <<<'The generated page says `spin nothing-here`.'
run "$work/site" "$good"
is "commands the release has are not reported, nor a flag after one, nor the generated pages" silent MISSING
is "nothing missing is exit 0" exits 0

page use/b.md <<<'Stop it with `spin workspace halt demo`.'
run "$work/site" "$good"
is "a command the release lacks is reported, with where the page says it" says '^MISSING: spin workspace halt .*use/b\.md:1'
is "a missing command is exit 1" exits 1

site v20261230.04
page use/a.md <<<'Run `spin ssh demo`.'
echo 'New: `spin teleport`.' >"$work/site/src/content/docs/use/new.md"
run "$work/site" "$good"
is "a page not added to git yet is checked" says '^MISSING: spin teleport .*use/new\.md:1'

# --- the binary ---
site v20261230.04
page use/a.md <<<'Run `spin ssh demo`.'
run "$work/site" "$work/bin/spin"
is "a binary of another release is refused, with both releases named" says 'v20261230\.02.*v20261230\.04'
is "a binary of another release is exit 2" exits 2

run "$work/site"
is "with no binary it takes the release the site documents, not the one installed" says '^spin: .*website-docs-sync/v20261230\.04/spin'
is "with no binary the check runs" exits 0
is "the CLI never runs with the home of whoever runs this" \
  bash -c '[ -s "$1" ] && ! grep -v "^$2/" "$1"' _ "$FAKE_HOMES" "$XDG_CACHE_HOME"
rm -rf "$FAKE_RELEASES/v20261230.04"
run "$work/site"
is "the binary taken once is used again" exits 0

release v20261230.05
sed -i 's/^./x/' "$FAKE_RELEASES/v20261230.05/checksums.txt"
site v20261230.05
page use/a.md <<<'Run `spin ssh demo`.'
run "$work/site"
is "a download that is not what the release's checksums say is refused" says checksum
is "a refused download is exit 2" exits 2
run "$work/site"
is "a refused download is not left to be used by the next run" exits 2

site v20261230.09
page use/a.md <<<'Run `spin ssh demo`.'
run "$work/site"
is "a release that cannot be downloaded is exit 2" exits 2

# --- the wrong folder ---
site v20261230.04
page use/a.md <<<'No command here.'
run "$work/site"
is "a site with no command quoted is an error with a message, not a pass" says 'no `spin \.\.\.` command'
is "a site with no command quoted is exit 2" exits 2
run "$work/bin"
is "a folder that is not the site is refused by name" says 'pins no spin'
is "a folder that is not the site is exit 2" exits 2
run --help
is "--help prints the usage" says '^usage: inline_commands\.sh'
is "--help is exit 0" exits 0

exit $failed
