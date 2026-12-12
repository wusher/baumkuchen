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
  // Tops of the lines of the text in p, one per line. Only text-node rects count (the padded box of an
  // inline <code> sits above its line and would read as a line of its own); a rect joins the current line
  // when its vertical centre falls inside that line's span. A line's top comes from text in p's own font
  // when it has any, so a code face's metrics do not shift it.
  const summaryLines = (p) => {
    const rects = [];
    const walker = document.createTreeWalker(p, NodeFilter.SHOW_TEXT);
    for (let n = walker.nextNode(); n; n = walker.nextNode()) {
      if (!n.nodeValue.trim()) continue;
      const own = n.parentElement === p;
      const r = document.createRange(); r.selectNodeContents(n);
      for (const q of r.getClientRects()) if (q.height > 0) rects.push({ top: q.top, bottom: q.bottom, own });
    }
    rects.sort((x, y) => x.top - y.top);
    const lines = [];
    for (const q of rects) {
      const mid = (q.top + q.bottom) / 2, last = lines[lines.length - 1];
      if (last && mid < last.bottom && mid > last.top) {
        last.bottom = Math.max(last.bottom, q.bottom);
        if (q.own) last.ownTop = Math.min(last.ownTop ?? Infinity, q.top);
      } else lines.push({ top: q.top, bottom: q.bottom, ownTop: q.own ? q.top : undefined });
    }
    return lines.map((l) => Math.round((l.ownTop ?? l.top) * 100) / 100);
  };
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
    // probes with inline code: the padded <code> rects must not read as extra lines.
    // A one-line centred summary with three code elements has no line pitch (skipped, and counted);
    // the same code in a long summary still measures its true pitch.
    const codeP = (text) => text.split(/(`[^`]+`)/).map((x) => x[0] === '`' ? '<code style="padding:.35em .5em">' + x.slice(1, -1) + '</code>' : x).join('');
    const probes = [
      ['A short title', 'Three vim: `nu`, `rnu`, `list`', true],
      ['A long title that cannot fit on one line, so it takes a second line at every width the page is shown at', 'Three vim: `nu`, `rnu`, `list`', true],
      ['A short title', words + 'Use `set nu`, `set rnu` and `set list` ' + words, false],
    ];
    for (const [title, text, one] of probes) {
      const c = src.cloneNode(true);
      c.querySelector('h2 a').textContent = title;
      const p = c.querySelector('.lead p') || c.querySelector('.lead');
      p.innerHTML = codeP(text);
      if (one) p.style.textAlign = 'center';
      c.dataset.probe = one ? 'one-line-code' : 'multi-line-code';
      feed.appendChild(c);
    }
  }
  const probe = () => { const s = document.createElement('span'); s.style.cssText = 'display:inline-block;width:0;height:0'; return s; };
  const out = { one: [], two: [], skipped: [], badProbe: false, multi: 0 };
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
    // the second summary line: the text's own line boxes, not the padded box of an inline <code>
    const lines = summaryLines(p);
    if (lines.length < 2) { // a one-line summary has no line pitch to compare
      if (card.dataset.probe) out.skipped.push(card.dataset.probe);
      continue;
    }
    if (card.dataset.probe === 'one-line-code') out.badProbe = true; // a one-line probe measured as several lines
    const pitch = lines[1] - lines[0]; // same font and line box, so the pitch is the baseline pitch
    const row = { title: a.textContent.trim().slice(0, 30), titleLines, titleToS1: s1 - tBase, s1ToS2: pitch };
    if (card.dataset.probe === 'multi-line-code') out.multi++;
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
    check(!m.badProbe && m.skipped.length === 2, tag + ': a one-line summary with three code elements is one line (skipped, ' + m.skipped.length + '/2)');
    check(m.multi === 1, tag + ': a multi-line summary with code elements still measures its line pitch');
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
