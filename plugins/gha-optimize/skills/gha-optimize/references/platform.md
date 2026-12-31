# What GitHub Actions offers

Checked on 2026-12-30. Prices, labels and versions change within weeks: open the linked page before you
quote one. GitHub Enterprise Server is behind GitHub.com.

## Parallel steps

[Reference](https://docs.github.com/en/actions/reference/workflows-and-actions/workflow-syntax#jobsjob_idstepsbackground).
Steps of one job can overlap, on the same runner and for the same bill.

```yaml
steps:
  - uses: actions/checkout@<pinned>
  - parallel: # each step runs in the background, and the group ends when all have ended
      - uses: actions/setup-go@<pinned>
        with: { go-version-file: go.mod }
      - run: docker pull postgres:17
  - id: db
    run: ./start-database.sh
    background: true
  - run: go test ./...
  - cancel: db
```

- `wait: <id>` and `wait-all:` block until background steps end. Outputs and environment of a background
  step exist only after its `wait`.
- A background step that fails turns the job red at its `wait`, or at the end of the job when there is
  none. Put the `wait` where the result is needed, and run the step that usually fails in the foreground.
- At most 10 run at once. `wait`, `wait-all` and `cancel` take no `if`. A composite action can be a
  background step and cannot contain one.
- It helps steps that download or wait. Two steps that compute share the cores and gain little.
- No two steps of a group write the same path or use the same port.
- A self-hosted runner needs [2.336.0](https://github.com/actions/runner/releases/tag/v2.336.0). The
  syntax came in 2.335.0, where a cancelled background step could still change the job's result.

**actionlint rejects this syntax.** Version 1.7.12, the latest, fails on all five keywords, and on
`cache-mode` and `concurrency.queue`. Support is an open pull request
([#694](https://github.com/rhysd/actionlint/pull/694)). Try the newest release on the file. If it still
fails and the repository's checks run it, the change includes this:

```yaml
# .github/actionlint.yaml
paths:
  .github/workflows/ci.yml:
    ignore: # until actionlint knows parallel steps
      - 'step must run script with "run" section or run action with "uses" section'
      - 'unexpected key "background" for step'
```

Say what it costs: actionlint does not look inside a `parallel` group, so an injection there goes unseen.
zizmor 1.34 does look, and calls its support experimental.

## Runners

[Labels and sizes](https://docs.github.com/en/actions/reference/runners/github-hosted-runners),
[prices](https://docs.github.com/en/billing/reference/actions-runner-pricing).

- `ubuntu-latest` has 4 cores and 16 GB in a public repository, and 2 cores and 8 GB in a private one.
- **`ubuntu-slim`**, 1 core, costs a third of that private runner. It is a container with a limit of 15
  minutes. It suits jobs that decide (what changed, the gate, labels), and not builds or Docker.
- **arm64** (`ubuntu-24.04-arm`) is a standard runner in public and private repositories. It costs 17%
  less than x64 at 2 cores and 36% less at 8. Every tool and image needs an arm64 build. Keep x64 where
  the product ships on x64 and the tests depend on it.
- **Larger runners** need GitHub Team or Enterprise Cloud, and cost money in public repositories too.
  Twice the cores cost about twice as much, so they pay only when the job becomes twice as fast.
- When the queue is long and the runners are your own, the fleet is full. That is a matter for its
  owners, and no change to the workflow fixes it.

## Which run can restore which cache

[Reference](https://docs.github.com/en/actions/reference/workflows-and-actions/dependency-caching).

- A run restores what its own branch, the base branch and the default branch saved. What a `pull_request`
  run saves, from a fork or not, only that pull request can restore. So a cache that only pull requests
  write is cold for each new one: let `push` on the default branch save it too.
- Events that run on the default branch for somebody outside (`pull_request_target`, `issue_comment`,
  `workflow_run`) restore and do not save. `cache-mode` (`read`, `write`, `write-only`, `none`) changes
  it. Never propose `write` there: a stranger's input could then poison the cache of trusted jobs.
- Above 10 GB in a repository, the entries used least recently go first. An admin can raise the limit
  for money. Show the hit rate that the limit costs before you propose it.

## Smaller things

- `concurrency.queue: max` keeps up to 100 runs waiting in order. It is for deploys, and is an error
  together with `cancel-in-progress: true`.
- `actions/upload-artifact` 7 with `archive: false` stores one file as it is. Use it for a file that is
  already compressed.
- **`.github/workflows/actions.lock`** ([docs](https://docs.github.com/en/actions/concepts/security/workflow-dependency-lockfiles))
  holds the commit of every action, written by the extension `github/gh-actions-lock`. In a repository
  that has it, write `uses:` with version tags, run `gh actions-lock` after a change and commit both.
  Calls to reusable workflows are not in it, and stay pinned by commit. To adopt it is a security change,
  so never mix it with one of these.
