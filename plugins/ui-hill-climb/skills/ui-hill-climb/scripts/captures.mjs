// What the other scripts share: reading capture folders (capture.mjs writes them) and their --help.
import fs from 'node:fs'
import path from 'node:path'
import { parseArgs } from 'node:util'

export function die(message) {
  console.error(message)
  process.exit(2)
}

// The options of a script. --help prints the comment at the head of its file.
export function options(file, spec, required, argv = process.argv.slice(2)) {
  const usage = fs
    .readFileSync(file, 'utf8')
    .split('\n')
    .slice(1)
    .reduce((out, line) => (out.done || !line.startsWith('//') ? { ...out, done: true } : { lines: [...out.lines, line.slice(3)] }), { lines: [] })
    .lines.join('\n')
  if (argv.includes('--help') || argv.includes('-h')) {
    console.log(usage)
    process.exit(0)
  }
  let values
  try {
    ;({ values } = parseArgs({ args: argv, options: spec }))
  } catch (e) {
    die(e.message)
  }
  for (const name of required) if (!values[name]) die(`--${name} is required. See --help.`)
  return values
}

// A folder's shots, by name (<screen>.<viewport>.<theme>). `image` is false for one that failed.
export function readCapture(dir) {
  if (!fs.existsSync(dir)) die(`no capture in ${dir}`)
  const reportFile = path.join(dir, 'report.json')
  const report = fs.existsSync(reportFile) ? JSON.parse(fs.readFileSync(reportFile, 'utf8')) : { shots: [] }
  const shots = new Map()
  for (const f of fs.readdirSync(dir)) if (f.endsWith('.png')) shots.set(f.slice(0, -4), { image: true })
  for (const s of report.shots) {
    const name = s.file.slice(0, -4)
    shots.set(name, { image: shots.has(name) && !s.error, ...s })
  }
  return { dir, shots, axe: report.axe }
}

// The names of the shots to compare. A shot that only one of the two has is an error, never a shot
// less: the screen that broke is the one that would be left out. `only` names screens or shots.
export function sharedShots(before, after, only) {
  const wanted = only?.split(',').map((s) => s.trim())
  const all = [...new Set([...before.shots.keys(), ...after.shots.keys()])].sort()
  const names = wanted ? all.filter((n) => wanted.some((w) => n === w || n.split('.')[0] === w)) : all
  const problems = (wanted ?? []).filter((w) => !names.some((n) => n === w || n.split('.')[0] === w)).map((w) => `${w}: in neither capture`)
  for (const n of names) for (const c of [before, after]) if (!c.shots.get(n)?.image) problems.push(`${n}: missing from ${c.dir}`)
  if (names.length === 0) problems.push('the two captures have no shot')
  if (problems.length) die(`these captures cannot be compared:\n  ${problems.join('\n  ')}`)
  return names
}
