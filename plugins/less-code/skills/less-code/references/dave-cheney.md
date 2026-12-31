# Go design criteria, after Dave Cheney

From [The Zen of Go](https://dave.cheney.net/2020/02/23/the-zen-of-go) and
[Practical Go](https://dave.cheney.net/practical-go/presentations/qcon-china.html). They are
questions, not violations. A finding names the criterion, the place, what it costs and the remedy.
Go "is not a language which optimises for the least number of lines in a program": line counts
compare two versions, they do not choose between them.

The report gives the outcome of each criterion marked *, "none found" included.

| Criterion | Ask | What usually goes |
|---|---|---|
| Package state * | Does a mutable package-level `var` or an `init()` tie distant code together, or keep tests from running in parallel? "Mutable global state introduces tight coupling between independent parts of your program" | `init()`, global registries, `sync.Once` guards. Dependencies become fields |
| Goroutines * | For each `go`: what ends it, who triggers that, and how do its end and its error reach whoever started it? If the result is needed before anything else can happen, why is it not a plain call? | goroutines with no end, done channels |
| Concurrency belongs to the caller | Does a library function start goroutines that its caller cannot see, stop or wait for? A returned channel decides buffering and cancellation for everybody | internal worker pools, result channels. A synchronous function stays, unless callers rely on the asynchronous one |
| Errors handled once * | Is an error both logged and returned, or ignored? Does the wrap use `%w` and add something? | duplicate log lines, log-and-return |
| No errors to handle | "Change your code so you do not have errors to handle": would a helper type that keeps the first error replace the checks? | an `if err != nil` after each write in a row |
| Useful zero value * | Could the type work without a constructor, as `sync.Mutex`, `bytes.Buffer` and a nil slice do? | constructors, nil checks at the call sites |
| Early return * | Is the success path at the left margin? | `else` after `return`, ladders of `if` |
| Hard to misuse * | Are there neighboring parameters of one type, a `bool` that selects a mode, `nil` as a default? | the `bool`: two modes are two functions |
| Narrow interfaces | Does it take `*os.File` where `io.Reader` would do? Does the standard library already define the interface (`io.Writer`, `fs.FS`, `http.Handler`)? | home-made interfaces |
| Fewer, larger packages | Does the package's name say what it provides? "Your default position should be to not create a new package" | `util`, `common`, a package for one type |
| Benchmark first | Is there a measurement behind the cache, the pool or the fast path? | the ones without it |
| Moderation | Does a channel, embedding, generics or reflection do what a mutex, a field or a plain function would? | the clever one |
