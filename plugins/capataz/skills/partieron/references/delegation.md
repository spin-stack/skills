# Delegating

## When

Start an agent for work that is independent, bulky to read, or better judged by someone who did
not write it. Do a handful of commands yourself. One feature or one migration has one owner.

**Read the thing yourself before you hand it over.** Say in the brief what is wrong with it and
what you expect in its place. A brief that only passes the request on gets back the laziest
reading of it, such as the same work split in more pieces.

## The brief

```
Read <absolute path>/worker.md before anything else.
Then read <absolute path>/playbooks/<name>.md.          (when one fits)
Then read <run folder>/rules.md.                        (when the run has one)
Goal: <what the user gets from this, one sentence>
Task: <the exact slice; files; what is out of scope>
Place: <worktree, branch, folder for temporary files>
Allowed: <push? pull request? issues? downloads? agents? wait for CI?>
Known: <what was tried or ruled out, decisions in force, what is wrong today>
Done when: <commands and the result each must give>
```

- Take the path from the folder this skill was loaded from. Never guess it.
- Say what is allowed as plainly as what is not. Most wasted work comes from a brief that left out
  who pushes, who merges, or where to write.
- Point at files, do not paste them.
- What two briefs would repeat (toolchain, commit trailers, gates, limits of this machine) goes
  once in `rules.md` in the run folder. A way around a fault of the repository that is written
  there twice is a bug in the repository: fix it.

## How many

The number the user gives is the number to keep busy, not only a ceiling. Without one, start with
two that write code on a machine somebody is using. Agents that only read or review, and neither
build nor test, do not count.

Memory runs out before processors do. Every build, suite and container goes through
`scripts/capataz heavy`, which gives one turn at a time to all agents. Raise `HEAVY_SLOTS` in `rules.md`
only when the free memory holds that many at `HEAVY_MEM` each. What starts databases or mutates
code belongs in CI. Look at `free -g`, `df -h` and the running containers at each wave: test
containers escape the limit, and the ones a dead suite left behind are yours to remove.

## Keeping them apart

- Each writer gets its own worktree, branch and output folder. Merge where the results are read.
  Two agents that write their own field of one file still share it.
- When one target is a true need (the merge queue, the live installation), give it one owner or a
  lock. An instruction is not a lock.
- Name the exact commit in a brief that verifies or measures.
- A wave ends when its branches are merged together and checked. Each branch alone being green does
  not show that the sum compiles.

## Models

If the session's rules name a model for a kind of work (writing code, review, mechanical edits,
prose), use it. Otherwise use the session's model. Set a reasoning effort only when those rules or
the user name one: otherwise the host decides. If a model is refused, use the session's and say so. For a
second opinion prefer another vendor's model if there is one.

## While they run

- Do not redo their work, and do not guess their result.
- Collect corrections and send one message. Each message interrupts the agent's next command.
- Judge an agent by what it left (commits, files, checks), not by what it says. One with nothing
  new for longer than its kind usually takes is stuck: replace it.
- Give a follow-up to a fresh agent with the original brief and the last report. Resume the old one
  only when it holds uncommitted work or a running process.
- An agent's notice that it still waits is not news for the user. Do not pass it on.

## When one returns

Read the diff. Rerun the one check the result depends on. Hold the report against `worker.md`: a
missing cause, failing line or "not checked" goes back once. Then write your own summary, and
update the run record and the issue in the same step.

Send large outputs, long logs and transcripts to an agent or a file, and keep the finding here.
