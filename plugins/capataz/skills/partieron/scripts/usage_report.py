#!/usr/bin/env python3
"""usage_report.py <skill folder> [--since YYYY-MM-DD]: which files of a skill reach the agents.

Reads this user's Claude Code transcripts and counts, for each Markdown file of the skill, the main
sessions and the agents in which its text appeared, however it was opened. Prints counts and file
names, never what a transcript says. An opened file was not necessarily followed.
"""
import argparse
import datetime
import json
import os
import pathlib
from multiprocessing import Pool


def marks(folder):
    """A line for each file that no other file of the skill has, as JSON writes it."""
    texts = {p: p.read_text() for p in sorted(folder.rglob("*.md"))}
    found = {}
    for path, text in texts.items():
        body = text.split("\n---\n", 1)[-1] if text.startswith("---\n") else text
        for line in sorted((l.strip() for l in body.splitlines()), key=len, reverse=True):
            if len(line) < 40:
                break
            if not any(line in t for p, t in texts.items() if p != path):
                found[str(path.relative_to(folder))] = [json.dumps(line, ensure_ascii=a)[1:-1] for a in (True, False)]
                break
    return found


def scan(job):
    path, wanted = job
    seen = set()
    with open(path, errors="ignore") as lines:
        for line in lines:
            # Only what an agent received. What it wrote, such as an edit of the skill, is no use.
            if '"type":"user"' in line:
                seen.update(name for name, forms in wanted.items() if any(f in line for f in forms))
    return "subagents" in path.parts, seen


def main():
    args = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    args.add_argument("skill", type=pathlib.Path)
    args.add_argument("--since", type=datetime.date.fromisoformat, default=datetime.date.min)
    args.add_argument("--transcripts", type=pathlib.Path, default=pathlib.Path.home() / ".claude/projects")
    a = args.parse_args()
    wanted = marks(a.skill)
    if not wanted:
        raise SystemExit(f"no Markdown files in {a.skill}")
    files = [p for p in a.transcripts.rglob("*.jsonl")
             if datetime.date.fromtimestamp(p.stat().st_mtime) >= a.since]
    files.sort(key=lambda p: p.stat().st_size, reverse=True)
    with Pool(min(6, os.cpu_count() or 1)) as pool:
        used = [r for r in pool.map(scan, [(p, wanted) for p in files], chunksize=1) if r[1]]
    print(f"{len(files)} transcripts, {len(used)} received some of the skill")
    print(f"{'main':>5} {'agents':>7}  file")
    rows = [(sum(n in s for sub, s in used if not sub), sum(n in s for sub, s in used if sub), n) for n in wanted]
    for main_count, agents, name in sorted(rows, key=lambda r: (-r[0] - r[1], r[2])):
        print(f"{main_count:5} {agents:7}  {name}")


if __name__ == "__main__":
    main()
