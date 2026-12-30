# Report template

Drop the sections that are empty. Do not look for findings to fill them.

```markdown
# KISS + YAGNI review: [scope]

**Findings:** [N blockers · N replacements · N should-fix · N optional | nothing to fix] · round [r]
**Verdict:** simplify as proposed | fix the blockers first | leave as it is
**Tier:** low | medium | high, set by [files]
**Net lines:** [−N] · [types, files, packages and dependencies that go]
**Go version:** [the `go` directive, when Go is in scope]

## Blockers
### B1. [title] (`path:line`)
- **What goes wrong:** [the input, and the wrong result]
- **Fix:**

## Replacements
### R1. [title] (`path:line`)
- **Use:** [the exact call, and the version it needs]
- **Edges compared:** [each one, and that it is the same]
- **Net lines:** [−N]
- **Checked:** [ran | read], [what] · **After applying, run:** [command]
- **Before / after:** [short sketch]

## Should-fix
### S1. [title] (`path:line`)
- **Why:** [unused | layer | written twice | hard to follow | the Go criterion], and what it costs a reader
- **Evidence:** [callers, tests, contract]
- **Smaller design:** [a sentence or two, or a sketch]
- **Net lines:** [−N, or +N and what it buys]
- **Checked:** [ran | read], [what] · **After applying, run:** [command]

## Optional
[As in should-fix, shorter.]

## Earlier rounds
`S1 fixed in <sha>` · `R2 still open` · `S3 declined: <reason>`

## Go criteria
[The outcome of each criterion marked * in dave-cheney.md, one line each.]

## Left alone on purpose
- [what looks heavy and is needed, and why]
- [what `REVIEW.md` calls intended, or the author declined]

## Limits
- [what the code must keep doing, as you understood it]
- [what you could not check, and the candidates dropped for doubt]

## Order
[Blockers, then deletions and replacements, then the rest.]
```

## Example

```markdown
### R1. Sorted map keys by hand (`internal/scan/scan.go:31`)
- **Use:** `slices.Sorted(maps.Keys(m))`, Go 1.23. The module is on 1.25.
- **Edges compared:** nil map and empty map: both give a nil slice, as the loop does.
- **Net lines:** −2, imports included
- **Checked:** ran, `go test ./internal/scan` in a worktree · **After applying, run:** `go test ./internal/scan`
- **Before / after:** a `for k := range m { keys = append(keys, k) }` and `sort.Strings(keys)`, against one call

### S1. A factory for the one mail we send (`notify/service.py:18`)
- **Why:** layer. To follow one `send_welcome` call a reader learns an interface, a class and a factory.
- **Evidence:** `grep -rn NotifierFactory` finds one call site. No other channel is registered, and the package is not imported elsewhere.
- **Smaller design:** `mailer.send(to=user.email, template="welcome")` in `send_welcome`
- **Net lines:** −41, one interface and one factory
- **Checked:** ran, `pytest tests/notify` in a worktree · **After applying, run:** `pytest tests/notify`
```
