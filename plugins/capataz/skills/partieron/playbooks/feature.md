# Feature

1. **Say what the user will see or be able to do**, and what is left out. Look at the real product,
   not at a mock-up or a guide that may be out of date.
2. Trace the code it touches, and look at how a product that already does this solved it. If it is
   large, `playbooks/plan.md` comes first.
3. Choose the shape (`references/design.md`). If the doubt is how it feels, `playbooks/prototype.md`.
4. Order the work: what all else needs first, then what can go in parallel on different files.
   Prefer one owner when the parts share code.
5. Build it in units that each end in a passing check (`references/delegation.md` for the briefs).
6. **Use it as the user would**, from the start to the end of the task: the empty state, the error,
   the second time, the wait. An error message says what happened and what to do. When ease for the
   user and ease for us conflict, the user wins. Three finished things beat ten rough ones.
7. Review if `SKILL.md` asks for it. Then `playbooks/landing.md`.

What you find on the way that is not a bug goes to an issue. Do not grow the change.

**Report:** what they can do now, what you chose and why, how you tried it, what is left.
