// Rendered-browser check of the sticky header and the slider that comes into it.
// Run: node scripts/sticky-browser.mjs http://127.0.0.1:4318 POST [SOLO [FOOT]] [--shots DIR]
//   POST  path of a post with two or more depths and a long text
//   SOLO  path of a post with one depth (long enough to scroll)
//   FOOT  path of a post with a footnote in its longest depth
// Needs playwright-core and a chromium it can launch (PLAYWRIGHT_CHROMIUM, PLAYWRIGHT_CORE_DIR).
import { createRequire } from 'node:module';
const require = createRequire(process.env.PLAYWRIGHT_CORE_DIR ? process.env.PLAYWRIGHT_CORE_DIR + '/' : import.meta.url);
const { chromium } = require('playwright-core');

const args = process.argv.slice(2);
const si = args.indexOf('--shots');
const shots = si >= 0 ? args.splice(si, 2)[1] : null;
const [base, POST, SOLO, FOOT] = args;
if (!base || !POST) { console.error('usage: sticky-browser.mjs BASE POST [SOLO [FOOT]] [--shots DIR]'); process.exit(2); }
let failed = 0;
const check = (ok, what) => { console.log((ok ? 'ok   ' : 'FAIL ') + what); if (!ok) failed++; };

const browser = await chromium.launch({ executablePath: process.env.PLAYWRIGHT_CHROMIUM || undefined, args: ['--no-sandbox'] });
const open = async (w, h, o = {}) => {
  const ctx = await browser.newContext({ viewport: { width: w, height: h }, ...o });
  const page = await ctx.newPage();
  return page;
};
const hdr = (page) => page.evaluate(() => {
  const r = document.querySelector('header.site').getBoundingClientRect();
  const c = getComputedStyle(document.querySelector('header.site'));
  return { top: r.top, left: r.left, width: r.width, bottom: r.bottom, bg: c.backgroundColor, z: +c.zIndex, pos: c.position };
});
// the alpha of a computed colour: rgb(...), rgba(...) or color(srgb r g b / a)
const alphaOf = (c) => { const m = /\/\s*([\d.]+%?)\s*\)$/.exec(c) || /^rgba\(.*,\s*([\d.]+)\)$/.exec(c); if (!m) return 1; const v = m[1]; return v.endsWith('%') ? parseFloat(v) / 100 : parseFloat(v); };
const settle = (page, ms = 900) => page.waitForTimeout(ms);
const scrollTo = async (page, y) => { await page.evaluate((y) => window.scrollTo(0, y), y); await settle(page, 350); };

// 1. the header stays at the top: every kind of page, four widths, two themes
const pages = ['/', POST, '/post/about', '/no-such-page'];
for (const w of [390, 800, 1280, 1920]) {
  for (const theme of ['light', 'dark']) {
    for (const p of pages) {
      const page = await open(w, 800, { colorScheme: theme });
      await page.addInitScript((t) => { try { localStorage.setItem('theme', t); } catch (e) {} }, theme);
      await page.goto(base + p);
      await page.evaluate(() => document.fonts.ready);
      const scrollable = await page.evaluate(() => document.documentElement.scrollHeight - innerHeight);
      const col = await page.evaluate(() => document.querySelector('main, footer.site').getBoundingClientRect());
      const before = await hdr(page);
      await scrollTo(page, Math.min(600, scrollable));
      const h = await hdr(page);
      const tag = w + 'px ' + theme + ' ' + p;
      if (scrollable > 100) check(await page.evaluate(() => scrollY) > 0, tag + ': page scrolled');
      check(Math.abs(h.top) < 0.5 && h.pos === 'sticky', tag + ': header at the top (top ' + h.top + ')');
      check(Math.abs(h.left - before.left) < 0.5 && Math.abs(h.width - before.width) < 0.5, tag + ': same width and edges');
      check(alphaOf(h.bg) >= 0.85 && h.bg !== 'transparent', tag + ': ground is the paper, a little thin (alpha ' + alphaOf(h.bg).toFixed(2) + ' >= 0.85) ' + h.bg);
      check(h.z > 0 && h.z < 100, tag + ': above text, below lightbox (z ' + h.z + ')');
      await page.context().close();
    }
  }
}

