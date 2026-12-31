// Tests of the scripts, from the command line as an agent runs them. They need no network, no
// Playwright and no browser: the captures are made here, and Playwright is a stand-in.
//
//   node --test scripts.test.mjs
import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import fs from 'node:fs'
import path from 'node:path'
import { after, test } from 'node:test'

const scripts = process.env.SCRIPTS_DIR ?? import.meta.dirname
const cache = path.join(process.env.XDG_CACHE_HOME || path.join(process.env.HOME, '.cache'), 'ui-hill-climb')
fs.mkdirSync(cache, { recursive: true })
const root = fs.mkdtempSync(path.join(cache, 'test-'))
after(() => fs.rmSync(root, { recursive: true, force: true }))

const folder = (() => {
  let n = 0
  return () => {
    const dir = path.join(root, String(++n))
    fs.mkdirSync(dir)
    return dir
  }
})()
const json = (file) => JSON.parse(fs.readFileSync(file, 'utf8'))
function run(cwd, script, ...args) {
  const r = spawnSync(process.execPath, [path.join(scripts, script), ...args], { cwd, encoding: 'utf8', env: { ...process.env, XDG_CACHE_HOME: path.join(root, 'cache') } })
  return { code: r.status, out: r.stdout + r.stderr }
}

// A PNG as far as these scripts read one (its size), which also carries how good the screen is. A
// reviewer here reads that and nothing else, as a real one has only the picture.
function png(quality) {
  const b = Buffer.alloc(24)
  b.writeUInt32BE(1440, 16)
  b.writeUInt32BE(900, 20)
  return Buffer.concat([b, Buffer.from(String(quality))])
}
const quality = (file) => Number(fs.readFileSync(file).subarray(24).toString())

// capture(dir, {shot: quality or {quality, ...what the report says}})
function capture(dir, shots, report = {}) {
  fs.mkdirSync(dir, { recursive: true })
  const list = Object.entries(shots).map(([name, s]) => {
    const { quality: q, ...rest } = typeof s === 'object' ? s : { quality: s }
    if (q !== undefined) fs.writeFileSync(path.join(dir, `${name}.png`), png(q))
    return { screen: name.split('.')[0], file: `${name}.png`, consoleErrors: [], ...rest }
  })
  fs.writeFileSync(path.join(dir, 'report.json'), JSON.stringify({ shots: list, ...report }))
}
const screens = (n, q) => Object.fromEntries(Array.from({ length: n }, (_, i) => [`screen${String(i + 1).padStart(2, '0')}.desktop.light`, q]))

const CATEGORIES = 'hierarchy typography spacing color consistency density usability polish responsive identity'.split(' ')
const all = (score) => Object.fromEntries(CATEGORIES.map((c) => [c, score]))

// An honest reviewer: prefers the better picture, and gives each version what its pictures show.
function honest(dir) {
  const ids = [...new Set(fs.readdirSync(dir).filter((f) => /^s\d+-a/.test(f)).map((f) => f.slice(0, 3)))]
  const q = (id, side) => quality(path.join(dir, `${id}-${side}.png`))
  const mean = (side) => Math.round(ids.reduce((sum, id) => sum + q(id, side), 0) / ids.length)
  return {
    pairs: ids.map((id) => ({ pair: id, winner: q(id, 'a') === q(id, 'b') ? 'tie' : q(id, 'a') > q(id, 'b') ? 'a' : 'b', reason: 'the better one' })),
    scores: { a: all(mean('a')), b: all(mean('b')) },
    findings: [{ pair: ids[0], side: q(ids[0], 'a') > q(ids[0], 'b') ? 'b' : 'a', location: 'header', severity: 'structural', problem: 'the worse one', fix: 'like the other' }],
  }
}
// A reviewer that likes the letter a, whatever is in it.
const sideways = (dir) => ({ ...honest(dir), pairs: honest(dir).pairs.map((p) => ({ ...p, winner: 'a' })) })

// One that sees the difference in the first three pairs and says "a" to the rest.
const wavering = (dir) => ({ ...honest(dir), pairs: honest(dir).pairs.map((p, i) => (i < 3 ? p : { ...p, winner: 'a' })) })

