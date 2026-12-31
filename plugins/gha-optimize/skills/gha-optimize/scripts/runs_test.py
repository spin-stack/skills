#!/usr/bin/env python3
"""The collectors and what is computed from them, run as a user runs them, against answers recorded
from public repositories (testdata/). The numbers expected here were worked out from the timestamps."""
import json, os, subprocess, sys, tempfile, unittest

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, HERE)
from gha_metrics import analyze, load, phase
from ghdata import attempts, fmt, pct


def scratch():
    """A folder on disk. The system's default is often a /tmp that is memory."""
    base = os.path.join(os.environ.get("XDG_CACHE_HOME") or os.path.expanduser("~/.cache"), "gha-optimize", "tests")
    os.makedirs(base, exist_ok=True)
    return tempfile.TemporaryDirectory(dir=base)


class Recorded(unittest.TestCase):
    def setUp(self):
        tmp = scratch()
        self.addCleanup(tmp.cleanup)
        self.cache = tmp.name

    def script(self, name, *args, repo="spin-stack-skills", errors=None, **env):
        env = {**os.environ, "PATH": os.path.join(HERE, "testdata", "bin") + os.pathsep + os.environ["PATH"], "XDG_CACHE_HOME": self.cache,
               "FAKE_GH_DATA": os.path.join(HERE, "testdata", f"{repo}.json"), "FAKE_GH_ERRORS": json.dumps(errors or {}), **env}
        return subprocess.run([sys.executable, "-B", os.path.join(HERE, name), *args], env=env, capture_output=True, text=True)

    def collect(self, repo, name, **kw):
        p = self.script("collect_runs.py", "-R", repo, repo=name, **kw)
        self.assertEqual(p.returncode, 0, p.stderr)
        return p.stdout.strip()

    def metrics(self, folder, *args):
        p = self.script("gha_metrics.py", folder, "--json", *args)
        self.assertEqual(p.returncode, 0, p.stderr)
        return json.loads(p.stdout)["results"]


class RequiredChecks(Recorded):
    def checks(self, repo, name, **kw):
        with open(os.path.join(self.collect(repo, name, **kw), "collection.json")) as f:
            return json.load(f)

    def test_from_a_ruleset(self):
        c = self.checks("spin-stack/skills", "spin-stack-skills")
        self.assertEqual((c["required_checks"], c["unavailable"]), (["Gate"], {}))

    def test_from_branch_protection_without_being_an_admin(self):
        c = self.checks("cli/cli", "cli-cli")
        self.assertEqual(c["required_checks"], ["build (macos-latest)", "build (ubuntu-latest)", "build (windows-latest)"])

    def test_an_answer_that_was_refused_is_unknown_and_not_none(self):
        refused = "gh: Resource not accessible by integration (HTTP 403)"
        folder = self.collect("spin-stack/skills", "spin-stack-skills", errors={"repos/spin-stack/skills/rules/branches/main?per_page=100": refused})
        out = self.script("gha_metrics.py", folder).stdout
        self.assertIn("Required checks on main: unknown", out)
        self.assertIn(refused, out)


