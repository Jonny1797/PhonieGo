import { test, expect } from '@playwright/test'
import { createServer, type Server } from 'node:http'
import type { AddressInfo } from 'node:net'
import { startBox, expectFits, words, type RunningBox } from './box'

let releases: Server
let releaseUrl: string
let box: RunningBox

test.beforeAll(async () => {
  // Stands in for GitHub: the checksums of the latest release.
  releases = createServer((req, res) => {
    if (req.url !== '/releases/latest/download/SHA256SUMS') { res.writeHead(404).end(); return }
    res.end(`${'0'.repeat(64)}  phoniego-v1.3.0_linux_arm64\n`)
  })
  await new Promise<void>((ok) => releases.listen(0, '127.0.0.1', ok))
  releaseUrl = `http://127.0.0.1:${(releases.address() as AddressInfo).port}/releases`
  box = await startBox(undefined, { version: 'v1.2.0', previous: 'v1.1.0', releaseUrl })
})
test.afterAll(() => { box.stop(); releases.close() })

test('a newer version is found', async ({ page, locale }) => {
  const t = words(locale)
  await page.goto(box.url + '/#/settings')
  const software = page.getByRole('region', { name: t('software.title') })
  await expect(software).toContainText(t('software.version', { version: 'v1.2.0' }))
  await expect(software).toContainText(t('software.previous', { version: 'v1.1.0' }))
  await expect(software.getByRole('status')).toBeEmpty()
  await software.getByRole('button', { name: t('software.check') }).click()
  await expect(software.getByRole('status')).toContainText(t('software.available', { version: 'v1.3.0' }))
  await expect(software.getByRole('link', { name: t('software.notes') })).toHaveAttribute('href', `${releaseUrl}/tag/v1.3.0`)
  await expectFits(page)
  await software.scrollIntoViewIfNeeded()
  await page.screenshot({ path: 'test-results/software.png' })
})

test('outside an installed box, updating is unavailable', async ({ page, locale }) => {
  const t = words(locale)
  const laptop = await startBox()
  try {
    await page.goto(laptop.url + '/#/settings')
    const software = page.getByRole('region', { name: t('software.title') })
    await expect(software).toContainText(t('software.unavailable'))
    await expect(software.getByRole('button')).toHaveCount(0)
  } finally {
    laptop.stop()
  }
})
