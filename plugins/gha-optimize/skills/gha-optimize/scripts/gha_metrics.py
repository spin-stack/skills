#!/usr/bin/env python3
"""gha_metrics.py: a CI baseline from the folder that collect_runs.py printed.

Usage:
    python3 gha_metrics.py <folder> [--event EV] [--workflow NAME] [--split-at ISO_TIME] [--legs] [--top N] [--json]

Tables, each split by event and workflow, because their runs are different populations:
  Wait per commit   until every required check is green, minutes and billed minutes, and the chain of
                    jobs that decided it (a job starts its link when the one before it ends)
  Runs              duration, wait for a runner, minutes, failures, re-runs, superseded runs
  Jobs              duration, wait for a runner, slowest matrix leg
  Phases            setup, checkout, install, build, test... of each job, from its step names
  Failures          jobs that failed, and commits on which the same job failed and passed
  After a failure   what a run went on spending after its first failed job (references/fail-fast.md)

Durations come only from first attempts that ended green, and from jobs that ran. Failed, cancelled,
skipped and re-run work is counted apart, and all of it counts as minutes. --split-at compares the
runs created before a time with those after it. --legs keeps matrix legs apart, for legs on
different runners.
"""
import argparse, json, os, re, sys
from collections import Counter, defaultdict
from ghdata import FAILED, attempts, billed, fmt, pct, queued, seconds, ts

MATRIX = re.compile(r"\s*\([^()]*\)\s*$")

# The word that comes first in a step's name decides, so a verb wins over its object: "Install test
# tools" installs, "Upload test results" uploads. At the same place, the row that comes first wins.
PHASES = [(name, re.compile(rx, re.I)) for name, rx in [
    ("post", r"^post |^complete job$|^stop containers"),
    ("runner", r"^set up job$|^set up runner|^initialize containers|^pull .*image"),
    ("checkout", r"\bcheckout\b|\bcheck out\b|\bgit (clone|fetch)\b"),
    ("save", r"\bactions/cache/save\b|\bsave\b|\bupload|\bpublish|\bpush\b|\bcodecov|\bcoveralls"),
    ("restore", r"\bcache\b|\brestore\b|\bdownload-artifact\b|\bdownload artifact"),
    ("install", r"\bset-?up\b|\bset up\b|\binstall|\bnpm ci\b|\bapt(-get)?\b|\bbrew\b|\bgo mod download\b|\bcargo fetch\b"
                r"|\bdocker pull\b|\buv sync\b|\btoolchain\b|\b(yarn|pnpm|bundle|dependencies)$"),
    ("build", r"\bbuild|\bcompil|\bgenerat|\bcodegen\b|\bbundl(e|ing)\b(?! exec)|\btsc\b|\btype-?check|\bprisma\b|\bmigrat"),
    ("test", r"\be2e\b|\bpytest\b|\bvitest\b|\w*tests?\b|\btesting\b|\brspec\b|\bspecs?\b|\bjest\b|\bcypress\b|\bplaywright\b"
             r"|\w*lint\b|\bruff\b|\bvet\b|\bcheck|\bverify\b|\bvalidat"),
]]


def phase(step):
    found = [(m.start(), i) for i, (_, rx) in enumerate(PHASES) if (m := rx.search(step or ""))]
    return PHASES[min(found)[1]][0] if found else "other"


def load(folder):
    try:
        with open(os.path.join(folder, "collection.json")) as f:
            collection = json.load(f)
        with open(os.path.join(folder, "runs.json")) as f:
            runs = json.load(f)
    except FileNotFoundError as e:
        sys.exit(f"gha_metrics: {e.filename} is missing: run collect_runs.py and give the folder it prints")
    for run in runs:
        path = os.path.join(folder, "jobs", f"{run['databaseId']}.json")
        run["attempts"] = None
        if str(run["databaseId"]) not in collection["runs_without_jobs"] and os.path.exists(path):
            with open(path) as f:
                run["all_jobs"] = json.load(f)["jobs"]
            run["attempts"] = attempts(run["all_jobs"])
            # Not always number 1: the approval of a fork's run counts as an attempt without jobs.
            run["first"] = min(run["attempts"], default=None)
    return collection, runs


