"""ghdata.py: what every script here shares. It talks to gh, says where data goes, and knows which
jobs of a run really ran. It is a module, not a command."""
import json, math, os, re, signal, subprocess, time
from datetime import datetime, timezone
from functools import lru_cache

if hasattr(signal, "SIGPIPE"):
    signal.signal(signal.SIGPIPE, signal.SIG_DFL)  # `| head` ends the script, without a traceback

FAILED = {"failure", "timed_out", "startup_failure"}
TRANSIENT = re.compile(r"HTTP 5\d\d|timeout|timed out|connection reset|unexpected EOF|TLS handshake", re.I)


class Unavailable(Exception):
    """gh could not answer. The message is gh's own."""


def gh(*args):
    """gh's standard output as bytes. Read-only calls only: no script here changes anything."""
    for wait in (3, 9, None):
        try:
            p = subprocess.run(["gh", *args], capture_output=True)
        except FileNotFoundError:
            raise Unavailable("gh is not installed") from None
        if p.returncode == 0:
            return p.stdout
        error = " ".join(p.stderr.decode(errors="replace").split()) or f"gh exited with {p.returncode}"
        if wait is None or not TRANSIENT.search(error):
            raise Unavailable(error)
        time.sleep(wait)


def api(path, key=None):
    """Every item of a list endpoint, over all its pages, or the one document of another endpoint."""
    out, dec, pos, pages = gh("api", "--paginate", path).decode(errors="replace"), json.JSONDecoder(), 0, []
    while pos < len(out):
        if out[pos].isspace():
            pos += 1
            continue
        page, pos = dec.raw_decode(out, pos)
        pages.append(page)
    if key:
        return [item for page in pages for item in page[key]]
    return [item for page in pages for item in page] if isinstance(pages[0], list) else pages[0]


@lru_cache(None)
def _raw_flags():
    # Since 2.97.0 gh refuses to print a body with terminal escape sequences, which every Actions
    # log has, and older versions do not know the flag. The body goes to a file, never to a terminal.
    return ["--allow-escape-sequences"] if b"--allow-escape-sequences" in gh("api", "--help") else []


def raw(path):
    """A body that is not JSON: a job's log, an artifact."""
    return gh("api", *_raw_flags(), path)


def repository(given):
    return given or gh("repo", "view", "--json", "nameWithOwner", "--jq", ".nameWithOwner").decode().strip()


def folder(repo, *parts):
    """The default place for a repository's data: the user's cache, on disk and outside the checkout."""
    base = os.environ.get("XDG_CACHE_HOME") or os.path.join(os.path.expanduser("~"), ".cache")
    return os.path.join(base, "gha-optimize", *(re.sub(r"[^\w.-]+", "-", p) for p in (repo, *parts)))


RUN_FIELDS = "databaseId,workflowName,event,status,conclusion,createdAt,startedAt,updatedAt,headBranch,headSha"


def list_runs(repo, limit, workflow=None, event=None, branch=None, status=None):
    # No `attempt`: gh 2.46, Ubuntu's, refuses the whole list for it. The jobs carry `run_attempt`.
    args = ["run", "list", "-R", repo, "--limit", str(limit), "--json", RUN_FIELDS]
    for flag, value in (("--workflow", workflow), ("--event", event), ("--branch", branch), ("--status", status)):
        if value:
            args += [flag, value]
    return json.loads(gh(*args))


def run_jobs(repo, run):
    """The jobs of every attempt. The endpoint's default is the last attempt, which hides each failure a re-run fixed."""
    return api(f"repos/{repo}/actions/runs/{run}/jobs?per_page=100&filter=all", "jobs")


def attempts(jobs):
    """{attempt: the jobs that ran in it}, each execution once.

    Re-running the failed jobs of a run copies the others into the new attempt with their old times.
    A job without a runner (skipped, or cancelled in the queue) has times too, and did no work.
    """
    first, out = {}, {}
    for job in sorted(jobs, key=lambda j: j.get("run_attempt") or 1):
        attempt = job.get("run_attempt") or 1
        if not (job.get("runner_id") or job.get("steps")) or not job.get("started_at") or not job.get("completed_at"):
            continue
        if first.setdefault((job["name"], job["started_at"], job["completed_at"]), attempt) == attempt:
            out.setdefault(attempt, []).append(job)
    return out


def ts(value):
    """Seconds since the epoch of an ISO 8601 time. One without a zone is UTC."""
    if not value:
        return None
    t = datetime.fromisoformat(re.sub(r"[Zz]$", "+00:00", value))
    return (t if t.tzinfo else t.replace(tzinfo=timezone.utc)).timestamp()


def seconds(job):
    return max(ts(job["completed_at"]) - ts(job["started_at"]), 0)


def queued(job):
    """The wait for a runner, or None when the job does not say when it was created."""
    return max(ts(job["started_at"]) - ts(job["created_at"]), 0) if job.get("created_at") else None


def billed(job):
    """Minutes as GitHub bills them: each job rounded up."""
    return max(math.ceil(seconds(job) / 60), 1)


def pct(values, p):
    """Nearest rank: the smallest value with p% of the values at or below it."""
    values = sorted(v for v in values if v is not None)
    return values[max(math.ceil(p / 100 * len(values)), 1) - 1] if values else None


def fmt(s):
    if s is None:
        return "-"
    m, s = divmod(int(round(s)), 60)
    if m >= 60:
        return f"{m // 60}h{m % 60:02d}m"
    return f"{m}m{s:02d}s" if m else f"{s}s"
