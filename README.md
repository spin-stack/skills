# spin-stack skills

A plugin marketplace for [Claude Code](https://code.claude.com/docs/en/skills) and
[Codex](https://learn.chatgpt.com/docs/build-skills): skills for CI, tests, code review and
writing. Every skill runs the same in both hosts, without MCP servers or host-specific tool names.

## Plugins

| Plugin | What it does |
|---|---|
| [gha-optimize](plugins/gha-optimize/skills/gha-optimize/SKILL.md) | Measures GitHub Actions workflows from real run history (`gh`), finds the critical path, wasted minutes and tests run twice, and proposes changes with before/after numbers. Draws a run as a Perfetto timeline. |
| [test-audit](plugins/test-audit/skills/test-audit/SKILL.md) | Judges whether tests earn their place, in a file, a package or a whole subsystem, and prunes the duplicated, the implementation-coupled and the ones that cannot fail. A test goes only after the code is broken and another test catches it. Adapted from [OpenClaw](plugins/test-audit/LICENSE) (MIT). |
| [test-performance](plugins/test-performance/skills/test-performance/SKILL.md) | Finds why tests are slow or heavy on memory and fixes it. Its helper measures the tests and not the build or a cached result, sums the memory of all processes at once, and calls a gain only what five runs a side can show. Covers `go test`, pytest, Vitest, Jest and Cargo. Adapted in part from [OpenClaw](plugins/test-performance/LICENSE) (MIT). |
| [gha-coverage-summary](plugins/gha-coverage-summary/skills/gha-coverage-summary/SKILL.md) | Adds a coverage Job Summary and a retained HTML artifact to an existing GitHub Actions test job (Go, Vitest, Jest), with no PR comments or external services. |
| [kiss-yagni-review](plugins/kiss-yagni-review/skills/kiss-yagni-review/SKILL.md) | Reviews a diff, some files or a package for unused code, idle layers, decisions written twice and hand-written code the standard library already has. Reports only findings checked against the code and the repository's own rules. Asked to delete or reduce, it makes the cuts on a branch, each one proven. It replaces `code-to-zero`, which is gone: uninstall that (`claude plugin uninstall code-to-zero@spin-stack`), install this, and ask it to reduce. |
| [capataz](plugins/capataz/skills/partieron/SKILL.md) | Runs a piece of work end to end as its owner: a playbook for each kind of task, briefs for the agents, proof on the real thing, landing the PRs, and status reports in plain words. Needs no other plugin. Opt-in. |
| [once-and-only-once](plugins/once-and-only-once/skills/once-and-only-once/SKILL.md) | A campaign of days or weeks over a whole repository: every decision written once, every behavior tested once, the bugs found fixed, the slow paths made faster, each finding with its evidence in a tracker. A security finding goes to the owner in private. Uses the skills above where they are installed. Opt-in. |
| [ui-hill-climb](plugins/ui-hill-climb/skills/ui-hill-climb/SKILL.md) | Makes the UI of an existing web app better in rounds: you pick the direction on a real screen, reviewers who do not know which version is new compare screenshots, and a round counts only when it wins by more than their measured noise. Long and costly; opt-in. |
| [d2-diagrams](plugins/d2-diagrams/skills/d2-diagrams/SKILL.md) | Puts D2 diagrams in a page or a repository so that they read well there: a pinned D2, the size of the text at the page's width, shared classes, and a look at the render before calling it done. Reads D2's own skill for the language. |

Two plugins only work inside a [spin-stack](https://github.com/spin-stack) checkout:

| Plugin | What it does |
|---|---|
| [versions-review](plugins/versions-review/skills/versions-review/SKILL.md) | Finds what every `versions.yaml` of the organization pins behind its upstream, and what two repositories pin differently, asks once about one table, and opens one PR per repository. |
| [website-docs-sync](plugins/website-docs-sync/skills/website-docs-sync/SKILL.md) | Brings the Spinbox documentation site up to a `spin` release: pins, reference, and the pages checked against that release's source and CLI. |

## Install

Claude Code:

```bash
claude plugin marketplace add spin-stack/skills
claude plugin install <plugin>@spin-stack      # e.g. gha-optimize@spin-stack
```

Codex:

```bash
codex plugin marketplace add spin-stack/skills
codex plugin add <plugin>@spin-stack
```

Inside a Claude Code session, `/plugin marketplace add spin-stack/skills` and `/plugin install
<plugin>@spin-stack` do the same.

## Use

Ask in plain words, and the skill whose description matches loads itself:

- "our CI takes 12 minutes per PR, find out why and how to cut it" (gha-optimize)
- "audit the tests in pkg/storage for low-value or duplicated coverage" (test-audit)
- "review the staged diff for overengineering" (kiss-yagni-review)
- "cut internal/scan down to what is needed" (kiss-yagni-review, which then edits)

Or invoke one by name: `/<plugin>:<plugin>` in Claude Code (`/gha-optimize:gha-optimize`),
`$<plugin>` in Codex (`$gha-optimize`). capataz's skill has a name of its own:
`/capataz:partieron`, `$partieron`. The opt-in skills (once-and-only-once, ui-hill-climb,
capataz) run only when invoked or asked for by name.

## Update

Claude Code:

```bash
claude plugin marketplace update spin-stack
claude plugin update <plugin>@spin-stack
```

Then restart Claude Code. Codex:

```bash
codex plugin marketplace upgrade spin-stack
codex plugin add <plugin>@spin-stack           # installs the refreshed version
```

## Requirements

Most skills use the target repository's own tools. The extras:

- **gha-optimize**: `gh` logged in with read access to the repository's Actions, and `python3`.
- **test-performance**: `python3`; Linux with systemd for the memory of all processes at once.
- **ui-hill-climb**: Node 20.11 or later, and Playwright in the target repository
  (`npm i -D playwright @axe-core/playwright`), the app running locally, and two reviewers or more:
  other model CLIs (`claude`, `codex`, `agy`) or agents of the host.
- **d2-diagrams**: `curl`; downloads a pinned, checksum-verified D2 for Linux or macOS.
- **capataz**: `gh` and `git`. Its tools are one program (`scripts/capataz <command>`) that the
  first call downloads from this repository's releases with `curl`, for Linux or macOS, and checks
  against the checksums in the plugin. Linux with a systemd user session for the memory limit in
  `capataz heavy`, which says so and runs the command without it elsewhere. In Claude Code the
  plugin adds one hook ([hooks.json](plugins/capataz/hooks/hooks.json)) that runs in every session
  while the plugin is enabled: where `/tmp` is memory it refuses the commands and the files that
  write there, and names the folder on disk to use. It does nothing where `/tmp` is on disk. Codex
  has no such hook, so there the skill's rule stands alone. To change the program
  (`cmd/capataz` and `internal/`, Go): `task capataz:test`, raise the version in its manifest, then
  `task capataz:sums` and commit the checksums.
- **versions-review**, **website-docs-sync**: Go, `git`, `gh` logged in with read access to the
  organization's repositories, and go-tools' [`task`](https://spin-stack.github.io/go-tools/start/).

## Layout

Each plugin is a directory under `plugins/`:

```
.claude-plugin/marketplace.json     the catalog, for Claude Code and Codex
plugins/<plugin>/
  plugin.json                       the manifest, for both hosts: bump "version" on every release
  skills/<skill>/                   named as the plugin, except skills/partieron/ in capataz
    SKILL.md                        the skill
    references/                     loaded when the skill needs them
    scripts/                        helpers the skill runs
```

The catalog repeats each plugin's description from its manifest, and `scripts/validate.sh` fails
when the two differ. It finds the plugins in the catalog and checks every script it finds, so a
new plugin needs no line there. It also holds every skill to four rules:

- The version is in `plugin.json` and nowhere else.
- The description is one line of at most 400 characters, and says when to load the skill and when not.
- Nothing writes to `/tmp`, which is memory on many machines. A script writes under
  `${XDG_CACHE_HOME:-$HOME/.cache}/<plugin>/`, and `mktemp` names its folder.
- A script that decides something has tests beside it, named `*_test.sh`, `*_test.py` or
  `*.test.mjs`. They run offline, and the validator runs every one it finds.

## Contributing

Run what CI runs before pushing:

```bash
task lint
```

That is `scripts/validate.sh` plus go-tools' workflow gates; it needs [Task](https://taskfile.dev),
Go, Node, `jq`, `python3` and `rg`. `claude plugin validate ./plugins/<plugin>` checks a single
plugin.

## License

[MIT](LICENSE). capataz adapts parts of pstack and cursor-team-kit, also MIT: its
[LICENSE](plugins/capataz/LICENSE) keeps their notices.
