# pytest

Run with pytest 9.2.0, pytest-xdist 3.9.0, pytest-randomly 5.1.0 and Python 3.13.18 on Linux,
2026-12-30.

## The tests without the start

- pytest keeps no results, but the first run compiles every module. 2,000 small tests took 6.7 s
  and then 1.7 s with nothing changed. The helper's uncounted first run takes care of it.
- Serial is `-n 0`. `-p no:xdist` ends with `unrecognized arguments: -n` where the project sets
  `addopts = -n ...`, which is where you need it. Without the pytest-xdist plugin there are no
  workers and no `-n`: leave it out of the commands below.
- With workers, look at all processes at once. With `-n 4`, tests that hold 150 MiB read as 184 MiB
  in `/usr/bin/time` and as 567 to 719 MiB in the helper.

## Where it goes

- Rank: `pytest --durations=30 -vv`. It gives `setup`, `call` and `teardown` apart, and a slow
  `setup` is a fixture. Without `-vv` it hides everything under 5 ms, however many there are.
- Imports: `python -X importtime -m pytest -s -n 0 --collect-only -q <path> 2> imports.log`, then
  `sort -t'|' -k2 -n imports.log | tail`. The second column is cumulative, in microseconds. Without
  `-s`, or with workers, what the test files import is missing from the log.
- CPU: `python -m cProfile -o run.prof -m pytest -n 0 <path>`, then
  `python -c "import pstats; pstats.Stats('run.prof').sort_stats('tottime').print_stats(20)"`.

## Sharing

A `scope="session"` fixture starts once for each worker: once with `-n 0`, four times with `-n 4`.
To start it once, put a lock file around it, as the
[pytest-xdist guide](https://pytest-xdist.readthedocs.io/en/stable/how-to.html) shows.

## Same tests, any order

`pytest --collect-only -q` prints the names. Core pytest has no random order. The pytest-randomly
plugin shuffles every run once it is installed and prints the seed; `-p no:randomly` turns it off,
which both sides of a comparison need.
