# Cargo

Run with cargo 1.100.1 in a Linux container, 2026-12-30, except the last section.

## The tests without the build

```bash
cargo test --no-run --message-format=json | jq -r '.executable // empty'
```

That builds and prints the test binaries. Measure one from its package's folder:
`measure.py '<binary>'`.

- `cargo test` compiles first and compiles the documentation tests again on every run, changed or
  not. `cargo test --lib --tests` leaves those out.
- `finished in` on each result line is that binary's own time, without the build.
- The binaries run one after another, and the tests of one binary as threads of one process. So
  the largest process is already the sum of its parallel tests.
- Serial is `cargo test -- --test-threads=1`.

## Same tests, any order

`<binary> --list` prints the names. `--shuffle` and `--report-time` need the nightly compiler; the
stable one refuses them, so stable `cargo test` has no time for each test.

## cargo-nextest (read in its documentation, not run)

It runs [each test in its own process](https://nexte.st/docs/design/how-it-works/) and
[prints the time of each](https://nexte.st/docs/running/). State that tests share in memory is
then built again for every test, and all processes at once is the number to watch.