// A round, from two captures to the ledger. `reviewers` maps a name to how it answers.
function council(dir, { round = 1, baseline = 'base', candidate = 'cand', reviewers = { one: honest, two: honest, three: honest } } = {}) {
  fs.writeFileSync(path.join(dir, 'context.md'), 'A console for people on call.')
  const prepared = run(dir, 'council.mjs', 'prepare', '--round', String(round), '--baseline', baseline, '--candidate', candidate, '--reviewers', Object.keys(reviewers).join(), '--context', 'context.md')
  assert.equal(prepared.code, 0, prepared.out)
  const key = json(path.join(dir, candidate, `council-${round}.json`))
  for (const seat of key.seats) {
    const at = path.join(key.calls, seat.folder)
    fs.writeFileSync(path.join(at, 'answer.json'), JSON.stringify(reviewers[seat.reviewer](at)))
  }
  return key
}
const record = (dir, { round = 1, candidate = 'cand' } = {}, ...more) => run(dir, 'council.mjs', 'record', '--round', String(round), '--candidate', candidate, '--ledger', 'ledger.jsonl', ...more)
const verdict = (dir, ...more) => run(dir, 'council.mjs', 'verdict', '--ledger', 'ledger.jsonl', ...more)
const ledger = (dir) => fs.readFileSync(path.join(dir, 'ledger.jsonl'), 'utf8').trim().split('\n').map((l) => JSON.parse(l))

test('each score and each verdict is filed under the version that was judged', () => {
  for (const [base, cand] of [[8, 5], [5, 8]]) {
    const dir = folder()
    capture(path.join(dir, 'base'), screens(6, base))
    capture(path.join(dir, 'cand'), screens(6, cand))
    council(dir)
    assert.equal(record(dir).code, 0)
    for (const line of ledger(dir)) {
      assert.deepEqual(line.scores.baseline, all([base, base]))
      assert.deepEqual(line.scores.candidate, all([cand, cand]))
      assert.ok(line.pairs.every((p) => p.winner === (cand > base ? 'candidate' : 'baseline')))
      assert.ok(line.findings.every((f) => f.version === (cand > base ? 'baseline' : 'candidate')))
    }
    assert.equal(verdict(dir).code, cand > base ? 0 : 1)
  }
})

test('in a call a letter is one version on every image, and the second call has the other one', () => {
  const dir = folder()
  capture(path.join(dir, 'base'), screens(12, 3))
  capture(path.join(dir, 'cand'), screens(12, 7))
  const key = council(dir)
  for (const reviewer of ['one', 'two', 'three']) {
    const first = {}
    for (const seat of key.seats.filter((s) => s.reviewer === reviewer)) {
      const at = path.join(key.calls, seat.folder)
      const a = new Set(fs.readdirSync(at).filter((f) => f.endsWith('-a.png')).map((f) => quality(path.join(at, f))))
      assert.equal(a.size, 1)
      ;(first[seat.pass] ??= new Set()).add([...a][0])
    }
    assert.equal(first[1].size, 1)
    assert.notDeepEqual(first[1], first[2])
  }
})

test('a reviewer finds nothing in its folder that says which version is new', () => {
  const dir = folder()
  capture(path.join(dir, 'base'), screens(6, 3))
  capture(path.join(dir, 'cand'), screens(6, 7))
  const key = council(dir)
  assert.ok(!key.calls.startsWith(dir))
  for (const seat of key.seats) {
    const at = path.join(key.calls, seat.folder)
    for (const f of ['prompt.md', 'schema.json']) assert.doesNotMatch(fs.readFileSync(path.join(at, f), 'utf8'), /baseline|candidate|round|\/cand|\/base/)
  }
})

test('a verdict that changes with the sides is noise, and noise does not win', () => {
  const dir = folder()
  capture(path.join(dir, 'base'), screens(8, 5))
  capture(path.join(dir, 'cand'), screens(8, 5))
  council(dir, { reviewers: { one: sideways, two: sideways, three: sideways } })
  assert.equal(record(dir).code, 0)
  assert.ok(ledger(dir).every((l) => l.pairs.every((p) => p.winner === 'unsettled')))
  const v = verdict(dir)
  assert.equal(v.code, 1)
  assert.match(v.out, /0 won, 0 lost, 8 unsettled/)
})

