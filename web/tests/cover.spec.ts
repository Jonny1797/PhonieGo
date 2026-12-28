import { test, expect } from '@playwright/test'
import { execFileSync } from 'node:child_process'
import { join } from 'node:path'
import { startBox, post, type RunningBox } from './box'

let box: RunningBox
test.beforeAll(async () => { box = await startBox() })
test.afterAll(() => box.stop())
test.beforeEach(async () => { await post(box.url, '/dev/register', { id: 'S', folder: 'Story' }) })

const cover = () => join(box.music, 'Story', 'cover.jpg')

// A box of its own: MPD remembers for a moment which picture a song had.
test('music without a cover shows the placeholder in purple', async ({ page }) => {
  const plain = await startBox()
  try {
    await post(plain.url, '/dev/register', { id: 'S', folder: 'Story' })
    await post(plain.url, '/dev/place', { id: 'S' })
    await page.goto(plain.url)
    await expect(page.getByTestId('title')).toBeVisible()
    await expect(page.getByTestId('cover').locator('svg')).toBeVisible()
    await expect(page.getByTestId('cover').locator('img')).toHaveCount(0)
    const bg = await page.locator('.controls .main').evaluate((e) => getComputedStyle(e).backgroundColor)
    const [r, g, b] = bg.match(/\d+/g)!.map(Number)
    expect(b).toBeGreaterThan(g + 40)
  } finally {
    plain.stop()
  }
})

test('the cover of the folder is shown, and the colour follows it', async ({ page }) => {
  execFileSync('ffmpeg', ['-loglevel', 'error', '-y', '-f', 'lavfi', '-i', 'color=c=red:s=64x64', '-frames:v', '1', cover()])
  await post(box.url, '/dev/place', { id: 'S' })
  await page.goto(box.url)
  await expect(page.getByTestId('cover').locator('img')).toBeVisible()
  // A red cover makes the accent colour red: the red channel of the play button's background leads.
  const bg = await page.locator('.controls .main').evaluate((e) => getComputedStyle(e).backgroundColor)
  const [r, g, b] = bg.match(/\d+/g)!.map(Number)
  expect(r).toBeGreaterThan(g + 40)
  expect(r).toBeGreaterThan(b + 40)
  // The player bar on other screens shows it as well.
  await page.getByRole('link', { name: /Music|Musik/ }).click()
  await expect(page.getByTestId('bar').locator('img')).toBeVisible()
  await post(box.url, '/dev/lift', { id: 'S' })
})
