# Reduce: delete, prove, keep or take back

Only when the user asked for the edits. "Apply R1 and S2" is those two, once each. "Cut this down" is
the loop below until nothing more goes.

## Before the first deletion

1. Work in the worktree of `SKILL.md`, step 5, on a branch: `git -C "$work" switch -c <name>`. If you
   copied untracked files in, commit them as they are and make that commit the new `$start`.
2. Run the repository's checks there before any change: build, tests, linters, and the race detector
   and fuzz seeds where they exist. If something fails already, leave out the code it covers, or stop
   and say so.
3. **Write the missing tests first, then freeze them.** Where no test holds a piece you want to cut,
   write that test in its own commit, green on the untouched code. From the first deletion on, no
   test, fixture or check is changed, skipped or removed to make a deletion pass. The tests of code
   that only tests call go with that code (`SKILL.md`, step 4), and nothing else does.
4. Count the production lines in scope, without tests, generated code, vendored code, blank lines and
   comments. Comments are not a target.

## The loop

One candidate at a time, the largest first: a feature, a file, a type, a function, a branch.

1. Delete it whole, with everything that only it used: helpers, configuration, documents, a dependency
   (`go mod tidy`).
2. Run the fastest check that covers it.
3. If the check fails, take back this candidate only (`git -C "$work" reset --hard`) and try its
   halves. A check that fails at times proves nothing: take it back too.
4. If it passes, read the diff for what tests rarely reach: error paths, cancellation, order, who
   closes what, two callers at once. A passing suite is evidence, not proof.
5. Commit it alone, saying what went and what showed it was not needed. Then look again from the
   largest: one deletion makes the next one possible, and so does inlining a wrapper or deriving a
   value instead of storing it.

Stop when a whole pass finds nothing, or at the limit of time or cost that the user gave.

## Give it back

1. Run every check of step 2 again, and read the whole diff once against "What must stay".
2. Bring it to the user's files in one patch. `git apply` changes nothing if they edited the same
   lines meanwhile. Then give them the branch and say how to resolve it.

   ```bash
   git diff --binary "$start" <name> | git apply      # git apply -R takes it back
   ```

   If they asked for a branch or a pull request, that branch is the result, but only when `$start` is
   a commit of theirs: a branch over uncommitted changes carries them.
3. Remove the worktree. Keep the branch until the user has the change.

**Report:** production lines before and after and what the count leaves out; what went; which checks ran,
with their results, and what they do not cover; the largest thing left and what it would take to
remove it; why you stopped. Never call the result minimal or proven equal.
