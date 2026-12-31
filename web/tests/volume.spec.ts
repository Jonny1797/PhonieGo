import { test, expect } from '@playwright/test'
import { startBox, post, expectFits, words, type RunningBox } from './box'

let box: RunningBox
// A maximum of 100, so that the number can have three digits.
test.beforeAll(async () => { box = await startBox('{"version":1,"startup_volume":30,"max_volume":100,"startup_sound":false}') })
test.afterAll(() => box.stop())

test('the Player shows the volume as a number that follows the slider and outside changes', async ({ page, locale }) => {
  const t = words(locale)
  await page.goto(box.url)
  const slider = page.getByRole('slider', { name: t('player.volume') })
  const number = page.getByTestId('volume-number')
  await expect(number).toHaveText('30')

  await slider.fill('7')
  await expect(number).toHaveText('7')

  const before = await slider.boundingBox()
  await post(box.url, '/api/volume', { value: '100' })
  await expect(number).toHaveText('100')
  const after = await slider.boundingBox()
  // Going from one to three digits doesn't move or resize the slider.
  expect(after).toEqual(before)
  await expectFits(page)
  await page.screenshot({ path: 'test-results/volume-player.png' })
})

test('the play option of a card shows its volume only while it is set', async ({ page, locale }) => {
  const t = words(locale)
  await post(box.url, '/dev/register', { id: 'V1', folder: 'Story' })
  await page.goto(box.url + '/#/cards')
  await page.getByRole('button', { name: /V1|Story/ }).first().click()
  await expect(page.getByTestId('volume-number')).toHaveCount(0)
  await page.getByLabel(t('cards.setVolume')).check()
  const slider = page.getByRole('slider', { name: t('player.volume') })
  await expect(page.getByTestId('volume-number')).toHaveText('30')
  await slider.fill('5')
  await expect(page.getByTestId('volume-number')).toHaveText('5')
  await slider.fill('80')
  await expect(page.getByTestId('volume-number')).toHaveText('80')
  await expectFits(page)
  await page.getByLabel(t('cards.setVolume')).uncheck()
  await expect(page.getByTestId('volume-number')).toHaveCount(0)
})

test('assigning music to a card shows the volume of its play option', async ({ page, locale }) => {
  const t = words(locale)
  await page.goto(box.url + '/#/music')
  await page.locator('.grid .tile').first().getByRole('button').first().click()
  await page.getByRole('button', { name: t('music.assignName', { name: 'Story' }) }).click()
  await expect(page.getByTestId('volume-number')).toHaveCount(0)
  await page.getByLabel(t('cards.setVolume')).check()
  const slider = page.getByRole('slider', { name: t('player.volume') })
  await slider.fill('12')
  await expect(page.getByTestId('volume-number')).toHaveText('12')
  await expectFits(page)
  await page.screenshot({ path: 'test-results/volume-assign.png' })
})
