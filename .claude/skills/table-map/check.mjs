// SPDX-License-Identifier: AGPL-3.0-only
//
// Opens <dir>/index.html in Chromium and uses it as a reader does: wheel, drag, hover, search, pin, the reference
// toggle, light and dark, a phone. map.sh runs it. The tables it picks come from the page's data, not from names
// written here, so it holds when the schema changes. Screenshots go to <dir>; exit status 1 when a check fails.
import { createRequire } from 'node:module'
const { chromium } = createRequire(process.cwd() + '/package.json')('@playwright/test')
const dir = process.argv[2]
const browser = await chromium.launch().catch(() => chromium.launch({ channel: 'chrome' }))
const failed = []
const check = (what, ok, got = '') => {
  console.log(ok ? 'ok  ' : 'FAIL', what, got)
  if (!ok) failed.push(what)
}
const settled = (page) =>
  page.evaluate(() =>
    document.fonts.ready.then(() => new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(r)))),
  )
const open = async (options = {}, hash = '') => {
  const context = await browser.newContext({
    viewport: { width: 1500, height: 900 },
    colorScheme: 'light',
    reducedMotion: 'reduce',
    ...options,
  })
  const page = await context.newPage()
  page.on('pageerror', (e) => check('no page error', false, String(e)))
  await page.goto(`file://${dir}/index.html${hash}`)
  await settled(page)
  return page
}
const shot = (page, name) => page.screenshot({ path: `${dir}/${name}.png` })
const picture = (page) => page.evaluate(() => document.querySelector('#cv').toDataURL())
const title = (page) => page.locator('#side h2').innerText()
const green = (page) =>
  page.evaluate(() => {
    const c = document.querySelector('#cv')
    const d = c.getContext('2d').getImageData(0, 0, c.width, c.height).data
    let n = 0
    for (let i = 0; i < d.length; i += 4)
      if (Math.abs(d[i] - 11) < 12 && Math.abs(d[i + 1] - 117) < 12 && Math.abs(d[i + 2] - 102) < 12) n++
    return n
  })

const first = await open()
const data = await first.evaluate(() => JSON.parse(document.querySelector('#data').textContent))
const anchor = (kind, name) => `#${kind}-${name.replace(/[_.]/g, '-')}`
const most = (count) => data.t.map((t, i) => [count(t, i), t.n]).sort((a, b) => b[0] - a[0])[0][1]
const updated = most((t, i) => (t.c === 'p' ? data.ev.filter((e) => e.t.includes(i)).length : 0))
const referring = most((t) => new Set(t.r.map((r) => r[1])).size)
const hub = most((_, i) => data.t.filter((t) => t.p !== i && t.r.some((r) => r[1] === i)).length)
const event = [...data.ev].sort((a, b) => b.t.length - a.t.length)[0].n

const jobs = {
  async pointer() {
    const page = first
    await shot(page, 'overview')
    const start = await picture(page)
    await page.mouse.move(500, 400)
    await page.mouse.wheel(0, -500)
    await settled(page)
    const zoomed = await picture(page)
    check('the wheel zooms', start !== zoomed)
    await page.mouse.down()
    await page.mouse.move(620, 470, { steps: 4 })
    await page.mouse.up()
    await settled(page)
    check('a drag pans', zoomed !== (await picture(page)))
    check('a drag pins nothing', !(await page.locator('#pin').count()))
    await page.fill('#q', updated)
    await page.keyboard.press('Enter')
    await settled(page)
    check('the search pins its table', (await title(page)) === updated, updated)
    await shot(page, 'projection')
    await page.keyboard.press('Escape')
    await page.selectOption('#mod', data.t[0].m)
    await settled(page)
    const box = await page.locator('#cv').boundingBox()
    const names = new Set(data.t.map((t) => t.n))
    let over = ''
    for (let x = 0.1; x < 0.9 && !names.has(over); x += 0.1)
      for (let y = 0.15; y < 0.9 && !names.has(over); y += 0.05) {
        await page.mouse.move(box.x + box.width * x, box.y + box.height * y)
        over = await title(page)
      }
    check('hovering shows a table', names.has(over), over)
  },
  async event() {
    const page = await open({}, anchor('event', event))
    check('a link opens its event', (await title(page)) === event, event)
    await shot(page, 'event')
  },
  async dark() {
    await shot(await open({ colorScheme: 'dark' }, anchor('table', referring)), 'dark')
  },
  async references() {
    const page = await open({}, anchor('table', referring))
    const on = await green(page)
    await shot(page, 'references')
    await page.click('#c-f')
    await settled(page)
    check('the toggle draws and removes the references', on > 0 && (await green(page)) === 0, referring)
  },
  async hub() {
    const page = await open({}, anchor('table', hub))
    const before = await green(page)
    await page.click('#hub')
    await settled(page)
    check('the button draws all references of a hub', (await green(page)) > before, hub)
    await shot(page, 'hub')
  },
  async phone() {
    const page = await open({ viewport: { width: 390, height: 800 }, hasTouch: true })
    check('a phone does not scroll sideways', (await page.evaluate(() => document.documentElement.scrollWidth)) === 390)
    await shot(page, 'phone')
  },
}
const results = await Promise.allSettled(Object.values(jobs).map((job) => job()))
results.forEach((r, i) => r.status === 'rejected' && check(Object.keys(jobs)[i], false, r.reason))

// The frame time of the busiest picture, alone. Reported, not judged: it depends on the machine.
for (const context of browser.contexts()) await context.close()
const page = await open({ reducedMotion: 'no-preference' }, anchor('table', hub))
await page.click('#hub')
const frames = await page.evaluate(
  () =>
    new Promise((done) => {
      const t = []
      let last = 0
      const step = (now) => {
        if (last) t.push(now - last)
        last = now
        if (t.length < 150) requestAnimationFrame(step)
        else done(t.sort((a, b) => a - b))
      }
      requestAnimationFrame(step)
    }),
)
console.log(`      frame time with every line of ${hub}: median ${frames[75].toFixed(1)} ms, p95 ${frames[142].toFixed(1)} ms`)
await browser.close()
process.exit(failed.length ? 1 : 0)
