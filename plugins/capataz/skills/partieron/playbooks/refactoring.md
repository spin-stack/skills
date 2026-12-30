# Refactoring

The structure changes and the behavior does not. A bug or a missing feature you find goes in its
own change.

1. **Hold the behavior first.** Tests, a recorded output, or a script that compares old and new.
   Where nothing covers the code, write that before moving anything. Types and lint do not count.
2. **Name what gets better for a reader**: fewer layers between a question and its answer, less
   state to keep in mind, one place where a decision is made. If you cannot name it, stop.
3. **Remove first.** Dead code, wrappers with one caller, checks repeated inside the boundary.
4. **Move in small steps**, each with the comparison green and its own commit.
5. **Change every caller and delete the old way in the same change.** No shims, no two ways side by
   side, unless somebody outside the repository depends on the old one. In a planned rewrite, say
   where it may be broken in between, and check everything at the end.
6. After a rename, search strings, documents, scripts and configuration too.
7. **Compare on the real thing.** If the diff makes nothing easier to read, take it back.

Many mechanical edits are a script, tried on one file and then run on all.

For a whole repository use `once-and-only-once`, and to shrink code under fixed tests ask
`kiss-yagni-review` to reduce it, both from this marketplace.

**Report:** what is simpler now, what held the behavior, the comparison's result, what you took back.
