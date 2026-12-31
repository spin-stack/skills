#!/usr/bin/env node
// Captures the screen set of a running web app and measures the defects that need no opinion:
// horizontal overflow, clipped elements, text out of its box, console errors, and with --axe the
// accessibility violations. defects.mjs compares two captures.
//
// Run it from the target repository, whose node_modules has Playwright:
//   node capture.mjs --base-url http://localhost:3000 --screens ui-hill-climb/screens.json \
//     --out ui-hill-climb/rounds/03 [--axe] [--only runs-table,settings]
//
// screens.json:
// {
//   "viewports": {"desktop": [1440, 900], "mobile": [390, 844]},
//   "themes": ["light", "dark"],                  // prefers-color-scheme
//   "init": "localStorage.setItem('theme', '{theme}')",  // optional: JS that runs before the page's
//                                                 // own, for a theme that is a stored setting
//   "time": "2026-01-15T10:00:00Z",               // optional: the time the page reads, fixed
//   "storageState": "ui-hill-climb/auth.json",    // optional: a logged-in session
//   "screens": [
//     {"id": "runs-table", "path": "/runs", "viewports": ["desktop", "mobile"],
//      "steps": [{"click": "text=Filters"}, {"fill": ["#q", "failed"]}, {"press": "Enter"},
//                {"waitFor": "[data-row]"}, {"wait": 300}]},
//     {"id": "runs-loading", "path": "/runs", "hold": "**/api/runs*"},
//     {"id": "live-log", "path": "/runs/7/log", "waitUntil": "load", "fullPage": false}
//   ]
// }
// steps      click, fill [selector, value], press, hover, waitFor (selector), wait (ms), eval (JS).
// hold       requests that match never get an answer: how to capture a loading state.
// waitUntil  "networkidle" unless said. A page that polls or keeps a stream open needs "load".
// A screen with no "viewports" or "themes" gets all of them.
//
// Writes <out>/<id>.<viewport>.<theme>.png and <out>/report.json. A folder holds one capture of one
// state of the code, so one that already has a report is refused. Exit 1 when a shot failed.

import { createRequire } from 'node:module';
import { existsSync } from 'node:fs';
import { mkdir, readFile, writeFile } from 'node:fs/promises';
import path from 'node:path';
import { die, options } from './captures.mjs';

const text = { type: 'string' };
const args = options(
  import.meta.filename,
  { 'base-url': text, screens: text, out: text, axe: { type: 'boolean', default: false }, only: text },
  ['base-url', 'screens', 'out'],
);
if (existsSync(path.join(args.out, 'report.json'))) die(`${args.out} already holds a capture: give --out a new folder`);

const require = createRequire(path.join(process.cwd(), 'noop.js'));
function load(names) {
  for (const n of names) {
    try {
      return require(n);
    } catch {}
  }
  return null;
}
const pw = load(['playwright', '@playwright/test']);
if (!pw) die('Playwright not found from the current directory: install it in the target repository (npm i -D playwright && npx playwright install chromium)');
const AxeBuilder = args.axe ? load(['@axe-core/playwright'])?.default : null;
if (args.axe && !AxeBuilder) die('--axe: @axe-core/playwright not found: install it in the target repository (npm i -D @axe-core/playwright)');

const cfg = JSON.parse(await readFile(args.screens, 'utf8'));
const only = args.only ? new Set(args.only.split(',')) : null;
for (const id of only ?? []) if (!cfg.screens.some((s) => s.id === id)) die(`--only ${id}: no such screen in ${args.screens}`);
await mkdir(args.out, { recursive: true });

