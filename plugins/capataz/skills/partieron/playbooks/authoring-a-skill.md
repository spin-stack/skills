# Writing a skill

1. **Start from use.** Read what agents did with it: `scripts/capataz usage-report <skill folder>` shows
   which of its files reach them. Read the user's corrections, and the rules that people wrote by
   hand in briefs because the skill lacked them.
2. **Put a rule where it is read when it applies.** An optional file that the reader has to choose to
   open is mostly not opened. What everybody needs goes in the file that everybody reads, and the
   rest in the step that needs it.
3. **Ask for a result, not for belief.** "Paste the line that failed before the fix" can be checked.
   "Apply test-first" cannot.
4. Keep a sentence only if it changes what an agent does. Cut reasons that nobody would doubt.
   What a script can check, a script checks.
5. The description says when to use it and when not. Follow the repository's layout and validation.
6. Every path it names exists, and every command in it has been run.
7. **Try it on a fresh agent** with a request as a user would write it. Read what it opened and did,
   not what it says it did.

To compare two versions, give both the same tasks, at least twice each, without telling the agent
that it is a test. Settle beforehand what counts as better. Use checks where possible, and a judge
that does not know which is which for the rest. If the gap is smaller than the spread, nothing was
shown.

**Report:** what changes for an agent that uses it, the evidence behind each change, and what was
not tried.
