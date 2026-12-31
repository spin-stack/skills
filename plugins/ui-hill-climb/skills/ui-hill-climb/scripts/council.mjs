#!/usr/bin/env node
// The blind council: hands two captures to reviewers under names that do not say which is new, files
// every answer under the version it judged, and says whether the candidate won.
//
//   node council.mjs prepare --round 3 --baseline ui-hill-climb/rounds/00 --candidate ui-hill-climb/rounds/03 \
//     --reviewers opus,gpt,gemini --context ui-hill-climb/context.md [--references ui-hill-climb/references] \
//     [--only runs-table.desktop.light,settings]
//   node council.mjs record  --round 3 --candidate ui-hill-climb/rounds/03 --ledger ui-hill-climb/ledger.jsonl [--drop gemini]
//   node council.mjs verdict --ledger ui-hill-climb/ledger.jsonl [--round 3] [--findings]
//
// prepare  makes a folder for each call, with the images, prompt.md and schema.json. Each reviewer
//          is called twice. In a call one version is "a" on every image, and in the second call it is
//          "b". Up to 8 pairs go in a call, so many pairs make more calls. The folders are in
//          ${XDG_CACHE_HOME:-$HOME/.cache}/ui-hill-climb, away from the repository and from the key
//          (<candidate>/council-<round>.json), so that a reviewer cannot read which is which. A
//          capture is judged once against each baseline: asking again until it wins is no council.
// record   reads answer.json from every folder, refuses an incomplete one, writes one line for each
//          reviewer in the ledger, and removes the folders.
// verdict  exit 0 when the candidate won the round, 1 when it did not.
import { randomInt } from 'node:crypto'
import fs from 'node:fs'
import path from 'node:path'
import { die, options, readCapture, sharedShots } from './captures.mjs'

const CATEGORIES = ['hierarchy', 'typography', 'spacing', 'color', 'consistency', 'density', 'usability', 'polish', 'responsive', 'identity']
const PAIRS_IN_A_CALL = 8
const FEWEST_PAIRS = 6
const REFERENCES = path.join(import.meta.dirname, '..', 'references')
const other = { baseline: 'candidate', candidate: 'baseline' }
const text = { type: 'string' }

const commands = {
  prepare: [prepare, { round: text, baseline: text, candidate: text, reviewers: text, context: text, references: text, only: text }, ['round', 'baseline', 'candidate', 'reviewers', 'context']],
  record: [record, { round: text, candidate: text, ledger: text, drop: text }, ['round', 'candidate', 'ledger']],
  verdict: [verdict, { ledger: text, round: text, findings: { type: 'boolean' } }, ['ledger']],
}
const [command, ...argv] = process.argv.slice(2)
const [run, spec, required] = commands[command] ?? [null, {}, []]
if (!run && !['--help', '-h'].includes(command)) die('prepare, record or verdict? See --help.')
const args = options(import.meta.filename, spec, required, run ? argv : [command])
run(args)

