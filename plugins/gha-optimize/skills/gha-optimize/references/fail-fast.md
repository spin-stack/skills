# Stop the run at the first failure

After the first red job a run costs minutes and teaches little. `gha_metrics.py` measures it: "After the
first failed job" has the time to the first failure, the minutes after it, and which job fails first.
Without those numbers a proposal here is a guess.

GitHub has no switch for this. These are layers, from cheap to invasive. Stop when the measured waste is
gone.

## 1. Order the steps in a job

What fails often and costs little goes first: format, lint, a compile of what changed. The full suite and
the image builds go last. A pipe in `run` hides a failure on its left side unless the step sets
`shell: bash`, which turns `pipefail` on.

## 2. Timeouts

The default is 360 minutes. Give every job two to three times its p90 (Jobs table), and a shorter
`timeout-minutes` to each step that uses the network. Look at them again when the suite grows.

## 3. Matrices

`strategy.fail-fast` is `true` by default and cancels the other legs when one fails. Turning it off in a
required matrix needs a written reason. To see the result of every platform is a reason for a matrix that
is not required. `max-parallel` limits how many legs run at once. It makes the wait longer and stops nothing.

## 4. Across jobs

`fail-fast` does not reach other jobs. There are two ways.

**A cheap gate before the shards**: they `need` a short job with the frequent failures.

```text
saved on a red run    ≈ share of red runs × minutes after the first failure
added to a green run  ≈ the gate's duration + the wait for one more runner
```

With 5% red runs, a gate of 90 seconds in front of three-minute shards is a loss. With 40% it is not.

**A cancel step**, when no short job predicts the failure:

```yaml
  test:
    permissions:
      contents: read
      actions: write # for the cancel, in this job only
    steps:
      - run: go test ./...
      - if: failure()
        run: gh run cancel "$GITHUB_RUN_ID" -R "$GITHUB_REPOSITORY"
        env:
          GH_TOKEN: ${{ github.token }}
```

Its price: `actions: write` in a job that runs the pull request's code, so ask first, and never use it
with `pull_request_target`. A pull request from a fork gets a read-only token, and there the cancel
fails. The run ends as `cancelled`. Never do it in a job that deploys or publishes.

## 5. The required job at the end

One required job that `needs` the others is easier to keep than a list of required checks. It must read
their results, because with `always()` it is green by itself:

```yaml
  gate:
    needs: [lint, test, build]
    if: always()
    runs-on: ubuntu-slim
    timeout-minutes: 5
    steps:
      - run: jq -e 'all(.[]; .result == "success")' <<<"$NEEDS"
        env:
          NEEDS: ${{ toJSON(needs) }}
```

- **`needs` goes through `env`, never into the script.** It holds every output of the jobs it needs, and
  an output made from a file name or a title is text that the author of a pull request chose. Written as
  `echo '${{ toJSON(needs) }}'`, a quote in that text ends the string and the rest runs as a command.
  actionlint does not report it, and zizmor only as information.
- **`always()`, not `!cancelled()`.** GitHub counts a skipped required check as success, so a gate that
  is skipped with its run unlocks the merge.
- `skipped` fails here, as it should: a job that did not run must not unlock the merge. When a job is
  skipped on purpose (section 6), accept it only if the output that skipped it says so:

```yaml
      - run: |
          jq -e --arg go "$GO" 'all(to_entries[];
            .value.result == "success"
            or (.key == "test" and .value.result == "skipped" and $go == "false"))' <<<"$NEEDS"
        env:
          NEEDS: ${{ toJSON(needs) }}
          GO: ${{ needs.changes.outputs.go }}
```

## 6. Skip what the change cannot affect

A workflow that `paths` or `branches` skips leaves its checks pending, and a required one blocks the
merge. So a required workflow has no such filters. A first short job says what changed, each costly job
has `if: needs.changes.outputs.<area> == 'true'`, and the gate of section 5 reports. What may be skipped,
and how to prove it, is in `test-selection.md`.

## 7. Superseded runs

A new push makes the previous run of a pull request useless. If the Runs table shows minutes after the
newer push:

```yaml
concurrency:
  group: ${{ github.workflow }}-${{ github.event_name == 'pull_request' && github.ref || github.run_id }}
  cancel-in-progress: true
```

Outside pull requests each run is a group of its own. With `github.ref` there, GitHub keeps one run
waiting and cancels the older ones even without `cancel-in-progress`, and commits on the default branch
lose their result. Never cancel a deploy or a release.
