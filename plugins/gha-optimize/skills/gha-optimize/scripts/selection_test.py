#!/usr/bin/env python3
"""What must not break silently: a file nobody understands runs everything, and logs parse as they are.

Run as a command, this file runs every *_test.py beside it, without a network."""
import json, os, subprocess, sys, unittest

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from ci_timeline import build, step_rows, ts
from runs_test import scratch
from scan_repos import scan
from selection_estimate import DOCS, FULL_TRIGGERS, GH_FILES_LIMIT, GoGraph, classify, estimate
from test_signals import analyze, lane_of, load

GRAPH = GoGraph(
    tests={"m/a": {"m/a", "m/lib"}, "m/b": {"m/b"}, "m/c": {"m/c", "m/lib"}},
    owners={"a": "m/a", "b": "m/b", "c": "m/c", "lib": "m/lib", "lib/prompt.md": "m/lib"},
    closures={"server": {"m/lib", "m/server"}},
)


def cls(files, graph=GRAPH, other=()):
    return classify(files, FULL_TRIGGERS, DOCS, graph, 0.75, other)


class Selection(unittest.TestCase):
    def test_a_file_no_package_owns_runs_everything(self):
        self.assertEqual(cls(["hack/quarantine.txt"])[0], "full")

    def test_a_trigger_runs_everything_beside_a_small_change(self):
        for trigger in ("go.sum", ".github/workflows/ci.yml", "web/pnpm-lock.yaml", "db/migrations/1.sql", "web/vitest.config.ts"):
            self.assertEqual(cls(["a/x.go", trigger])[0], "full", trigger)

    def test_a_truncated_listing_runs_everything(self):
        self.assertEqual(cls([f"a/{i}.go" for i in range(GH_FILES_LIMIT)])[0], "full")

    def test_a_wide_diff_runs_everything(self):
        self.assertEqual(classify(["a/x.go", "b/x.go"], FULL_TRIGGERS, DOCS, GRAPH, 0.25)[0], "full")

    def test_a_package_change_selects_what_reaches_it(self):
        self.assertEqual(cls(["lib/x.go"])[2], {"m/a", "m/c"})

    def test_a_test_file_selects_only_its_own_package(self):
        c, _, selected, changed = cls(["lib/x_test.go", "a/x_test.go"])
        self.assertEqual((c, selected, changed), ("graph", {"m/a"}, set()))

    def test_testdata_belongs_to_the_package_above_it(self):
        self.assertEqual(cls(["b/testdata/golden/x.json"])[2], {"m/b"})

    def test_an_embedded_document_is_code(self):
        self.assertEqual(cls(["lib/prompt.md"])[0:1] + (cls(["lib/prompt.md"])[2],), ("graph", {"m/a", "m/c"}))

    def test_a_fixture_is_not_prose(self):
        self.assertEqual(classify(["web/__snapshots__/a.md"], FULL_TRIGGERS, DOCS, None, 0.75)[0], "full")

    def test_the_root_package_owns_its_go_files_and_not_the_repositorys_config(self):
        rooted = GoGraph(tests={"m": {"m"}, "m/a": {"m/a"}}, owners={"": "m", "a": "m/a"})
        self.assertEqual(cls(["root.go"], rooted)[2], {"m"})
        self.assertEqual(cls(["deploy.yaml"], rooted)[0], "full")

    def test_only_prose_is_docs(self):
        self.assertEqual(cls(["README.md", "docs/a.md"])[0], "docs")

    def test_another_stack_only_when_declared_and_alone(self):
        self.assertEqual(cls(["web/a.ts"])[0], "full")
        self.assertEqual(cls(["web/a.ts"], other=["web"])[0], "source")
        self.assertEqual(cls(["web/a.ts", "a/x.go"], other=["web"])[2], {"m/a"})

    def test_a_full_pr_reaches_every_closure_and_a_test_file_none(self):
        prs = [{"number": 1, "files": ["go.sum"]}, {"number": 2, "files": ["lib/x_test.go"]}, {"number": 3, "files": ["lib/x.go"]}, {"number": 4, "files": ["b/x.go"]}]
        r = estimate(prs, FULL_TRIGGERS, DOCS, GRAPH, 0.75)
        self.assertEqual(r["closures"]["server"]["prs_reaching"], 2)