function prepare(a) {
  const round = Number(a.round)
  if (!Number.isInteger(round) || round < 1) die(`--round is a number from 1: ${a.round}`)
  const reviewers = a.reviewers.split(',')
  const bad = reviewers.find((r, i) => !/^[\w.-]+$/.test(r) || reviewers.indexOf(r) !== i)
  if (bad !== undefined) die(`--reviewers needs different names of letters, digits, dots and dashes: ${bad}`)
  const names = sharedShots(readCapture(a.baseline), readCapture(a.candidate), a.only)
  if (names.length < FEWEST_PAIRS) die(`${names.length} pairs: with fewer than ${FEWEST_PAIRS} a reviewer that guesses wins too often`)
  const keyFile = path.join(a.candidate, `council-${round}.json`)
  for (const f of fs.readdirSync(a.candidate).filter((f) => /^council-\d+\.json$/.test(f))) {
    const judged = path.join(a.candidate, f)
    if (judged === keyFile || JSON.parse(fs.readFileSync(judged, 'utf8')).baseline === path.resolve(a.baseline)) {
      die(`${judged} is a council on this capture: judge a new one. If nobody has answered it, delete the file to start again.`)
    }
  }
  const references = a.references ? fs.readdirSync(a.references).filter((f) => /\.(png|jpe?g|webp)$/i.test(f)) : []

  const cache = path.join(process.env.XDG_CACHE_HOME || path.join(process.env.HOME, '.cache'), 'ui-hill-climb')
  fs.mkdirSync(cache, { recursive: true })
  const calls = fs.mkdtempSync(path.join(cache, 'council-'))
  const template = fs.readFileSync(path.join(REFERENCES, 'reviewer-prompt.md'), 'utf8')
  const context = fs.readFileSync(a.context, 'utf8').trim()
  const dirs = { baseline: a.baseline, candidate: a.candidate }
  const key = { round, baseline: path.resolve(a.baseline), candidate: path.resolve(a.candidate), calls, seats: [] }

  for (const reviewer of reviewers) {
    let first = randomInt(2) ? 'baseline' : 'candidate'
    for (const pass of [1, 2]) {
      for (let at = 0; at < names.length; at += PAIRS_IN_A_CALL) {
        const seat = { folder: `${reviewer}-${pass}${String.fromCharCode(97 + at / PAIRS_IN_A_CALL)}`, reviewer, pass, a: first, b: other[first], shots: {} }
        const folder = path.join(calls, seat.folder)
        fs.mkdirSync(folder)
        names.slice(at, at + PAIRS_IN_A_CALL).forEach((name, i) => {
          const id = `s${String(i + 1).padStart(2, '0')}`
          seat.shots[id] = name
          for (const side of ['a', 'b']) fs.copyFileSync(path.join(dirs[seat[side]], `${name}.png`), path.join(folder, `${id}-${side}.png`))
        })
        for (const f of references) fs.copyFileSync(path.join(a.references, f), path.join(folder, `ref-${f}`))
        const fill = {
          CONTEXT: context,
          PAIRS: Object.entries(seat.shots).map(([id, name]) => `- ${id}: ${name.split('.').join(', ')}`).join('\n'),
          REFERENCES: references.length ? references.map((f) => `- ref-${f}`).join('\n') : '- none: a 10 is the best product of this kind that you know',
        }
        fs.writeFileSync(path.join(folder, 'prompt.md'), template.replace(/\{\{(\w+)\}\}/g, (_, k) => fill[k]))
        fs.copyFileSync(path.join(REFERENCES, 'review.schema.json'), path.join(folder, 'schema.json'))
        key.seats.push(seat)
      }
      first = other[first]
    }
  }
  fs.writeFileSync(keyFile, JSON.stringify(key, null, 1))
  console.log(`${names.length} pairs, ${key.seats.length} calls: put each reviewer's JSON in its folder's answer.json\n${calls}`)
  for (const s of key.seats) console.log(`  ${s.folder}`)
}

// The answer of one call, or the reasons it cannot be used.
function readAnswer(file, seat) {
  let answer
  try {
    answer = JSON.parse(fs.readFileSync(file, 'utf8'))
  } catch (e) {
    return { problems: [e.code === 'ENOENT' ? 'no answer.json' : `answer.json is not JSON: ${e.message}`] }
  }
  // Claude Code and Antigravity put the answer inside their own result.
  answer = answer.structured_output ?? answer
  const problems = []
  const ids = Object.keys(seat.shots)
  for (const id of ids) {
    const n = (answer.pairs ?? []).filter((p) => p.pair === id && ['a', 'b', 'tie'].includes(p.winner)).length
    if (n !== 1) problems.push(`${n} verdicts on ${id}`)
  }
  for (const p of answer.pairs ?? []) if (!ids.includes(p.pair)) problems.push(`a verdict on ${p.pair}, which it was not shown`)
  for (const side of ['a', 'b']) {
    const missing = CATEGORIES.filter((c) => ![1, 2, 3, 4, 5, 6, 7, 8, 9, 10].includes(answer.scores?.[side]?.[c]))
    if (missing.length) problems.push(`no score from 1 to 10 of ${side} for ${missing.join(', ')}`)
  }
  return { answer, problems }
}

