# Audit of a file or a package

Read-only until the user wants the pruning. Prefer a few sure candidates to a long list of guesses.

## Read before you judge

The whole test with its tables and helpers, the code it covers with its callers, the other tests of
that behavior, the lanes that run it, and the history of why it was added. When the test is about a
dependency, read the dependency.

## Junk patterns

Each one is a reason to look, and none is a verdict.

- It asserts nothing, or only that no error came back.
- The expected value comes from the code under test, or a thing is compared with itself.
- It repeats a constant, a list, a fixture or a manifest that has to be edited along with the source.
- It searches source text or imports where running the code would say more.
- It checks a private function or the shape of an internal call that a public path already covers.
- Same setup and same act as another test, under another name or at another layer.
- The mock implements the behavior that is asserted, or the fixture supplies the state that the code
  should have produced, or the store it reads is one the code never writes.
- A negative test that passes for another reason: a different guard refused, or the setup was invalid.
- The name promises more than the input exercises.
- Only tests use the export, hook, wrapper or code that it covers.

Reading alone gets this wrong in both directions. Among this marketplace's own tests, "a redirect"
and "a look that writes through a redirect" read as one case. With the redirect check taken out of
the code, only the second failed: it was the only guard. "a clone" read as a case of its own, and
the break that failed it failed three others.

## Candidate evidence

A candidate is ready when all of this is written down:

- name, place, and the lanes that run it;
- what it asserts, and who relies on that;
- who calls the covered code besides tests;
- why the test exists, from its history;
- [the proof](../SKILL.md#the-proof-before-a-test-goes): the break, what the candidate did, and the
  test that failed in its place;
- what can go with it: helpers, fixtures, exports, dead code.

## Candidates from CI

Which lanes run a test, how long it takes and when it last failed come from the `gha-optimize` skill.
They decide what to read first. The evidence above is still needed, all of it.

## Prune

- One owner's tests at a time. First move the assertions worth keeping to the test that stays, then
  run the proof, then delete.
- The exports, hooks, wrappers and dead code that only those tests used go in the same change.
- No replacement test that says the same thing, and no doubtful candidate to make the count larger.
- Do not run `code-to-zero` on the same change: it needs the tests to stand still.
- Run the tests of that owner, then what CI requires for the change. Do not edit while a test runner
  is watching the checkout.
- For more than a handful of deletions, have somebody who did not make them repeat some of the
  breaks and try new ones.

## Report

| Test | Verdict | Break | Failed in its place |
|---|---|---|---|

The verdict is delete, merge, repair or keep. After the table: tests that look redundant and stay,
with the reason; behaviors that no test guards; product bugs found; what was not probed.
