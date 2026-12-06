// Rendered-browser check of the rhythm inside an index card: the gap from the
// last line of the title to the first line of the summary equals the gap from
// that line to the next one (the summary's own line pitch), within 2px.
// It is held for the current type settings and for an older, smaller pair, so a
// margin worked out from the settings is proved, not a margin that fits one size.
// A one-line and a two-line title are put in at each width, so every width has both.
// Run: node scripts/card-rhythm-browser.mjs http://127.0.0.1:4318 [--shots DIR]
// Needs playwright-core and a chromium it can launch (PLAYWRIGHT_CHROMIUM, PLAYWRIGHT_CORE_DIR).
import { createRequire } from 'node:module';
const require = createRequire(process.env.PLAYWRIGHT_CORE_DIR ? process.env.PLAYWRIGHT_CORE_DIR + '/' : import.meta.url);
const { chromium } = require('playwright-core');

const args = process.argv.slice(2);
const si = args.indexOf('--shots');
const shots = si >= 0 ? args.splice(si, 2)[1] : null;
const base = args[0];
if (!base) { console.error('usage: card-rhythm-browser.mjs BASE [--shots DIR]'); process.exit(2); }
let failed = 0;
const check = (ok, what) => { console.log((ok ? 'ok   ' : 'FAIL ') + what); if (!ok) failed++; };

// baselines are read with a zero-size inline-block: its bottom edge sits on the baseline
const measure = () => {
  const feed = document.querySelector('.feed:not(.pinned)');
  const src = feed.querySelector('.card .lead') ? feed.querySelector('.card .lead').closest('.card') : null;
  if (src) {
    const words = 'The title and the first line of the summary keep the same room as two lines of the summary do, whatever the size of either one is set to. ';
    for (const title of ['A short title', 'A long title that cannot fit on one line, so it takes a second line at every width the page is shown at']) {
      const c = src.cloneNode(true);
      c.querySelector('h2 a').textContent = title;
      const p = c.querySelector('.lead p') || c.querySelector('.lead');
      p.textContent = words + words;
      feed.appendChild(c);
    }
  }
  const probe = () => { const s = document.createElement('span'); s.style.cssText = 'display:inline-block;width:0;height:0'; return s; };
  const out = { one: [], two: [] };
  for (const card of document.querySelectorAll('.feed:not(.pinned) .card')) {
    const a = card.querySelector('h2 a'), lead = card.querySelector('.lead');
    if (!a || !lead) continue;
    const lh = parseFloat(getComputedStyle(a.parentElement).lineHeight);
    const titleLines = Math.round(a.getBoundingClientRect().height / lh);
    const pt = probe(); a.appendChild(pt);
    const tBase = pt.getBoundingClientRect().bottom; pt.remove();
    const p = lead.querySelector('p') || lead;
    const p1 = probe(); p.insertBefore(p1, p.firstChild);
    const s1 = p1.getBoundingClientRect().bottom; p1.remove();
    // the second summary line: the first rect of the text whose top is below the first line's
    const range = document.createRange(); range.selectNodeContents(p);
    const tops = [...new Set([...range.getClientRects()].map((r) => Math.round(r.top * 100) / 100))].sort((x, y) => x - y);
    if (tops.length < 2) continue;
    const pitch = tops[1] - tops[0]; // same font and line box, so the pitch is the baseline pitch
    const row = { title: a.textContent.trim().slice(0, 30), titleLines, titleToS1: s1 - tBase, s1ToS2: pitch };
    (titleLines >= 2 ? out.two : out.one).push(row);
  }
  return out;
};

const browser = await chromium.launch({ executablePath: process.env.PLAYWRIGHT_CHROMIUM || undefined, args: ['--no-sandbox'] });
// the type settings the card carries (--card-*), current and an older pair
const settings = [
  { name: 'current 1.6rem/1.16 + 1rem/1.6', css: '' },
  { name: 'older 1.42rem + .98rem/1.62', css: '.card { --card-title-size: 1.42rem; --card-lead-size: .98rem; --card-lead-lh: 1.62; }' },
];
for (const set of settings) {
for (const w of [390, 1280]) {
  for (const theme of ['light', 'dark']) {
    const ctx = await browser.newContext({ viewport: { width: w, height: 900 }, colorScheme: theme });
    const page = await ctx.newPage();
    await page.addInitScript((t) => { try { localStorage.setItem('theme', t); } catch (e) {} }, theme);
    await page.goto(base + '/');
    await page.evaluate(() => document.fonts.ready);
    if (set.css) await page.addStyleTag({ content: set.css });
    const m = await page.evaluate(measure);
    const tag = set.name + ' ' + w + 'px ' + theme;
    for (const k of ['one', 'two']) {
      check(m[k].length > 0, tag + ': ' + (k === 'one' ? 'a one-line' : 'a two-line') + ' title is on the page');
      for (const r of m[k]) {
        const d = Math.abs(r.titleToS1 - r.s1ToS2);
        console.log('     ' + tag + ' ' + k + ' "' + r.title + '" title→s1 ' + r.titleToS1.toFixed(2) + ' s1→s2 ' + r.s1ToS2.toFixed(2) + ' diff ' + d.toFixed(2));
        check(d <= 2, tag + ' ' + k + ' "' + r.title + '": title→summary gap matches the summary line pitch');
      }
    }
    if (shots) await page.screenshot({ path: shots + '/' + (set.css ? 'older-' : '') + w + '-' + theme + '.png' });
    await ctx.close();
  }
}
}
await browser.close();
console.log(failed ? failed + ' check(s) failed' : 'all checks passed');
process.exit(failed ? 1 : 0);