def span(jobs):
    """From the first job's creation to the last job's end."""
    return max(ts(j["completed_at"]) for j in jobs) - min(ts(j.get("created_at") or j["started_at"]) for j in jobs)


def first_jobs(run):
    return run["attempts"].get(run["first"], [])


def first_result(run):
    """How the first attempt ended. The run itself only says how the last one did."""
    if not run["attempts"]:
        return "no job ran"
    if len(run["attempts"]) == 1:
        return "failed" if run["conclusion"] in FAILED else run["conclusion"]
    ends = {j["conclusion"] for j in first_jobs(run)}
    return "failed" if ends & FAILED else "cancelled" if "cancelled" in ends else "success"


def minutes(jobs):
    return sum(seconds(j) for j in jobs) / 60


def every(run):
    return [j for jobs in run["attempts"].values() for j in jobs]


def chain(last, jobs):
    """The jobs of a run that led to `last`: before each, the job that ended last before it was created."""
    links = [last]
    while True:
        created = ts(links[-1].get("created_at") or links[-1]["started_at"])
        before = [j for j in jobs if j not in links and ts(j["completed_at"]) <= created + 1]
        if not before:
            return " → ".join(j["name"] for j in reversed(links))
        links.append(max(before, key=lambda j: ts(j["completed_at"])))


def commits(runs, required):
    """One commit's runs of one event are what a person waits for, so they are measured together.

    A check that ran twice for a commit counts the first time.
    """
    by_commit = defaultdict(list)
    for run in runs:
        by_commit[run["headSha"]].append(run)
    waits, chains, red, incomplete, mins, bills = [], Counter(), 0, 0, [], []
    for group in by_commit.values():
        if any(r["attempts"] is None for r in group) or not any(r["attempts"] for r in group):
            incomplete += 1
            continue
        ran = [j for r in group for j in every(r)]
        mins.append(minutes(ran))
        bills.append(sum(billed(j) for j in ran))
        checks = {}
        for run in sorted(group, key=lambda r: r["createdAt"]):
            for job in run["all_jobs"]:
                if (job.get("run_attempt") or 1) == run["first"] and (job["name"] in required or not required and job["conclusion"] != "skipped"):
                    checks.setdefault(job["name"], (job, run))
        if any(job["conclusion"] in FAILED | {"cancelled"} for job, _ in checks.values()):
            red += 1
        elif not checks or required - set(checks):
            incomplete += 1
        else:
            last, run = max(checks.values(), key=lambda c: ts(c[0]["completed_at"]))
            began = min(ts(j.get("created_at") or j["started_at"]) for r in group for j in first_jobs(r))
            waits.append(ts(last["completed_at"]) - began)
            chains[chain(last, first_jobs(run))] += 1
    return {"commits": len(by_commit), "green": len(waits), "red": red, "incomplete": incomplete,
            "wait_p50": pct(waits, 50), "wait_p90": pct(waits, 90), "wait_max": max(waits, default=None),
            "runner_min_p50": pct(mins, 50), "runner_min_mean": sum(mins) / len(mins) if mins else None,
            "billed_min_p50": pct(bills, 50), "billed_min_mean": sum(bills) / len(bills) if bills else None,
            "chains": chains.most_common(5)}


def superseded(runs):
    """Runs of a branch that were alive when the next commit's run was created, and their minutes after that."""
    n, mins = 0, 0.0
    by_branch = defaultdict(list)
    for run in runs:
        by_branch[run["headBranch"]].append(run)
    for group in by_branch.values():
        group.sort(key=lambda r: r["createdAt"])
        for old, new in zip(group, group[1:]):
            pushed = ts(new["createdAt"])
            after = [ts(j["completed_at"]) - max(ts(j["started_at"]), pushed) for j in every(old) if ts(j["completed_at"]) > pushed]
            if after and old["headSha"] != new["headSha"]:
                n, mins = n + 1, mins + sum(after) / 60
    return n, mins


