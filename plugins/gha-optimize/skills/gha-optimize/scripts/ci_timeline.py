#!/usr/bin/env python3
"""ci_timeline.py: one workflow run as a timeline that Perfetto opens, a row per job with its steps inside.

Usage:
    python3 ci_timeline.py <run-url-or-id> [-R owner/repo] [-o file]
    python3 ci_timeline.py --jobs <collect_runs.py's folder>/jobs/<run-id>.json [-o file]

Open the file at https://ui.perfetto.dev (Open trace file). It names jobs and steps, so treat it as
you treat the run's page. By default it goes to the user's cache.

A re-run draws its last attempt, or the one that the URL names, and only the jobs that ran in it. A
job's row has its wait for a runner as a `queued` slice, then the job with its steps nested. The label
has its duration and billed minutes, and a cross when it did not succeed. Steps that overlap (parallel
steps) get a row of their own, because slices on one row must nest.
"""
import argparse, json, os, re, sys
from ghdata import Unavailable, api, attempts, billed, fmt, folder, repository, run_jobs, ts

RUN_URL = re.compile(r"github\.com/([^/]+/[^/]+)/actions/runs/(\d+)(?:/attempts/(\d+))?")
PID = 1
OK = {"success", "skipped", "neutral"}


def slice_event(name, tid, start, end, origin, args=None):
    return {"ph": "X", "pid": PID, "tid": tid, "name": name, "ts": int((start - origin) * 1e6), "dur": int(max(end - start, 0) * 1e6), "args": args or {}}


def thread_meta(tid, name, order):
    return [
        {"ph": "M", "pid": PID, "tid": tid, "name": "thread_name", "args": {"name": name}},
        {"ph": "M", "pid": PID, "tid": tid, "name": "thread_sort_index", "args": {"sort_index": order}},
    ]


def step_rows(steps, job_start, job_end):
    """Each step that ran, clamped to its job, on the first row where it overlaps nothing."""
    rows, ends = [], []
    ran = [(s["name"], ts(s.get("started_at")), ts(s.get("completed_at")), s.get("conclusion")) for s in steps]
    for name, start, end, conclusion in sorted((r for r in ran if r[1] and r[2] and r[2] > r[1]), key=lambda r: r[1]):
        start, end = max(start, job_start), min(end, job_end)
        if end <= start:
            continue
        for i, last in enumerate(ends):
            if start >= last:
                rows[i].append((name, start, end, conclusion))
                ends[i] = end
                break
        else:
            rows.append([(name, start, end, conclusion)])
            ends.append(end)
    return rows


def build(info, started):
    """(Chrome trace object, summary text) of the jobs that ran in one attempt."""
    origin = min(ts(j.get("created_at") or j["started_at"]) for j in started)
    end = max(ts(j["completed_at"]) for j in started)
    minutes = sum(billed(j) for j in started)
    title = f"{info.get('name') or 'run'} {info.get('id', '')}".strip()

    events = [{"ph": "M", "pid": PID, "name": "process_name", "args": {"name": f"{title} · {fmt(end - origin)} · {minutes} billed min"}}]
    events += thread_meta(1, "run", 0)
    events.append(slice_event(title, 1, origin, end, origin, {"conclusion": info.get("conclusion"), "url": info.get("html_url")}))

    tid = 2
    for order, job in enumerate(sorted(started, key=lambda j: (ts(j["started_at"]), j["name"])), start=1):
        s, e = ts(job["started_at"]), ts(job["completed_at"])
        queued = ts(job.get("created_at"))
        mark = "" if job.get("conclusion") in OK else " ✗"
        label = f"{job['name']}{mark} · {fmt(e - s)} · {billed(job)} billed"
        job_tid = tid
        tid += 1
        events += thread_meta(job_tid, label, order * 100)
        if queued and queued < s:
            events.append(slice_event("queued", job_tid, queued, s, origin, {"seconds": s - queued}))
        events.append(slice_event(label, job_tid, s, e, origin, {"conclusion": job.get("conclusion"), "runner": job.get("runner_name"), "labels": job.get("labels")}))
        for i, row in enumerate(step_rows(job.get("steps") or [], s, e)):
            row_tid = job_tid
            if i:
                row_tid = tid
                tid += 1
                events += thread_meta(row_tid, f"{job['name']} (overlapping steps {i + 1})", order * 100 + i)
            for name, a, b, conclusion in row:
                step_mark = "" if conclusion in OK else " ✗"
                events.append(slice_event(f"{name}{step_mark} · {fmt(b - a)}", row_tid, a, b, origin, {"conclusion": conclusion}))
    last = max(started, key=lambda j: ts(j["completed_at"]))["name"]
    return {"traceEvents": events, "displayTimeUnit": "ms"}, f"{title}: {fmt(end - origin)} wall, {minutes} billed minutes, {len(started)} jobs; last to finish: {last}"


def main():
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("run", nargs="?")
    ap.add_argument("-R", dest="repo")
    ap.add_argument("--jobs", help="a jobs/<run-id>.json of collect_runs.py, instead of asking gh")
    ap.add_argument("-o", dest="out", help="default: ~/.cache/gha-optimize/<repo>/trace-<run>.json")
    args = ap.parse_args()
    wanted = None
    if args.jobs:
        with open(args.jobs) as f:
            data = json.load(f)
        info, jobs = {"id": data["run"]["databaseId"], "name": data["run"]["workflowName"], "conclusion": data["run"]["conclusion"]}, data["jobs"]
        out = args.out or os.path.join(os.path.dirname(args.jobs), "..", f"trace-{info['id']}.json")
    elif args.run:
        m = RUN_URL.search(args.run)
        try:
            repo, run, wanted = m.groups() if m else (repository(args.repo), args.run, None)
            info, jobs = api(f"repos/{repo}/actions/runs/{run}"), run_jobs(repo, run)
        except Unavailable as e:
            sys.exit(f"ci_timeline: {e}")
        out = args.out or folder(repo, f"trace-{run}.json")
    else:
        ap.error("give a run URL or id, or --jobs")
    ran = attempts(jobs)
    if not ran:
        sys.exit("ci_timeline: no job of this run ran")
    attempt = int(wanted or max(ran))
    if attempt not in ran:
        sys.exit(f"ci_timeline: no job ran in attempt {attempt}; these have some: {', '.join(map(str, ran))}")
    if max(ran) > 1 and not args.out:
        out = out.replace(".json", f"-attempt-{attempt}.json")
    trace, summary = build(info, ran[attempt])
    os.makedirs(os.path.dirname(os.path.abspath(out)), exist_ok=True)
    with open(out, "w") as f:
        json.dump(trace, f)
    print(summary + (f" (attempt {attempt} of {max(ran)})" if max(ran) > 1 else ""))
    print(f"open at https://ui.perfetto.dev: {os.path.normpath(out)}")


if __name__ == "__main__":
    main()