function record(a) {
  const keyFile = path.join(a.candidate, `council-${a.round}.json`)
  if (!fs.existsSync(keyFile)) die(`no ${keyFile}: run prepare first`)
  const key = JSON.parse(fs.readFileSync(keyFile, 'utf8'))
  const dropped = a.drop?.split(',') ?? []
  const unknown = dropped.find((r) => !key.seats.some((s) => s.reviewer === r))
  if (unknown) die(`--drop ${unknown}: no such reviewer in this round`)
  const seats = key.seats.filter((s) => !dropped.includes(s.reviewer))
  const failures = []
  for (const seat of seats) {
    const { answer, problems } = readAnswer(path.join(key.calls, seat.folder, 'answer.json'), seat)
    seat.answer = answer
    failures.push(...problems.map((p) => `${seat.folder}: ${p}`))
  }
  if (failures.length) die(`nothing recorded. Call these again, or leave a reviewer out with --drop:\n  ${failures.join('\n  ')}`)

  const from = path.dirname(path.resolve(a.ledger))
  const lines = [...new Set(seats.map((s) => s.reviewer))].map((reviewer) => {
    const verdicts = {}
    const scores = { baseline: [[], []], candidate: [[], []] }
    const findings = []
    for (const seat of seats.filter((s) => s.reviewer === reviewer)) {
      for (const p of seat.answer.pairs) (verdicts[seat.shots[p.pair]] ??= []).push({ winner: seat[p.winner] ?? 'tie', reason: p.reason ?? '' })
      for (const side of ['a', 'b']) scores[seat[side]][seat.pass - 1].push(seat.answer.scores[side])
      for (const f of seat.answer.findings ?? []) {
        findings.push({ ...f, pair: undefined, side: undefined, screen: seat.shots[f.pair] ?? f.pair, version: seat[f.side] ?? 'both' })
      }
    }
    // A pass over many pairs is several calls: its score is their mean.
    const mean = (calls, c) => calls.reduce((sum, s) => sum + s[c], 0) / calls.length
    return {
      round: key.round,
      reviewer,
      baseline: path.relative(from, key.baseline),
      candidate: path.relative(from, key.candidate),
      pairs: Object.entries(verdicts).map(([screen, two]) => ({
        screen,
        winner: two[0].winner === two[1].winner ? two[0].winner : 'unsettled',
        reason: [...new Set(two.map((v) => v.reason))].join(' / '),
      })),
      scores: Object.fromEntries(Object.entries(scores).map(([v, passes]) => [v, Object.fromEntries(CATEGORIES.map((c) => [c, passes.map((p) => mean(p, c))]))])),
      findings,
    }
  })
  const kept = readLedger(a.ledger).filter((l) => l.round !== key.round)
  fs.writeFileSync(a.ledger, [...kept, ...lines].map((l) => JSON.stringify(l) + '\n').join(''))
  fs.rmSync(key.calls, { recursive: true, force: true })
  console.log(`round ${key.round}: ${lines.map((l) => l.reviewer).join(', ')} recorded in ${a.ledger}`)
}

function readLedger(file) {
  if (!fs.existsSync(file)) return []
  return fs.readFileSync(file, 'utf8').split('\n').filter(Boolean).map((l) => JSON.parse(l))
}

function median(v) {
  const s = [...v].sort((x, y) => x - y)
  return (s[Math.floor((s.length - 1) / 2)] + s[Math.ceil((s.length - 1) / 2)]) / 2
}