// 2. the slider comes into the header
{
  const page = await open(1280, 800);
  await page.addInitScript(() => { try { localStorage.setItem('depth', 'pages'); } catch (e) {} });
  await page.goto(base + POST + '#long');
  await page.evaluate(() => document.fonts.ready);
  await settle(page);
  const inHome = await page.evaluate(() => !!document.querySelector('#depth-home #depth'));
  check(inHome, 'at the top the slider is in its place');
  const first = await page.evaluate(() => document.getElementById('depth').getBoundingClientRect().top);
  const wm0 = await page.evaluate(() => [...document.querySelectorAll('header.site .wordmark, #theme')].map((e) => e.getBoundingClientRect().toJSON()));
  const docH = await page.evaluate(() => document.documentElement.scrollHeight);
  if (shots) await page.screenshot({ path: shots + '/top.png' });
  await scrollTo(page, 900);
  check(await page.evaluate(() => !!document.querySelector('#dock #depth')), 'past the place the slider is in the header');
  check(await page.evaluate(() => document.querySelectorAll('#range').length) === 1, 'one #range');
  check(await page.evaluate(() => document.documentElement.scrollHeight) === docH, 'the page keeps its height when the slider moves');
  const wm1 = await page.evaluate(() => [...document.querySelectorAll('header.site .wordmark, #theme')].map((e) => e.getBoundingClientRect().toJSON()));
  check(JSON.stringify(wm0) === JSON.stringify(wm1), 'wordmark and theme button did not move');
  check(await page.evaluate(() => { const d = document.getElementById('dock').getBoundingClientRect(), h = document.querySelector('header.site').getBoundingClientRect(); return d.top >= h.top - 0.5 && d.bottom <= h.bottom + 0.5; }), 'the dock is inside the one row of the header');
  if (shots) await page.screenshot({ path: shots + '/sticky.png' });
  // back up
  await scrollTo(page, 0);
  check(await page.evaluate(() => !!document.querySelector('#depth-home #depth')), 'back at the top the slider is back in its place');
  check(Math.abs((await page.evaluate(() => document.getElementById('depth').getBoundingClientRect().top)) - first) < 1, 'and in the same place');
  await scrollTo(page, 900);

  // tab order: wordmark, slider, theme (the order they are drawn in)
  await page.evaluate(() => { document.activeElement && document.activeElement.blur(); window.scrollTo(0, 900); });
  await page.focus('.wordmark');
  const order = [];
  for (let i = 0; i < 5; i++) { await page.keyboard.press('Tab'); order.push(await page.evaluate(() => document.activeElement.id || document.activeElement.className || document.activeElement.tagName)); }
  // the longest depth has no longer step, so its button is not in the order
  const at = (n) => order.indexOf(n);
  check(at('shorter') === 0 && at('range') === 1 && at('theme') > at('range') && (at('longer') < 0 || at('longer') < at('theme')), 'tab order: wordmark, slider, theme (' + order.join(', ') + ')');

  // arrow keys, step buttons, mouse on the sticky slider; check no jump
  const y0 = await page.evaluate(() => scrollY);
  const textTopOk = async (what) => {
    await settle(page, 1300);
    const r = await page.evaluate(() => ({ top: document.getElementById('levels').getBoundingClientRect().top, stick: document.querySelector('header.site').getBoundingClientRect().bottom, vh: innerHeight, y: scrollY, max: document.documentElement.scrollHeight - innerHeight, now: document.querySelector('#now .lbl').textContent, docked: !!document.querySelector('#dock #depth'), n: document.querySelectorAll('#range').length }));
    check(r.top >= r.stick - 1 && r.top < r.vh && r.docked !== undefined && r.n === 1, what + ': first line in view below the header (text top ' + Math.round(r.top) + ', header ' + Math.round(r.stick) + ', depth ' + r.now + ')');
    return r;
  };
  await page.focus('#range');
  await page.keyboard.press('ArrowLeft');
  await textTopOk('arrow key');
  await page.click('#shorter');
  await textTopOk('shorter button');
  await page.click('#longer');
  await textTopOk('longer button');
  await scrollTo(page, 1200);
  const box = await page.locator('#range').boundingBox();
  await page.mouse.click(box.x + 6, box.y + box.height / 2);
  const r = await textTopOk('mouse on the track');
  check(r.now.length > 0, 'mouse changed the depth to ' + r.now);
  if (shots) await page.screenshot({ path: shots + '/after-change.png' });
  await page.context().close();
}

