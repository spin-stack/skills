---
name: once-and-only-once
description: "Run a campaign of days or weeks over a whole repository: read every contract (API, RPC, CLI command) from the top down, leave each decision written once and each behavior tested once, fix the bugs found and speed up the slow paths, all followed in a tracker. Use only when asked for by name or as a campaign. For a diff, some files or a package use kiss-yagni-review, or test-audit for tests."
---

# Once and only once

A campaign over a whole repository. At its end every decision is written once, every behavior is
tested once, the slow paths people wait on are faster, and the bugs met on the way are fixed. It takes
days or weeks, several agents, and answers from the owner. For anything smaller use
`kiss-yagni-review` for the code and `test-audit` for the tests, from the same marketplace.

- Progress is **bugs fixed, copies merged, tests merged and paths made faster**. Lines are reported
  only when asked, and no change is made or judged to reach a count: a slice can end longer and be a
  good one. Asked for "20% less code" or "100 times faster", say before starting that the campaign
  promises neither, and what it will report.
- A feature goes only by the owner's call.
- Never merge or delete code that holds a security or isolation boundary, encryption, or the
  durability of stored data. Its tests stay. A bug in it is fixed.

## Security findings

This section wins over the rest of the skill and over the tracker. Give it to every agent that reads
code.

A security finding is one that lets somebody read, change, run or reach what they should not.

1. **Tell the owner at once, and only them**: what it reaches, who can use it, and the probe. It waits
   for no phase.
2. **Nothing that shows how to use the hole goes where others can read it before the fix is released**
   (merged, where nothing is released): no issue, tracker row, pull request, commit, pushed branch or
   CI log. This holds in a private repository too. The row has its ID, its urgency and
   `Security, with the owner`. Its evidence, files and links stay empty.
3. **Write it down in a private place.** On GitHub, `gh api repos/<owner>/<repo> --jq .visibility` says
   which:
   - Public: a draft security advisory if you administer the repository. If not, a private report, when
     `gh api repos/<owner>/<repo>/private-vulnerability-reporting --jq .enabled` says `true`. If not,
     the contact in `SECURITY.md`. With none of these, ask the maintainers for a private contact and
     say nothing about the finding.
   - Private or internal: where the owner says, and until then a file outside the repository.
4. **Fix it in private.** For a public repository that is the advisory's temporary private fork. CI
   cannot reach it, so run the repository's whole gate yourself. In a private one it is a pull request.
   Either way the title, the commits and the description say what the change does, not how the hole is
   used.
5. **The test that reproduces it is a probe.** Run it on main and on the fix, and put both results in
   the private report. It lands after the release that carries the fix.
6. Publishing the advisory is the owner's decision. After the release, fill in the row.

## Sibling skills

See which are installed. Put the install lines of the missing ones in the first message
(`claude plugin install <name>@spin-stack`, `codex plugin add <name>@spin-stack`), and until then work
by the last column.

| Work | Skill | Without it |
|---|---|---|
| Question 7 | `kiss-yagni-review`. Every finding that passes its check is a row. Its limit of optional findings, its rounds and its line counts do not apply, and its blocker is a `fix` | Of each function in the slice: what needs it today, does the standard library or a present dependency have it, would its callers be simpler without it? |
| Question 8 | `test-audit`: the ledger, the layer plan and the preservation review of its campaign mode, not its landing. Its R is `leave`, F is `tests` + `fix`, C is `tests` + `merge`, D is `tests` + `delete` | Of each test: what promise does it hold, what bug would it catch, and does another test hold the same one? |
| A slow test package | `test-performance` | The `faster` verdict, on that package |
| A slow CI gate | `gha-optimize` | The `faster` verdict, with the times of real runs (`gh run view <id> --json jobs`) |
| Agents, watching and landing | `capataz`, as a long run. Two rules here win over its own: no fix starts before every question has its answer, and every bug has its issue before its fix | An agent for each area, in a worktree of its own. Small pull requests, one theme each. Merge only with the owner's leave and a green gate. Look inside a merged worktree before removing it |

## Before the first slice

Ask the owner in one message, and create nothing before the answer: the campaign issue and the
tracker, and who can read them; the two checks below, which can fail other people's pull requests;
whether agents may merge; how many agents, for how long; and which slices matter most. Then:

1. Open the campaign issue with the goal, a checklist of slices and the measures. Every pull request
   says `Part of #N`. Make the tracker ([references/tracker.md](references/tracker.md)) and link it.
