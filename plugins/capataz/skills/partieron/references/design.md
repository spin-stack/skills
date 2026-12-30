# Choosing the shape

Read this before code that crosses a module boundary, adds shared state, or adds a type or an
endpoint that others will use.

1. Trace every place the change touches: who calls it, who stores it, who reads it back.
2. Write the data first: types, states, who owns each piece, and how it is read most often. Ask:
   if this requirement had been there from the first day, what would we have built?
3. Sketch two shapes that really differ, with signatures and boundaries. Prefer the one where each
   state has one owner, each task has one way to do it, and callers know least.
4. Check the pick against the questions below. Then write the code.

## Questions

- Can an impossible state be written? Two booleans that must agree, or a chain of conditions that
  gains one more branch, want a state machine, a table or a union type. If the shape is clear and
  local, leave it plain.
- Can two values of the same primitive type be swapped by mistake? Give each its own type.
- Where does outside data enter (arguments, files, network, database)? Parse it there, once, into
  the internal type. Derive that type from the schema when a schema owns it.
- What if it runs twice, or dies at any line? Compare the state that exists with the goal and apply
  the difference. Write to a temporary name and rename. Leftovers must be recognizable as stale.
- What if another process changes this at the same time? If the answer is not "nothing", separate
  the state before you reach for a lock.
- Does a library or service that others run in production already do this? Say why ours is better,
  or use theirs.
- Can an operator see it? A setting the system needs lives in a file under version control. The
  program checks it and names what is missing. It does not change the host silently.

## When the order of events is the risk

Optional, and rarely worth it: use it when several processes change the same state, messages can be
lost or come late, and a mistake loses data. Check a small model before you write the code.

1. Write a TLA+ model of one item and one of each process, with the rules read from the code, not from
   its documents. Every loss, restart and late message is a step of its own, with a limit on how many.
2. Write two to four rules that must always hold. "Nobody waits for ever" is one people forget.
3. Prove that the model can fail. Take out a rule that fixed a known bug: the checker (TLC) must find that
   bug again. If it does not, the model is wrong, not the code safe.
4. Each path it finds is a suspicion until a test of the real code fails on it. Then ask whether the
   behavior was chosen: look for a test or a note that says so.

Report what the model leaves out. It proves nothing about that, or about code that differs from it.

## Competing designs

For a costly choice that is hard to undo, start two or three agents on the same brief, each in its
own folder, none told about the others. Write three to six criteria first and keep them to
yourself. Read every result to the end and score it by criterion. Pick the one a later maintainer
can extend most easily, then move over by hand the one or two best ideas of the others. If they all
agree, stop there. If they share nothing, the brief was vague: rewrite it.