test('most reviewers have to prefer it, by more than their losses and their noise', () => {
  // Of 8 pairs the candidate is better in `better` and worse in the rest.
  const mixed = (better) => Object.fromEntries(Object.keys(screens(8)).map((s, i) => [s, i < better ? 9 : 1]))
  const cases = [
    { better: 5, reviewers: { one: honest, two: honest }, won: false, why: 'three pairs are lost for both' },
    { better: 8, reviewers: { one: honest, two: honest }, won: true, why: 'both prefer it' },
    { better: 8, reviewers: { one: honest, two: sideways }, won: false, why: 'one of two is not most' },
    { better: 8, reviewers: { one: honest, two: honest, three: sideways }, won: true, why: 'two of three' },
    { better: 8, reviewers: { one: wavering, two: wavering }, won: false, why: 'three settled wins and five unsettled' },
    { better: 8, reviewers: { one: honest }, won: false, why: 'one is no council' },
  ]
  for (const c of cases) {
    const dir = folder()
    capture(path.join(dir, 'base'), screens(8, 5))
    capture(path.join(dir, 'cand'), mixed(c.better))
    council(dir, c)
    assert.equal(record(dir).code, 0)
    assert.equal(verdict(dir).code, c.won ? 0 : 1, c.why)
  }
})

test('two rounds in a row that do not win say to stop', () => {
  const dir = folder()
  capture(path.join(dir, 'base'), screens(6, 5))
  for (const [round, q] of [[1, 8], [2, 4], [3, 4]]) {
    capture(path.join(dir, `r${round}`), screens(6, q))
    council(dir, { round, candidate: `r${round}` })
    assert.equal(record(dir, { round, candidate: `r${round}` }).code, 0)
    assert.equal(/STOP/.test(verdict(dir).out), round === 3)
  }
})

test('a capture is judged once against each baseline', () => {
  const dir = folder()
  for (const [name, q] of [['base', 5], ['best', 6], ['cand', 8]]) capture(path.join(dir, name), screens(6, q))
  council(dir, { round: 1, baseline: 'best' })
  assert.equal(record(dir).code, 0)
  const again = (round, baseline) => run(dir, 'council.mjs', 'prepare', '--round', String(round), '--baseline', baseline, '--candidate', 'cand', '--reviewers', 'one,two', '--context', 'context.md')
  assert.equal(again(2, 'best').code, 2)
  council(dir, { round: 2, baseline: 'base' })
  assert.equal(record(dir, { round: 2 }).code, 0)
  assert.deepEqual(ledger(dir).map((l) => l.baseline), ['best', 'best', 'best', 'base', 'base', 'base'])
})

test('an incomplete answer is refused, and the ledger is not touched', () => {
  const broken = {
    'no verdict on a pair': (d) => ({ ...honest(d), pairs: honest(d).pairs.slice(1) }),
    'scores of one version only': (d) => ({ ...honest(d), scores: { a: honest(d).scores.a } }),
    'a pair it was not shown': (d) => ({ ...honest(d), pairs: [...honest(d).pairs, { pair: 's99', winner: 'a' }] }),
  }
  for (const [why, answer] of Object.entries(broken)) {
    const dir = folder()
    capture(path.join(dir, 'base'), screens(6, 5))
    capture(path.join(dir, 'cand'), screens(6, 8))
    council(dir, { reviewers: { one: honest, two: honest, bad: answer } })
    const r = record(dir)
    assert.notEqual(r.code, 0, why)
    assert.match(r.out, /bad-1a/)
    assert.ok(!fs.existsSync(path.join(dir, 'ledger.jsonl')))
    assert.equal(record(dir, {}, '--drop', 'bad').code, 0)
    assert.deepEqual(ledger(dir).map((l) => l.reviewer), ['one', 'two'])
  }
})

test("an answer inside the host's own result is read", () => {
  const dir = folder()
  capture(path.join(dir, 'base'), screens(6, 5))
  capture(path.join(dir, 'cand'), screens(6, 8))
  const wrapped = (d) => ({ type: 'result', structured_output: honest(d) })
  council(dir, { reviewers: { one: wrapped, two: wrapped } })
  assert.equal(record(dir).code, 0)
  assert.equal(verdict(dir).code, 0)
})

