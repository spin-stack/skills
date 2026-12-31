---
name: gha-coverage-summary
description: Add test coverage to an existing GitHub Actions test job, for Go, Vitest or Jest. It writes the totals in the Job Summary and keeps the HTML report as an artifact for 7 days, with a minimum (floor) only when asked. Not for Codecov or another external service, for coverage in pull request comments, or for making CI faster.
---

# Coverage in the Job Summary

The result stays inside GitHub Actions: totals in the summary of the job that runs the tests, and the
HTML report as an artifact. Extend that job. Do not add a second one that runs the tests again.

## Limits

- No external service, token, pull request comment or `pull-requests: write`.
- An upload to Codecov or similar that is already there stays, and the report mentions it. If the user
  asks to remove it, remove its configuration file and ignore entries too, and name the secret and the
  app that the user must delete in the settings.
- The tests keep their flags (`-race`, `-coverpkg`, `-short`, tags), matrix, paths and permissions.
- No floor unless the user asks for one, and never a number that you chose.
- **GitHub shows coverage on the pull request itself only with
  [Code Quality](https://github.blog/changelog/2026-07-20-github-code-quality-is-now-generally-available/)**,
  a paid product for Team and Enterprise Cloud. It takes a Cobertura file through
  `actions/upload-code-coverage`, with `code-quality: write`, and a ruleset can enforce a threshold. When
  the user wants that, or has it already, say that it exists. Do not turn it on.

## Before you edit

1. Read what the repository says about its CI (`AGENTS.md`, `CLAUDE.md`, `CONTRIBUTING.md`, comments in
   the workflow). It wins over this file.
2. Find the command that runs the tests. When the workflow calls `task test`, `make test` or a package
   script, the coverage flags go in that target. If the target must stay fast for local use, add one
   beside it (`test:ci`) that CI calls.
3. Look for coverage that is already there: a `-coverprofile`, a total in the summary, a threshold. Build
   on it, and keep its file names.
4. **If no workflow runs the tests, stop and ask.** A first test workflow is another decision.

Pin actions as the repository does. For a pin by commit:

```bash
gh api repos/actions/upload-artifact/releases/latest --jq .tag_name
gh api repos/actions/upload-artifact/commits/<tag> --jq .sha
```

Add the files that the job writes to `.gitignore`: `coverage.out`, `coverage.func`, `coverage-go.html`,
`coverage/`. A local run writes them too.

## Matrix and shards

An artifact name can be used once in a run. The second leg that uploads the same name fails, and a green
test job turns red. What to do depends on why there are several legs:

- **The same tests on several systems or versions**: report from one Linux leg. Add
  `&& matrix.os == 'ubuntu-latest'`, or the key it has, to the `if` of both steps.
- **Different code in each leg**, such as one module: put the matrix value in the heading, in the file
  name and in the artifact name. A name cannot contain `/` or `:`. For such values use
  `${{ strategy.job-index }}`.
- **Shards of one suite**: the total of a shard is false for the repository. Each shard uploads its raw
  profile, and one job that needs all of them merges and reports. Leave `!cancelled()` out of that job:
  with a shard missing, its total would be false too.

How to merge:

- **Go**, when the shards wrote `-covermode=atomic`:

  ```bash
  { echo 'mode: atomic'; cat profiles/*/coverage.out | grep -v '^mode:'; } > coverage.out
  ```

- **Vitest**: the shards run with `--coverage --reporter=blob`, and the last job runs
  `vitest --merge-reports --coverage`. Vitest prints the folder it writes. That folder is hidden, so its
  upload needs `include-hidden-files: true`.
- **Jest**: the shards add `--coverageReporters=json`, which writes `coverage-final.json`. Collect them in
  one folder under different names, then run `nyc merge <folder> <out>/coverage.json` and
  `nyc report -t <out> --reporter=json-summary --reporter=html`.

## Go

Add `-covermode=atomic -coverprofile=coverage.out` to the test command. Then, after the tests:

```yaml
- name: Go coverage summary
  if: ${{ !cancelled() }}
  env:
    STATUS: ${{ job.status }}
  run: |
    {
      echo "## Go coverage"
      echo
      if ! grep -qsv '^mode:' coverage.out; then
        echo "Nothing was measured: coverage.out is missing or empty."
        exit 0
      fi
      [ "$STATUS" = success ] || printf 'The job failed, so the total may leave code out.\n\n'
      go tool cover -func=coverage.out > coverage.func
      echo "**$(awk '/^total:/ {print $3}' coverage.func)** of statements"
      # GitHub drops the whole summary of a step above 1 MiB, with the total in it.
      if [ "$(wc -c < coverage.func)" -le 900000 ]; then
        printf '\n<details><summary>By function</summary>\n\n```\n'
        cat coverage.func
        printf '```\n\n</details>\n'
      fi
    } >> "$GITHUB_STEP_SUMMARY"
    go tool cover -html=coverage.out -o coverage-go.html

