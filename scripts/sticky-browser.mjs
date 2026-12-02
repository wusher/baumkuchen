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
      check(!/rgba\(.*, 0\)$/.test(h.bg) && h.bg !== 'transparent', tag + ': solid ground ' + h.bg);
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
  check(await page.evaluate(() => { const d = document.getElementById('dock').getBoundingClientRect(), h = document.querySelector('header.site').getBoundingClientRect(); return Math.abs(d.top - h.bottom) < 1.5; }), 'dock hangs from the lower edge of the header');
  if (shots) await page.screenshot({ path: shots + '/sticky.png' });
  // back up
  await scrollTo(page, 0);
  check(await page.evaluate(() => !!document.querySelector('#depth-home #depth')), 'back at the top the slider is back in its place');
  check(Math.abs((await page.evaluate(() => document.getElementById('depth').getBoundingClientRect().top)) - first) < 1, 'and in the same place');
  await scrollTo(page, 900);

  // tab order: wordmark, theme, slider
  await page.evaluate(() => { document.activeElement && document.activeElement.blur(); window.scrollTo(0, 900); });
  await page.focus('.wordmark');
  const order = [];
  for (let i = 0; i < 4; i++) { await page.keyboard.press('Tab'); order.push(await page.evaluate(() => document.activeElement.id || document.activeElement.className || document.activeElement.tagName)); }
  check(order[0] === 'theme' && order[1] === 'shorter' && order[2] === 'range', 'tab order: wordmark, theme, slider (' + order.join(', ') + ')');

  // arrow keys, step buttons, mouse on the sticky slider; check no jump
  const y0 = await page.evaluate(() => scrollY);
  const textTopOk = async (what) => {
    await settle(page, 1300);
    const r = await page.evaluate(() => ({ top: document.getElementById('levels').getBoundingClientRect().top, stick: document.getElementById('dock').getBoundingClientRect().bottom, vh: innerHeight, y: scrollY, max: document.documentElement.scrollHeight - innerHeight, now: document.querySelector('#now .lbl').textContent, docked: !!document.querySelector('#dock #depth'), n: document.querySelectorAll('#range').length }));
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
  const rect = () => page.evaluate(() => ({ top: document.getElementById('levels').getBoundingClientRect().top, hd: document.getElementById('dock').getBoundingClientRect().bottom, y: scrollY, vh: innerHeight, now: document.querySelector('#now .lbl').textContent }));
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
  const h = await page.evaluate(() => document.getElementById('dock').getBoundingClientRect().bottom);
  check(h <= 667 * 0.25, 'phone: header with the slider is ' + Math.round(h) + 'px of 667 (' + Math.round(h / 6.67) + '%)');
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
  const below = (sel) => page.evaluate((s) => { const e = document.querySelector(s); const t = e.getBoundingClientRect().top; const h = document.querySelector('header.site').getBoundingClientRect().bottom + (document.getElementById('dock') ? document.getElementById('dock').getBoundingClientRect().height : 0); return { t, h }; }, sel);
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

await browser.close();
process.exit(failed ? 1 : 0);