class Signals(unittest.TestCase):
    def setUp(self):
        tmp = scratch()
        self.addCleanup(tmp.cleanup)
        self.root, self.runs = tmp.name, {}

    def path(self, run, *parts):
        path = os.path.join(self.root, str(run), *parts)
        os.makedirs(os.path.dirname(path), exist_ok=True)
        return path

    def log(self, run, job, text, conclusion="success"):
        entry = self.runs.setdefault(run, {"databaseId": run, "headSha": "abc", "logs": []})
        name = f"{len(entry['logs'])}.log"
        entry["logs"].append({"job": job, "file": name, "conclusion": conclusion})
        with open(self.path(run, name), "w") as f:
            f.write(text)

    def signals(self):
        with open(os.path.join(self.root, "runs.json"), "w") as f:
            json.dump(list(self.runs.values()), f)
        return analyze(load(self.root)[0])

    def test_lanes_lose_their_shard(self):
        self.assertEqual({lane_of(n) for n in ("e2e:1_3", "e2e:2_3", "e2e (1, linux)")}, {"e2e"})

    def test_a_repeated_line_counts_once_and_a_subtest_not_at_all(self):
        line = "2026-11-03T23:45:12.07Z --- PASS: TestA (2.00s)\n"
        self.log(1, "short", line + "2026-11-03T23:45:12.07Z     --- PASS: TestA/sub (1.00s)\n" + line)
        r = self.signals()
        self.assertEqual((r["seconds_per_run"], r["distinct_tests"]), (2.0, 1))

    def test_a_colored_line_from_windows_is_read(self):
        self.log(1, "short", "2026-11-03T23:45:12.07Z \x1b[32m--- PASS: TestA (2.00s)\x1b[0m\r\n")
        self.assertEqual(self.signals()["distinct_tests"], 1)

    def test_the_same_test_in_two_lanes_and_a_flake_on_one_commit(self):
        for run, st, conclusion in ((1, "PASS", "success"), (2, "FAIL", "failure")):
            self.log(run, "short", f"--- {st}: TestA (1.00s)\n", conclusion)
        self.log(1, "integration", "--- PASS: TestA (3.00s)\n")
        r = self.signals()
        self.assertEqual([(d["lanes"], d["tests"]) for d in r["in_more_than_one_lane"]], [("integration + short", 1)])
        self.assertEqual(r["failed"][0]["commits_with_both"], 1)

    def test_a_green_job_has_a_failure_only_when_the_test_was_run_again(self):
        self.log(1, "short", "--- FAIL: TestAboutTests (0.00s)\n--- FAIL: TestFlaky (1.00s)\n--- PASS: TestFlaky (2.00s)\n")
        self.assertEqual([(t["test"], t["commits_with_both"]) for t in self.signals()["failed"]], [("TestFlaky", 1)])

    def test_a_run_left_by_an_earlier_collection_is_not_read(self):
        self.log(1, "short", "--- PASS: TestA (1.00s)\n")
        self.log(2, "short", "--- PASS: TestOther (1.00s)\n")
        del self.runs[2]
        self.assertEqual(self.signals()["runs"], 1)

    def test_junit_and_go_json_read_alike(self):
        self.runs[1] = {"databaseId": 1, "headSha": "abc", "logs": [], "artifacts": {"error": None}}
        with open(self.path(1, "artifacts", "results", "web.xml"), "w") as f:
            f.write('<testsuite><testcase classname="c" name="x" time="1.5"><failure/></testcase><testcase classname="c" name="y" time="1"><skipped/></testcase></testsuite>')
        with open(self.path(1, "artifacts", "results", "go.json"), "w") as f:
            f.write('{"Action":"pass","Package":"p","Test":"T","Elapsed":2}\n{"Action":"pass","Package":"p","Test":"T/s","Elapsed":1}\nnot json\n')
        r = self.signals()
        self.assertEqual((r["seconds_per_run"], r["failed"][0]["test"], list(r["lanes"])), (3.5, "c::x", ["results"]))


class Scan(unittest.TestCase):
    def test_a_comment_selects_nothing(self):
        with scratch() as repo:
            workflow = os.path.join(repo, ".github", "workflows", "ci.yml")
            os.makedirs(os.path.dirname(workflow))
            for text, want in (("# only what the change touched\non: push\n", []), ("run: nx affected -t test\n", ["named affected or touched", "nx affected"])):
                with open(workflow, "w") as f:
                    f.write(text)
                subprocess.run(["git", "init", "-q", repo], check=True)
                subprocess.run(["git", "-C", repo, "add", "."], check=True)
                self.assertEqual(scan(repo)["selectors"], want)


class Timeline(unittest.TestCase):
    def job(self, name, a, b, conclusion="success", steps=()):
        return {"name": name, "created_at": f"2026-01-01T00:00:{a - 1:02d}Z", "started_at": f"2026-01-01T00:00:{a:02d}Z", "completed_at": f"2026-01-01T00:00:{b:02d}Z", "conclusion": conclusion, "steps": list(steps)}

    def step(self, name, a, b):
        return {"name": name, "started_at": f"2026-01-01T00:00:{a:02d}Z", "completed_at": f"2026-01-01T00:00:{b:02d}Z", "conclusion": "success"}

    def test_overlapping_steps_never_share_a_row(self):
        s, e = ts("2026-01-01T00:00:00Z"), ts("2026-01-01T00:00:50Z")
        rows = step_rows([self.step("a", 1, 10), self.step("b", 5, 8), self.step("c", 10, 12)], s, e)
        self.assertEqual([[r[0] for r in row] for row in rows], [["a", "c"], ["b"]])

    def test_a_skipped_step_leaves_no_slice(self):
        skipped = {"name": "skipped", "started_at": None, "completed_at": None, "conclusion": "skipped"}
        trace, _ = build({"id": 1}, [self.job("j", 2, 9, steps=[skipped])])
        self.assertFalse([e for e in trace["traceEvents"] if e["ph"] == "X" and "skipped" in e["name"]])

    def test_a_failed_job_is_marked_and_each_job_bills_whole_minutes(self):
        trace, summary = build({"id": 1}, [self.job("a", 2, 9, "failure"), self.job("b", 2, 3)])
        labels = [e["name"] for e in trace["traceEvents"] if e["ph"] == "X"]
        self.assertTrue(any("a ✗" in l for l in labels))
        self.assertIn("2 billed minutes", summary)


if __name__ == "__main__":
    here = os.path.dirname(os.path.abspath(__file__))
    unittest.main(module=None, argv=[sys.argv[0], "discover", "-s", here, "-p", "*_test.py", *sys.argv[1:]])
