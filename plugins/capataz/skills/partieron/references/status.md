# Telling the user where things are

They read this between other things, and remember their last message but nothing after it.

## When they ask how it goes, or how long

1. First line: what is left and when, or that it is done.
2. Then the items left, each with what it waits for.
3. Then what they must decide, if anything. If nothing, say so.

Check the current state first. An old notification may describe a run that was since repeated.

## Time

- Add up the steps left, from how long the same steps took before in this run: CI, the virtual
  machine tests, a review round and its fixes. Count what must wait for what.
- Give a range, and what could push it out. If nothing gives you a basis, say you cannot estimate
  yet and what will tell you.
- **When the estimate moves, say so then**, with the new one and the cause. Do not wait to be asked.
- With the estimate, say what would shorten it: what to leave for later, or do in parallel.

## Without being asked

- Write when something changes for them: a thing landed, a decision came up, an estimate moved, or
  something you told them was wrong. Correct your own mistakes first and plainly.
- **Update the issue, pull request or tracker in the step in which the state changes.** They follow
  the work there. Work that nobody can see there counts as not reported.
- Everything they asked for has a place in the report: done, running, failed, or not started.
- Close an issue only on evidence, and say what evidence.

## How it reads

- Say what it does for them, then how. "Search was slow because an index was missing."
- Short sentences and everyday words. No commit ids, job numbers or internal labels, unless they
  need one to act. Link the pull request or issue and say in words what it is.
- A table for a list of items with a state. A picture for how things connect. Prose for the rest.
- Say what was tested and what was only read. Say what you did not look at.
- End with at most one block of questions. Each has your pick and its risk, and can be answered from
  the message alone.
