# Independent review

The reviewer never wrote the code and does not get your conclusion. Give it the scope (exact
commits), what the change is meant to do, the author's table of cases if there is one, and this brief:

> Break this change. Prove each finding with a run: a failing test, a script, or output that shows
> the wrong result. Where a run is not possible, quote the code on both sides and say it was read,
> not run. For each finding give what goes wrong, for whom, `file:line`, the command, its output,
> and how sure you are. Worst first. No style remarks. Finding nothing is a valid result. Say which
> of the points below you checked and found clean. Answer first: YES or NO to merging it.

Add the points that fit:

- State that several processes or stores hold: start from the author's table of cases (`worker.md`).
  Look first for the column and the row that are missing, then for a row whose test does not reach its
  case. With no table, write it yourself and say so. Go through all of it in the first review: what
  the second one finds there costs a whole round.
- A mend: every path to the data of the finding, not only the one in the finding, and what the mend
  itself adds.
- Every path to the same data keeps the same check. Look for the one that lost it.
- A large deletion: conditions whose surviving side is the wrong one, tests deleted whose behavior
  still exists, code that only the deleted code used.
- Two versions running together during an update, and data written by the version before. Leave
  this out when nobody runs the old one.
- Tests that still pass when the behavior is broken: a fixture that no longer reaches the case, a
  match on text, an expected value computed by the code under test.
- Bugs next to the change that were there before. They get an issue and do not block.

Rerun each finding's command yourself.

## When to stop

Shipping beats one more round.

- **What blocks:** a bug a user would hit, a way around a security check, or something that worked
  on main and does not now. Fix it before the change lands.
- **A small finding or a missing test on the lines the change touches** is fixed in the same change,
  in one round, with no new review of the whole.
- **The rest** is one issue, if it is a fault that was there before and no issue has it yet.
- **A mend that needs a new mechanism** (a job, a stored field, a step between two stores) for a fault
  that main has too goes in a change of its own, and this one lands without it. If the title or the
  body promised it, correct them.
- After the first whole review, review only the fixes of what blocked, each time one blocks. That
  needs nobody's word. A second review of the whole change does.

## A change somebody else wrote

When the request is to review a pull request: read its description and every commit, run its checks
and its scripts yourself, and give the same answer as the brief above asks for. Hold what it claims
(counts, measurements, "tested") against a run of your own. Post the review only if the user asks
you to, and leave out of a public comment what you learned from private work.

For needless complexity use the `less-code` skill, and for the worth of tests `test-audit`,
both from this marketplace, if they are installed.