// 2b. a change of depth far down a long text, from the sticky slider
if (FOOT) {
  const page = await open(1280, 800);
  await page.goto(base + FOOT + '#long');
  await page.evaluate(() => document.fonts.ready);
  await settle(page);
  await scrollTo(page, 4000);
  check(await page.evaluate(() => !!document.querySelector('#dock #depth')), 'far down: the slider is in the header');
  const rect = () => page.evaluate(() => ({ top: document.getElementById('levels').getBoundingClientRect().top, hd: document.querySelector('header.site').getBoundingClientRect().bottom, y: scrollY, vh: innerHeight, now: document.querySelector('#now .lbl').textContent }));
  await page.click('#shorter');
  await settle(page, 1500);
  let r = await rect();
  check(r.top >= r.hd - 1 && r.top < r.vh, 'far down, longer -> shorter: first line below the header (top ' + Math.round(r.top) + ', header ' + Math.round(r.hd) + ', depth ' + r.now + ')');
  await scrollTo(page, 600);
  await page.click('#shorter').catch(() => {});
  await settle(page, 1500);
  r = await rect();
  check(r.top >= r.hd - 1 && r.top < r.vh, 'again to the shortest: first line in view (top ' + Math.round(r.top) + ', header ' + Math.round(r.hd) + ', depth ' + r.now + ')');
  if (shots) await page.screenshot({ path: shots + '/far-down-change.png' });
  await page.context().close();
}

// 3. a drag that starts in the page and goes on through a scroll is not stopped
{
  const page = await open(1280, 800);
  await page.goto(base + (FOOT || POST) + '#long');
  await page.evaluate(() => document.fonts.ready);
  await settle(page);
  await scrollTo(page, 40);
  check(await page.evaluate(() => !!document.querySelector('#depth-home #depth')), 'drag: the slider starts in the page');
  const box = await page.locator('#range').boundingBox();
  const n = await page.evaluate(() => +document.getElementById('range').max);
  await page.mouse.move(box.x + box.width - 8, box.y + box.height / 2);
  await page.mouse.down();
  await page.mouse.move(box.x + box.width - 40, box.y + box.height / 2, { steps: 4 });
  await page.mouse.wheel(0, 700); // the place of the slider leaves the view mid-drag
  await settle(page, 500);
  check(await page.evaluate(() => scrollY) > 300, 'drag: the page scrolled during the drag (' + await page.evaluate(() => scrollY) + ')');
  check(await page.evaluate(() => !!document.querySelector('#depth-home #depth')), 'drag: the slider stays in place while the pointer is down');
  await page.mouse.move(box.x + box.width * 0.5, box.y + box.height / 2, { steps: 6 });
  await settle(page, 300);
  const mid = await page.evaluate(() => +document.getElementById('range').value);
  check(mid < n - 0.3, 'drag: the thumb kept following the pointer (value ' + mid.toFixed(2) + ' of ' + n + ')');
  await page.mouse.up();
  await settle(page, 1500);
  check(await page.evaluate(() => document.querySelectorAll('#range').length) === 1, 'drag: one #range');
  const y = await page.evaluate(() => scrollY);
  await scrollTo(page, y + 5);
  check(await page.evaluate(() => !!document.querySelector('#dock #depth') || scrollY < 100), 'drag: after the release the slider goes to the header when it is away');
  await page.context().close();
}

// 4. phone: the height of the header with the slider
{
  const page = await open(390, 667);
  await page.goto(base + POST + '#long');
  await page.evaluate(() => document.fonts.ready);
  await settle(page);
  await scrollTo(page, 1200);
  const h = await page.evaluate(() => document.querySelector('header.site').getBoundingClientRect().bottom);
  check(h <= 64, 'phone: header with the slider is ' + Math.round(h) + 'px (<= 64)');
  check(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), 'phone: no sideways scroll');
  const wc = await page.evaluate(() => getComputedStyle(document.querySelector('#dock .wc')).display);
  check(wc === 'none', 'phone: count and time hidden in the header');
  if (shots) await page.screenshot({ path: shots + '/phone-sticky.png' });
  await page.context().close();
}

// 5. one depth: no slider, no empty slot
if (SOLO) {
  const page = await open(1280, 800);
  await page.goto(base + SOLO);
  await page.evaluate(() => document.fonts.ready);
  await scrollTo(page, 500);
  check(await page.evaluate(() => !document.querySelector('#range, #dock, #depth-home')), 'one depth: no slider and no slot');
  check(Math.abs((await hdr(page)).top) < 0.5, 'one depth: the header is sticky');
  await page.context().close();
}

