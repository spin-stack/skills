# Go: what the standard library already has

Only rows newer than Go 1.13, or with an edge that changes behavior. "Go" is the version that the
module's `go` directive needs. `go vet`'s `stdversion` check, which `go test` runs since Go 1.27, fails
on a call newer than the directive.

"fix" marks what `go fix` rewrites by itself: `go tool fix help` lists the analyzers of the installed
toolchain, and `go fix -<analyzer> -diff <packages>` runs one. It exits with 1 when there is a diff.
How its output is reported is in `SKILL.md`, step 3.

## Slices, maps, comparison

| By hand | Use | Go | fix | Watch for |
|---|---|---|---|---|
| loop that returns true on `x == v` | `slices.Contains`, `slices.ContainsFunc` | 1.21 | `slicescontains` | |
| loop that finds an index | `slices.Index`, `slices.IndexFunc` | 1.21 | | |
| `if a < b { m = a } else { m = b }` | `min`, `max` | 1.21 | `minmax` | NaN in floats |
| delete every key in a loop | `clear(m)` | 1.21 | | on a slice it zeroes the elements |
| `sort.Slice` with `<` | `slices.Sort`, `slices.SortFunc` with `cmp.Compare` | 1.21 | `slicessort` | `SortFunc` takes a three-way comparison. Equal elements in order: `SortStableFunc` |
| binary search | `slices.BinarySearch`, `BinarySearchFunc` | 1.21 | | sorted input |
| drop repeated neighbors | `slices.Compact`, `CompactFunc` | 1.21 | | sort first |
| copy, insert, delete, join | `slices.Clone`, `Insert`, `Delete`; `Concat` 1.22 | 1.21 | | `Delete` zeroes the tail since 1.22 |
| compare element by element | `slices.Equal`, `maps.Equal` | 1.21 | | |
| swap from both ends | `slices.Reverse` | 1.21 | | |
| collect a map's keys and sort them | `slices.Sorted(maps.Keys(m))` | 1.23 | | `maps.Keys` returns an iterator. An empty map gives a nil slice |
| copy a map into another | `maps.Copy`, `maps.Clone` | 1.21 | `mapsloop` | |
| `for i := 0; i < n; i++` | `for i := range n` | 1.22 | `rangeint` | the body must assign neither `i` nor `n` |
| `x := x` in a loop | delete it | 1.22 | `forvar` | |
| first value that is not zero | `cmp.Or` | 1.22 | | it evaluates every argument |
| a generic `Ptr[T]` that returns `&v` | `new(expr)` | 1.26 | `newexpr` | |

## Strings and bytes

| By hand | Use | Go | fix | Watch for |
|---|---|---|---|---|
| `Index` and two slicings | `strings.Cut` | 1.18 | `stringscut` | |
| `HasPrefix` and `TrimPrefix` | `strings.CutPrefix`, `CutSuffix` | 1.20 | `stringscutprefix` | |
| `LastIndex` and slicing | `strings.CutLast`, `bytes.CutLast` | 1.27 | | |
| range over `strings.Split` or `Fields` | `strings.SplitSeq`, `FieldsSeq` | 1.24 | `stringsseq` | the same items as before |
| range over the lines of a string | `strings.Lines` | 1.24 | | not the items of `Split(s, "\n")`: it keeps each newline, `"a\n"` gives 1 and not 2, `""` gives 0 and not 1 |
| `s += piece` in a loop | `strings.Builder` | 1.10 | `stringsbuilder` | |
| `[]byte(fmt.Sprintf(...))` | `fmt.Appendf(nil, ...)` | 1.19 | | |
| lines from a `bufio.Reader`, with care for `io.EOF` | `bufio.Scanner`, `sc.Err()` at the end | 1.1 | | fails on a line over 64 KiB unless `sc.Buffer` raises it |
| `strings.Title` | `cases.Title` in `golang.org/x/text` | | | deprecated since 1.18 |

## Errors

| By hand | Use | Go | fix | Watch for |
|---|---|---|---|---|
| text match on `err.Error()`, `err == ErrX` | `errors.Is` | 1.13 | | |
| `%v` or concatenation to add context | `%w` | 1.13 | | it makes the inner error part of the API. Wrapping a `*E` when `E` itself is the error breaks `errors.Is` (`go vet` reports it since 1.27) |
| `err.(*PathError)`, `errors.As` with a variable | `errors.AsType[*PathError](err)` | 1.26 | `errorsastype` | `errors.As` before 1.26 |
| a home-made list of errors | `errors.Join` | 1.20 | | |
| `if err != nil` after each write in a row | a writer that keeps the first error, or `bufio.Writer` and one check of `Flush` | | | |

## Concurrency and lifecycle

| By hand | Use | Go | fix | Watch for |
|---|---|---|---|---|
| `wg.Add(1)`, `go`, `defer wg.Done()` | `wg.Go` | 1.25 | `waitgroupgo` (`waitgroup` in 1.26) | |
| goroutines, an error channel, first error wins | `errgroup` in `golang.org/x/sync` | | | cancels the derived context at the first error |
| a mutex and a `bool` to do it once | `sync.OnceFunc`, `OnceValue`, `OnceValues` | 1.21 | | |
| a mutex around one number or flag | `atomic.Int64`, `atomic.Bool`, `atomic.Pointer[T]` | 1.19 | | keep the mutex when two fields change together |
| `atomic.AddInt64(&x, 1)` | `atomic.Int64` | 1.19 | `atomictypes` (1.27) | |
| `signal.Notify`, a channel and a cancel | `signal.NotifyContext` | 1.16 | | `context.Cause` names the signal since 1.26 |
| a goroutine that waits for a context to end | `context.AfterFunc` | 1.21 | | |
| a context that must outlive its parent | `context.WithoutCancel` | 1.21 | | |
| one flight for many equal requests, a token bucket | `singleflight` in `golang.org/x/sync`, `golang.org/x/time/rate` | | | |

