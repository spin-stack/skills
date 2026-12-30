#!/usr/bin/env bash
# Validates the cross-host package structure without changing user settings.
set -euo pipefail

root=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)
market="$root/.claude-plugin/marketplace.json"
schema=https://agent-plugins.org/schemas/1.0.0/plugin.schema.json

jq -e '.name == "spin-stack"' "$market" >/dev/null
# The catalog and the folders name the same plugins.
diff <(jq -r '.plugins[].name' "$market" | sort) <(ls "$root/plugins" | sort)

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
python3 -B "$root/plugins/gha-optimize/skills/gha-optimize/scripts/selection_test.py" 2>&1 | tail -n 1 | grep -qx OK
capataz="$root/plugins/capataz/skills/partieron"
sh -n "$capataz/scripts/capataz"
# Every file that capataz names exists, and it names every file it has. The commands of its program
# are held to the same rule by the program's own tests (task capataz:test).
diff <(rg -oNI '(playbooks|references)/[a-z_-]+\.md|scripts/capataz' "$capataz" --glob '*.md' | sort -u) \
  <(cd "$capataz" && find playbooks references scripts -type f ! -name capataz.sums | sort)
! rg -F '"${CLAUDE_PLUGIN_ROOT}"/skills/' "$root/plugins" --glob 'SKILL.md'

if command -v claude >/dev/null; then
  claude plugin validate "$root" >/dev/null
  for plugin in "$root"/plugins/*; do
    claude plugin validate "$plugin" >/dev/null
  done
fi

printf 'Cross-host skill validation passed.\n'
