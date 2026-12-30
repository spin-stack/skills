# Forensics

The product is a diagnosis with its evidence. No fix unless asked.

1. **Get the evidence before it is gone.** From a live process: a profile, a heap or goroutine dump,
   the open files, the system log. From a file you were given: identify the format and keep the
   original untouched. Look at the machine too (memory, disk, what the kernel killed).
2. Make it something you can query, such as a table with a row per sample or event. Give a large file
   to an agent or a script and keep the finding here.
3. Narrow it: the function where the time goes, the chain that keeps the object alive, the lock and
   its holder, the first bad line in time order.
4. Prove the mechanism. Change the one thing it depends on and see the symptom follow. With only a
   file, call it the best explanation the file supports, not a confirmed cause.
5. Tie it to source, `file:line`. A frame with no source is not a diagnosis yet.

**Report:** what happened in one sentence, the evidence, how sure you are, where it is in the code,
and what to do next. A fix goes to `playbooks/bug-fix.md` or `playbooks/performance.md`.