## Files, processes

| By hand | Use | Go | fix | Watch for |
|---|---|---|---|---|
| anything in `io/ioutil` | `os` and `io` | 1.16 | | `os.ReadDir` returns `DirEntry`, not `FileInfo` |
| `filepath.Walk` | `filepath.WalkDir` | 1.16 | | |
| checks for `..` in a path from outside | `os.OpenRoot` and the methods of `os.Root` | 1.24 | | `ReadFile`, `WriteFile` and `MkdirAll` since 1.25 |
| an environment variable with a default | `cmp.Or(os.Getenv("X"), "default")` | 1.22 | | set and empty counts as not set |
| `exec` with a timer that kills it | `exec.CommandContext`, `cmd.Cancel`, `cmd.WaitDelay` | 1.20 | | |
| files that ship beside the program | `embed` | 1.16 | | |
| a file system in memory for tests | `fstest.MapFS` | 1.16 | | |

## HTTP and network

| By hand | Use | Go | fix | Watch for |
|---|---|---|---|---|
| a switch on the method, splitting the path | `mux.HandleFunc("GET /items/{id}", h)`, `r.PathValue("id")` | 1.22 | | |
| joining a URL with `+` | `URL.JoinPath`, `url.Values.Encode` | 1.19 | | `JoinPath` cleans `..` |
| `host + ":" + port` | `net.JoinHostPort` | 1.0 | `hostport` | IPv6 |
| IP addresses as strings or `net.IP` | `net/netip` | 1.18 | | |
| a request body with no limit | `http.MaxBytesReader` | 1.0 | | |
| a check of the origin against CSRF | `http.CrossOriginProtection` | 1.25 | | |

## Encoding, time, logging, randomness

| By hand | Use | Go | fix | Watch for |
|---|---|---|---|---|
| leaving out a zero `time.Time` or struct in JSON | `json:",omitzero"` | 1.24 | `omitzero` | |
| `reflect.TypeOf((*T)(nil)).Elem()` | `reflect.TypeFor[T]()` | 1.22 | `reflecttypefor` | |
| a date layout spelled out | `time.DateOnly`, `time.DateTime` | 1.20 | | |
| a home-made logger with levels and keys | `log/slog`; `slog.DiscardHandler` 1.24, `slog.NewMultiHandler` 1.26 | 1.21 | | a repository that uses `zap` everywhere keeps it |
| `math/rand` with a seed from the clock | `math/rand/v2` | 1.22 | | a fixed seed in a test gives other numbers |
| a random token from bytes | `crypto/rand.Text` | 1.24 | | |

## Tests

| By hand | Use | Go | fix | Watch for |
|---|---|---|---|---|
| a temporary folder and its removal | `t.TempDir` | 1.15 | | |
| saving and restoring a variable | `t.Setenv` | 1.17 | | not with `t.Parallel` |
| `os.Chdir` and back | `t.Chdir` | 1.24 | | not with `t.Parallel` |
| `context.WithCancel` and `defer cancel()` | `t.Context` | 1.24 | `testingcontext` | canceled just before the `t.Cleanup` functions run |
| `for i := 0; i < b.N; i++` | `for b.Loop()` | 1.24 | | |
| sleeping until a goroutine or a timer is done | `synctest.Test`, `synctest.Wait`; `synctest.Sleep` 1.27 | 1.25 | | |

## Dependencies to drop

| Dependency | Use | Go |
|---|---|---|
| `github.com/pkg/errors` | `%w`, `errors.Is`, `errors.As`, unless somebody reads its stack traces | 1.13 |
| `golang.org/x/exp/slices`, `maps`, `constraints`, `rand` | `slices`, `maps`, `cmp.Ordered`, `math/rand/v2`. `maps.Keys` in `x/exp` returned a slice | 1.21; `rand` 1.22; `maps.Keys` 1.23 |
| `golang.org/x/crypto/sha3`, `hkdf`, `pbkdf2` | `crypto/sha3`, `crypto/hkdf`, `crypto/pbkdf2` | 1.24 |
| `github.com/mitchellh/go-homedir` (archived) | `os.UserHomeDir` | 1.12 |
| `gorilla/mux`, `chi`, `httprouter`, for the method and path only | `http.ServeMux`. Middleware chains and sub-routers are a reason to keep them | 1.22 |
| `errgroup` with no error and no limit | `wg.Go` | 1.25 |
| `gopkg.in/yaml.v3` (archived, its README says unmaintained) | `go.yaml.in/yaml/v3`, its successor in the YAML organization: the same functions under a new import path, security fixes only | 1.16 |

## Libraries worth a new dependency

Where the standard library has nothing, and the code is easy to get wrong:

- `golang.org/x/sync`, `x/time/rate`, `x/crypto` (`ssh`, `argon2`, `bcrypt`, `acme`), `x/net`, `x/term`,
  `x/sys`, `x/mod/semver`, `x/text`. Not `x/exp`: it is unstable.
- `github.com/google/go-cmp` for differences in tests, `github.com/spf13/cobra` for a program with
  subcommands, `github.com/google/uuid`, `github.com/cenkalti/backoff/v5` for retries,
  `github.com/prometheus/client_golang`.
- YAML: `go.yaml.in/yaml/v4`, or `sigs.k8s.io/yaml` for types with JSON tags.

Before you name another, look at its repository: archived, last release, open security reports.
