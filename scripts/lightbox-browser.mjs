// Rendered-browser check: while the lightbox is open the reading-depth
// arrow keys must leave the depth, the address hash and the saved choice
// alone, and Escape must give the focus back to the picture that opened it.
// Run: node scripts/lightbox-browser.mjs http://127.0.0.1:4318/post/why-the-sky-is-blue
// Needs playwright-core and a chromium it can launch (PLAYWRIGHT_CHROMIUM or default).
import { createRequire } from 'node:module';
const require = createRequire(process.env.PLAYWRIGHT_CORE_DIR ? process.env.PLAYWRIGHT_CORE_DIR + '/' : import.meta.url);
const { chromium } = require('playwright-core');

const url = process.argv[2];
if (!url) { console.error('usage: lightbox-browser.mjs URL'); process.exit(2); }
let failed = 0;
const check = (ok, what) => { console.log((ok ? 'ok   ' : 'FAIL ') + what); if (!ok) failed++; };

const browser = await chromium.launch({ executablePath: process.env.PLAYWRIGHT_CHROMIUM || undefined, args: ['--no-sandbox'] });
let page;
const state = () => page.evaluate(() => ({ hash: location.hash, saved: localStorage.getItem('depth') }));

let tried = 0;
for (const depth of ['sentence', 'paragraph', 'short', 'medium', 'long']) {
  // a fresh context per depth: no saved choice, no leftover page state
  if (page) await page.context().close();
  page = await (await browser.newContext({ viewport: { width: 1200, height: 900 } })).newPage();
  await page.goto(url + '#' + depth);
  const img = page.locator('.level img:visible').first();
  if (!(await img.count())) { console.log('skip ' + depth + ': no visible picture'); continue; }
  tried++;
  await img.focus();
  await page.keyboard.press('Enter');
  const before = await state();
  check(await page.evaluate(() => document.activeElement.classList.contains('lb-x')), depth + ': close button has focus');
  for (const key of ['ArrowRight', 'ArrowLeft', 'ArrowRight']) {
    await page.keyboard.press(key);
    const now = await state();
    check(now.hash === before.hash && now.saved === before.saved, depth + ': ' + key + ' leaves hash/saved depth (' + before.hash + ' -> ' + now.hash + ', ' + before.saved + ' -> ' + now.saved + ')');
    check(await page.evaluate(() => document.activeElement.classList.contains('lb-x')), depth + ': ' + key + ' keeps focus on close button');
  }
  await page.keyboard.press('Escape');
  check(await page.evaluate(() => document.querySelector('.lb').hidden), depth + ': Escape closes');
  check(await img.evaluate((el) => el === document.activeElement), depth + ': focus back on the opener');
  await page.evaluate(() => document.activeElement.blur());
  await page.keyboard.press('ArrowRight');
  const after = await state();
  check(after.hash !== before.hash || depth === 'long', depth + ': ArrowRight works after closing (' + before.hash + ' -> ' + after.hash + ')');
}
check(tried >= 2, 'at least two depths with a picture were exercised (' + tried + ')');
await browser.close();
process.exit(failed ? 1 : 0);
