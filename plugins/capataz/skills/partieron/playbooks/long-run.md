# Long run

For many items, several agents, or work the user leaves you with.

## Set up

1. **Write the done condition** so that it can be false: "no open issue on this topic", "every row
   closed", "p50 under 2 s". Never weaken it to finish.
2. **Run `scripts/capataz preflight`** and read it whole: the standing orders, the logins, the room on
   the machine, what the host lets you merge and push, the open pull requests, and the other
   sessions. Settle what it shows before the user leaves. With another session on the repository,
   `references/sessions.md`.
3. **List every item and its state.** Read them all before starting the first.
4. **Get the permissions once** (`SKILL.md`, Deciding and asking).
5. **Open the run record.** What must outlive this machine goes where another machine can read it:
   a tracking issue, or the document the user named, holds the goal, the user's orders in their own
   words with dates, the items with their state, and a last section called START HERE. Beside it, a
   folder outside version control and outside any worktree, such as `_output/<run>/`, holds
   - `RUN.md`: a link to that issue, the path of this skill's `SKILL.md` to read again after a
     summary, permissions, decisions and why, and what is only true on this machine;
   - `rules.md`: what every agent of this run must know (`references/delegation.md`).

   Without a forge, `RUN.md` holds all of it. If something is going to be forgotten when the
   conversation is summarized, it belongs in the record.

## Loop

1. Take the next item: what is broken for users first, then what others wait for. Before you take
   it, look for an open pull request, a branch or a session that already has it.
2. Do it with its own playbook. Land it (`playbooks/landing.md`) before starting many more. Work that
   piles up unmerged goes stale and conflicts.
3. Update the record, the issue and the tracker in the same step. When a child closes, close its
   parent or say what it still waits for.
4. Wait on an event, not by looking again and again: `scripts/capataz pr-watch` in the background, or the
   host's notifications. Keep one slow timer as a fallback. When a watcher returns, act and start it
   again in the same step.
5. **Keep the slots full.** The number of agents the user gave is the number to keep busy while the
   list has work. A free slot goes first to a review that a green pull request waits for. An agent
   does not hold a slot to wait for CI: it pushes, reports the runs and ends, and you watch them.
6. At each wave: are agents alive and leaving results, are their branches pushed, is there disk and
   memory, how many containers run, does main still pass, has the estimate moved
   (`references/status.md`)? Group the new bugs by why no test caught them. When a kind repeats,
   build the check for that kind before fixing one more.

## Limits

- Bugs that block the goal are yours to fix. A small finding is fixed in the change that showed it
  (`references/review.md`, When to stop). If items still grow faster than they close, say so with
  the two numbers. Propose where to cut once: after the user says to finish all of it, do not
  propose it again.
- One question blocks one item, not the run. Take the next one.
- When you stop advancing, change the approach. If there is truly no way, say so with the evidence.
- If you say that you will go on, go on in the same turn.
- A notice that agents ended with the session, a restart, or a summary of the conversation is a
  resume (`playbooks/pause-and-resume.md`). Never report an agent as running without having looked.

**Report:** the done condition and whether it holds, what landed, what did not and why, decisions you
took for the user, and what remains.