class Baseline(Recorded):
    def test_the_wait_is_that_of_green_runs(self):
        # Four green runs of up to 9m20s, and four that waited hours for an approval and ran no job.
        r = self.metrics(self.collect("cli/cli", "cli-cli"))[0]
        w = r["workflows"]["Unit and Integration Tests [pull_request]"]
        self.assertEqual((w["runs"], w["green"], w["no_job_ran"]), (8, 4, 4))
        self.assertEqual([fmt(w[k]) for k in ("p50", "p90", "max")], ["8m15s", "9m20s", "9m20s"])

    def test_the_wait_for_a_runner_comes_from_the_jobs(self):
        r = self.metrics(self.collect("spin-stack/skills", "spin-stack-skills"))[0]
        self.assertEqual(r["workflows"]["CI [pull_request]"]["queue_p50"], 5)

    def test_a_failure_that_a_re_run_fixed_is_seen_and_its_copied_jobs_are_not(self):
        # Three attempts. The jobs that did not run again are listed in each attempt with their old times.
        r = self.metrics(self.collect("vitejs/vite", "vitejs-vite"))[0]
        w, f = r["workflows"]["CI [pull_request]"], r["failures"]["CI [pull_request]"]
        self.assertEqual((w["green"], w["failed"], w["re_run"]), (0, 1, 1))
        self.assertEqual({k: (v["failed"], v["passed"], v["commits_with_both"]) for k, v in f.items()},
                         {"Build&Test: node-20, ubuntu-latest": (1, 1, 1), "Build&Test: node-22, ubuntu-latest": (2, 1, 1)})
        self.assertAlmostEqual(w["runner_min_mean"] * 60, 981 + 171 + 139)

    def test_the_wait_per_commit_ends_with_the_required_check(self):
        c = self.metrics(self.collect("cli/cli", "cli-cli"))[0]["commits"]["pull_request"]
        self.assertEqual((c["commits"], c["green"], c["incomplete"]), (8, 4, 4))
        self.assertEqual(c["chains"][0], ["build (windows-latest)", 4])

    def test_runs_whose_jobs_could_not_be_read_are_named(self):
        gone = "gh: Not Found (HTTP 404)"
        folder = self.collect("spin-stack/skills", "spin-stack-skills", errors={"repos/spin-stack/skills/actions/runs/52859800820/jobs?per_page=100&filter=all": gone})
        self.assertIn("Not read: the jobs of 1 runs", self.script("gha_metrics.py", folder).stdout)

    def test_no_data_is_a_failure(self):
        with open(os.path.join(HERE, "testdata", "spin-stack-skills.json")) as f:
            errors = {p: "gh: Server says no (HTTP 403)" for p in json.load(f)["api"] if "/jobs" in p}
        p = self.script("collect_runs.py", "-R", "spin-stack/skills", errors=errors)
        self.assertNotEqual(p.returncode, 0)
        self.assertIn("HTTP 403", p.stderr)

    def test_data_goes_to_the_cache_and_a_changed_run_is_read_again(self):
        folder = self.collect("spin-stack/skills", "spin-stack-skills")
        self.assertEqual(folder, os.path.join(self.cache, "gha-optimize", "spin-stack-skills", "runs"))
        path = os.path.join(folder, "jobs", "52861554913.json")
        with open(path) as f:
            data = json.load(f)
        with open(path, "w") as f:
            json.dump({"run": {**data["run"], "updatedAt": "2026-12-01T00:00:00Z"}, "jobs": []}, f)
        self.collect("spin-stack/skills", "spin-stack-skills")
        with open(path) as f:
            self.assertEqual(json.load(f), data)

    def test_a_split_accepts_any_zone(self):
        folder = self.collect("spin-stack/skills", "spin-stack-skills")
        for at in ("2026-12-20T00:00:00-03:00", "2026-12-20T03:00:00Z", "2026-12-20"):
            before, after = self.metrics(folder, "--split-at", at)
            self.assertEqual((before["runs"], after["runs"]), (3, 3), at)


def job(name, start, end, conclusion="success", created=None, attempt=1, runner=1):
    at = lambda s: f"2026-01-01T{s // 3600:02d}:{s // 60 % 60:02d}:{s % 60:02d}Z"
    return {"name": name, "conclusion": conclusion, "created_at": at(start if created is None else created), "started_at": at(start), "completed_at": at(end),
            "run_attempt": attempt, "runner_id": runner, "steps": []}


def measure(jobs, conclusion="success", **kw):
    ran = attempts(jobs)
    run = {"databaseId": 1, "workflowName": "CI", "event": "pull_request", "status": "completed", "conclusion": conclusion, "createdAt": "2026-01-01T00:00:00Z",
           "headBranch": "b", "headSha": "s", "all_jobs": jobs, "attempts": ran, "first": min(ran, default=None)}
    return analyze({"required_checks": []}, [run], **kw)


class Jobs(unittest.TestCase):
    def test_a_skipped_job_is_no_zero_second_job(self):
        r = measure([job("test (1)", 0, 360), job("test (2)", 0, 360), job("test (3)", 5, 5, "skipped", runner=None), job("test (4)", 5, 5, "cancelled", runner=0)])
        t = r["jobs"]["CI [pull_request]"]["test"]
        self.assertEqual((t["ran"], t["p50"]), (2, 360))

    def test_a_red_leg_beside_a_green_one_is_no_flake(self):
        r = measure([job("test (linux)", 0, 60), job("test (mac)", 0, 60, "failure")], "failure")
        self.assertEqual(r["failures"]["CI [pull_request]"], {"test (mac)": {"failed": 1, "passed": 0, "commits_with_both": 0}})

    def test_minutes_after_the_first_failure(self):
        r = measure([job("lint", 0, 60, "failure"), job("test", 0, 300), job("e2e", 120, 180, created=61)], "failure")
        a = r["after_failure"]["CI [pull_request]"]
        self.assertEqual((a["first_p50"], a["after_total"], a["jobs_after_mean"]), (60, 5.0, 2))

    def test_the_chain_follows_the_job_that_ended_before_each_was_created(self):
        r = measure([job("changes", 0, 30), job("lint", 0, 40), job("test", 50, 300, created=31), job("gate", 310, 320, created=301)])
        self.assertEqual(r["commits"]["pull_request"]["chains"], [("changes → test → gate", 1)])