- name: Upload Go coverage
  if: ${{ !cancelled() }}
  uses: actions/upload-artifact@<pin>
  with:
    path: coverage-go.html
    archive: false # the browser opens it without a zip, and the artifact takes the name of the file
    retention-days: 7
    if-no-files-found: ignore
```

- `archive: false` needs `upload-artifact` 7. With an older major (GitHub Enterprise Server stays at 3),
  write `name: coverage-go` in its place.
- A module that is not at the root needs `working-directory` in the summary step, and its folder in
  `path`: `working-directory` does not apply to a `uses` step.
- Keep the `^total:`. Without it, a function with "total" in its name gives the number.

## Vitest and Jest

Both write `coverage/coverage-summary.json` with the reporter `json-summary`, and `coverage/index.html`
with `html`. (`coverage/lcov-report/` comes only from `lcov`.)

- **Vitest** needs `@vitest/coverage-v8` or `@vitest/coverage-istanbul` at the version of `vitest`, with
  the lockfile committed. In its configuration:

  ```ts
  coverage: {
    provider: "v8",
    reporter: ["text", "json-summary", "html"],
    reportOnFailure: true, // without it, a red suite writes no report
  }
  ```

  Then `vitest run --coverage`.
- **Jest**: `--coverage --coverageReporters=text --coverageReporters=json-summary --coverageReporters=html`.
- **Neither counts a file that no test loads**, so the total looks better than it is. To count them, set
  `coverage.include` in Vitest and `collectCoverageFrom` in Jest. The number drops, so say which one you
  report.

```yaml
- name: JavaScript coverage summary
  if: ${{ !cancelled() }}
  working-directory: web # the folder of the package
  env:
    STATUS: ${{ job.status }}
  run: |
    node - <<'NODE' >> "$GITHUB_STEP_SUMMARY"
    const { existsSync } = require('node:fs');
    const file = './coverage/coverage-summary.json';
    const total = existsSync(file) && require(file).total;
    console.log('## JavaScript coverage\n');
    if (!total || !total.lines.total) {
      console.log(`Nothing was measured: ${file} is missing, or no test loaded a source file.`);
      process.exit(0);
    }
    if (process.env.STATUS !== 'success') console.log('The job failed, so the total may leave code out.\n');
    console.log('| Metric | Covered | Total | % |\n|---|---:|---:|---:|');
    for (const key of ['lines', 'statements', 'functions', 'branches']) {
      const { covered, total: all, pct } = total[key];
      console.log(`| ${key} | ${covered} | ${all} | ${all ? pct : 'n/a'} |`);
    }
    NODE

- name: Upload JavaScript coverage
  if: ${{ !cancelled() }}
  uses: actions/upload-artifact@<pin>
  with:
    name: coverage-web
    path: web/coverage
    retention-days: 7
    if-no-files-found: ignore
```

## Floor

Only when the user asks.

1. **Measure what CI will see**, in a fresh clone under `~/.cache/gha-coverage-summary`, and delete the
   clone afterwards. A working checkout has build outputs and downloaded tools, so tests that CI skips
   run there and the total is higher.
2. **Offer numbers below that total**, such as 3 points less, and let the user choose. A floor equal to
   the total fails on the first small drop.
3. **Put it in the target that CI calls**, so that it fails the same way on a laptop, and never in the
   summary step. Vitest: `coverage.thresholds: { statements: N }`. Jest:
   `coverageThreshold: { global: { statements: N } }`. Go, after `go test`:

   ```bash
   go tool cover -func=coverage.out | awk -v floor=N '
     /^total:/ { seen = 1; got = $3 + 0; printf "coverage %s%%, floor %s%%\n", got, floor }
     END { exit (!seen || got < floor) }'
   ```

4. **Prove that it fails**: put the floor above the total, run the target and see it fail. Then restore
   the number and see it pass.
5. Beside the number, write the rule: raise it when coverage stays higher, and never lower it to let a
   change in.

## Check

- Run the changed target. The profile or the JSON exists, and the HTML opens.
- Run the script of the summary step by hand with `GITHUB_STEP_SUMMARY` set to a file, once with the
  coverage file and once without it.
- Run `actionlint` on the workflow (`go run github.com/rhysd/actionlint/cmd/actionlint@latest <file>` when
  it is not installed). An unknown label of a self-hosted runner is not your error: tell the user, and hide
  it with `-ignore 'label "<prefix>'` to see the rest.

## Report

Say which files changed, the totals measured here, and where to look: the run, the job's **Summary**, and
**Artifacts**. Say what you left as it was and why, and that the workflow has not run on GitHub until
somebody pushes it.
