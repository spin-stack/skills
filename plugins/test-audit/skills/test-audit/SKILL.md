---
name: test-audit
description: "Judge whether tests earn their place and prune the ones that do not: duplicated, tied to the implementation, unable to fail, or alone in keeping code alive. Use to audit, review or prune the tests of a file, package or subsystem, or when asked if a test is worth adding or keeping. Not for tests written during other work, slow tests (test-performance), or a whole repository (once-and-only-once)."
---

# Test Audit

A test earns its place when it fails because something people rely on broke, and no other test
would have said so. Paths below are relative to this file's folder.

| Asked for | Do |
|---|---|
| Is this test worth adding? | The four questions below |
| Audit, review or prune the tests of a file or package | [references/audit.md](references/audit.md) |
| Prune every test a subsystem owns | [references/audit.md](references/audit.md), then [CAMPAIGN.md](CAMPAIGN.md) |

**A review ends at the report.** Edit or delete tests only when the user asked for that, or said yes
to the list of candidates.

## A new test

1. What can a caller see that this test protects, and which change would break it?
2. Does a test already fail on that change? Then extend that one, or do not add this.
3. Does it still pass when the internals are rewritten? Does the expected value come from the
   requirement, and not from the code under test?
4. Does it need an export, a flag or a hook that only tests use? Then test at the real boundary.

The test of a bug must fail on the code before the fix, for the reason of the bug. If the user asked
for a test that has no good answer to these, write it and say what it duplicates.

## The proof before a test goes

This is the only ground for deleting a test, merging it into another, or loosening it. It holds in
every mode and whoever proposed the test: a reader, a tool, or the CI history. **Break the code and
see which tests fail.**

1. List the behaviors the candidate asserts. Each one needs a break. One break answers for every
   candidate that asserts the same behavior.
2. In a worktree, change the production code in the smallest way that makes that behavior wrong. Use
   the repository's mutation tool if it has one.
3. Run the candidate and the tests that would stay.
4. Undo the break, and check that `git diff` shows nothing.

| Candidate | Tests that stay | Verdict |
|---|---|---|
| fails | one fails, on an assertion about the same behavior | it may go. Write down the break and that test's name |
| fails | all pass | it is the only guard: keep it, or move the assertion and probe again |
| passes | one fails | it does not guard this behavior. It may go when that is so for all it claims |
| passes | all pass | nobody guards it: repair the candidate, do not delete it |

- A break that does not compile, or that fails the setup of half the suite, proves nothing. Make it
  smaller.
- The test that stays must run where the candidate ran: same platform and build tags, and a lane that
  blocks the merge if the candidate's did.
- One case has no behavior left to break: the code goes in the same change because only tests call
  it. Then the evidence is the search that found no other caller, in configuration, reflection and
  generated code too.

## Retention bar

These are behaviors, even when the test looks like a copy of the implementation: a public API or
extension interface, a protocol or stored bytes, configuration and defaults, a migration, a security
or platform rule, generated code shared between languages, the contents of a package or a release, an
architecture rule, and the order of calls when somebody can observe it. A test that reads source text
stays when it fails if the contract changes and survives a rename.

Slow, old, flaky and "never failed" are not reasons. A flaky test gets its cause found first: it may
be the only witness of a race. A test that fails before you changed anything may be a product bug:
reproduce it, and repair the code.