// Runs in the page: what overflows the viewport, its container, or its own box.
function measure() {
  const vw = document.documentElement.clientWidth;
  const label = (el) => {
    const id = el.id ? `#${el.id}` : '';
    const cls = typeof el.className === 'string' && el.className ? '.' + el.className.trim().split(/\s+/).slice(0, 2).join('.') : '';
    return `${el.tagName.toLowerCase()}${id}${cls}`;
  };
  const out = { pageOverflowX: document.documentElement.scrollWidth - vw, offscreen: [], clipped: [], textOverflow: [] };
  for (const el of document.querySelectorAll('body *')) {
    const cs = getComputedStyle(el);
    if (cs.display === 'none' || cs.visibility === 'hidden') continue;
    const r = el.getBoundingClientRect();
    // One pixel is how text for screen readers only is hidden. It is clipped on purpose.
    if (r.width <= 1 || r.height <= 1) continue;
    if (r.right > vw + 1 && cs.position !== 'fixed') {
      // Inside a horizontally scrollable ancestor is intended (wide tables).
      let p = el.parentElement, scrolls = false;
      while (p && p !== document.body) {
        const ox = getComputedStyle(p).overflowX;
        if (ox === 'auto' || ox === 'scroll') { scrolls = true; break; }
        p = p.parentElement;
      }
      if (!scrolls) out.offscreen.push({ el: label(el), right: Math.round(r.right), vw });
    }
    const hidesX = cs.overflowX === 'hidden' || cs.overflowX === 'clip';
    const ellipsis = cs.textOverflow === 'ellipsis';
    if (hidesX && !ellipsis && el.scrollWidth > el.clientWidth + 1 && el.children.length === 0 && el.textContent.trim()) {
      out.clipped.push({ el: label(el), text: el.textContent.trim().slice(0, 60) });
    }
    if (!hidesX && el.children.length === 0 && el.textContent.trim() && el.scrollWidth > el.clientWidth + 1 && cs.display !== 'inline') {
      out.textOverflow.push({ el: label(el), text: el.textContent.trim().slice(0, 60) });
    }
  }
  for (const k of ['offscreen', 'clipped', 'textOverflow']) out[k] = out[k].slice(0, 25);
  return out;
}

async function runStep(page, step) {
  if (step.click) await page.click(step.click);
  else if (step.fill) await page.fill(step.fill[0], step.fill[1]);
  else if (step.press) await page.keyboard.press(step.press);
  else if (step.hover) await page.hover(step.hover);
  else if (step.waitFor) await page.waitForSelector(step.waitFor);
  else if (step.wait) await page.waitForTimeout(step.wait);
  else if (step.eval) await page.evaluate(step.eval);
  else throw new Error(`unknown step ${JSON.stringify(step)}`);
}

const browser = await pw.chromium.launch();
const report = { baseUrl: args['base-url'], capturedAt: new Date().toISOString(), axe: args.axe, shots: [] };
let failed = 0;

for (const screen of cfg.screens) {
  if (only && !only.has(screen.id)) continue;
  for (const vpName of screen.viewports ?? Object.keys(cfg.viewports)) {
    const [width, height] = cfg.viewports[vpName];
    for (const theme of screen.themes ?? cfg.themes ?? ['light']) {
      const file = `${screen.id}.${vpName}.${theme}.png`;
      const shot = { screen: screen.id, viewport: vpName, theme, file, consoleErrors: [] };
      const ctx = await browser.newContext({
        viewport: { width, height },
        colorScheme: theme === 'dark' ? 'dark' : 'light',
        reducedMotion: 'reduce',
        storageState: cfg.storageState,
      });
      if (cfg.init) await ctx.addInitScript(cfg.init.replaceAll('{theme}', theme));
      const page = await ctx.newPage();
      if (cfg.time) await page.clock.setFixedTime(new Date(cfg.time));
      if (screen.hold) await page.route(screen.hold, () => {});
      page.on('console', (m) => m.type() === 'error' && shot.consoleErrors.push(m.text().slice(0, 200)));
      page.on('pageerror', (e) => shot.consoleErrors.push(String(e).slice(0, 200)));
      try {
        await page.goto(new URL(screen.path, args['base-url']).href, { waitUntil: screen.waitUntil ?? (screen.hold ? 'load' : 'networkidle') });
        for (const step of screen.steps ?? []) await runStep(page, step);
        await page.evaluate(() => document.fonts.ready);
        Object.assign(shot, await page.evaluate(measure));
        await page.screenshot({ path: path.join(args.out, file), fullPage: screen.fullPage ?? true, animations: 'disabled' });
        if (AxeBuilder) {
          const res = await new AxeBuilder({ page }).analyze();
          shot.axe = res.violations.map((v) => ({ id: v.id, impact: v.impact, nodes: v.nodes.length }));
        }
      } catch (e) {
        shot.error = String(e).slice(0, 500);
        failed++;
      }
      await ctx.close();
      report.shots.push(shot);
      const defects = (shot.pageOverflowX > 0 ? 1 : 0) + (shot.offscreen?.length ?? 0) + (shot.clipped?.length ?? 0) + (shot.textOverflow?.length ?? 0);
      console.log(`${shot.error ? 'FAIL' : 'ok  '} ${file}${defects ? `  defects=${defects}` : ''}${shot.consoleErrors.length ? `  console=${shot.consoleErrors.length}` : ''}${shot.axe?.length ? `  axe=${shot.axe.length}` : ''}`);
    }
  }
}

await browser.close();
await writeFile(path.join(args.out, 'report.json'), JSON.stringify(report, null, 2));
process.exit(failed ? 1 : 0);
