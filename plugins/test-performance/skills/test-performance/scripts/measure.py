#!/usr/bin/env python3
"""Measure a test command, or an old and a new one against each other.

    measure.py [-n RUNS] [--refuse REGEX] [--logs DIR] 'COMMAND' ['NEW COMMAND']

Each command is one shell string. Each gets a first run that is reported and not counted, then
RUNS runs (5 by default), the old and the new in turn. It prints the median and the range of the
wall time, the CPU time, the largest process and all processes at once, and how many tests passed.
With two commands it says which changes are real: runs of equal cost would split that way less
than one time in a hundred. Five runs a side is the fewest that can show it.

It stops when a command fails, when a result came from a cache, when no test ran, or when two runs
of one command passed a different number of tests. None of those is a measurement.

Memory needs Linux. All processes at once also needs control groups v2 and systemd-run.
"""

import argparse
import functools
import math
import os
import pathlib
import re
import statistics
import subprocess
import sys
import threading
import time

CACHED = r"^ok .*\(cached\)"
MIB = 1024 * 1024
CGROUPS = pathlib.Path("/sys/fs/cgroup")
INSIDE = "TEST_PERFORMANCE_SCOPE"
ANSI = re.compile(r"\x1b\[[0-9;]*m")

ROWS = [
    ("wall", "wall s", 2),
    ("cpu", "CPU s", 2),
    ("largest", "largest process MiB", 0),
    ("held", "all processes at once MiB", 0),
    ("peak", "the same plus file cache MiB", 0),
]


def tests_passed(log):
    """How many tests passed, from what go test -v, pytest, cargo, Vitest and Jest print."""
    go = len(re.findall(r"^\s*--- PASS: ", log, re.M))
    if go:
        return go
    lines = [line for line in log.splitlines() if not re.match(r"\s*Test (Files|Suites)[ :]", line)]
    counts = [int(n) for line in lines for n in re.findall(r"\b(\d+) passed\b", line)]
    if counts:
        return sum(counts)
    return 0 if "no tests to run" in log else None


def enter_scope():
    """Run this program again in a control group of its own, or return why that cannot be done."""
    if os.environ.pop(INSIDE, None):
        return None
    if not (CGROUPS / "cgroup.controllers").exists():
        return "no control groups v2 here"
    user = [] if os.geteuid() == 0 else ["--user"]
    scope = ["systemd-run", *user, "--scope", "--quiet", "--collect", "-p", "Delegate=yes", "--"]
    try:
        probe = subprocess.run([*scope, "true"], capture_output=True, text=True)
    except FileNotFoundError:
        return "no systemd-run here"
    if probe.returncode:
        return (probe.stderr.strip() or "systemd-run failed").splitlines()[-1]
    os.environ[INSIDE] = "1"
    sys.stdout.flush()
    os.execvp(scope[0], [*scope, sys.executable, "-B", *sys.argv])


def split_scope():
    """Make room for a group per run: a group that holds processes gives no memory to its children."""
    path = pathlib.Path("/proc/self/cgroup").read_text().strip().split("::", 1)[1]
    scope = CGROUPS / path.lstrip("/")
    (scope / "measure").mkdir()
    (scope / "measure/cgroup.procs").write_text(str(os.getpid()))
    (scope / "cgroup.subtree_control").write_text("+memory")
    return scope


def number(path):
    return int(path.read_text()) if path.exists() else 0


def fields(path):
    return {key: int(value) for key, value in map(str.split, path.read_text().splitlines())}


def held(group):
    """Bytes the kernel cannot take back: all that is charged to the group but the file cache."""
    now = number(group / "memory.current") + number(group / "memory.swap.current")
    stat = fields(group / "memory.stat")
    return now - (stat["file"] - stat["shmem"]) - stat["slab_reclaimable"]


def run(command, log, scope):
    """One run of a command: its numbers and what it left running."""
    group = scope / log.stem if scope else None
    if group:
        group.mkdir()
    ended, high = threading.Event(), [0]

    def sample():
        while not ended.wait(0.02):
            high[0] = max(high[0], held(group))

    sampler = threading.Thread(target=sample, daemon=True)
    with log.open("w") as out:
        start = time.monotonic()
        child = subprocess.Popen(
            ["sh", "-c", command],
            stdin=subprocess.DEVNULL,
            stdout=out,
            stderr=out,
            preexec_fn=(lambda: (group / "cgroup.procs").write_text("0")) if group else None,
        )
        if group:
            sampler.start()
        _, status, usage = os.wait4(child.pid, 0)
        wall = time.monotonic() - start
        child.returncode = os.waitstatus_to_exitcode(status)
        ended.set()

    got = {
        "exit": child.returncode,
        "log": ANSI.sub("", log.read_text(errors="replace")),
        "left": 0,
        "wall": wall,
        "cpu": usage.ru_utime + usage.ru_stime,
        "largest": usage.ru_maxrss / 1024 if sys.platform == "linux" else None,
        "held": None,
        "peak": None,
    }
    got["tests"] = tests_passed(got["log"])
    if group:
        sampler.join()
        got["cpu"] = fields(group / "cpu.stat")["usage_usec"] / 1e6
        got["held"] = high[0] / MIB or None
        got["peak"] = number(group / "memory.peak") / MIB or None
        got["left"] = len((group / "cgroup.procs").read_text().split())
        (group / "cgroup.kill").write_text("1")
        while fields(group / "cgroup.events")["populated"]:
            time.sleep(0.01)
        group.rmdir()
    return got


