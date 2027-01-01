#!/usr/bin/env bash
# Validates the cross-host package structure without changing user settings.
set -euo pipefail

root=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)
market="$root/.claude-plugin/marketplace.json"
schema=https://agent-plugins.org/schemas/1.0.0/plugin.schema.json

jq -e '.name == "spin-stack"' "$market" >/dev/null
# The catalog and the folders name the same plugins.
diff <(jq -r '.plugins[].name' "$market" | sort) <(ls "$root/plugins" | sort)

# The front matter of a skill: no version, which plugin.json holds, and a description that fits a
# listing, on one line.
front_matter() {
  awk 'NR > 1 && $0 == "---" { exit } NR > 1' "$1" >"$scratch/front"
  ! grep -nE '^[[:space:]]*version:' "$scratch/front" || { echo "$1: the version lives in plugin.json only" >&2; return 1; }
  local description
  description=$(sed -nE 's/^description: *"?(.*[^"])"?$/\1/p' "$scratch/front")
  [ -n "$description" ] && [[ $description != [\>\|]* ]] && [ "${#description}" -le 400 ] ||
    { echo "$1: the description is one line of at most 400 characters, and this one has ${#description}" >&2; return 1; }
}

# refuse WHY ARGS...: fail, with the lines, if rg finds ARGS. A bare `! rg` would not stop the script.
refuse() {
  local why=$1
  shift
  if rg -n "$@"; then
    echo "validate: the lines above: $why" >&2
    exit 1
  fi
}

scratch=$(mktemp -d "${XDG_CACHE_HOME:-$HOME/.cache}/spin-stack-validate.XXXXXX")
trap 'rm -rf "$scratch"' EXIT

for plugin in $(jq -r '.plugins[].name' "$market"); do
  dir="$root/plugins/$plugin"
  # One manifest for both hosts. A second one drifts from the first.
  test ! -e "$dir/.claude-plugin"
  jq -e --arg name "$plugin" --arg schema "$schema" '.name == $name and ."$schema" == $schema and (.version | test("^[0-9]+\\.[0-9]+\\.[0-9]+$"))' "$dir/plugin.json" >/dev/null
  jq -e --arg name "$plugin" --slurpfile manifest "$dir/plugin.json" \
    'any(.plugins[]; .name == $name and .source == ("./plugins/" + $name) and .description == $manifest[0].description)' "$market" >/dev/null
  for skill in "$dir"/skills/*/SKILL.md; do
    grep -qx "name: $(basename "$(dirname "$skill")")" "$skill"
    awk 'NR == 1 { ok = ($0 == "---") } NR > 1 && NR < 20 && $0 == "---" { end = 1 } END { exit !(ok && end) }' "$skill"
    front_matter "$skill"
  done
  # An agent is named as its file, and the files of the plugin it sends its reader to exist.
  for agent in "$dir"/agents/*.md; do
    [ -e "$agent" ] || continue
    grep -qx "name: $(basename "$agent" .md)" "$agent"
    front_matter "$agent"
    while IFS= read -r path; do
      test -f "$dir/$path" || { echo "$agent: no such file: $path" >&2; exit 1; }
    done < <(sed -nE 's/.*\$\{CLAUDE_PLUGIN_ROOT\}\/([^`]+)`.*/\1/p' "$agent")
  done
done

# Every script parses, whichever plugin it belongs to.
while IFS= read -r script; do
  case $script in
    *.sh) bash -n "$script" ;;
    *.py) python3 -B -c 'import ast, sys; ast.parse(open(sys.argv[1]).read())' "$script" ;;
    *.mjs) node --check "$script" ;;
  esac
done < <(find "$root/plugins" -type f \( -name '*.sh' -o -name '*.py' -o -name '*.mjs' \))

ui="$root/plugins/ui-hill-climb/skills/ui-hill-climb"
jq -e '.properties.scores and .properties.pairs' "$ui/references/review.schema.json" >/dev/null

# Nothing writes to /tmp, which is memory on many machines: no path under it, no fallback to it, and
# no mktemp without a folder. capataz is left out: its guard has to name what it refuses.
refuse 'writes to /tmp' '(^|[^A-Za-z0-9_.~/-])/tmp/[A-Za-z0-9_$]|:-/tmp\b|mktemp( -[a-z]+)* *($|[^" -])' "$root/plugins" --glob '!capataz/**'

# Every test beside a script runs, offline, whichever plugin it belongs to.
while IFS= read -r t; do
  case $t in
    *_test.sh) bash "$t" ;;
    *_test.py) (cd "$(dirname "$t")" && python3 -B -m unittest -q "$(basename "$t" .py)") ;;
    *.test.mjs) node --test "$t" ;;
  esac >"$scratch/test.log" 2>&1 || { cat "$scratch/test.log" >&2; echo "failed: $t" >&2; exit 1; }
done < <(find "$root/plugins" -type f \( -name '*_test.sh' -o -name '*_test.py' -o -name '*.test.mjs' \) | sort)
capataz="$root/plugins/capataz/skills/partieron"
sh -n "$capataz/scripts/capataz"
# Every file that capataz names exists, and it names every file it has. The commands of its program
# are held to the same rule by the program's own tests (task capataz:test).
diff <(rg -oNI '(playbooks|references)/[a-z_-]+\.md|scripts/capataz' "$capataz" --glob '*.md' | sort -u) \
  <(cd "$capataz" && find playbooks references scripts -type f ! -name capataz.sums | sort)
refuse 'quotes CLAUDE_PLUGIN_ROOT apart from its path' -F '"${CLAUDE_PLUGIN_ROOT}"/skills/' "$root/plugins" --glob 'SKILL.md'

if command -v claude >/dev/null; then
  claude plugin validate "$root" >/dev/null
  for plugin in "$root"/plugins/*; do
    claude plugin validate "$plugin" >/dev/null
  done
fi

printf 'Cross-host skill validation passed.\n'
