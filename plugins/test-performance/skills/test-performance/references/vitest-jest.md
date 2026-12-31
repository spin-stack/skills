# Vitest and Jest

Run with Vitest 5.1.2, Jest 30.5.2 and Node 22.24.0 on Linux, 2026-12-30.

## The tests without the start

- Both keep transformed files on disk between runs, so the first run is slower: 3.4 s and then
  2.6 s in Jest with nothing changed. For the cold number, clear it before each run
  (`vitest --clearCache`, `jest --no-cache`) and say that is what you measured.
- Serial is `vitest run --maxWorkers=1` or `jest --runInBand`.
- **Both print less when an agent runs them.** With `AI_AGENT` or `CLAUDECODE` set, passing tests
  and their heap sizes are missing. Ask for them: `vitest run --reporter=verbose`,
  `jest --reporters=default`.
- `--logHeapUsage` counts the JavaScript heap only. A Vitest worker that held a
  150 MiB buffer logged 8 MB and was a process of 217 MiB. For memory, trust the helper.

## Where it goes

- Rank: `vitest run --reporter=json --outputFile=run.json` or `jest --json --outputFile=run.json`.
  In Vitest the time of a file (`endTime - startTime`) leaves out its imports: a file that spent
  0.7 s importing and 1.1 s testing reads 1.1 s. Jest's includes them.
- Vitest's `Duration` line gives the share of `import`, `transform` and `tests`, added over all
  workers.
- Imports: `vitest run <file> --experimental.importDurations.print` gives the time of each module,
  its own and with what it loads.
- CPU: `vitest run <file> --execArgv=--cpu-prof --execArgv=--cpu-prof-dir=<folder>` profiles the
  worker, which is where the tests are. In Jest,
  `node --cpu-prof node_modules/jest/bin/jest.js --runInBand <file>`.

## Sharing

- Vitest loads every module again for each test file. `--no-isolate` loads them once for each
  worker. To do it for some files only, give them a
  [project](https://vitest.dev/guide/improving-performance) of their own with `isolate: false`
  (documentation, not run).
- `vitest doctor <filter>` runs the suite with other pools and without isolation and says which is
  faster. It looks at time, not at memory or order, and its gain depends on the workers: over three
  files it advised against `--no-isolate` with three workers, and with one worker that saved 25%.

## Same tests, any order

`vitest list --json=names.json` prints the names. `vitest run --sequence.shuffle` shuffles files and
tests. `jest --randomize` shuffles only inside a file, so it does not find one file that needs
another.
