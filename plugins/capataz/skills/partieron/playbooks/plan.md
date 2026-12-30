# Plan

The product is a plan the user can read, change and approve. **Write no code until they say so.**

1. If it is one or two files with an obvious way, say so and skip the plan.
2. Settle what a run can settle (`playbooks/prototype.md`), most uncertain first. Look for what
   could sink the plan now: missing support, limits, licenses, what others hit in production.
3. Write a parent issue: the goal, what changes for the user, what is decided and by whom, what is
   left out, and the list of children in landing order. Use the repository's format for issues.
   When a team will read it, also publish one page they can open (`references/status.md`): the goal,
   a picture, the order, the state. Update it in the same step as the issue.
4. Write a child for each change that lands alone: what it does, the files, what it waits for, how it
   is proven, and when it is done. Say which can go in parallel.
5. Label facts as measured, read, or not tried.
6. Plan for the users that exist. With nobody depending on the old way, do not build migrations, two
   versions side by side or a way back. Ask if you do not know.
7. Findings that could be used against an installation go to the user, not in an issue.

Ask every open question in one message, each with your pick. Then stop.

After the go, each child is a unit of `playbooks/long-run.md`, and its issue is updated as it moves.
