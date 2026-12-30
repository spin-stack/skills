# Pause and resume

## Pause

When the user stops the work or the machine. "Keep going" is not a pause.

1. Start nothing new. Tell the agents to commit what they have and stop. Ask how long there is if a
   step would take more than a few minutes.
2. Commit loose work as `wip:` on its own branch, and say if it does not build. Push it if you may,
   so that it outlives the machine.
3. Copy what lives in a temporary folder and is still needed to the run folder.
4. List what goes on without you (a merge armed in the forge, a CI run) and what died with the
   session (agents, watchers, scripts).
5. Write START HERE as the last section of `RUN.md`: date, state of each item, the next three
   actions with their commands, what is armed, traps, what waits on the user.
6. Tell the user it is safe to stop, only once it is, and the words to resume with.

## Resume

1. Read the last START HERE. If there is none, rebuild it from the branches, the requests and this
   project's own transcripts. Do not read those of other projects.
2. **Check it against the real state** before acting: requests, main, CI, worktrees, running
   processes. Others may have merged since.
3. Trust the decisions and do not redo finished work. Do check a claim that the next step rests on.
4. Say in two sentences where it was and what comes next, and go on.
