# Prune every test of a subsystem

For all the tests that one package, service or module owns. The proof and the retention bar are in
[SKILL.md](SKILL.md), the patterns and the evidence in [references/audit.md](references/audit.md).
How the work is cut into pull requests, takes changes from main and is counted belongs to the
repository, or to the campaign that called this one. Finish each step before the next.

## 1. Baseline

Run every test file at one commit and write down the result. Failures get a list of their own.

Done when every test file has a result.

## 2. Lanes

Split the tests by the production code that owns the behavior, not by file name. Include the
subsystem's cases in shared suites and in the end-to-end tests.

Done when every test file is in exactly one lane.

## 3. Ledger

Read-only, one reader for each lane, in parallel where agents are available. Every test gets a line
with one mark. A table-driven test is one line, unless its rows need different marks.

- `R` retain: the behavior, and the bug it would catch. A move to a better file is still `R`.
- `F` fix: the behavior is right and the assertion is not, such as a negative test that cannot fail.
- `C` consolidate: the test or table that takes the assertion.
- `D` delete: the test expected to fail in its place.

`C` and `D` are proposals until step 5. Judge by what a test asserts, not by its name.

Done when every test in the lane has a mark and a line of evidence.

## 4. Layers

Read the ledger again for whole layers that repeat: several suites that drive one shared helper
through the same mock, beside a suite that drives the real one. Name the **keeper** of each behavior.
Prefer the real transport with a fake network to a mocked collaborator.

Done when each lane names its keepers, the assertions they take over, the files that go, and the
exports and hooks that go with them.

## 5. Prove and cut

One lane at a time. Put the assertions in the keepers. With the old tests still in the tree, break
each behavior that a `C` or a `D` asserts. Delete only what a keeper caught. A break that no keeper
catches turns its line back to `R`, or sends the assertion to a keeper and the break again.

Shared harness files have one editor at a time. Update CI and any list of tests for the suites that
moved, and write in the subsystem's `AGENTS.md` or `CLAUDE.md` who owns which behavior.

Done when every deleted test has, in the ledger, its break and the keeper that failed.

## 6. Look for what was lost

A reviewer who did not write the ledger takes the deleted tests and the keepers, without the verdicts.
They choose breaks of their own from what the deleted tests asserted, and look for new assertions that
cannot fail. Expect real gaps.

Done when each gap is guarded again, with a break that proves it, or is refused with evidence from
the source.

## 7. Product bugs

A baseline failure that a keeper still shows is a bug. Fix it where it belongs, in a commit of its
own, with the test failing before and passing after. Unrelated problems go in the report.

## 8. Close

If main changed a test that you deleted, leave it deleted, bring the new assertion to the keeper, and
probe it. Run the whole subsystem again on the final code.

Report as in [references/audit.md](references/audit.md), with the lanes, the layers that went and
their keepers, and the gaps that step 6 found.
