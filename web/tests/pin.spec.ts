import { test, expect } from '@playwright/test'
import { startBox, post, currentState, type RunningBox } from './box'

let box: RunningBox
test.beforeAll(async () => {
  box = await startBox()
  await post(box.url, '/api/pin/set', { pin: '2468' })
})
test.afterAll(() => box.stop())

function texts(locale: string | undefined) {
  return locale?.startsWith('de')
    ? { tab: 'Mehr', dialog: 'PIN eingeben', unlock: 'Freischalten', wrong: 'Die PIN stimmt nicht.', pause: 'Pausieren', tap: 'Weiterspielen', lock: 'Diesen Browser sperren' }
    : { tab: 'More', dialog: 'Enter the PIN', unlock: 'Unlock', wrong: 'That PIN is not right.', pause: 'Pause', tap: 'Keep playing', lock: 'Lock this browser' }
}

test('a protected change asks for the PIN, and goes through after unlocking', async ({ page, locale }) => {
  const x = texts(locale)
  await page.goto(box.url + '/')
  await page.getByRole('link', { name: x.tab }).click()
  await page.getByRole('button', { name: x.tap }).click()
  const dialog = page.getByRole('dialog', { name: x.dialog })
  await expect(dialog).toBeVisible()
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(360)
  await page.screenshot({ path: 'test-results/pin.png', fullPage: true })
  await dialog.getByLabel('PIN').fill('1111')
  await dialog.getByRole('button', { name: x.unlock }).click()
  await expect(dialog.getByText(x.wrong)).toBeVisible()
  expect((await currentState(box.url)).card_mode).toBe('hold')
  await dialog.getByLabel('PIN').fill('2468')
  await dialog.getByRole('button', { name: x.unlock }).click()
  await expect(dialog).toBeHidden()
  // The change the user asked for was made after unlocking.
  await expect.poll(async () => (await currentState(box.url)).card_mode).toBe('tap')
  await page.getByRole('button', { name: x.pause }).click()
  await expect.poll(async () => (await currentState(box.url)).card_mode).toBe('hold')
  // Locking asks again.
  await page.getByRole('button', { name: x.lock }).click()
  await page.getByRole('button', { name: x.tap }).click()
  await expect(dialog).toBeVisible()
})
