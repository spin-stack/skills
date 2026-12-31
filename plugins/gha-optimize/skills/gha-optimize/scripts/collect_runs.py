#!/usr/bin/env python3
"""collect_runs.py: a repository's Actions history (runs, jobs, steps) and what blocks its merges, as JSON.

Usage:
    python3 collect_runs.py [-R owner/repo] [-w workflow] [-e event] [-b branch] [-n runs] [-j runs] [-o folder]

Read-only. The last line of standard output is the folder; give it to gha_metrics.py. It holds:
    collection.json       repository, filters, required checks, merge queue, and what could not be read
    runs.json             the runs of this collection, the only ones the readers use
    jobs/<run-id>.json    a run with the jobs and steps of all its attempts (kept, and fetched again
                          only when the run changed)
"""
import argparse, json, os, sys
from collections import Counter
from concurrent.futures import ThreadPoolExecutor
from ghdata import Unavailable, api, folder, list_runs, repository, run_jobs


def protection(repo):
    """What blocks a merge into the default branch, from two endpoints that need only read access.

    `branches/<branch>/protection` needs an admin and answers 404 to others, so it is not asked.
    """
    branch = api(f"repos/{repo}")["default_branch"]
    out = {"default_branch": branch, "required_checks": [], "merge_queue": None, "unavailable": {}}
    checks = []
    try:
        classic = api(f"repos/{repo}/branches/{branch}").get("protection") or {}
        checks += (classic.get("required_status_checks") or {}).get("contexts") or []
    except Unavailable as e:
        out["unavailable"]["branch protection"] = str(e)
    try:
        for rule in api(f"repos/{repo}/rules/branches/{branch}?per_page=100"):
            if rule["type"] == "required_status_checks":
                checks += [c["context"] for c in rule["parameters"]["required_status_checks"]]
            if rule["type"] == "merge_queue":
                out["merge_queue"] = rule["parameters"]
    except Unavailable as e:
        out["unavailable"]["rulesets"] = str(e)
    out["required_checks"] = sorted(set(checks))
    return out


def fetch_jobs(repo, run, path):
    """None, or why the run's jobs could not be read."""
    if os.path.exists(path):
        with open(path) as f:
            if json.load(f)["run"]["updatedAt"] == run["updatedAt"]:
                return None
    try:
        jobs = run_jobs(repo, run["databaseId"])
    except Unavailable as e:
        return str(e)
    with open(path + ".part", "w") as f:
        json.dump({"run": run, "jobs": jobs}, f)
    os.replace(path + ".part", path)
    return None


def main():
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("-R", dest="repo", help="default: the current directory's repository")
    ap.add_argument("-w", dest="workflow", help="name or .yml file")
    ap.add_argument("-e", dest="event", help="pull_request, push, merge_group, schedule...")
    ap.add_argument("-b", dest="branch")
    ap.add_argument("-n", dest="limit", type=int, default=100, help="runs to list (default 100)")
    ap.add_argument("-j", dest="jobs_max", type=int, help="most recent runs to read jobs for (default: all listed)")
    ap.add_argument("-o", dest="out", help="default: ~/.cache/gha-optimize/<repo>/runs")
    args = ap.parse_args()
    try:
        repo = repository(args.repo)
        runs = list_runs(repo, args.limit, args.workflow, args.event, args.branch)
        collection = {"repo": repo, "workflow": args.workflow, "event": args.event, "branch": args.branch, **protection(repo)}
    except Unavailable as e:
        sys.exit(f"collect_runs: {e}")
    if not runs:
        sys.exit(f"collect_runs: {repo} has no run that matches")

    out = args.out or folder(repo, "runs")
    os.makedirs(os.path.join(out, "jobs"), exist_ok=True)
    completed = [r for r in runs if r["status"] == "completed"][: args.jobs_max]
    with ThreadPoolExecutor(4) as pool:
        errors = pool.map(lambda r: fetch_jobs(repo, r, os.path.join(out, "jobs", f"{r['databaseId']}.json")), completed)
        missing = {str(r["databaseId"]): e for r, e in zip(completed, errors) if e}
    collection["runs_without_jobs"] = missing
    for name, data in (("runs.json", runs), ("collection.json", collection)):
        with open(os.path.join(out, name), "w") as f:
            json.dump(data, f, indent=1)

    print(f"{repo}: {len(runs)} runs listed, jobs read for {len(completed) - len(missing)} of {len(completed)} completed", file=sys.stderr)
    for what, e in collection["unavailable"].items():
        print(f"not read: {what}: {e}", file=sys.stderr)
    for e, n in Counter(missing.values()).items():
        print(f"not read: the jobs of {n} runs: {e}", file=sys.stderr)
    if completed and len(missing) == len(completed):
        sys.exit("collect_runs: no run's jobs could be read")
    print(out)


if __name__ == "__main__":
    main()
