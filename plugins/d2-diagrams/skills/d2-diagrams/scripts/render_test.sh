#!/usr/bin/env bash
# Tests of render.sh. They need no network and no D2: curl and d2 are stand-ins.
#
#   bash render_test.sh [path of the render.sh to test]
set -uo pipefail

here=$(cd -- "$(dirname -- "$0")" && pwd)
script=${1:-$here/render.sh}
base=${XDG_CACHE_HOME:-$HOME/.cache}/d2-diagrams
mkdir -p "$base"
work=$(mktemp -d "$base/test.XXXXXX")
trap 'rm -rf "$work"' EXIT
failed=0
check() { # check <what must be true> <command...>
  local what=$1; shift
  if "$@" >/dev/null 2>&1; then echo "ok    $what"; else echo "FAIL  $what"; failed=1; fi
}
mkdir -p "$work/bin"
cat > "$work/bin/curl" <<'S'
#!/usr/bin/env bash
# Answers every download with an archive that is not D2's.
echo "$*" >> "$CALLS/curl"
while [ $# -gt 0 ]; do case $1 in -*o) echo "not the release" > "$2"; exit 0 ;; esac; shift; done
S
cat > "$work/d2" <<'S'
#!/usr/bin/env bash
# Records its arguments, one call a line, and writes what it is asked for.
printf '%s|' "$@" >> "$CALLS/d2"; echo "bold=${D2_FONT_BOLD:-}" >> "$CALLS/d2"
out=${!#}
case $out in
  *.svg) echo '<svg viewBox="0 0 1920 800"><text style="font-size:20px">a</text><text class="t" font-size="14">b</text></svg>' > "$out" ;;
  *.png) echo png > "$out" ;;
esac
S
chmod +x "$work/bin/curl" "$work/d2"
printf 'a -> b\n' > "$work/in.d2"

# run <cache> <arguments...>: a TMPDIR that does not exist makes any use of it fail.
run() {
  local cache=$1; shift
  mkdir -p "$cache"
  CALLS=$cache XDG_CACHE_HOME=$cache TMPDIR=$work/none PATH=$work/bin:$PATH \
    bash "$script" "$@" > "$cache/out" 2> "$cache/err"
}

# A download that is not the pinned release.
run "$work/bad" "$work/in.d2" "$work/bad.svg"
check "a wrong checksum fails" [ $? -ne 0 ]
check "it is said to be the checksum" grep -q checksum "$work/bad/err"
check "nothing of the download is kept" [ -z "$(find "$work/bad/d2-diagrams" -type f)" ]
check "nothing is rendered" [ ! -e "$work/bad.svg" ]

# With D2 already in the cache.
dir=$(find "$work/bad/d2-diagrams" -mindepth 1 -maxdepth 1 -type d -name 'v*' | head -n 1)
mkdir -p "$work/good/d2-diagrams/${dir##*/}" "$work/fonts"
cp "$work/d2" "$work/good/d2-diagrams/${dir##*/}/d2"
run "$work/good" "$work/in.d2" "$work/out.svg" --width 960 --layout elk --elk-padding '[top=40,left=24]'
check "a render exits 0" [ $? -eq 0 ]
check "the cached D2 is used without a download" [ ! -e "$work/good/curl" ]
check "the source is validated first" sh -c "head -n 1 '$work/good/d2' | grep -q '^validate|'"
check "D2's own flags reach it whole" grep -qF -- '--layout|elk|--elk-padding|[top=40,left=24]|' "$work/good/d2"
check "a PNG to look at is beside the SVG" [ -s "$work/out.png" ]
check "the size is said" grep -q '1920 x 800' "$work/good/out"
check "the smallest text is said as large as the column shows it" grep -q '14 px.* 7.0 px' "$work/good/out"

run "$work/good" "$work/in.d2" "$work/out.svg" --fonts "$work/fonts"
check "a folder without regular.ttf fails" [ $? -ne 0 ]
touch "$work/fonts/regular.ttf" "$work/fonts/bold.ttf"
run "$work/good" "$work/in.d2" "$work/out.svg" --fonts "$work/fonts"
check "the page's fonts reach D2" grep -q "bold=$work/fonts/bold.ttf" "$work/good/d2"

run "$work/good" "$work/in.d2" "$work/out.png"
check "an output that is not .svg fails" [ $? -ne 0 ]
run "$work/good" --bin
check "--bin prints the path of the pinned D2" [ -x "$(cat "$work/good/out")" ]
run "$work/good" --help
check "--help exits 0" [ $? -eq 0 ]

# The version is written in the script. The links in SKILL.md follow it.
pin=$(sed -n 's/^D2_VERSION=//p' "$script")
check "SKILL.md links to the pinned version and to no other" \
  [ "$(grep -oE 'v[0-9]+[.][0-9]+[.][0-9]+' "$here/../SKILL.md" | sort -u)" = "v$pin" ]

[ $failed = 0 ] && echo "PASS" || { echo "FAILED"; exit 1; }
