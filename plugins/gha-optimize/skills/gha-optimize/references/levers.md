# Levers inside the workflow

Read the section that the signal points to.

## Flakes and hangs

A flake is a job that failed and passed on the same commit. `gha_metrics.py` counts those commits by
job, and `test_signals.py` by test (`test-selection.md`, section 5). A job that fails on different
commits is doing its work.

1. Read the attempt that failed: `gh run view <run> --attempt <n> --log-failed`.
2. Find the owner of the cause:
   - **Network** (registry, `apt`, `docker pull`, `git fetch`): `timeout-minutes` and a retry with a
     pause on that step only.
   - **Runner** (lost, disk full, killed for memory): the runner's size or its cleanup.
   - **Test**: fix it, or move it to a job that is not required, with an issue, an owner and a date.
3. Do not retry the whole job and do not add `continue-on-error`. Both hide the next real failure.

A job that hangs has no timeout: `fail-fast.md`, section 2.

## Work that decides nothing

Uploads, cache saves, reports and notifications do not change whether a merge is right. Judge them by
measured time. An upload of a few seconds, in the job that made the data, is fine where it is, and a
job of its own would cost more. A longer one can run in the background until the job ends
(`platform.md`), move to a job that nothing required needs, or move to `push` on the default branch.

## Checkout and setup

- `fetch-depth: 0` belongs only to a job that reads history, with `filter: blob:none` if it needs only
  the commits. A job that needs a part of a large repository takes `sparse-checkout`.
- To know what changed, `gh api repos/{owner}/{repo}/compare/{base}...{head}` needs no checkout. It
  returns 300 files at most.
- The same `apt install`, toolchain, migration or code generation in every shard goes into the image, or
  into one earlier job that hands over the result, if the handover is faster than the work.
- Install what the job needs, not the workspace: `pnpm --filter`, `turbo prune`, one build target.

## Caches

A cache saves `hit rate × rebuild − restore − save`. Below zero, remove it. The restore and save times
are in the Phases table. For the hit rate, collect the logs with `collect_test_logs.py` and count
`Cache restored from key` against `Cache is not found` or `Cache not found`.

A key made from a lockfile that changes every day misses every day. Cache what is stable (toolchain,
compiler output, image layers) and give the key a `restore-keys` prefix. Which runs can restore which
cache is in `platform.md`.

## Few long jobs, balanced shards

```text
wait    ≈ setup + slowest shard
minutes ≈ shards × setup + all the tests, and each job is rounded up to a minute
```

- **Balance first.** When the slowest leg is far above the median, one file or package usually holds it.
  Split it, or distribute by recorded duration and not by file count.
- **Then reduce setup.** While setup is longer than a shard's tests, another shard costs more minutes
  than it saves in the wait.
- **Then add shards**, with both numbers in the proposal.
- **Join the short jobs** that repeat the same setup (format, lint, type check). Parallel steps keep
  them side by side (`platform.md`). Keep apart the jobs with other permissions or secrets, and do not
  make a required check wait for one that was not on its chain.

## The tool is the cost

When a compiler, type checker, linter or bundler takes most of a job, look at the tool before the YAML:
its incremental mode, its cache, or a faster tool for the same work. Compare their results on this
repository, not only their times.

## Merge queue

Measure it apart (`--event merge_group`): it has its own chain. Work that runs in the pull request and
again in the queue can leave the pull request, because the queue decides what lands. Never move a check
out of the queue to make its number better.
