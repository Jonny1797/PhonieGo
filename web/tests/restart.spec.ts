import { test, expect } from '@playwright/test'
import { createServer, request, type ServerResponse } from 'node:http'
import type { AddressInfo } from 'node:net'
import { startBox, words, type RunningBox } from './box'

// What the page does while the box restarts. A server in front of the box
// rewrites the software part of the state and cuts the connections, as older
// versions and phones that lose the Wi-Fi would.

let box: RunningBox
let url: string
/** What the state says about the software; null for a version from before updating. */
let software: object | null
const streams = new Set<ServerResponse>()
let connections = 0
let down = false

const run = (phase: string) => ({
  available: true, version: 'v1.3.0', previous: 'v1.2.0', result: null,
  operation: { operation: 'rollback', from: 'v1.3.0', to: 'v1.2.0', phase },
})

/** Ends the state streams; the page reconnects once the box answers again. */
function cut() {
  down = true
  for (const s of streams) s.destroy()
  streams.clear()
}

const proxy = createServer((req, res) => {
  if (down) return void req.socket.destroy()
  const events = req.url === '/api/events'
  if (events) {
    connections++
    streams.add(res)
  }
  const up = request(box.url + req.url, { method: req.method, headers: req.headers }, (r) => {
    res.writeHead(r.statusCode!, r.headers)
    if (!events) return void r.pipe(res)
    let text = ''
    r.on('data', (d) => {
      text += d
      const parts = text.split('\n\n')
      text = parts.pop()!
      for (const part of parts) {
        res.write(part.replace(/^data: (.*)$/m, (_, json) => {
          const state = JSON.parse(json)
          if (software) state.update = software
          else delete state.update
          return 'data: ' + JSON.stringify(state)
        }) + '\n\n')
      }
    })
  })
  res.on('close', () => up.destroy())
  up.on('error', () => res.destroy())
  req.pipe(up)
})

test.beforeAll(async () => {
  box = await startBox()
  await new Promise<void>((ok) => proxy.listen(0, '127.0.0.1', ok))
  url = `http://127.0.0.1:${(proxy.address() as AddressInfo).port}`
})

test.afterAll(() => {
  proxy.closeAllConnections()
  proxy.close()
  box.stop()
})

test.beforeEach(() => (down = false))

test('only a phase that restarts the box reads as the restart', async ({ page, locale }) => {
  const t = words(locale)
  software = run('downloading')
  await page.goto(url)
  await expect(page.getByText(t('software.phase.downloading'))).toBeVisible()
  cut()
  await expect(page.getByText(t('offline'))).toBeVisible()
  await expect(page.getByText(t('software.reconnecting'))).toBeHidden()
  for (const phase of ['restarting', 'going_back']) {
    software = run(phase)
    down = false
    await expect(page.getByText(t(phase === 'restarting' ? 'software.phase.restarting' : 'software.back.returning'))).toBeVisible()
    cut()
    await expect(page.getByText(t('software.reconnecting'))).toBeVisible()
  }
})

test('a version from before updating is loaded only once it has kept running', async ({ page, locale }) => {
  software = run('restarting')
  await page.goto(url + '/#/settings')
  await expect(page.getByRole('status').filter({ hasText: 'v1.2.0' })).toBeVisible()
  await page.evaluate(() => ((window as any).loadedBefore = true))
  const loaded = () => page.evaluate(() => (window as any).loadedBefore)
  const reconnect = async () => {
    const before = connections
    cut()
    down = false
    await expect.poll(() => connections).toBeGreaterThan(before)
  }

  // The older version answers while the updater still checks it, then stops:
  // the box switches back, and the page shows how that ended.
  software = null
  await reconnect()
  // As long as the updater's check.
  await page.waitForTimeout(5000)
  expect(await loaded()).toBe(true)
  software = { ...run(''), operation: null, result: { operation: 'rollback', to: 'v1.2.0', result: 'start_failed' } }
  await reconnect()
  const t = words(locale)
  await expect(page.getByRole('region', { name: t('software.back.resultTitle') }))
    .toContainText(t('software.back.start_failed', { to: 'v1.2.0', version: 'v1.3.0' }))
  // The wait that began before has ended with the connection.
  await page.waitForTimeout(7000)
  expect(await loaded()).toBe(true)

  // One that stays is loaded.
  software = null
  await reconnect()
  await expect.poll(loaded, { timeout: 20_000 }).toBeUndefined()
})
