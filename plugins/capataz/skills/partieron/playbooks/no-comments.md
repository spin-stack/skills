# No comments

A pass over the comments that a change adds or touches. The code should not need them. Whoever makes
the pass did not write the code: start an agent with this file, the exact scope and the base. Without
a scope, it is the diff against main with the working tree, not the whole files.

## What stays

- **What a tool reads**: build tags, generator lines, `nolint`, `eslint-disable`, `@ts-expect-error`,
  a repository's own markers. Removing one changes what runs. If you are not sure that it is prose,
  search for who reads it. Question a suppression that hides a real fault: flag it, do not delete it.
- License headers, and documentation of a public interface.
- A surprise forced from outside: a dependency, a platform, a protocol. It is true today, and you
  checked it.
- A link to the issue or standard behind a rule that code cannot express.
- **What the repository asks for.** If its rules want comments that say why, one that does and is
  true stays. The rest of this file still applies to the others.

## What goes

- What the next line says already, banners, code commented out, the story of the change, and notes to
  the reviewer. Version control keeps history.
- A comment that is no longer true. If it says what the code should do, the code may be the bug: flag it.
- "Temporary", "do not remove", "too risky", with no reason that you can confirm.

## What the comment was hiding

A comment that explains a surprise in our own code marks code to fix. Find the smallest change that
makes it unnecessary: a better name, a type, a function, a dead path removed. A rule such as "keep in
step with X" wants a test or a check. Make the change if it is small and inside the scope, then remove
the comment. If not, leave the comment, and list it with what would replace it.

## Steps

1. List every comment in the scope. Decide each one from the code around it, not from its tone.
2. Delete in one commit with no other change, and run the repository's checks and linters.
3. Make the small fixes in commits of their own.
4. The owner reads the diff, and puts back what took away a directive or a true reason.

**Report:** how many went and how many stayed; each one kept, with its reason from the list above; each
flag, with `file:line` and what should replace it; and the checks you ran.
