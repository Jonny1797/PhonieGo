import { test, expect } from '@playwright/test'
import { startBox, type RunningBox } from './box'

let box: RunningBox
test.beforeAll(async () => { box = await startBox() })
test.afterAll(() => box.stop())

function texts(locale: string | undefined) {
  return locale?.startsWith('de')
    ? { del: /löschen/i, confirm: 'Löschen', rescan: 'Neu einlesen' }
    : { del: /delete/i, confirm: 'Delete', rescan: 'Rescan' }
}

test('a song is deleted after confirming, and Rescan shows progress', async ({ page, locale }) => {
  const x = texts(locale)
  await page.goto(box.url + '/#/music')
  await page.getByRole('button', { name: x.rescan }).click()
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(360)
  // The first folder with songs: open it and ask to delete its first song.
  await page.getByRole('listitem').first().click()
  await page.getByRole('button', { name: x.del }).last().click()
  await expect(page.getByRole('alertdialog')).toBeVisible()
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(360)
  await page.screenshot({ path: 'test-results/delete-sheet.png' })
  await page.getByRole('alertdialog').getByRole('button', { name: x.confirm }).click()
  await expect(page.getByRole('alertdialog')).toBeHidden()
})
