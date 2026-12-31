# ghatrace: what runs in sequence inside a step

[ghatrace](https://spin-stack.github.io/go-tools/ghatrace/) records more than the API has: the steps of
composite actions, the spans that a step marks, and each Go package and test. Use this for a repository
that already runs it (`grep -rl ghatrace .github/workflows`), after the baseline says which jobs matter.
To add ghatrace to a repository is a proposal of its own.

```bash
python3 <skill>/scripts/collect_ghatrace.py -R owner/repo -w ci.yml -n 20
python3 <skill>/scripts/ghatrace_serial.py <folder> --min 5   # 1 to see single tests
```

The collector says where each page came from. GitHub keeps them for days, and a local `ghatrace` writes an
expired one again. A page that is `regenerated-no-spans` has nothing inside its steps, so do not compare
it with one that has.

## Read the output

A row is a node with two or more children of at least `--min` seconds, as medians over the runs.

| Column | Meaning |
|---|---|
| `sum` | the children's times added up |
| `union` | the time when at least one ran |
| `conc` | `sum / union`: 1.0 is one after another |
| `ceiling` | `union` minus the longest child: the most that overlap could save, before dependencies and cores |
| `crit` | share of runs in which the job was on the critical path |

A row with a low `crit` lowers the cost of its job, and not the wait. One shard on the critical chain in
most runs asks for balance (`levers.md`).

## Why it is in sequence

The trace says that the children ran one after another. The code says why. For each row at the top, find
the line that orders them:

| What | Where the order comes from |
|---|---|
| jobs | `needs`, a `concurrency` group, or the wait for a runner |
| steps | always, unless they are parallel steps (`platform.md`) |
| spans in a step | the task runner: Taskfile `cmds` against `deps`, `make` without `-j`, `&&` in a script |
| Go packages | `-p 1`, a fixed port, container or database, or the number of cores |
| tests in a package | no `t.Parallel()`, or shared state |

Then give the row one of four names:

- **Dependency**: the next child reads what this one wrote. Make the parts shorter instead.
- **Shared resource**: they would meet on a port, a folder, a database or the memory. The proposal is to
  separate them first.
- **Deliberate**: the code or its history says why, such as a cheap check that goes first. Report it as
  right. Read the commit that set the order, because often the overlap was tried and failed.
- **No reason found**: this is the candidate.

**A parallel Go test looks longer than it is.** Its span starts at `=== RUN` and includes the pause until
the package's sequential tests end, so `sum` and `conc` of a package say too much. The time in
`--- PASS (Xs)` leaves the pause out. A package lasts as long as its sequential tests added up, plus its
parallel phase. A sharder that balances the sum of all the tests balances the wrong number.

`conc` above 1 with children much longer than they are alone means that they fight for the cores.

In a proposal, quote the row, the line that orders the children, and its name from the list above. The
ceiling is a bound: estimate from the dependencies that stay.