// 6. footnote and its return link show below the header
if (FOOT) {
  const page = await open(1280, 800);
  await page.goto(base + FOOT + '#long');
  await page.evaluate(() => document.fonts.ready);
  await settle(page);
  const below = (sel) => page.evaluate((s) => { const e = document.querySelector(s); const t = e.getBoundingClientRect().top; const h = document.querySelector('header.site').getBoundingClientRect().bottom; return { t, h }; }, sel);
  await page.click('a[href="#fn:1"]');
  await settle(page, 700);
  let r = await below('#fn\\:1');
  check(r.t >= r.h - 1, 'footnote target below the header (' + Math.round(r.t) + ' >= ' + Math.round(r.h) + ')');
  await page.click('a[href="#fnref:1"]');
  await settle(page, 700);
  r = await below('#fnref\\:1');
  check(r.t >= r.h - 1, 'return target below the header (' + Math.round(r.t) + ' >= ' + Math.round(r.h) + ')');
  await page.context().close();
}

// 7. no script: sticky from CSS alone; slider where it was
{
  const page = await open(1280, 800, { javaScriptEnabled: false });
  await page.goto(base + POST);
  await scrollTo(page, 800);
  check(Math.abs((await hdr(page)).top) < 0.5, 'no script: the header is sticky');
  check(await page.evaluate(() => !document.documentElement.classList.contains('js') && !!document.querySelector('#depth-home #depth')), 'no script: slider in its place, all depths shown');
  await page.context().close();
}

// 8. reduced motion: the slider moves with no animation
{
  const page = await open(1280, 800, { reducedMotion: 'reduce' });
  await page.goto(base + POST + '#long');
  await page.evaluate(() => document.fonts.ready);
  await settle(page);
  await scrollTo(page, 900);
  check(await page.evaluate(() => getComputedStyle(document.getElementById('dock')).animationName === 'none'), 'reduced motion: dock has no animation');
  check(await page.evaluate(() => !!document.querySelector('#dock #depth')), 'reduced motion: slider in the header');
  await page.context().close();
}

// 9. lightbox: the header does not move sideways
{
  const page = await open(1280, 800);
  await page.goto(base + POST + '#medium');
  await page.evaluate(() => document.fonts.ready);
  await settle(page);
  const img = page.locator('.level img:visible').first();
  if (await img.count()) {
    await scrollTo(page, 400);
    const a = await page.evaluate(() => { const r = document.querySelector('header.site').getBoundingClientRect(); return [r.left, r.width]; });
    await img.focus();
    await page.keyboard.press('Enter');
    await settle(page, 300);
    const b = await page.evaluate(() => { const r = document.querySelector('header.site').getBoundingClientRect(); return [r.left, r.width]; });
    check(a[0] === b[0] && a[1] === b[1], 'lightbox: the header keeps its edges (' + a + ' -> ' + b + ')');
    await page.keyboard.press('Escape');
  } else console.log('skip lightbox: no visible picture');
  await page.context().close();
}