def fault(got, first, refuse):
    """Why a run is not a measurement, or None."""
    if got["exit"]:
        return f"the command ended with status {got['exit']}"
    found = re.search(refuse, got["log"], re.M)
    if found:
        return f"nothing was measured, the output says {' '.join(found.group(0).split())!r}"
    if got["tests"] == 0:
        return "no test ran"
    if first and got["tests"] != first["tests"]:
        return f"{got['tests']} tests passed, and {first['tests']} in the first run"
    return None


@functools.cache
def orders(m, n, inversions):
    """Ways to interleave m and n values so that this many pairs are out of order."""
    if inversions < 0:
        return 0
    if not m or not n:
        return int(inversions == 0)
    return orders(m - 1, n, inversions - n) + orders(m, n - 1, inversions)


def chance(old, new):
    """How often runs of equal cost would separate this much (exact Mann-Whitney, two-sided)."""
    pairs = len(old) * len(new)
    wins = sum((a > b) + (a == b) / 2 for a in old for b in new)
    least = math.ceil(min(wins, pairs - wins))
    ways = sum(orders(len(old), len(new), i) for i in range(least + 1))
    return min(1, 2 * ways / math.comb(len(old) + len(new), len(old)))


def change(old, new):
    if len(old) < 5:
        return "fewer than 5 runs: no verdict"
    if chance(old, new) > 0.01:
        return "no measurable difference"
    before = statistics.median(old)
    return f"{(statistics.median(new) - before) / before:+.1%}"


def report(sides):
    """The table, from {name: runs}: a line for each number, a column for each command."""
    both = ["change"] if len(sides) == 2 else []
    rows = [["", *sides, *both], ["---"] * (1 + len(sides) + len(both))]
    for key, label, digits in ROWS:
        values = [[got[key] for got in runs] for runs in sides.values()]
        if None in sum(values, []):
            rows.append([label, *["not measured"] * len(sides), *[""] * len(both)])
            continue
        cells = [f"{statistics.median(v):.{digits}f} ({min(v):.{digits}f} to {max(v):.{digits}f})" for v in values]
        rows.append([label, *cells, *([change(*values)] if both else [])])
    counts = [runs[0]["tests"] for runs in sides.values()]
    same = ["same" if counts[0] == counts[-1] else "NOT THE SAME TESTS"] if both else []
    rows.append(["tests passed", *["not recognized" if c is None else str(c) for c in counts], *same])
    return "\n".join("| " + " | ".join(row) + " |" for row in rows)


def main():
    parser = argparse.ArgumentParser(
        description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter
    )
    parser.add_argument("command", nargs="+", metavar="COMMAND", help="one, or the old and the new")
    parser.add_argument("-n", type=int, default=5, metavar="RUNS", help="runs a side (default 5)")
    parser.add_argument("--refuse", default=CACHED, metavar="REGEX", help="output that voids a run (default %(default)s)")
    parser.add_argument("--logs", type=pathlib.Path, metavar="DIR", help="where the outputs go")
    args = parser.parse_args()
    if len(args.command) > 2 or args.n < 1:
        parser.error("give one command or two, each as one quoted string, and at least one run")

    scope, missing = None, enter_scope()
    if not missing:
        try:
            scope = split_scope()
        except OSError as error:
            missing = str(error)
    cache = pathlib.Path(os.environ.get("XDG_CACHE_HOME") or pathlib.Path.home() / ".cache")
    logs = args.logs or cache / "test-performance" / time.strftime("%Y%m%d-%H%M%S")
    logs.mkdir(parents=True, exist_ok=True)

    commands = dict(zip(["command"] if len(args.command) == 1 else ["old", "new"], args.command))
    for name, command in commands.items():
        print(f"{name}: {command}")
    load, cores = os.getloadavg()[0], os.cpu_count()
    print(f"Load {load:.1f} on {cores} cores. Outputs in {logs}")
    if load > cores / 2:
        print("The machine is busy: wall time says little now, CPU time says more.")
    if missing:
        print(f"All processes at once cannot be measured: {missing}.")

    sides = {name: [] for name in commands}
    for turn in range(args.n + 1):
        for name, command in commands.items():
            log = logs / f"{name}-{turn}.log"
            got = run(command, log, scope)
            why = fault(got, next(iter(sides[name]), None), args.refuse)
            if why:
                print(f"\nStopped at {name}, run {turn}: {why}. The end of {log}:")
                print("\n".join(got["log"].splitlines()[-15:]))
                return 1
            if got["left"]:
                print(f"{name}, run {turn}: ended {got['left']} processes that it left running.")
            if turn:
                sides[name].append(got)
            else:
                print(f"{name}, first run, not counted: wall {got['wall']:.2f} s, CPU {got['cpu']:.2f} s")
    print("\n" + report(sides))
    return 0


if __name__ == "__main__":
    sys.exit(main())
