# Cleanup

This deletes things that no review can bring back.

1. Measure: `df -h`, `free -g`, and the largest folders. Usual suspects: compiler and package caches,
   containers and their volumes, worktrees, old logs. If `/tmp` is a `tmpfs`, files there use memory:
   empty it first, and move what writes there to the folder `scripts/capataz tmp` prints.
2. For worktrees, run `scripts/capataz worktree-audit [-b origin/<base>] [repo]`. It only reads. Its last
   column is advice.
3. Before removing one, make sure no agent or session uses it, and look at what it holds, ignored
   files too: a run record or a result may live there.
   Uncommitted work and commits that exist nowhere else need the user's word, with the files named.
4. What you made in this run and is merged, remove without asking: `git worktree remove <path>`,
   then the branch. Without `--force`: if git refuses, find out why.
5. For a cache, say its size and what rebuilding costs, and ask if it is not yours. Prefer dropping
   old entries to emptying it.
6. Containers: only yours, by id. Never prune everything.
7. Branches: `scripts/capataz branch-audit [-b origin/<base>] [repo]` lists those on origin with their
   pull request and last author. Delete the merged ones that are yours. Ask for the others.
8. Measure again. If it will fill up again, propose what prevents it.

**Report:** space before and after, what went, and what you kept and why.
