import { test, expect } from '@playwright/test'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { startBox, currentState, expectFits, words, type RunningBox } from './box'

let box: RunningBox
test.beforeAll(async () => { box = await startBox() })
test.afterAll(() => box.stop())

function texts(locale: string | undefined) {
  return locale?.startsWith('de')
    ? { tab: 'Mehr', idle: /Ausschalten bei Ruhe/, tap: 'Weiterspielen', hold: 'Pausieren', shutdown: 'Box ausschalten', confirm: 'Ausschalten', language: 'Sprache', log: 'Protokoll herunterladen' }
    : { tab: 'More', idle: /Switch off when idle/, tap: 'Keep playing', hold: 'Pause', shutdown: 'Shut down the box', confirm: 'Shut down', language: 'Language', log: 'Download the log' }
}

test('a setting is changed, saved and shown on another page', async ({ page, browser, locale }) => {
  const x = texts(locale)
  await page.goto(box.url + '/')
  await page.getByRole('link', { name: x.tab }).click()
  await expectFits(page)
  await page.screenshot({ path: 'test-results/settings.png', fullPage: true })
  const other = await browser.newPage()
  await other.goto(box.url + '/#/settings')
  await page.getByRole('button', { name: x.tap }).click()
  await expect(page.getByRole('button', { name: x.tap })).toHaveAttribute('aria-pressed', 'true')
  await expect(other.getByRole('button', { name: x.tap })).toHaveAttribute('aria-pressed', 'true')
  await page.getByLabel(x.idle).fill('12')
  await page.getByLabel(x.idle).blur()
  await expect.poll(async () => (await currentState(box.url)).idle_shutdown_minutes).toBe(12)
  expect(readFileSync(join(box.data, 'settings.json'), 'utf8')).toContain('"card_mode": "tap"')
  await page.getByRole('button', { name: x.hold }).click()
  await other.close()
})

test('the language can be set, whatever the browser says', async ({ page, locale }) => {
  const x = texts(locale)
  await page.goto(box.url + '/#/settings')
  await page.getByLabel(x.language).selectOption('de')
  await expect(page.getByRole('button', { name: 'Weiterspielen' })).toBeVisible()
  await expect(page.locator('html')).toHaveAttribute('lang', 'de')
  await page.getByLabel(/Sprache/).selectOption('en')
  await expect(page.getByRole('button', { name: 'Keep playing' })).toBeVisible()
  await page.getByLabel(/Language/).selectOption('')
})

test('shutting down asks first', async ({ page, locale }) => {
  const x = texts(locale)
  await page.goto(box.url + '/#/settings')
  await page.getByRole('button', { name: x.shutdown }).click()
  await page.getByRole('button', { name: /Cancel|Abbrechen/ }).click()
  expect((await currentState(box.url)).shutting_down).toBe(false)
  await page.getByRole('button', { name: x.shutdown }).click()
  await page.getByRole('button', { name: x.confirm, exact: true }).click()
  await expect.poll(async () => (await currentState(box.url)).shutting_down || (await currentState(box.url)).power_off).toBe(true)
})

test('the log can be downloaded', async ({ page, locale }) => {
  const x = texts(locale)
  await page.goto(box.url + '/#/settings')
  const download = page.waitForEvent('download')
  await page.getByRole('button', { name: x.log }).click()
  expect((await download).suggestedFilename()).toBe('phoniego.log')
})

test('a broken settings file is shown and not overwritten', async ({ page, locale }) => {
  const x = texts(locale)
  const bad = await startBox('{"version":1,"startup_volume":25, oops')
  try {
    await page.goto(bad.url + '/#/settings')
    await expect(page.getByRole('alert').first()).toContainText('settings.json')
    await expectFits(page)
    await page.screenshot({ path: 'test-results/settings-error.png', fullPage: true })
    await expect(page.getByLabel(x.idle)).toBeDisabled()
    expect(readFileSync(join(bad.data, 'settings.json'), 'utf8')).toBe('{"version":1,"startup_volume":25, oops')
  } finally {
    bad.stop()
  }
})

test('unknown fields and commands are named in a warning, and the controls still work', async ({ page, locale }) => {
  const x = texts(locale)
  const w = words(locale)
  const file = '{"version":1,"startup_sound":false,"max_volum":99,"max_volume":40,"buttons":[{"name":"vol","pin":5,"short":"explode","colour":"red"}]}'
  const odd = await startBox(file)
  try {
    await page.goto(odd.url + '/#/settings')
    const warning = page.getByTestId('settings-ignored')
    await expect(warning).toContainText(w('settings.ignoredTitle'))
    await expect(warning).toContainText('max_volum')
    await expect(warning).toContainText('colour')
    await expect(warning).toContainText('explode')
    await expect(warning).toContainText('vol')
    await expect(warning).not.toContainText('99')
    await expect(page.getByLabel(x.idle)).toBeEnabled()
    await expectFits(page)
    await page.getByRole('button', { name: x.tap }).click()
    await expect(page.getByRole('button', { name: x.tap })).toHaveAttribute('aria-pressed', 'true')
    await expect(warning).toHaveCount(0)
  } finally {
    odd.stop()
  }
})