def workflow_row(runs):
    results = Counter(first_result(r) for r in runs)
    green = [span(first_jobs(r)) for r in runs if first_result(r) == "success"]
    waits = [queued(j) for r in runs for j in every(r)]
    mins = [minutes(every(r)) for r in runs if r["attempts"]]
    n, late = superseded(runs)
    return {"runs": len(runs), "green": results["success"], "p50": pct(green, 50), "p90": pct(green, 90), "max": max(green, default=None),
            "queue_p50": pct(waits, 50), "queue_p90": pct(waits, 90),
            "runner_min_p50": pct(mins, 50), "runner_min_mean": sum(mins) / len(mins) if mins else None,
            "failed": results["failed"], "cancelled": results["cancelled"], "no_job_ran": results["no job ran"],
            "re_run": sum(1 for r in runs if len(r["attempts"]) > 1), "superseded": n, "superseded_min": late}


def after_failure(runs):
    first_at, spent, alive, names = [], [], [], Counter()
    for jobs in [jobs for r in runs for jobs in r["attempts"].values()]:
        red = [j for j in jobs if j["conclusion"] in FAILED]
        if not red:
            continue
        culprit = min(red, key=lambda j: ts(j["completed_at"]))
        at = ts(culprit["completed_at"])
        late = [ts(j["completed_at"]) - max(ts(j["started_at"]), at) for j in jobs if ts(j["completed_at"]) > at]
        first_at.append(at - min(ts(j.get("created_at") or j["started_at"]) for j in jobs))
        spent.append(sum(late) / 60)
        alive.append(len(late))
        names[culprit["name"]] += 1
    if not first_at:
        return None
    return {"failed": len(first_at), "first_p50": pct(first_at, 50), "first_p90": pct(first_at, 90), "after_mean": sum(spent) / len(spent),
            "after_total": sum(spent), "jobs_after_mean": sum(alive) / len(alive), "fails_first": names.most_common(3)}


def groups(jobs, group_of):
    out = defaultdict(list)
    for job in jobs:
        out[group_of(job["name"])].append(job)
    return out


def job_rows(runs, group_of):
    rows = defaultdict(lambda: {"jobs": [], "slowest": [], "phases": defaultdict(list)})
    for run in runs:
        for name, legs in groups(first_jobs(run), group_of).items():
            times = [seconds(j) for j in legs if j["conclusion"] == "success"]
            if len(times) > 1:
                rows[name]["slowest"].append(max(times))
        for job in every(run):
            row = rows[group_of(job["name"])]
            row["jobs"].append(job)
            if job["conclusion"] != "success":
                continue
            by_phase = defaultdict(float)
            for step in job.get("steps") or []:
                if step.get("started_at") and step.get("completed_at"):
                    by_phase[phase(step["name"])] += seconds(step)
            for name, s in by_phase.items():
                row["phases"][name].append(s)
    out = {}
    for name, row in rows.items():
        green = [seconds(j) for j in row["jobs"] if j["conclusion"] == "success"]
        waits = [queued(j) for j in row["jobs"]]
        out[name] = {"ran": len(row["jobs"]), "green": len(green), "p50": pct(green, 50), "p90": pct(green, 90), "max": max(green, default=None),
                     "queue_p50": pct(waits, 50), "queue_p90": pct(waits, 90), "runner_min_total": minutes(row["jobs"]),
                     "slowest_leg_p50": pct(row["slowest"], 50), "slowest_leg_p90": pct(row["slowest"], 90),
                     "phases": {k: {"p50": pct(v, 50), "p90": pct(v, 90), "share": sum(v) / sum(green) if sum(green) else 0} for k, v in row["phases"].items()}}
    return out


