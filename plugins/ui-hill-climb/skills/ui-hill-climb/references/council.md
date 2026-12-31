# The council

Two or more reviewers compare the baseline and the candidate from the pictures alone. The agent
that wrote the candidate does not draw the sides, file the answers or apply the rule. The script does.

## A round

```
node <skill>/scripts/council.mjs prepare --round 3 --baseline ui-hill-climb/rounds/00 \
  --candidate ui-hill-climb/rounds/03 --reviewers opus,gpt,gemini \
  --context ui-hill-climb/context.md --references ui-hill-climb/references
# call the reviewers, see below
node <skill>/scripts/council.mjs record --round 3 --candidate ui-hill-climb/rounds/03 --ledger ui-hill-climb/ledger.jsonl
node <skill>/scripts/council.mjs verdict --ledger ui-hill-climb/ledger.jsonl --findings
```

**Choose the pairs.** A pair is one screen at one size in one theme. All of them is often too many:
take each screen once, the main ones on a phone too, and a few in the other theme, with `--only`.
Choose before you see an answer, and keep the choice from round to round.

**Choose the reviewers.** Three, of different model families if the user allowed it, otherwise
different models of one. None is the session that wrote the code. Name each one by its model.

**Never tell a reviewer** which version is new, what changed, another reviewer's answer or an earlier
score. `prompt.md` is all it gets. If you open the key (`council-3.json`), do it after `record`.

If `record` refuses an answer, call that folder again. If a reviewer fails twice, leave it out with
`--drop` and say so in the report.

## The rule

Each reviewer judges every pair twice, and the second time the two versions have changed places. A
verdict counts when both answers are the same. The others are unsettled: they are that reviewer's
noise, measured in this round and on these pictures.

- A reviewer prefers the candidate when its wins are more than its losses and its unsettled pairs
  together.
- The candidate wins the round when more than half of the reviewers prefer it, at least two do, and
  no pair is lost for more than half of them.

A reviewer that guesses between a and b passes 3.8% of the time with 6 pairs and 1.4% with 12. One
that always says "a" never passes.

The scores say where to work next. Each is the mean of the two passes, and a change that is not
larger than the distance between them is printed as noise. No score accepts or refuses a round.

## Calling the reviewers

`prepare` prints the folder of the calls. Give it to these as `CALLS`. They run all the calls of one
reviewer at once, and each writes its `answer.json`. The flags were checked on 2026-12-30 against
Claude Code 2.1.358 (`--help`), Codex 0.180.0 (its source) and Antigravity's reference.

**Claude Code.** `--restricted` keeps it inside its folder, and `--safe-mode` keeps out the
instructions of the user and of the project, which may say what you are doing.

```
for d in "$CALLS"/opus-*/; do (cd "$d" && claude -p --model opus --restricted --safe-mode --tools Read \
  --output-format json --json-schema "$(cat schema.json)" "$(cat prompt.md)" </dev/null >answer.json) & done; wait
```

**Codex.** `-i` takes every argument after it, so the prompt goes in by stdin.

```
for d in "$CALLS"/gpt-*/; do (cd "$d" && codex exec -s read-only --skip-git-repo-check --ephemeral \
  --output-schema schema.json -o answer.json -i *.png <prompt.md) & done; wait
```

**Antigravity**, for Gemini. `agy models` lists the models. It may try a command to open an image and
be refused, so tell it to use its file viewer.

```
for d in "$CALLS"/gemini-*/; do (cd "$d" && agy -p "$(cat prompt.md)
Open the images with your file viewer and run no command." --model <model> --mode plan --sandbox \
  --output-format json --json-schema schema.json </dev/null >answer.json) & done; wait
```

**An agent of this host**, when there is no other way: a new one for each folder, with read access
only. Its whole brief is the path of the folder and "do what `prompt.md` says". Write its JSON to
`answer.json` as it came.
