# Long run

For many items, several agents, or work the user leaves you with.

## Set up

1. **Write the done condition** so that it can be false: "no open issue on this topic", "every row
   closed", "p50 under 2 s". Never weaken it to finish.
2. **List every item and its state.** Read them all before starting the first.
3. **Get the permissions once** (`SKILL.md`, Deciding and asking).
4. **Open the run record**: a folder outside version control, such as `_output/<run>/`, with
   - `RUN.md`: the goal, the user's orders in their own words with dates, permissions, decisions and
     why, items with their state, and a last section called START HERE;
   - `rules.md`: what every agent of this run must know (`references/delegation.md`).

   If something is going to be forgotten when the conversation is summarized, it belongs there.

## Loop

1. Take the next item: what is broken for users first, then what others wait for.
2. Do it with its own playbook. Land it (`playbooks/landing.md`) before starting many more. Work that
   piles up unmerged goes stale and conflicts.
3. Update `RUN.md`, the issue and the tracker in the same step.
4. Wait on an event, not by looking again and again: `scripts/pr_watch.sh` in the background, or the
   host's notifications. Keep one slow timer as a fallback.
5. At each wave: are agents alive and leaving results, is there disk and memory, does main still
   pass, has the estimate moved (`references/status.md`)?

## Limits

- Bugs that block the goal are yours to fix. Anything else you find becomes an issue. If items grow
  faster than they close, say so and propose where to cut.
- One question blocks one item, not the run. Take the next one.
- When you stop advancing, change the approach. If there is truly no way, say so with the evidence.
- After the conversation is summarized or resumed, read `RUN.md` before acting. Then check the real
  state: other people and sessions merge too.

**Report:** the done condition and whether it holds, what landed, what did not and why, decisions you
took for the user, and what remains.
