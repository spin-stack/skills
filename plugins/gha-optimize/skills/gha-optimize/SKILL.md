---
name: gha-optimize
description: Make GitHub Actions faster, cheaper and more reliable from measured run history. Use when CI is slow, costly or flaky, a run hangs, or to work on required checks, merge queues, shards, caches, runners, or tests selected by what changed, or to draw a run as a timeline. Not for making the tests themselves faster, adding coverage reports, or writing a first workflow.
---

# Faster GitHub Actions

Two numbers matter, and every change says which one it lowers:

- **Wait**: from the push until every required check is green.
- **Cost**: billed minutes per commit. Standard runners are free in public repositories, so only the
  wait counts there.

A job shortens the wait only if it is on the chain of jobs that ends last. Find that chain first. Do
not start from shards, caches or bigger runners.

`<skill>` below is the absolute path of this file's folder. Write it out in every command, because a
shell variable may not survive to the next one. The scripts need `python3` and a `gh` that is logged
in. They change nothing on GitHub, and write under `~/.cache/gha-optimize`, outside the repository.

## 1. Measure

```bash
python3 <skill>/scripts/collect_runs.py -R owner/repo -n 100         # its last line is a folder
python3 <skill>/scripts/gha_metrics.py <folder> --event pull_request
python3 <skill>/scripts/gha_metrics.py <folder> --event merge_group  # if the repository has a merge queue
python3 <skill>/scripts/ci_timeline.py <run-url>                     # one typical run, to look at
```

Read the output in this order:

1. **Required checks.** `none` means that nothing blocks a merge: ask which check people wait for.
   `unknown` means that GitHub refused the question. Report it, and do not guess.
2. **Wait per commit, and the chain that decided it.** This is the critical path. Everything off the
   chain is cost only.
3. **Jobs and Phases** of the jobs on the chain: is the time in the queue, setup, install, build or test?
4. **Failures and After the first failed job**: flakes, and minutes spent after the result was known.

Fewer than 20 green commits is a preliminary number: say so, or collect more with `-n`. Do not mix
events, or legs on different runners (`--legs` keeps them apart). A `not read` line goes in the report.

Then read the workflow files of the jobs that matter, with the actions and scripts they call. For each
job note `needs`, `timeout-minutes`, `fail-fast`, `concurrency` and `runs-on`, and how the repository
pins actions. The YAML says how CI should work, and the history says how it does.

Without `gh` or access, use a public repository's history, exported logs or a local timing. Label each
number measured or estimated, and name what is missing. Do not change anybody's authentication.

## 2. Find the lever

Start at the top: the order is from cheap and safe to costly. A lower row goes first when its numbers
are much larger.

| Signal | Lever | Read |
|---|---|---|
| Commits on which a job failed and passed; jobs that hang | Fix the flake or the hang | `references/levers.md` |
| Runner-minutes after the first failed job; no `timeout-minutes`; superseded runs with minutes | Stop the run earlier | `references/fail-fast.md` |
| A job on the chain uploads, reports or saves for more than a few seconds | Take it off the chain | `references/levers.md` |
| Checkout, install or restore is a large part of a job on the chain | Less setup | `references/levers.md` |
| Steps that download or wait run one after another | Parallel steps | `references/platform.md` |
| The full suite runs on every change; a test runs in two lanes | Run less | `references/test-selection.md` |
| Billed minutes far above runner-minutes | Fewer, longer jobs | `references/levers.md` |
| The slowest leg is far above the others | Balance, then shards | `references/levers.md` |
| A long queue, or a job that is limited by its processor | Another runner | `references/platform.md` |

- The repository runs ghatrace (`grep -rl ghatrace .github/workflows`): `references/ghatrace.md` shows
  what runs in sequence inside a step.
- Many repositories: `python3 <skill>/scripts/scan_repos.py <folder of checkouts>` gives a row for each.
  Then measure the ones that have tests, and rank them by wait and cost.
- The chain ends in a test step: stop at "this lane, this package, N seconds". To make the tests
  themselves faster, use the `test-performance` skill if it is installed, or else profile the slowest
  package with the test runner's own profiler.

A case study that the user brings is a hypothesis. Check its cause here before you adopt its cure.

## 3. Estimate, and know when to stop

A lever takes off the wait no more than it takes off its job, and no more than the gap to the next
longest chain. Estimate the wait, the minutes, and the work to review and maintain the change. When the best
lever left saves less than that work is worth, stop and say it: "the wait is N, the best lever saves M".

## 4. Propose

One format, in a few lines for a small change:

```markdown
### <title>: lowers the wait | the cost | both
Evidence: the numbers, how many runs, the event, and measured or estimated.
Change: the smallest diff or YAML.
Expected: wait p50 and p90, minutes per commit.
Risk: what can break, and what would show it.
Check: the comparison of section 6, or the measurement that is still missing.
```

Ask before a change that spends money (a larger runner, more cache storage), renames or removes a
required check, grants `actions: write`, or runs fewer tests than today. `gh` stays read-only: no
cancel, re-run, dispatch, merge, or change of settings, unless the user asks for that action.

## 5. Change

Only when asked, one hypothesis for each pull request, so that the result has one cause.

- Required checks keep their names and still report on every pull request. No assertion is relaxed.
- Every job has `timeout-minutes`, and so has every step that downloads.
- Text from outside (titles, branch and file names, outputs made from them) reaches a script through
  `env`, never through `${{ }}` inside `run`.
- Pin actions as the repository does. With a `.github/workflows/actions.lock`, run `gh actions-lock`
  after any change to a `uses:` and commit the result.
- Before you push, run `actionlint` on the changed files
  (`go run github.com/rhysd/actionlint/cmd/actionlint@latest <files>` when it is not installed), and
  `zizmor` where the repository uses it. For the syntax of 2026, see `references/platform.md`.

## 6. Compare

```bash
python3 <skill>/scripts/collect_runs.py -R owner/repo -e pull_request -n 200
python3 <skill>/scripts/gha_metrics.py <folder> --split-at <merge time, ISO 8601>
```

Claim an improvement with at least 20 green commits on each side and a difference larger than the
usual spread. The run of the pull request that makes the change proves nothing: its caches are cold.
Until then, report the change as made and the result as pending.

## Report

1. What hurts, in numbers, and the two or three levers that matter.
2. The baseline: runs, event, dates, required checks, wait, chain, minutes.
3. The proposals, in the order to do them.
4. What looks wrong and is right, and why.
5. What could not be read, and what is estimated.