// The screen that broke is the one that has no picture.
for (const [script, args, ok] of [
  ['compare.mjs', ['--before', 'base', '--after', 'cand', '--out', 'page'], 0],
  ['defects.mjs', ['--baseline', 'base', '--candidate', 'cand'], 0],
  ['council.mjs', ['prepare', '--round', '1', '--baseline', 'base', '--candidate', 'cand', '--reviewers', 'one,two', '--context', 'context.md'], 0],
]) {
  test(`${script}: a screen missing from one capture is an error that names it`, () => {
    const whole = { ...screens(7, 5), 'settings.desktop.light': 5 }
    const { 'settings.desktop.light': _, ...less } = whole
    const cases = [
      { base: whole, cand: less, code: 2 },
      { base: less, cand: whole, code: 2 },
      // An old picture beside a report that says the shot failed is not the screen of now.
      { base: whole, cand: { ...whole, 'settings.desktop.light': { quality: 5, error: 'Timeout' } }, code: 2 },
      { base: whole, cand: whole, code: ok },
    ]
    for (const c of cases) {
      const dir = folder()
      fs.writeFileSync(path.join(dir, 'context.md'), 'x')
      capture(path.join(dir, 'base'), c.base)
      capture(path.join(dir, 'cand'), c.cand)
      const r = run(dir, script, ...args)
      assert.equal(r.code, c.code, r.out)
      if (c.code) assert.match(r.out, /settings\.desktop\.light: missing from/)
      if (c.code) assert.ok(!fs.existsSync(path.join(dir, 'page')))
    }
  })
}

test('compare.mjs: a screen asked for by a name that does not exist is an error', () => {
  const dir = folder()
  capture(path.join(dir, 'base'), screens(2, 5))
  capture(path.join(dir, 'cand'), screens(2, 5))
  assert.notEqual(run(dir, 'compare.mjs', '--before', 'base', '--after', 'cand', '--out', 'page', '--only', 'screen01,setings').code, 0)
})

test('compare.mjs: the page holds its texts as they were written', () => {
  const dir = folder()
  capture(path.join(dir, 'base'), screens(1, 5))
  capture(path.join(dir, 'cand'), screens(1, 5))
  const r = run(dir, 'compare.mjs', '--before', 'base', '--after', 'cand', '--out', 'page', '--title', 'Costs $& $5', '--note', '</script><b>')
  assert.equal(r.code, 0, r.out)
  const page = fs.readFileSync(path.join(dir, 'page', 'index.html'), 'utf8')
  assert.match(page, /<title>Costs \$&amp; \$5<\/title>/)
  assert.equal(JSON.parse(page.match(/id="data">(.*?)<\/script>/s)[1]).note, '</script><b>')
})

test('compare.mjs: verdicts are shown only beside the two captures they judged', () => {
  const dir = folder()
  for (const [name, q] of [['base', 5], ['cand', 8], ['later', 8]]) capture(path.join(dir, name), screens(6, q))
  council(dir)
  record(dir)
  const page = (after) => run(dir, 'compare.mjs', '--before', 'base', '--after', after, '--out', 'page', '--ledger', 'ledger.jsonl', '--round', '1')
  assert.equal(page('cand').code, 0)
  assert.match(page('later').out, /judged cand/)
  assert.notEqual(page('later').code, 0)
})

test('defects.mjs: only what is new fails', () => {
  const clean = { quality: 5 }
  const flawed = { quality: 5, clipped: [{ el: 'span.a' }], consoleErrors: ['old'] }
  const cases = [
    { base: flawed, cand: flawed, code: 0 },
    { base: flawed, cand: clean, code: 0 },
    { base: clean, cand: { quality: 5, clipped: [{ el: 'span.new' }] }, code: 1, says: /1 clipped texts, 0 before .*span\.new/ },
    { base: clean, cand: { quality: 5, pageOverflowX: 12 }, code: 1, says: /12 pixels of horizontal overflow/ },
    { base: clean, cand: { quality: 5, axe: [{ id: 'color-contrast', impact: 'serious', nodes: 2 }] }, code: 1, says: /color-contrast/ },
    { base: clean, cand: { quality: 5, axe: [{ id: 'region', impact: 'moderate', nodes: 2 }] }, code: 0 },
  ]
  for (const c of cases) {
    const dir = folder()
    capture(path.join(dir, 'base'), { 'x.desktop.light': c.base }, { axe: true })
    capture(path.join(dir, 'cand'), { 'x.desktop.light': c.cand }, { axe: true })
    const r = run(dir, 'defects.mjs', '--baseline', 'base', '--candidate', 'cand')
    assert.equal(r.code, c.code, r.out)
    if (c.says) assert.match(r.out, c.says)
    assert.doesNotMatch(r.out, /not compared/)
  }
})

