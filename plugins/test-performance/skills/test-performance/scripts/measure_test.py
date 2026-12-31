#!/usr/bin/env python3
"""Tests for measure.py. Offline: python3 -B measure_test.py"""

import os
import pathlib
import shutil
import subprocess
import sys
import tempfile
import unittest

import measure

HERE = pathlib.Path(__file__).resolve().parent
# Holds 60 MiB until the three of them hold it at once.
HOLD = """import os, pathlib, time
data = bytearray(60 << 20)
data[::4096] = b"x" * len(data[::4096])
turn = pathlib.Path(os.environ["TURN"])
turn.mkdir(exist_ok=True)
(turn / str(os.getpid())).touch()
while len(list(turn.iterdir())) < 3:
    time.sleep(0.01)
time.sleep(0.5)
"""


class Counting(unittest.TestCase):
    """The lines are what each runner printed."""

    def check(self, log, passed):
        self.assertEqual(measure.tests_passed(log), passed)

    def test_go(self):
        self.check("=== RUN   TestA\n--- PASS: TestA (0.00s)\n    --- PASS: TestA/b (0.00s)\nPASS\n", 2)
        self.check("testing: warning: no tests to run\nPASS\n", 0)
        self.check("ok  \texample.test/m\t2.004s\n", None)

    def test_pytest(self):
        self.check("..s\n2 passed, 1 skipped in 1.59s\n", 2)

    def test_cargo_adds_its_binaries(self):
        line = "test result: ok. {} passed; 0 failed; 0 ignored; 0 measured; 0 filtered out\n"
        self.check(line.format(2) + line.format(1), 3)
        self.check(line.format(0), 0)

    def test_vitest_and_jest_count_tests_and_not_files(self):
        self.check(" Test Files  3 passed (3)\n      Tests  6 passed (6)\n", 6)
        self.check("Test Suites: 3 passed, 3 total\nTests:       1 failed, 5 passed, 6 total\n", 5)


class Verdict(unittest.TestCase):
    def test_five_runs_need_ranges_apart(self):
        self.assertAlmostEqual(measure.chance([6, 7, 8, 9, 10], [1, 2, 3, 4, 5]), 2 / 252)
        self.assertEqual(measure.change([6, 7, 8, 9, 10], [1, 2, 3, 4, 5]), "-62.5%")
        self.assertEqual(measure.change([5, 7, 8, 9, 10], [1, 2, 3, 4, 6]), "no measurable difference")

    def test_ten_runs_survive_one_outlier(self):
        self.assertEqual(measure.change([10.0] * 10, [5.0] * 9 + [30.0]), "-50.0%")

    def test_equal_runs(self):
        self.assertEqual(measure.change([3] * 5, [3] * 5), "no measurable difference")

    def test_four_runs_are_never_enough(self):
        self.assertGreater(measure.chance([9] * 4, [1] * 4), 0.01)
        self.assertIn("no verdict", measure.change([9] * 4, [1] * 4))


class Runs(unittest.TestCase):
    def setUp(self):
        cache = pathlib.Path(os.environ.get("XDG_CACHE_HOME") or pathlib.Path.home() / ".cache")
        (cache / "test-performance").mkdir(parents=True, exist_ok=True)
        folder = tempfile.TemporaryDirectory(dir=cache / "test-performance", prefix="selftest-")
        self.addCleanup(folder.cleanup)
        self.dir = pathlib.Path(folder.name)

    def measure(self, *args, **env):
        call = [sys.executable, "-B", HERE / "measure.py", "--logs", self.dir / "logs", *args]
        env = {**os.environ, **env}
        return subprocess.run(call, capture_output=True, text=True, cwd=self.dir, env=env)

    def row(self, done, label):
        lines = [line for line in done.stdout.splitlines() if line.startswith(f"| {label} |")]
        self.assertEqual(len(lines), 1, done.stdout + done.stderr)
        return [cell.strip() for cell in lines[0].strip("|").split("|")][1:]

    def groups(self, done):
        if "cannot be measured" in done.stdout:
            self.skipTest(done.stdout)
        return done

    def median(self, done, label):
        return float(self.row(self.groups(done), label)[0].split()[0])

    def stops(self, command, why, *args):
        done = self.measure("-n", "2", *args, command)
        self.assertEqual(done.returncode, 1, done.stdout + done.stderr)
        self.assertIn(why, done.stdout)
        self.assertNotIn("| wall s |", done.stdout)

    def test_a_cached_result_stops_it(self):
        self.stops(r"printf 'ok  \tpkg\t0.1s\nok  \tother\t(cached)\n'", "nothing was measured")

    def test_a_marker_of_another_tool_stops_it(self):
        self.stops("echo UP-TO-DATE", "'UP-TO-DATE'", "--refuse", "UP-TO-DATE")

    def test_a_failure_stops_it(self):
        self.stops("echo broken; exit 3", "ended with status 3")

    def test_no_tests_stops_it(self):
        self.stops("echo '0 passed'", "no test ran")

    def test_losing_tests_between_runs_stops_it(self):
        self.stops("echo x >> n; echo $((9 - $(wc -l < n))) passed", "tests passed, and")

    def test_old_and_new_run_in_turn_after_a_first_run_each(self):
        done = self.measure("-n", "2", "printf o >> order; echo 3 passed", "printf n >> order; echo 2 passed")
        self.assertEqual((self.dir / "order").read_text(), "ononon", done.stdout + done.stderr)
        self.assertEqual(self.row(done, "tests passed"), ["3", "2", "NOT THE SAME TESTS"])

    def test_the_first_run_is_not_counted(self):
        done = self.measure("-n", "2", "test -e built || sleep 2; touch built; echo 1 passed")
        self.assertRegex(done.stdout, r"first run, not counted: wall [2-9]")
        self.assertRegex(self.row(done, "wall s")[0], r"to [01]\.\d+\)$")

    def test_without_systemd_it_says_so_and_measures_the_rest(self):
        (self.dir / "bin").mkdir()
        (self.dir / "bin/sh").symlink_to(shutil.which("sh"))
        done = self.measure("-n", "1", "echo 1 passed", PATH=str(self.dir / "bin"))
        self.assertIn("cannot be measured: no ", done.stdout)
        self.assertEqual(self.row(done, "all processes at once MiB"), ["not measured"])
        self.assertRegex(self.row(done, "wall s")[0], r"^0\.")

    def test_memory_of_processes_at_once_is_their_sum(self):
        (self.dir / "hold.py").write_text(HOLD)
        done = self.measure("-n", "1", f"export TURN=$$; for i in 1 2 3; do {sys.executable} hold.py & done; wait")
        largest = self.median(done, "largest process MiB")
        together = self.median(done, "all processes at once MiB")
        self.assertTrue(60 <= largest < 90, done.stdout)
        self.assertTrue(180 <= together < 270, done.stdout)

    def test_file_cache_is_kept_apart(self):
        done = self.measure("-n", "1", "head -c 104857600 /dev/zero > big; sleep 0.2; rm big")
        self.assertLess(self.median(done, "all processes at once MiB"), 40)
        self.assertGreaterEqual(self.median(done, "the same plus file cache MiB"), 100)

    def test_what_a_run_leaves_behind_is_ended(self):
        done = self.groups(self.measure("-n", "1", "sleep 47.11 >/dev/null 2>&1 & echo 1 passed"))
        self.assertIn("ended 1 processes that it left running", done.stdout)


if __name__ == "__main__":
    unittest.main()
