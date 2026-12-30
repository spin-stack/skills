# Rounds, misses, and a REVIEW.md

## A second look at the same change

At most three rounds, then the thread is closed.

- Rounds 2 and 3 review only what changed since the last one: `git diff <last sha>..HEAD` on the files
  in scope.
- List each earlier finding by number as fixed, still open or declined, one line each. Do not argue it
  again. A finding that the author declined with a reason comes back only if new code made it worse.
- "Nothing new since `<sha>`" is a complete report.
- After round 3 the verdict is final. Say that the review ends here.

## When the review missed

A simplification that broke something, needless complexity that passed, or a finding the author had to
argue down. Ask what would have caught it, and propose the cheapest lasting form, as a diff. Prefer
the first ones, which run by themselves on every change:

1. a linter rule, a `go vet` check or a `go fix` modernizer;
2. a test that holds the behavior;
3. a line in `REVIEW.md`;
4. a line in this skill, when the lesson is not about one repository.

## A REVIEW.md for the owners

Offer it when the repository has none and the review met a rule that nothing wrote down. Do not create
it unasked.

```markdown
# Review rules for <area>

## What is a failure here
- A dropped error from <package> is a blocker: it is how we lose <data>.

## Intended, do not flag
- `<Interface>` has one implementation on purpose: the double in <path> is the second.
- `<helper>` wraps <call> because <reason>. Inlining it was tried in #<pr> and reverted.

## Simplicity rules of this codebase
- No new package under internal/ without two importers.
- No new dependency without a line in go.mod that says what it replaces.

## Caps and evidence
- At most 2 optional findings for each review.
- Every finding cites `path:line` and the caller, test or contract it rests on.

## Ignore
- `gen/`, `*.pb.go`, `testdata/`
```
