# Bug fix

Every line that ships traces to something you saw happen.

1. **See it fail**, where the user saw it (`references/surfaces.md`), on the current main: fetch first. For CI, read the whole job log
   and its artifacts: a summary often hides the real failure. If it will not fail, tighten the
   conditions or add logging until it does.
2. **Halve the search.** List the possible causes and run what rules out most of them. Check when it
   last worked. Go on until one is left, and see that mechanism at work. When the behavior belongs
   to somebody else's software, search its source, its issues and the web before you call it
   unknown. "We do not know why" is not where a diagnosis ends.
3. **Name the first wrong decision** (`file:line`). Ask whether the state that broke is allowed. If
   it is not, a check here hides the bug: find what produced it.
4. **Commit a test that fails for that reason**, then the fix in its own commit. Run the test before
   and after. If a test would be mostly mocks or timing, use a script and say so.
5. **Look for the same fault elsewhere**, and fix it there too or file it.
6. **Repeat step 1** on the fixed build.

Two fixes that failed share an assumption. Write it down and test it before the third.

A test that fails at times is a bug. Rerun it once to unblock. If it fails again, or has before,
find the cause: usually a wait on time in place of a condition, or an order that nothing promises.
Never skip it, and do not call it noise without having looked.

When the deciding fact took long to find, add the log line or check that would have shown it.

Then `playbooks/landing.md`. **Report:** what was broken for the user, the cause, the fix, the
output before and after, and what else had the fault.