class Numbers(unittest.TestCase):
    def test_a_percentile_is_the_nearest_rank(self):
        self.assertEqual([pct(range(1, 11), 90), pct(range(1, 11), 100), pct([1, 9], 50), pct(range(1, 6), 50), pct([7], 90), pct([], 50)],
                         [9, 10, 1, 3, 7, None])

    def test_the_first_word_that_names_a_phase_decides(self):
        for step, want in {
            "Run pnpm test": "test", "Run yarn test": "test", "Run poetry run pytest": "test", "Run bundle exec rspec": "test",
            "pnpm run build": "build", "Run pnpm install --frozen-lockfile": "install", "Run npm ci": "install", "Run yarn": "install",
            "Install test tools": "install", "Upload test results": "save", "Run golangci/golangci-lint-action@v9": "test",
            "Post Run actions/setup-go@v6": "post", "Post Run actions/checkout@v7": "post", "Set up job": "runner", "Set up Go": "install",
            "Run actions/cache@v5": "restore", "Run actions/cache/save@v5": "save", "Run apt-get update": "install",
            "Capture logs": "other", "Run ./ci.sh": "other",
        }.items():
            self.assertEqual(phase(step), want, step)


class TestLogs(Recorded):
    def signals(self, folder):
        p = self.script("test_signals.py", folder, "--json")
        return json.loads(p.stdout) if p.returncode == 0 else p

    def test_logs_with_escape_sequences_are_read_by_a_new_gh_and_an_old_one(self):
        for old in ("0", "1"):
            out = os.path.join(self.cache, old)
            p = self.script("collect_test_logs.py", "-R", "stretchr/testify", "-w", "All builds", "-J", "test-old-go", "-o", out, repo="stretchr-testify", FAKE_GH_OLD=old,
                            errors={f"repos/stretchr/testify/actions/jobs/{i}/logs": "gh: HTTP 410" for i in self.others()})
            self.assertEqual(p.returncode, 0, p.stderr)
            r = self.signals(out)
            self.assertEqual((r["runs"], r["distinct_tests"], r["lanes"]["test-old-go"]["tests"]), (1, 6, 6))
            self.assertEqual(r["not_read"], {"gh: HTTP 410": 7})

    def others(self):
        with open(os.path.join(HERE, "testdata", "stretchr-testify.json")) as f:
            data = json.load(f)
        jobs = next(v for k, v in data["api"].items() if "/jobs" in k)["jobs"]
        return [j["id"] for j in jobs if f"repos/stretchr/testify/actions/jobs/{j['id']}/logs" not in data["logs"]]

    def test_logs_that_are_gone_are_an_error_with_ghs_words(self):
        p = self.script("collect_test_logs.py", "-R", "vitejs/vite", "-w", "CI", repo="vitejs-vite")
        self.assertNotEqual(p.returncode, 0)
        self.assertEqual(p.stdout, "")
        self.assertIn("HTTP 404", p.stderr)


class Ghatrace(Recorded):
    def test_an_unzipped_page_is_read_and_a_run_without_one_is_named(self):
        p = self.script("collect_ghatrace.py", "-R", "spin-stack/go-tools", "-w", "CI", "-g", "", repo="spin-stack-go-tools")
        self.assertEqual(p.returncode, 0, p.stderr)
        self.assertIn("52845821493: missing: no trace.html", p.stderr)
        # Four steps of five seconds or more, one after another: 5, 107, 137 and 8.
        r = json.loads(self.script("ghatrace_serial.py", p.stdout.strip(), "--json").stdout)
        gate = next(g for g in r["serial"] if g["path"] == "Gate")
        self.assertEqual((r["runs"], r["chains"], gate["conc"]), (1, [["Gate", 1]], 1.0))
        self.assertAlmostEqual(gate["ceiling_ms"] / 1000, 5 + 107 + 8, delta=1)


class Timeline(Recorded):
    def draw(self, *args):
        p = self.script("ci_timeline.py", *args, repo="vitejs-vite")
        return p.stdout.splitlines()[0] if p.returncode == 0 else p.stderr

    def test_a_re_run_is_drawn_without_the_time_between_attempts(self):
        folder = self.collect("vitejs/vite", "vitejs-vite")
        self.assertIn("2m43s wall, 4 billed minutes, 2 jobs", self.draw("--jobs", os.path.join(folder, "jobs", "52434658931.json")))


if __name__ == "__main__":
    unittest.main()
