#!/usr/bin/env python3
"""collect_test_logs.py: the per-test evidence of a workflow's runs. Each job's log and, with -a, the
artifacts that hold JUnit XML or `go test -json`.

Usage:
    python3 collect_test_logs.py -w workflow [-R owner/repo] [-e event] [-n runs] [-J regex] [-a glob] [-o folder]

Read-only. Every attempt of a run is read, because the log of a failure that a re-run fixed belongs to
an earlier attempt. The last line of standard output is the folder; give it to test_signals.py. It
fails when it could read nothing, and names each log it could not read.
"""
import argparse, json, os, re, shutil, sys
from collections import Counter
from concurrent.futures import ThreadPoolExecutor
from ghdata import Unavailable, attempts, folder, gh, list_runs, raw, repository, run_jobs


def fetch_log(repo, job, path):
    entry = {"job": job["name"], "attempt": job.get("run_attempt") or 1, "conclusion": job["conclusion"]}
    if not os.path.exists(path):
        try:
            body = raw(f"repos/{repo}/actions/jobs/{job['id']}/logs")
        except Unavailable as e:
            return {**entry, "error": str(e)}
        with open(path + ".part", "wb") as f:
            f.write(body)
        os.replace(path + ".part", path)
    return {**entry, "file": os.path.basename(path)}


def fetch_artifacts(repo, run, glob, target):
    shutil.rmtree(target, ignore_errors=True)  # gh refuses to write over what an earlier call left
    try:
        gh("run", "download", str(run), "-R", repo, "-p", glob, "-D", target)
        return None
    except Unavailable as e:
        return str(e)


def main():
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("-w", dest="workflow", required=True, help="name or .yml file: one workflow is one population")
    ap.add_argument("-R", dest="repo", help="default: the current directory's repository")
    ap.add_argument("-e", dest="event")
    ap.add_argument("-n", dest="limit", type=int, default=10, help="completed runs (default 10)")
    ap.add_argument("-J", dest="jobs", default="", help="only jobs whose name matches this regular expression")
    ap.add_argument("-a", dest="artifacts", help="also download the artifacts that match this glob")
    ap.add_argument("-o", dest="out", help="default: ~/.cache/gha-optimize/<repo>/tests-<workflow>")
    args = ap.parse_args()
    lost, read = Counter(), 0
    try:
        repo = repository(args.repo)
        out = args.out or folder(repo, f"tests-{args.workflow}")
        runs = list_runs(repo, args.limit, args.workflow, args.event, status="completed")
        with ThreadPoolExecutor(4) as pool:
            for run in runs:
                here = os.path.join(out, str(run["databaseId"]))
                os.makedirs(here, exist_ok=True)
                ran = [j for jobs in attempts(run_jobs(repo, run["databaseId"])).values() for j in jobs if re.search(args.jobs, j["name"])]
                run["logs"] = list(pool.map(lambda j: fetch_log(repo, j, os.path.join(here, f"{j['id']}.log")), ran))
                errors = [log["error"] for log in run["logs"] if "error" in log]
                read += len(run["logs"]) - len(errors)
                if args.artifacts:
                    error = fetch_artifacts(repo, run["databaseId"], args.artifacts, os.path.join(here, "artifacts"))
                    run["artifacts"] = {"error": error}
                    read += error is None
                    errors += [error] if error else []
                lost.update(errors)
                print(f"{run['databaseId']}: {len(run['logs'])} jobs, {len(errors)} not read", file=sys.stderr)
    except Unavailable as e:
        sys.exit(f"collect_test_logs: {e}")
    for e, n in lost.items():
        print(f"not read, {n} times: {e}", file=sys.stderr)
    if not read:
        sys.exit(f"collect_test_logs: nothing was read from {len(runs)} runs of {args.workflow} in {repo}")
    with open(os.path.join(out, "runs.json"), "w") as f:
        json.dump(runs, f, indent=1)
    print(out)


if __name__ == "__main__":
    main()