def failure_rows(runs):
    """By full job name: one red matrix leg beside a green one is not a flake."""
    ends, by_commit = defaultdict(Counter), defaultdict(set)
    for run in runs:
        for job in every(run):
            end = "failed" if job["conclusion"] in FAILED else job["conclusion"]
            ends[job["name"]][end] += 1
            by_commit[(job["name"], run["headSha"])].add(end)
    both = Counter(name for (name, _), seen in by_commit.items() if {"failed", "success"} <= seen)
    return {name: {"failed": c["failed"], "passed": c["success"], "commits_with_both": both[name]} for name, c in ends.items() if c["failed"]}


def analyze(collection, runs, label="", legs=False, whole=True):
    """`whole` is false when a workflow filter hides part of what a commit runs."""
    done = [r for r in runs if r["status"] == "completed"]
    measured = [r for r in done if r["attempts"] is not None]
    out = {"label": label, "runs": len(runs), "measured": len(measured), "commits": {}, "workflows": {}, "jobs": {}, "failures": {}, "after_failure": {}}
    if whole:
        for event in sorted({r["event"] for r in measured}):
            out["commits"][event] = commits([r for r in runs if r["event"] == event], set(collection["required_checks"]))
    for wf, event in sorted({(r["workflowName"], r["event"]) for r in measured}):
        mine = [r for r in measured if (r["workflowName"], r["event"]) == (wf, event)]
        key = f"{wf} [{event}]"
        out["workflows"][key] = workflow_row(mine)
        out["jobs"][key] = job_rows(mine, (lambda n: n) if legs else (lambda n: MATRIX.sub("", n) or n))
        out["failures"][key] = failure_rows(mine)
        out["after_failure"][key] = after_failure(mine)
    return out


def table(title, head, rows):
    if not rows:
        return
    print(f"\n### {title}\n\n| {' | '.join(head)} |\n|{'---|' * len(head)}")
    for row in rows:
        print("| " + " | ".join("-" if c is None else f"{c:.1f}" if isinstance(c, float) else str(c) for c in row) + " |")


