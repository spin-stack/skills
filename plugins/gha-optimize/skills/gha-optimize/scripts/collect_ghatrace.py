#!/usr/bin/env python3
"""collect_ghatrace.py: the ghatrace page (trace.html) of a workflow's last runs, for ghatrace_serial.py.

Usage:
    python3 collect_ghatrace.py -w workflow [-R owner/repo] [-e event] [-b branch] [-n runs] [-g command] [-o folder]

For a repository whose workflow already runs ghatrace (https://spin-stack.github.io/go-tools/ghatrace/).
Read-only. A page that GitHub no longer holds is written again with `ghatrace run`, if there is a
ghatrace here (-g, else `go tool ghatrace` when go.mod has it, else the one on PATH): jobs and steps
come back while the run exists, the steps of composite actions while its logs do, and spans only while
its ghatrace-* artifacts do, often days.

The last line of standard output is the folder; give it to ghatrace_serial.py. Its runs.json says where
each page came from: artifact, regenerated, regenerated-no-spans, or missing with the reason.
"""
import argparse, io, json, os, shlex, shutil, subprocess, sys, zipfile
from collections import Counter
from ghdata import Unavailable, api, folder, gh, list_runs, raw, repository

PAGE = b"const data = "


def local_ghatrace():
    if os.path.exists("go.mod"):
        with open("go.mod") as f:
            if "go-tools/cmd/ghatrace" in f.read():
                return "go tool ghatrace"
    return "ghatrace" if shutil.which("ghatrace") else ""


def from_artifact(repo, artifact):
    """An artifact uploaded with `archive: false` is the file itself, and the zip endpoint returns it as it is."""
    body = raw(f"repos/{repo}/actions/artifacts/{artifact['id']}/zip")
    if body.startswith(b"PK"):
        with zipfile.ZipFile(io.BytesIO(body)) as z:
            body = z.read(next((n for n in z.namelist() if n.endswith("trace.html")), z.namelist()[0]))
    return body if PAGE in body else None


def page(repo, run, here, ghatrace):
    """(source, reason): writes trace.html unless it is missing."""
    path = os.path.join(here, "trace.html")
    if os.path.exists(path):
        with open(path + ".source") as f:
            return f.read(), None
    source, reason, held = "missing", "no trace.html among its artifacts", []
    try:
        held = [a for a in api(f"repos/{repo}/actions/runs/{run}/artifacts?per_page=100", "artifacts") if not a["expired"]]
        for artifact in held:
            if artifact["name"].startswith("trace.html") and (body := from_artifact(repo, artifact)):
                with open(path, "wb") as f:
                    f.write(body)
                source = "artifact"
                break
    except (Unavailable, zipfile.BadZipFile) as e:
        reason = str(e)
    if source == "missing" and ghatrace:
        env = {**os.environ, "GH_TOKEN": os.environ.get("GH_TOKEN") or gh("auth", "token").decode().strip()}
        p = subprocess.run([*shlex.split(ghatrace), "run", "-repo", repo, "-run", str(run), "-out", here], env=env, capture_output=True, text=True)
        if p.returncode == 0 and os.path.exists(path):
            source = "regenerated" if any(a["name"].startswith("ghatrace-") for a in held) else "regenerated-no-spans"
        else:
            reason += f"; {ghatrace}: {' '.join(p.stderr.split())[-300:] or f'exited with {p.returncode}'}"
    if source == "missing":
        return source, reason
    with open(path + ".source", "w") as f:
        f.write(source)
    return source, None


def main():
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("-w", dest="workflow", required=True, help="name or .yml file of the workflow that runs ghatrace")
    ap.add_argument("-R", dest="repo", help="default: the current directory's repository")
    ap.add_argument("-e", dest="event")
    ap.add_argument("-b", dest="branch")
    ap.add_argument("-n", dest="limit", type=int, default=20, help="completed runs (default 20)")
    ap.add_argument("-g", dest="ghatrace", default=local_ghatrace(), help="command that runs ghatrace; empty for none")
    ap.add_argument("-o", dest="out", help="default: ~/.cache/gha-optimize/<repo>/ghatrace-<workflow>")
    args = ap.parse_args()
    try:
        repo = repository(args.repo)
        out = args.out or folder(repo, f"ghatrace-{args.workflow}")
        runs = list_runs(repo, args.limit, args.workflow, args.event, args.branch, "completed")
        for run in runs:
            here = os.path.join(out, str(run["databaseId"]))
            os.makedirs(here, exist_ok=True)
            run["page"], run["page_missing"] = page(repo, run["databaseId"], here, args.ghatrace)
            print(f"{run['databaseId']}: {run['page']}{': ' + run['page_missing'] if run['page_missing'] else ''}", file=sys.stderr)
    except Unavailable as e:
        sys.exit(f"collect_ghatrace: {e}")
    sources = Counter(r["page"] for r in runs)
    if len(runs) == sources["missing"]:
        sys.exit(f"collect_ghatrace: none of {len(runs)} runs of {args.workflow} in {repo} has a page")
    with open(os.path.join(out, "runs.json"), "w") as f:
        json.dump(runs, f, indent=1)
    print(f"{len(runs)} runs: " + ", ".join(f"{n} {s}" for s, n in sources.most_common()), file=sys.stderr)
    print(out)


if __name__ == "__main__":
    main()
