---
name: test-performance
description: "Find why tests are slow or run out of memory, fix it, and prove the gain with every test kept. Use when a suite, file or test takes too long or its workers exhaust memory, or to profile tests, run them in parallel, or make them share processes and servers. Not for the layout of CI jobs or which tests CI runs (gha-optimize), nor for whether a test is worth keeping (test-audit)."
---

# Test Performance

A test command measures more than the tests: the build, the start of the runner, and results kept
from an earlier run. Get a number that is the tests' own, then change them. Paths below are
relative to this file's folder.

## 1. Measure

First read the page of the runner: how to run the tests without their build, what is cached, which
flags are really serial.

| Runner | Read |
|---|---|
| `go test` | [references/go.md](references/go.md) |
| pytest | [references/pytest.md](references/pytest.md) |
| Vitest, Jest | [references/vitest-jest.md](references/vitest-jest.md) |
| Cargo | [references/cargo.md](references/cargo.md) |

For another runner, find those same answers in its documentation before you believe a number.

1. **Rank once.** Run the whole suite with its per-test report. Then work on the smallest command
   that holds the slow part, and measure the whole suite again only at the end.
2. **Measure with the helper**, called by its absolute path from the folder the tests need:

   ```bash
   export TMPDIR=<a folder on disk>                    # files in a /tmp that is memory count as memory
   scripts/measure.py '<command>'                      # what it costs now
   scripts/measure.py '<old command>' '<new command>'  # what a change did, the two in turn
   ```

   It runs a command once without counting it, then five times, and prints median and range. It
   stops when a result came from a cache, when no test ran, or when a run lost tests. For a cache it
   does not know (Nx, Turborepo, Gradle, Bazel), pass that tool's marker with `--refuse`.
3. **Five runs a side make a number.** The helper reports a change only when runs of equal cost
   would split that way less than one time in a hundred, and fewer than five cannot show that. After
   `no measurable difference`, raise `-n` to 10 once if the gain matters, then accept the answer.
4. **Memory is two questions.** `largest process` is what one worker needs. `all processes at once`
   is what the machine must hold, and it grows with every worker. `/usr/bin/time` answers only the
   first: for three processes of 200 MiB it says 209, and the helper says 612. The file cache has a
   line of its own because the kernel takes it back when memory is short.

Memory needs Linux, and all processes at once needs systemd. In a container without it, run the test
command alone in a fresh container and read `/sys/fs/cgroup/memory.peak` as its last step; that
includes the file cache. Containers and services that tests start through a daemon are in none of
these numbers: measure them apart.

## 2. Find what limits it

| Reading | Meaning | Look at |
|---|---|---|
| CPU far below wall | the tests wait: sleeps, polling, timeouts, a server that starts | setup time and the slowest tests; a CPU profile does not show waiting |
| CPU about equal to wall, many cores | one thing at a time | serial tests, one file that holds most of the time |
| CPU near wall × cores | the machine is full, more workers will not help | a CPU profile |
| wall far above the sum of the tests | build, imports, start of the runner | import timing |
| memory at once grows with the workers | each one loads its own copy | imports, then the number of workers |

Memory that grows is a leak only when a heap snapshot shows what holds it.

## 3. Fix, cheapest first

1. **Do not do it.** A fake clock, or a wait on the condition, instead of a sleep. A narrow import
   instead of the whole application. No setup for a test that does not use it.
2. **Do it once.** Share the server, the database or the container, and reset its state.
3. **Do it at the same time.** Parallel tests and workers, each with its own port, folder and
   database. Split the file that keeps one worker busy while the others are idle.
4. **Do it cheaper**, from a CPU profile.

The tests check afterwards everything they checked before. Do not skip a test, loosen an assertion,
mock what the test was there to exercise, switch off authentication or validation, or give
production code a switch that only tests use. Slow is no reason to delete a test; a redundant one
goes through the proof in `test-audit`.

**Sharing a process, a worker or a server** saves the start and gives up isolation. Turn it on for
one file or suite at a time, never for all:

- before the change, run the suite in random order three times. If it fails, fix that first;
- reset the state for each test and close what is shared at the end. No test leaves behind a fake
  timer, a mock, an environment variable or a changed global;
- after it, the suite passes in random order three times and each test you touched passes alone;
- look at memory. Three Vitest files in one worker without isolation took 25% less wall time and
  45% less CPU, and held 42% more.

## 4. Prove it, and stop

- One change at a time, old against new. Keep it if the number you wanted moved and the tests are
  the same by name, not only by count. Otherwise take it back whole.
- Then run the whole suite as CI runs it.
- Stop at the user's target. Without one, stop when no single cause holds a tenth of the time. When
  two changes in a row do nothing, the limit you assumed is wrong: go back to step 2.
- Where the repository has a time limit for a test or a suite, lower it to hold the gain.

**Report:** the helper's table with both commands and commits; what limited it and what limits it
now; the names compared and the runs in random order; what was not measured.