// The rule, in one place. A reviewer prefers the candidate when its settled wins are more than its
// losses and its unsettled pairs together. The candidate wins the round when more than half of the
// reviewers, and at least two, prefer it, and no pair is lost for more than half of them.
function judge(lines) {
  const count = (l, w) => l.pairs.filter((p) => p.winner === w).length
  const reviewers = lines.map((l) => {
    const r = { reviewer: l.reviewer, wins: count(l, 'candidate'), losses: count(l, 'baseline'), unsettled: count(l, 'unsettled'), ties: count(l, 'tie') }
    return { ...r, prefers: r.wins > r.losses + r.unsettled }
  })
  const majority = (n) => n > lines.length / 2
  const lost = lines[0].pairs.map((p) => p.screen).filter((s) => majority(lines.filter((l) => l.pairs.some((p) => p.screen === s && p.winner === 'baseline')).length))
  const prefer = reviewers.filter((r) => r.prefers).length
  return { reviewers, lost, prefer, won: lines.length >= 2 && majority(prefer) && lost.length === 0 }
}

function verdict(a) {
  const ledger = readLedger(a.ledger)
  const rounds = [...new Set(ledger.map((l) => l.round))].sort((x, y) => x - y).filter((r) => !a.round || r <= Number(a.round))
  if (!rounds.length || (a.round && !rounds.includes(Number(a.round)))) die(`${a.ledger} has no round ${a.round ?? ''}`)
  const judged = rounds.map((round) => ({ round, lines: ledger.filter((l) => l.round === round) })).map((r) => ({ ...r, ...judge(r.lines) }))
  const last = judged.at(-1)

  for (const r of judged) console.log(`round ${r.round}: ${r.won ? 'WON' : 'not won'}, ${r.lines[0].candidate} against ${r.lines[0].baseline}`)
  console.log()
  for (const r of last.reviewers) console.log(`${r.reviewer}: ${r.prefers ? 'prefers the candidate' : 'does not prefer it'}. ${r.wins} won, ${r.losses} lost, ${r.unsettled} unsettled, ${r.ties} tied`)
  if (last.lost.length) console.log(`lost for most reviewers: ${last.lost.join(', ')}`)
  if (last.lines.length < 2) console.log('one reviewer is no council: it takes two')

  console.log('\nscores, a hint of where to work and not a condition:')
  for (const c of CATEGORIES) {
    const moves = last.lines.map(({ scores }) => {
      const [b, n] = [scores.baseline[c], scores.candidate[c]]
      return { now: (n[0] + n[1]) / 2, gain: (n[0] + n[1] - b[0] - b[1]) / 2, noise: Math.max(Math.abs(b[0] - b[1]), Math.abs(n[0] - n[1])) }
    })
    const gain = median(moves.map((m) => m.gain))
    const real = moves.filter((m) => Math.abs(m.gain) > m.noise).length > moves.length / 2
    console.log(`  ${c.padEnd(12)} ${median(moves.map((m) => m.now)).toFixed(1)}  ${gain < 0 ? '' : '+'}${gain.toFixed(1)}${real ? '' : '  within the noise'}`)
  }

  if (a.findings) {
    console.log('\nfindings on the candidate:')
    const order = ['broken', 'structural', 'systemic', 'cosmetic']
    const found = last.lines.flatMap((l) => l.findings.filter((f) => f.version !== 'baseline').map((f) => ({ ...f, who: l.reviewer })))
    found.sort((x, y) => order.indexOf(x.severity) - order.indexOf(y.severity) || x.screen.localeCompare(y.screen))
    for (const f of found) console.log(`  ${f.severity}  ${f.screen}, ${f.location} (${f.who}): ${f.problem} Fix: ${f.fix}`)
  }
  if (judged.length >= 2 && judged.slice(-2).every((r) => !r.won)) console.log('\nSTOP: two rounds in a row did not win')
  process.exit(last.won ? 0 : 1)
}