// 10. measured heights, widths and touch targets, docked and not, both themes, all widths
{
  const rows = [];
  for (const w of [390, 1280, 1920]) {
    for (const theme of ['light', 'dark']) {
      const page = await open(w, 800, { colorScheme: theme, hasTouch: w === 390, isMobile: w === 390 });
      await page.addInitScript((t) => { try { localStorage.setItem('theme', t); } catch (e) {} }, theme);
      const measure = () => page.evaluate(() => {
        const q = (s) => document.querySelector(s), box = (e) => (e ? e.getBoundingClientRect() : null);
        const vis = (e) => !!e && getComputedStyle(e).display !== 'none' && e.getBoundingClientRect().width > 0;
        const h = box(q('header.site')), m = box(q('main')), wm = box(q('.wordmark')), th = box(q('#theme'));
        const tr = box(q('.track')), sb = [q('#shorter'), q('#longer')];
        return { h: h.height, left: h.left, width: h.width, mainLeft: m.left, mainWidth: m.width, wm: [wm.left, wm.top], th: [th.right, th.top],
          wmH: wm.height, thH: th.height, track: tr ? tr.width : null, docked: !!q('#dock #depth'),
          steps: sb.map(vis), stepH: sb.map((e) => (vis(e) ? box(e).height : null)), stepW: sb.map((e) => (vis(e) ? box(e).width : null)),
          rangeH: q('#range') ? box(q('#range')).height : null,
          name: q('#now .lbl') ? getComputedStyle(q('#now .lbl')).display !== 'none' && q('#now').offsetWidth > 0 : null,
          wc: q('#now .wc') ? q('#now').offsetWidth > 0 && getComputedStyle(q('#now .wc')).display !== 'none' : null,
          title: q('#range') ? q('#range').title : null, themeText: vis(q('.theme-name')),
          sideways: document.documentElement.scrollWidth > innerWidth };
      });
      const home = (p) => page.goto(base + p).then(() => page.evaluate(() => document.fonts.ready)).then(() => settle(page, 600));
      await home('/'); const idx = await measure();
      await home(POST + '#long'); await page.evaluate(() => scrollTo(0, 0)); await settle(page, 500);
      const top = await measure();
      if (shots) await page.screenshot({ path: shots + '/' + w + '-' + theme + '-undocked.png' });
      await scrollTo(page, 1200); const dk = await measure();
      if (shots) await page.screenshot({ path: shots + '/' + w + '-' + theme + '-docked.png' });
      const lim = w === 390 ? 64 : 56, tag = w + 'px ' + theme;
      check(idx.h <= lim && top.h <= lim && dk.h <= lim, tag + ': header ' + idx.h + '/' + top.h + '/' + dk.h + 'px (index/post/docked) <= ' + lim);
      check(idx.h === top.h && top.h === dk.h, tag + ': the same height on the index, the post and docked');
      check(dk.docked && !top.docked, tag + ': docked past the place, not at the top');
      check(Math.abs(dk.left - dk.mainLeft) < 0.5 && Math.abs(dk.width - dk.mainWidth) < 0.5, tag + ': header edges are the --measure column (' + dk.left + ',' + dk.width + ')');
      check(JSON.stringify(top.wm) === JSON.stringify(dk.wm) && JSON.stringify(top.th) === JSON.stringify(dk.th), tag + ': wordmark and theme button do not move sideways or up');
      check(dk.track >= 120, tag + ': track ' + Math.round(dk.track) + 'px >= 120');
      check(!dk.sideways, tag + ': no sideways scroll');
      check(dk.wc === false, tag + ': count and time hidden when docked');
      if (w === 390) {
        check(dk.name === false && !!dk.title, tag + ': depth name hidden, kept as title "' + dk.title + '"');
        check(!dk.themeText, tag + ': theme text hidden');
        check(dk.thH >= 44 && dk.wmH >= 44, tag + ': touch targets theme ' + dk.thH + ' wordmark ' + dk.wmH);
        check(dk.rangeH >= 44, tag + ': slider hit area ' + dk.rangeH);
        for (let i = 0; i < 2; i++) if (dk.steps[i]) check(dk.stepH[i] >= 44 && dk.stepW[i] >= 44, tag + ': step target ' + dk.stepW[i] + 'x' + dk.stepH[i]);
      } else {
        check(dk.steps[0] && dk.steps[1] && dk.name === true, tag + ': step buttons, track and depth name visible');
      }
      rows.push(tag + ' index=' + idx.h + ' post=' + top.h + ' docked=' + dk.h + ' track=' + Math.round(dk.track) + ' steps=' + dk.steps + ' name=' + dk.name);
      if (w === 390) {
        // touch: tap the track, then a step button if it is shown
        const b = await page.locator('#range').boundingBox();
        await page.evaluate(() => { const r = document.getElementById('range'); if (+r.value < 1) throw new Error('start at a long depth'); });
        const before = await page.evaluate(() => document.getElementById('range').value);
        await page.touchscreen.tap(b.x + b.width * 0.1, b.y + b.height / 2);
        await settle(page, 1300);
        check(await page.evaluate((v) => document.getElementById('range').value !== v, before), tag + ': a tap on the track changes the depth');
        // a shorter text may bring the reader back to the top, where the slider is in its place
        check(await page.evaluate(() => document.querySelectorAll('#range').length === 1 && document.querySelectorAll('#dock #depth, #depth-home #depth').length === 1), tag + ': one #range, in the header or in its place, after touch');
      }
      await page.context().close();
    }
  }
  console.log(rows.join('\n'));
}

