# Run fewer tests

Read this when tests are most of the chain or of the cost. If no test step is on the chain that ends last,
selection saves minutes and leaves the wait as it is: say so.

## 1. Spend in this order

Each row is cheaper and safer than the next. Measure one before you propose the one below it.

| What | How to measure it |
|---|---|
| Results the runner can reuse | Go: the share of `ok ... (cached)` lines. Go keys a result on the size and modification time of the files a test opens, and a checkout writes new times, so a restored `GOCACHE` can still run everything again |
| The same test in two lanes | `test_signals.py` (section 5) |
| Classes of change: only documents, one stack of a monorepo | `selection_estimate.py` |
| Selection by the build tool's graph | `selection_estimate.py`, or the tool's own list (section 3) |
| Selection by the coverage of each test, or by a model | Only a shadow period (section 4), after the graph fell short. For a service, ask what code leaves the runner |

## 2. Estimate before you build

```bash
cd <repository> && python3 <skill>/scripts/selection_estimate.py -n 150 --go-tags <the lane's tags> \
  --go-closure e2e=./cmd/server,./cmd/worker
```

It sorts the merged pull requests by what they would have run, and anything it does not understand runs
everything. A lane that runs a built binary depends on everything in that binary: name it with
`--go-closure`. Pass `--other-stack web` only after you check that nothing outside reads that folder, and
`--full-trigger` for an input it does not know. A document that a site, an embed or a test reads is code.

Expect less than you hope. On [cli/cli](https://github.com/cli/cli) (the last 150 merged pull requests on
2026-12-30), 93 touched a file that must run everything, 43 of them `go.mod`, and 143 reached the
closure of `./cmd/gh`. The median pull request selects every test. With numbers like these, report that
selection is not the lever, and stop.

## 3. The mechanisms

Prefer the graph of the build tool. A map of paths written by hand is wrong as soon as the code moves.

| Stack | Select | List without running |
|---|---|---|
| Vitest | `vitest run --changed <base>` | `vitest list --changed <base> --filesOnly` |
| Jest | `jest --changedSince=<base>`. `--onlyChanged` reads uncommitted files, so in CI it selects nothing | add `--listTests` |
| Nx | `nx affected -t test --base=<base> --head=HEAD` | `nx show projects --affected` |
| Turborepo | `turbo run test --affected` | add `--dry=json` |
| Go | the test binaries that reach a changed package, from `go list -test -deps -json ./...` | `selection_estimate.py` |
| Bazel, Pants | `bazel-diff` or `rdeps`; `--changed-since --changed-dependents=transitive` | the same query |
| pytest | `pytest --testmon`, by coverage, with a `.testmondata` that has seen the code | shadow period |

- No graph sees a test that reads another package's file or runs a built binary. In Vitest, name those
  files in `forceRerunTriggers`.
- `go test` with an empty list of packages tests the current folder and passes. An empty or failed list
  must run everything.
- Filter by `git diff --name-only <base>...HEAD`, with three dots.

## 4. What must stay true

**Everything runs when any of these changes**: lockfiles and manifests; `.github/**` and each script that
decides what CI runs (a selector that skips its own change cannot catch its own mistake); the
configuration of the test runner, compiler or image; shared fixtures and snapshots; migrations, schemas
and generated code; anything the selector does not understand.

- **It fails open.** An error, or a list cut at its limit, runs everything. The compare API returns 300
  files at most, and `gh pr list --json files` 100.
- **A full run decides what lands**: in the merge queue, or on every push to the default branch with an
  alert that somebody reads. Add a schedule for the slow tests.
- **A partial run proves only what it ran.** Anything that reads "this commit passed" (a release, a later
  lane) must know which lanes ran.
- The required check still reports (`fail-fast.md`, sections 5 and 6), and a person can ask for a full run.

**Shadow period.** For one or two weeks run everything, compute the selection beside it, and keep the
list as an artifact. A miss is a test that failed for a real reason and was not on the list. Report the
real failures caught over all real failures, the share of tests selected, and the cause of each miss. Each
miss is a missing edge: add it. Go on measuring after the switch, because the code goes on changing.

## 5. What CI knows about the tests

```bash
python3 <skill>/scripts/collect_test_logs.py -R owner/repo -w ci.yml -n 10 -J '<test jobs>'
python3 <skill>/scripts/test_signals.py <folder>
```

It reads `go test -v` and `-json` in the logs, and JUnit XML from artifacts (`-a <glob>`, as narrow as
possible: the reports of one large run unpack to gigabytes). If a lane has none of them, to write JUnit
XML is the first proposal.

| Signal | What to do |
|---|---|
| The same test in two lanes | Ask whether the copies differ on purpose (`-race`, `-short`, tags, another database). If not, narrow one lane. That deletes no test |
| A few tests hold half the time | Name them and hand them over: this is work on the tests, not on CI |
| Failed and passed on one commit | A flake: `levers.md` |
| One package, or one generated file, makes most pull requests run everything | Split what changes from what everybody imports. The owners decide |

A test that is slow or never failed is not worthless for that: a guard fails only when somebody breaks
what it guards. These signals say what to read first. To judge or delete tests is another job, for the
`test-audit` skill if it is installed.
