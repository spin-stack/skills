#!/usr/bin/env node
// What a capture has wrong that the other one does not: horizontal overflow, elements off the
// screen, clipped or overflowing text, console errors and accessibility violations.
//
//   node defects.mjs --baseline ui-hill-climb/rounds/00 --candidate ui-hill-climb/rounds/03 \
//     [--only runs-table,settings]
//
// Reads the two report.json that capture.mjs wrote. Exit 1 when the candidate has a new defect, or
// when a screen is missing from one of the two (exit 2).
import { options, readCapture, sharedShots } from './captures.mjs'

const a = options(import.meta.filename, { baseline: { type: 'string' }, candidate: { type: 'string' }, only: { type: 'string' } }, ['baseline', 'candidate'])
const baseline = readCapture(a.baseline)
const candidate = readCapture(a.candidate)

// The number of defects of each kind in one shot. Counts, not selectors: a redesign renames classes.
function count(shot) {
  const n = {
    'pixels of horizontal overflow': Math.max(0, shot.pageOverflowX ?? 0),
    'elements off the screen': shot.offscreen?.length ?? 0,
    'clipped texts': shot.clipped?.length ?? 0,
    'texts out of their box': shot.textOverflow?.length ?? 0,
    'console errors': shot.consoleErrors?.length ?? 0,
  }
  for (const v of shot.axe ?? []) if (['serious', 'critical'].includes(v.impact)) n[`elements that fail axe's ${v.id}`] = v.nodes
  return n
}

let worse = 0
for (const name of sharedShots(baseline, candidate, a.only)) {
  const before = count(baseline.shots.get(name))
  const shot = candidate.shots.get(name)
  for (const [kind, now] of Object.entries(count(shot))) {
    if (now <= (before[kind] ?? 0)) continue
    worse++
    const examples = { 'elements off the screen': shot.offscreen, 'clipped texts': shot.clipped, 'texts out of their box': shot.textOverflow }[kind]
    const detail = examples?.map((e) => e.el).slice(0, 3).join(', ') ?? (kind === 'console errors' ? shot.consoleErrors[0] : '')
    console.log(`NEW  ${name}: ${now} ${kind}, ${before[kind] ?? 0} before${detail ? `  (${detail})` : ''}`)
  }
}
if (!baseline.axe || !candidate.axe) console.log('accessibility not compared: capture both with --axe')
console.log(worse ? `${worse} new defects` : 'no new defect')
process.exit(worse ? 1 : 0)