// 11. the header ground is a little thin: no difference at the top, the page felt
//     under it when scrolled, and the words on it still read (>= 4.5:1)
{
  const dec = await open(100, 100);
  await dec.goto('about:blank');
  // decode a PNG in a page and return what the colours are in each box
  const pixels = (png, boxes) => dec.evaluate(async ({ b64, boxes }) => {
    const bmp = await createImageBitmap(await (await fetch('data:image/png;base64,' + b64)).blob());
    const c = document.createElement('canvas'); c.width = bmp.width; c.height = bmp.height;
    const x = c.getContext('2d', { willReadFrequently: true }); x.drawImage(bmp, 0, 0);
    const lum = (r, g, b) => [r, g, b].map((v) => { v /= 255; return v <= 0.03928 ? v / 12.92 : Math.pow((v + 0.055) / 1.055, 2.4); }).reduce((a, v, i) => a + v * [0.2126, 0.7152, 0.0722][i], 0);
    return boxes.map((bx) => {
      const d = x.getImageData(Math.max(0, Math.floor(bx.x)), Math.max(0, Math.floor(bx.y)), Math.max(1, Math.ceil(bx.w)), Math.max(1, Math.ceil(bx.h))).data;
      let lo = 9, hi = -1, rl = 9, rh = -1; const all = [];
      for (let i = 0; i < d.length; i += 4) { const l = lum(d[i], d[i + 1], d[i + 2]); all.push(l); if (l < lo) lo = l; if (l > hi) hi = l; }
      return { lums: [lo, hi] };
    });
  }, { b64: png.toString('base64'), boxes });
  const tops = [];
  // how far two pictures of the same place differ: the largest step in any colour, and how many pixels differ
  const diff = (a, b) => dec.evaluate(async ({ a, b }) => {
    const get = async (x) => { const bmp = await createImageBitmap(await (await fetch('data:image/png;base64,' + x)).blob()); const c = document.createElement('canvas'); c.width = bmp.width; c.height = bmp.height; const g = c.getContext('2d', { willReadFrequently: true }); g.drawImage(bmp, 0, 0); return g.getImageData(0, 0, bmp.width, bmp.height).data; };
    const [p, q] = [await get(a), await get(b)];
    let max = 0, n = 0;
    for (let i = 0; i < p.length; i += 4) { const d = Math.max(Math.abs(p[i] - q[i]), Math.abs(p[i + 1] - q[i + 1]), Math.abs(p[i + 2] - q[i + 2])); if (d > 0) n++; if (d > max) max = d; }
    return { max, n, total: p.length / 4 };
  }, { a: a.toString('base64'), b: b.toString('base64') });
  const lumOf = (rgb) => rgb.map((v) => { v /= 255; return v <= 0.03928 ? v / 12.92 : Math.pow((v + 0.055) / 1.055, 2.4); }).reduce((a, v, i) => a + v * [0.2126, 0.7152, 0.0722][i], 0);
  const ratio = (a, b) => (Math.max(a, b) + 0.05) / (Math.min(a, b) + 0.05);
  const same = (a, b) => a.length === b.length && a.every((v, i) => v === b[i]);
  // the ink colours of the words in the header, as rgb, and the boxes they sit in
  const words = (page) => page.evaluate(() => {
    const cv = document.createElement('canvas').getContext('2d');
    const rgb = (c) => { cv.clearRect(0, 0, 1, 1); cv.fillStyle = '#000'; cv.fillStyle = c; cv.fillRect(0, 0, 1, 1); const d = cv.getImageData(0, 0, 1, 1).data; return [d[0], d[1], d[2]]; };
    const out = [];
    for (const [name, sel] of [['wordmark', '.wordmark'], ['theme', '#theme'], ['theme-name', '#theme .theme-name'], ['depth-name', '#now .lbl'], ['shorter', '#shorter'], ['longer', '#longer']]) {
      const e = document.querySelector('header.site ' + sel);
      if (!e) continue;
      const cs = getComputedStyle(e), r = e.getBoundingClientRect();
      if (cs.display === 'none' || r.width < 1 || r.height < 1 || e.disabled) continue;
      out.push({ name, rgb: rgb(cs.color), box: { x: r.left, y: r.top, w: r.width, h: r.height } });
    }
    return out;
  });
  const bareHeader = '<style id="bare">header.site *, header.site { color: transparent !important; border-color: transparent !important; } header.site .theme .dot, header.site .track, header.site .step, header.site .range, header.site input { visibility: hidden !important; }</style>';
  // the contrast of each word against the worst pixel under it, with the words taken away
  const readable = async (page, what, floor) => {
    const ws = await words(page);
    await page.evaluate((h) => document.head.insertAdjacentHTML('beforeend', h), bareHeader);
    await settle(page, 300);
    const png = await page.screenshot();
    await page.evaluate(() => document.getElementById('bare').remove());
    const px = await pixels(png, ws.map((w) => w.box));
    const rows = ws.map((w, i) => {
      const [lo, hi] = px[i].lums, t = lumOf(w.rgb);
      return { name: w.name, worst: Math.min(ratio(t, lo), ratio(t, hi)), lo, hi, t };
    });
    for (const r of rows) {
      check(r.worst >= floor, what + ': ' + r.name + ' reads at ' + r.worst.toFixed(2) + ':1 (>= ' + floor + ')');
      contrasts.push(what + ' ' + r.name + ' ' + r.worst.toFixed(2));
    }
  };
  const contrasts = [];
  // what a header is drawn over: put the middle of the header over the thing
  const under = async (page, sel) => {
    const ok = await page.evaluate((sel) => {
      const es = [...document.querySelectorAll(sel)].filter((e) => e.getBoundingClientRect().height > 20 && getComputedStyle(e).display !== 'none');
      const e = es[Math.min(1, es.length - 1)];
      if (!e) return false;
      const h = document.querySelector('header.site').getBoundingClientRect().height;
      const r = e.getBoundingClientRect();
      window.scrollTo(0, scrollY + r.top + Math.min(r.height, 200) / 2 - h / 2);
      return true;
    }, sel);
    await settle(page, 400);
    return ok;
  };
  const pagesAll = [['index', '/'], ['post', POST], ['pinned', '/post/about'], ['404', '/no-such-page']];
  const lab = {};
  for (const w of [390, 1280]) {
    for (const theme of ['light', 'dark']) {
      for (const [pname, path] of pagesAll) {
        const page = await open(w, 800, { colorScheme: theme });
        await page.addInitScript((t) => { try { localStorage.setItem('theme', t); } catch (e) {} }, theme);
        await page.goto(base + path);
        await page.evaluate(() => document.fonts.ready);
        await settle(page, 500);
        const tag = w + 'px ' + theme + ' ' + pname;
        const hb = await page.locator('header.site').boundingBox();
        const clip = { x: 0, y: 0, width: w, height: Math.ceil(hb.height) + 2 };
        // at the top the header looks the same as if its ground were solid
        const thin = await page.screenshot({ clip });
        // the bare ground between the wordmark and the button, with no word on it
        const gap = await page.evaluate(() => { const a = document.querySelector('.wordmark').getBoundingClientRect(), b = document.querySelector('#theme').getBoundingClientRect(), h = document.querySelector('header.site').getBoundingClientRect(); return { x: a.right + 12, y: h.top + 2, width: Math.max(4, b.left - a.right - 24), height: h.height - 4 }; });
        const thinGap = await page.screenshot({ clip: gap });
        await page.addStyleTag({ content: 'header.site { background: var(--paper) !important; -webkit-backdrop-filter: none !important; backdrop-filter: none !important; }' });
        await settle(page, 600);
        const solid = await page.screenshot({ clip });
        const solidGap = await page.screenshot({ clip: gap });
        const dg = await diff(thinGap, solidGap);
        check(dg.max === 0, tag + ': at the top the bare ground is the very same colour as a solid one (largest step ' + dg.max + '/255)');
        const df = await diff(thin, solid);
        check(df.max <= 3 && df.n <= df.total * 0.03, tag + ': at the top the header looks the same as a solid one (under the words only, from text anti-aliasing: largest step ' + df.max + '/255 in ' + df.n + ' of ' + df.total + ' pixels)');
        tops.push(tag + ' max=' + df.max + ' pixels=' + df.n + '/' + df.total);
        if (shots) await page.screenshot({ path: shots + '/blur-' + w + '-' + theme + '-' + pname + '-top.png' });
        await page.reload();
        await page.evaluate(() => document.fonts.ready);
        await settle(page, 500);
        const scrollable = await page.evaluate(() => document.documentElement.scrollHeight - innerHeight);
        await scrollTo(page, Math.min(600, Math.max(0, scrollable)));
        const g = await page.evaluate(() => { const c = getComputedStyle(document.querySelector('header.site')); return { bg: c.backgroundColor, bf: c.backdropFilter || c.webkitBackdropFilter }; });
        check(alphaOf(g.bg) > 0.8 && alphaOf(g.bg) < 0.9 && /blur\(8px\)/.test(g.bf), tag + ': scrolled, the ground is thin (' + g.bg + ') with ' + g.bf);
        if (shots) await page.screenshot({ path: shots + '/blur-' + w + '-' + theme + '-' + pname + '-scrolled.png' });
        await page.context().close();
      }
    }
  }
  // the words over dark text, a picture, code: measured, both themes, both widths
  for (const w of [390, 1280]) {
    for (const theme of ['light', 'dark']) {
      for (const [what, path, sel] of [['text', POST, '.level.is-active p, .level p'], ['black picture', '/post/code-and-pictures', 'img[src$="black.png"]'], ['white picture', '/post/code-and-pictures', 'img[src$="white.png"]'], ['code', '/post/code-and-pictures', 'pre']]) {
        const page = await open(w, 800, { colorScheme: theme });
        await page.addInitScript((t) => { try { localStorage.setItem('theme', t); localStorage.setItem('depth', 'pages'); } catch (e) {} }, theme);
        await page.goto(base + path + '#long');
        await page.evaluate(() => document.fonts.ready);
        await settle(page, 600);
        const tag = w + 'px ' + theme + ' over ' + what;
        if (await under(page, sel)) {
          await readable(page, tag, 4.5);
          if (shots && what !== 'text') await page.screenshot({ path: shots + '/over-' + what.replace(' ', '-') + '-' + w + '-' + theme + '.png' });
        } else console.log('skip ' + tag + ': nothing of the kind to go under the header');
        await page.context().close();
      }
    }
  }
  // no script: sticky, thin, readable, with the picture not in the way
  for (const w of [390, 1280]) {
    for (const theme of ['light', 'dark']) {
      const page = await open(w, 800, { colorScheme: theme, javaScriptEnabled: false });
      await page.goto(base + '/post/code-and-pictures');
      await settle(page, 600);
      const tag = w + 'px ' + theme + ' no script';
      check(Math.abs((await hdr(page)).top) < 0.5, tag + ': at the top the header is in place');
      for (const [what, sel] of [['black picture', 'img[src$="black.png"]'], ['white picture', 'img[src$="white.png"]'], ['code', 'pre']]) {
        if (await under(page, sel)) {
          const h = await hdr(page);
          check(Math.abs(h.top) < 0.5 && alphaOf(h.bg) < 0.9, tag + ' over ' + what + ': sticky and thin (top ' + h.top + ', ' + h.bg + ')');
          await readable(page, tag + ' over ' + what, 4.5);
          if (shots) await page.screenshot({ path: shots + '/nojs-' + what.replace(' ', '-') + '-' + w + '-' + theme + '.png' });
        }
      }
      await page.context().close();
    }
  }
  // the fall-backs: reduced transparency gives a solid ground and no blur; a
  // browser with no blur gets the 95% rule (read from the stylesheet, since this
  // browser has the blur and so never takes that rule)
  {
    const ctx = await browser.newContext({ viewport: { width: 1280, height: 800 } });
    const page = await ctx.newPage();
    const cdp = await ctx.newCDPSession(page);
    await cdp.send('Emulation.setEmulatedMedia', { features: [{ name: 'prefers-reduced-transparency', value: 'reduce' }] });
    await page.goto(base + POST);
    await page.evaluate(() => document.fonts.ready);
    await scrollTo(page, 600);
    const on = await page.evaluate(() => matchMedia('(prefers-reduced-transparency: reduce)').matches);
    const g = await page.evaluate(() => { const c = getComputedStyle(document.querySelector('header.site')); return { bg: c.backgroundColor, bf: c.backdropFilter }; });
    check(on && alphaOf(g.bg) === 1 && (g.bf === 'none' || !g.bf), 'reduced transparency (' + (on ? 'emulated' : 'NOT emulated') + '): the ground is solid ' + g.bg + ', filter ' + g.bf);
    await ctx.close();
    const page2 = await open(1280, 800);
    await page2.goto(base + POST);
    const rules = await page2.evaluate(() => { const out = []; const walk = (rs) => { for (const r of rs) { if (r.conditionText !== undefined && r.cssRules) { out.push(r.conditionText + ' => ' + [...r.cssRules].map((x) => x.cssText).join(' ')); walk(r.cssRules); } } }; for (const s of document.styleSheets) walk(s.cssRules); return out; });
    const nb = rules.find((r) => /^not/.test(r) && /backdrop-filter/.test(r));
    check(!!nb && /95%/.test(nb), 'the no-blur fall-back rule is the paper at 95%: ' + (nb || 'MISSING').slice(0, 160));
    await page2.context().close();
  }
  console.log('TOP DIFFERENCES\n' + tops.join('\n'));
  console.log('CONTRASTS\n' + contrasts.join('\n'));
  await dec.context().close();
}

await browser.close();
process.exit(failed ? 1 : 0);
