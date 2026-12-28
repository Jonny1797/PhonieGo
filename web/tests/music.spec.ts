import { test, expect } from '@playwright/test'
import { startBox, post, currentState, type RunningBox } from './box'

let box: RunningBox
test.beforeAll(async () => { box = await startBox() })
test.afterAll(() => box.stop())

// What the translation files say, per language.
function texts(locale: string | undefined) {
  return locale?.startsWith('de')
    ? { search: 'Ordner, Alben und Lieder suchen', playAll: 'Alles abspielen', folders: 'Ordner', back: 'Zurück', playFolder: /Ordner Story abspielen/ }
    : { search: 'Search folders, albums and songs', playAll: 'Play all', folders: 'Folders', back: 'Back', playFolder: /Play folder Story/ }
}

test('browse a folder as a grid, play a whole folder and play from a song', async ({ page, locale }) => {
  const x = texts(locale)
  await page.goto(box.url + '/#/music')
  const tiles = page.locator('.grid .tile')
  await expect(tiles).toHaveCount(1)
  // Two columns: the tile is about half the width of the screen.
  expect((await tiles.first().boundingBox())!.width).toBeLessThan(180)
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(360)

  await page.getByRole('button', { name: x.playFolder }).click()
  await expect(page.getByTestId('bar')).toContainText('Song 01')

  await tiles.first().getByRole('button').first().click()
  await expect(page.getByRole('heading', { name: 'Story' })).toBeVisible()
  await page.getByRole('button', { name: /Song 02/ }).click()
  await expect(page.getByTestId('bar')).toContainText('Song 02')
  expect((await currentState(box.url)).queue).toHaveLength(2)
  await page.screenshot({ path: 'test-results/music-folder.png' })

  await page.getByRole('button', { name: x.back }).click()
  await expect(tiles).toHaveCount(1)
})

test('search finds a song and tapping it plays', async ({ page, locale }) => {
  const x = texts(locale)
  await page.goto(box.url + '/#/music')
  await page.getByRole('searchbox', { name: x.search }).fill('song 02')
  const result = page.getByRole('button', { name: /Song 02/ })
  await expect(result).toBeVisible()
  await page.screenshot({ path: 'test-results/music-search.png' })
  await result.click()
  await expect(page.getByTestId('bar')).toContainText('Song 02')
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(360)
})