def render(collection, a, top):
    print(f"\n## {a['label'] or 'All runs'}: {a['runs']} runs, {a['measured']} measured")
    what = "every required check" if collection["required_checks"] else "every check, because no required check is known"
    table(f"Wait per commit, until {what} is green at the first attempt",
          ["event", "commits", "green", "wait p50", "p90", "max", "red", "incomplete", "runner-min p50", "mean", "billed min p50", "mean"],
          [[e, c["commits"], c["green"], fmt(c["wait_p50"]), fmt(c["wait_p90"]), fmt(c["wait_max"]), c["red"], c["incomplete"],
            c["runner_min_p50"], c["runner_min_mean"], c["billed_min_p50"], c["billed_min_mean"]] for e, c in a["commits"].items()])
    table("What decided that wait: the chain of jobs that ends last", ["event", "commits", "chain"],
          [[e, n, names] for e, c in a["commits"].items() for names, n in c["chains"]])
    table("Runs (duration: green at the first attempt)",
          ["workflow [event]", "runs", "green", "p50", "p90", "max", "queue p50", "p90", "runner-min p50", "mean", "failed", "cancelled", "no job ran", "re-run", "superseded", "min after the newer push"],
          [[k, w["runs"], w["green"], fmt(w["p50"]), fmt(w["p90"]), fmt(w["max"]), fmt(w["queue_p50"]), fmt(w["queue_p90"]), w["runner_min_p50"], w["runner_min_mean"],
            w["failed"], w["cancelled"], w["no_job_ran"], w["re_run"], w["superseded"], w["superseded_min"]] for k, w in a["workflows"].items()])
    jobs = sorted(((k, n, j) for k, rows in a["jobs"].items() for n, j in rows.items()), key=lambda r: -r[2]["runner_min_total"])
    hidden, jobs = jobs[top:], jobs[:top]
    table("Jobs (duration: green)", ["workflow [event]", "job", "ran", "green", "p50", "p90", "max", "queue p50", "p90", "runner-min total", "slowest leg p50", "p90"],
          [[k, n, j["ran"], j["green"], fmt(j["p50"]), fmt(j["p90"]), fmt(j["max"]), fmt(j["queue_p50"]), fmt(j["queue_p90"]), j["runner_min_total"],
            fmt(j["slowest_leg_p50"]), fmt(j["slowest_leg_p90"])] for k, n, j in jobs])
    if hidden:
        print(f"\n{len(hidden)} more jobs, {sum(j['runner_min_total'] for _, _, j in hidden):.0f} runner-minutes: --top shows them.")
    names = [n for n, _ in PHASES] + ["other"]
    cell = lambda p: f"{fmt(p['p50'])} / {fmt(p['p90'])} / {p['share']:.0%}" if p else "-"
    table("Phases of green jobs (p50 / p90 / share of the job)", ["workflow [event]", "job", *names],
          [[k, n, *(cell(j["phases"].get(p)) for p in names)] for k, n, j in jobs if j["phases"]])
    if jobs:
        print("\nPhases are guessed from step names. A script that does everything is `other`: read its log.")
    table("Failures", ["workflow [event]", "job", "failed", "passed", "commits with both (flake?)"],
          [[k, n, f["failed"], f["passed"], f["commits_with_both"]] for k, rows in a["failures"].items() for n, f in sorted(rows.items(), key=lambda kv: -kv[1]["failed"])])
    table("After the first failed job", ["workflow [event]", "failed attempts", "first failure p50", "p90", "runner-min after it, mean", "total", "jobs still to end, mean", "fails first"],
          [[k, f["failed"], fmt(f["first_p50"]), fmt(f["first_p90"]), f["after_mean"], f["after_total"], f["jobs_after_mean"],
            ", ".join(f"{n} ×{c}" for n, c in f["fails_first"])] for k, f in a["after_failure"].items() if f])


def main():
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("folder")
    ap.add_argument("--event")
    ap.add_argument("--workflow", help="part of the workflow's name")
    ap.add_argument("--split-at", help="ISO 8601 time, UTC when it has no zone")
    ap.add_argument("--legs", action="store_true", help="do not group the legs of a matrix")
    ap.add_argument("--top", type=int, default=20, help="jobs to print, by minutes (default 20)")
    ap.add_argument("--json", action="store_true")
    args = ap.parse_args()
    collection, runs = load(args.folder)
    if args.event:
        runs = [r for r in runs if r["event"] == args.event]
    if args.workflow:
        runs = [r for r in runs if args.workflow.lower() in r["workflowName"].lower()]
    if not runs:
        sys.exit("gha_metrics: no run left after the filters")
    parts = [("", runs)]
    if args.split_at:
        cut = ts(args.split_at)
        parts = [(f"Before {args.split_at}", [r for r in runs if ts(r["createdAt"]) < cut]),
                 (f"After {args.split_at}", [r for r in runs if ts(r["createdAt"]) >= cut])]
    whole = not (args.workflow or collection["workflow"])
    results = [analyze(collection, rs, label, args.legs, whole) for label, rs in parts]
    if args.json:
        print(json.dumps({"collection": collection, "results": results}, indent=1))
        return
    checks, lost = collection["required_checks"], collection["unavailable"]
    print(f"# GitHub Actions baseline: {collection['repo']}\n")
    print(f"Required checks on {collection['default_branch']}: {', '.join(checks) or ('unknown' if lost else 'none')}")
    for what, e in lost.items():
        print(f"Not read: {what}, so a required check can be missing here: {e}")
    if collection["runs_without_jobs"]:
        print(f"Not read: the jobs of {len(collection['runs_without_jobs'])} runs, which are in no number below")
    if not whole:
        print("The wait per commit is left out: a workflow filter hides part of what a commit runs.")
    for a in results:
        render(collection, a, args.top)


if __name__ == "__main__":
    main()