2. **Stop growth before removing anything**: a check in CI that fails when an area has more lines than
   on main, code and tests apart, unless a commit says `Grows: <area> <code|tests> <lines> <why>`.
   `growth` from [go-tools](https://spin-stack.github.io/go-tools/growth/) does exactly this, for files
   of any language (`-ext`). Do not keep a file of ceilings: every pull request would conflict on it.
3. **Run mutation over a diff**, as a gate if the owner allows it. For Go,
   [`mutate`](https://spin-stack.github.io/go-tools/mutate/). For another language, its own tool on the
   changed lines. Where there is none, a probe by hand takes its place: break the code and see which
   test fails.
4. Map each contract to the code it reaches. What none reaches (workers, sweeps, start-up) gets
   slices of its own, read from the worker down. For Go,
   [`deadgate`](https://spin-stack.github.io/go-tools/deadgate/) lists the functions no program calls.
5. For each slow path, name the metric and take p50 and p90 from real runs. No single figure for the
   whole repository.

## Slices

A slice is a group of contracts that move the same state: "bring a workspace up and put it down", not
"the workspace service". It ends where another slice's state begins. One reader reads it whole: the
contracts, every path under them, and every test over them. A slow path is a slice of its own.
Documents are not evidence of what the code should do. The contract, its callers and what runs are.

Cut the whole repository into slices, with a sheet for each, before anyone reads the first one. Do not
run a model over one function at a time: the excess lives between functions, and taking it out means
editing the callers. Clone detectors miss most of it, because two functions that do the same thing are
rarely written alike.

## Order of work

Three phases. Each one starts when the one before has ended.

1. **Review every slice.** Answer the eight questions and write the rows, with the commit you read.
   Readers work in parallel, one slice each. They write probes and failing tests, no fixes. A bug gets
   its issue when it is found.
2. **Ask everything at once.** Send the owner every `Awaiting decision` row in one message, by slice,
   with its ID and its evidence: a delete that a person could notice, two copies that disagree with
   nothing to say which is right, an urgency they may rank otherwise. Write each answer in its row
   with the date. The first fix waits until every question has its answer.
3. **Fix by urgency**, one queue over all the slices. Within an urgency: `fix`, `merge`, `faster`,
   `delete`, then the lower slice. An agent takes the first row whose files nobody else holds.
   **Show the evidence again on the current main first**: the row may be weeks old. If it no longer
   holds, the row is `Left` with the commit that changed it. A merge or a delete also waits for steps 2
   and 3 of "Before the first slice", in the form the owner allowed.

A `Critical` row with a test that fails on main is fixed when it is found, in any phase. A finding made
while fixing gets its row and joins the queue. New questions wait on their rows and go to the owner
together, while the agents take other rows.

| Urgency | When |
|---|---|
| Critical | A user can hit it today, and it loses or corrupts data, crosses a security or isolation boundary, or answers wrong on a common path |
| High | A bug that needs a rarer condition, or a row that others wait on |
| Medium | Copies that differ where no test has shown a bug yet, or a slow path people wait on |
| Low | Copies that agree, tests to merge, a delete |

Give it from the evidence, not from how hard the change is.

## The eight questions

For each contract, in order. An answer needs its evidence: file and line, a caller, or a run.

1. **Who calls it, and what do they count on?** A field, an option or a procedure that nobody sends or
   reads is a candidate to delete.
2. **Does every path keep the same promise?** List what it answers and when, path by path.
3. **Is a decision written more than once?** The same decision written twice is a copy even if the
   code differs: three saves that each check a policy their own way, and one that does not. The same
   code for two decisions is not a copy. Ask whether a change to one must change the other. Where two
   copies answer differently, the difference is a suspected bug: it gets a test before anything is
   merged, and the owner decides if nothing says which answer is right.
4. **Who finishes the work once the caller has gone, or the process has?**
5. **What is held while something slow happens?** A transaction, a lock, a loop that others wait in.
6. **When it is undone, how does it know that the thing is its own?** Try it with two callers that read
   the same row.
7. **What would a reader remove?**
8. **What does each test decide that no other does?** Same setup and same act is one test. A decision
   over values is a table.

## Verdicts

| Verdict | Evidence it needs | Ships as |
|---|---|---|
| `fix` | A test that fails on main and passes after, each run twice | A pull request of its own. It may grow, and `Grows:` says why |
| `merge` | The copies listed, each difference decided, mutation over what it touched | A pull request with one copy left |
| `delete` | No caller in any client, job or end-to-end test, and the owner's yes if a person could see it go. The unit tests that call nothing else go with it | A pull request that only deletes |
| `faster` | What limits the path, from a profile or a trace. p50 and p90 against the baseline, same method and same runs. The same answers: its tests and mutation stay green | A pull request of its own, with a benchmark or a limit in CI that holds the gain |
| `leave` | One sentence that says why | Nothing. It is not asked again |

- Write the failing test against the contract that main has. One that calls what the fix adds cannot
  run before the fix, so it shows nothing: record it as "not shown".
- A test of code that stays goes only after a probe: break that code and see another test fail.
- A mutant that survives gets a test, or a written reason why no caller could see the edit. One that
  ends in a timeout is usually a test that leaks a transaction or waits with no limit: fix that.
- A check on types or on the call graph beats one that matches text.
- A change to a boundary or to stored data is reviewed by an agent that did not write it. It gets the
  code and the diff, not your conclusions, and it runs probes. Have it look for assertions that a new
  fixture made empty, for checks that match text, and for bugs beside the diff that were there before.

## Report

The tracker is the report. Keep it current as rows move, and end each step with its link and what
changed. The review phase ends with the open rows by urgency and the list of questions. At the end: bugs
fixed, copies merged, tests merged, and each slow path against its baseline.
