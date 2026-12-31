# go test

Run with go 1.27.4 on Linux, 2026-12-30.

## The tests without the build and the cache

```bash
go test -c -o "$OUT/old.test" ./pkg/foo        # with the suite's own -race, -tags and -cover
cd pkg/foo && measure.py "$OUT/old.test -test.v"
```

Run the binary from the package's folder, because `testdata` is relative to it. Build the new side
to another file and give both. One package whose only test sleeps two seconds:

| Command | Wall | Largest process |
|---|---|---|
| `go test -v`, empty build cache | 49.6 s | 299 MiB, the toolchain |
| the same again | 0.25 s, `(cached)` | 32 MiB |
| `go test -count=1` | 2.8 s, it links every time | 145 MiB, the toolchain |
| the test binary | 2.0 s | 11 MiB |

`$OUT` is a folder on disk outside the repository.

- `-count=1` turns off the result cache. `-v`, `-run`, `-short` and `-parallel` do not.
- The seconds on the `ok` line are the binary's alone. The run of 49.6 s printed `2.013s`.
- `-p` is how many packages run at once and `-parallel` how many `t.Parallel` tests inside one.
  Two such tests of 2 s took 2.0 s with `-p 1` and 4.0 s with `-parallel 1`. Serial is both.

## The whole suite

```bash
go test -count=1 -json ./... > "$OUT/run.json"
jq -r 'select(.Elapsed > 0 and (.Action == "pass" or .Action == "fail"))
  | [.Elapsed, .Package, .Test // "(package)"] | @tsv' "$OUT/run.json" | sort -rn | head -30
```

- `measure.py 'go test -count=1 -v ./...'` includes the compiler and the linker. So does a CI
  machine, so that is the right number for "does it fit".
- Memory of each package's binary: `go test -count=1 -v -exec "/usr/bin/time -f '%M KB'" ./...`.
  Without `-v` the output of a package that passes is hidden.

## Where it goes

- CPU: `old.test -test.cpuprofile $OUT/cpu.out`, then `go tool pprof -top old.test $OUT/cpu.out`.
- Allocation: `old.test -test.memprofile $OUT/mem.out -test.memprofilerate 1`, then
  `go tool pprof -top -sample_index=alloc_space old.test $OUT/mem.out`.
- One profile for each run. With `-test.trace` in the same run, half of the allocation was the
  tracer's.
- Start of the packages: `GODEBUG=inittrace=1 old.test -test.run '^$'`.

## Same tests, any order

`old.test -test.list .` prints the names. `old.test -test.shuffle=on -test.count=3` runs them in
random order and prints the seed that repeats it. After adding `t.Parallel`, run the package with
`-race`.
