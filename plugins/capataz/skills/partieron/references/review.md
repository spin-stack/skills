# Independent review

The reviewer never wrote the code and does not get your conclusion. Give it the scope (exact
commits), what the change is meant to do, and this brief:

> Break this change. Prove each finding with a run: a failing test, a script, or output that shows
> the wrong result. Where a run is not possible, quote the code on both sides and say it was read,
> not run. For each finding give what goes wrong, for whom, `file:line`, the command, its output,
> and how sure you are. Worst first. No style remarks. Finding nothing is a valid result. Say which
> of the points below you checked and found clean. Answer first: YES or NO to merging it.

Add the points that fit:

- Every path to the same data keeps the same check. Look for the one that lost it.
- A large deletion: conditions whose surviving side is the wrong one, tests deleted whose behavior
  still exists, code that only the deleted code used.
- Two versions running together during an update, and data written by the version before.
- Tests that still pass when the behavior is broken: a fixture that no longer reaches the case, a
  match on text, an expected value computed by the code under test.
- Bugs next to the change that were there before. They get an issue and do not block.

Rerun each finding's command yourself. Fix what fails and breaks the intent. Ask for a second
review when the fixes are large, and only of the fixes when they are small.

For needless complexity use the `kiss-yagni-review` skill, and for the worth of tests `test-audit`,
both from this marketplace, if they are installed.