// A Playwright that opens nothing and writes down what it is asked.
function app(set) {
  const dir = folder()
  const pw = path.join(dir, 'node_modules', 'playwright')
  fs.mkdirSync(pw, { recursive: true })
  fs.writeFileSync(path.join(pw, 'index.js'), `
    const fs = require('node:fs')
    const say = (...what) => fs.appendFileSync('calls', JSON.stringify(what) + '\\n')
    const page = {
      on() {}, keyboard: {},
      clock: { setFixedTime: async (t) => say('time', t) },
      route: async (url) => say('route', url),
      goto: async (url, o) => { say('goto', url, o.waitUntil); if (url.includes('broken')) throw new Error('no page') },
      evaluate: async (f) => (f.name === 'measure' ? { pageOverflowX: 0, offscreen: [], clipped: [], textOverflow: [] } : undefined),
      screenshot: async (o) => fs.writeFileSync(o.path, 'png'),
    }
    const context = { addInitScript: async (s) => say('init', s), newPage: async () => page, close: async () => {} }
    exports.chromium = { launch: async () => ({ newContext: async (o) => (say('context', o.colorScheme), context), close: async () => {} }) }
  `)
  fs.writeFileSync(path.join(dir, 'screens.json'), JSON.stringify({ viewports: { desktop: [1440, 900] }, ...set }))
  const shoot = (...more) => run(dir, 'capture.mjs', '--base-url', 'http://app', '--screens', 'screens.json', '--out', 'out', ...more)
  const calls = () => fs.readFileSync(path.join(dir, 'calls'), 'utf8').trim().split('\n').map((l) => JSON.parse(l))
  return { dir, shoot, calls }
}

test('capture.mjs: a loading state, a stored theme and a fixed time can be captured', () => {
  const a = app({
    themes: ['light', 'dark'],
    init: "localStorage.theme='{theme}'",
    time: '2026-01-15T10:00:00Z',
    screens: [{ id: 'runs', path: '/runs' }, { id: 'loading', path: '/runs', hold: '**/api/*' }, { id: 'log', path: '/log', waitUntil: 'load' }],
  })
  const r = a.shoot()
  assert.equal(r.code, 0, r.out)
  const of = (what) => a.calls().filter((c) => c[0] === what)
  assert.deepEqual(of('init').slice(0, 2).map((c) => c[1]), ["localStorage.theme='light'", "localStorage.theme='dark'"])
  assert.equal(of('time').length, 6)
  assert.deepEqual(of('goto').filter((_, i) => i % 2 === 0).map((c) => c[2]), ['networkidle', 'load', 'load'])
  assert.deepEqual(of('route').map((c) => c[1]), ['**/api/*', '**/api/*'])
  assert.equal(json(path.join(a.dir, 'out', 'report.json')).shots.length, 6)
})

test('capture.mjs: a failed shot fails the run and is in the report', () => {
  const a = app({ screens: [{ id: 'ok', path: '/' }, { id: 'broken', path: '/broken' }] })
  assert.equal(a.shoot().code, 1)
  assert.match(json(path.join(a.dir, 'out', 'report.json')).shots[1].error, /no page/)
})

test('capture.mjs: refuses what would pass for a capture and is not one', () => {
  const a = app({ screens: [{ id: 'ok', path: '/' }] })
  assert.equal(a.shoot('--only', 'okk').code, 2)
  assert.equal(a.shoot('--axe').code, 2, 'without @axe-core/playwright')
  assert.equal(a.shoot().code, 0)
  assert.equal(a.shoot().code, 2, 'into a folder that holds a capture')
})

for (const script of ['capture.mjs', 'compare.mjs', 'council.mjs', 'defects.mjs']) {
  test(`${script} --help says how to call it`, () => {
    const r = run(root, script, '--help')
    assert.equal(r.code, 0)
    assert.match(r.out, new RegExp(`node ${script}`))
    assert.notEqual(run(root, script).code, 0)
  })
}
