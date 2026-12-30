#!/usr/bin/env bash
# Render one .d2 file with a pinned, checksum-verified D2: the SVG to publish, a PNG of it to look
# at, and the size its smallest text will have where it is shown.
#
#   render.sh <in.d2> <out.svg> [--width PX] [--fonts DIR] [any flag of d2]
#   render.sh --bin      print the path of the pinned D2, for its other commands (fmt, layout, themes)
#
# --width PX   the width of the column that will show the SVG.
# --fonts DIR  the page's fonts: DIR/regular.ttf, and bold.ttf, semibold.ttf and italic.ttf if there.
#
# The layout engine is the file's own (vars.d2-config.layout-engine) unless --layout names one. D2 is
# kept in ${XDG_CACHE_HOME:-$HOME/.cache}/d2-diagrams, so only the first call needs the network.
set -euo pipefail

D2_VERSION=0.12.1
# From the release's SHA256SUMS. A case, not an associative array: macOS has bash 3.2.
sum_for() {
  case $1 in
    linux-amd64) echo a8f0d81ba6f9899ea077abdb50e8dde210de012c0f9234ae1d1aee15e6165bfe ;;
    linux-arm64) echo 015aaff15a5ca8ef44d16434584a4bff654d0919b9785770fbcd124fa27fcf83 ;;
    macos-amd64) echo 492cc3f312301f338583626b6e08196caf722220181ba2388d13c3416194bda4 ;;
    macos-arm64) echo 270f6e202b70d0e458bfedabc5dacf4a223d9863937684e6f01bf22816996a73 ;;
  esac
}
die() { echo "render.sh: $*" >&2; exit 2; }
usage() { sed -n '2,/^set /{/^#/s/^# \{0,1\}//p;}' "$0"; }

fetch() { # prints the path of the pinned D2
  local os arch dir tmp sum url
  case $(uname -s) in Linux) os=linux ;; Darwin) os=macos ;; *) die "no D2 for $(uname -s)" ;; esac
  case $(uname -m) in x86_64 | amd64) arch=amd64 ;; arm64 | aarch64) arch=arm64 ;; *) die "no D2 for $(uname -m)" ;; esac
  dir=${XDG_CACHE_HOME:-$HOME/.cache}/d2-diagrams/v$D2_VERSION-$os-$arch
  if [ ! -x "$dir/d2" ]; then
    url=https://github.com/d2lang/d2/releases/download/v$D2_VERSION/d2-v$D2_VERSION-$os-$arch.tar.gz
    mkdir -p "$dir"
    tmp=$(mktemp -d "$dir/fetch.XXXXXX")
    # shellcheck disable=SC2064 # the folder of now, not of when the shell ends
    trap "rm -rf '$tmp'" EXIT
    curl -fsSLo "$tmp/d2.tgz" "$url" || die "could not download $url"
    if command -v sha256sum >/dev/null; then sum=$(sha256sum "$tmp/d2.tgz"); else sum=$(shasum -a 256 "$tmp/d2.tgz"); fi
    [ "${sum%% *}" = "$(sum_for "$os-$arch")" ] || die "$url has checksum ${sum%% *}, not the pinned one: not used"
    tar -xzf "$tmp/d2.tgz" -C "$tmp" "d2-v$D2_VERSION/bin/d2"
    mv -f "$tmp/d2-v$D2_VERSION/bin/d2" "$dir/d2"
  fi
  echo "$dir/d2"
}

case ${1:-} in
  -h | --help) usage; exit 0 ;;
  --bin) fetch; exit 0 ;;
esac
[ $# -ge 2 ] || { usage >&2; exit 2; }
in=$1 out=$2 width=
shift 2
[ -f "$in" ] || die "no file $in"
case $out in *.svg) ;; *) die "the output ends in .svg: $out" ;; esac

flags=(--pad 24 --scale 1)
while [ $# -gt 0 ]; do
  case $1 in
    --width) width=${2:?--width needs the pixels of the column}; shift 2 ;;
    --fonts)
      fonts=${2:?--fonts needs a folder}; shift 2
      [ -f "$fonts/regular.ttf" ] || die "no $fonts/regular.ttf"
      export D2_FONT_REGULAR=$fonts/regular.ttf D2_FONT_ITALIC=$fonts/regular.ttf
      [ ! -f "$fonts/italic.ttf" ] || export D2_FONT_ITALIC=$fonts/italic.ttf
      [ ! -f "$fonts/bold.ttf" ] || export D2_FONT_BOLD=$fonts/bold.ttf
      [ ! -f "$fonts/semibold.ttf" ] || export D2_FONT_SEMIBOLD=$fonts/semibold.ttf
      ;;
    *) flags+=("$1"); shift ;;
  esac
done

d2=$(fetch)
"$d2" validate --warn unmatched-glob --warn overwritten-style "$in"
"$d2" "${flags[@]}" "$in" "$out"
# The PNG is twice the size, to read small text in it.
"$d2" "${flags[@]}" --scale 2 "$in" "${out%.svg}.png"

box=$(grep -oE 'viewBox="[^"]*"' "$out" | head -n 1 | tr -d '"')
smallest=$(grep -oE '<text[^>]*>' "$out" | grep -oE 'font-size[:=]"?[0-9.]+' | grep -oE '[0-9.]+' | sort -n | head -n 1 || true)
echo "$box" "${width:-0}" "${smallest:-0}" | awk '{
  printf "size: %d x %d", $3, $4
  if ($6 > 0) printf ", smallest text %g px", $6
  if ($5 > 0 && $6 > 0) printf ", shown at %.1f px in a column of %d", $6 * ($3 > $5 ? $5 / $3 : 1), $5
  print "" }'
echo "look at: ${out%.svg}.png"
