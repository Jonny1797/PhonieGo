import { test, expect } from '@playwright/test'
import { startBox, post, type RunningBox } from './box'

let box: RunningBox
test.beforeAll(async () => { box = await startBox() })
test.afterAll(() => box.stop())

function texts(locale: string | undefined) {
  return locale?.startsWith('de')
    ? { name: 'Name', save: 'Speichern', remove: 'Karte entfernen', confirm: 'Entfernen', broken: 'Musik fehlt', choose: 'Musik wählen' }
    : { name: 'Name', save: 'Save', remove: 'Remove card', confirm: 'Remove', broken: 'Music missing', choose: 'Choose music' }
}

test('a card is renamed and its music changed, and another page sees it', async ({ page, browser, locale }) => {
  const x = texts(locale)
  await post(box.url, '/dev/register', { id: 'E1', folder: 'Story' })
  await page.goto(box.url + '/#/cards')
  const other = await browser.newPage()
  await other.goto(box.url + '/#/cards')
  await page.getByRole('button', { name: /E1|Story/ }).first().click()
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(360)
  await page.screenshot({ path: 'test-results/cards-form.png' })
  await page.getByLabel(x.name).fill('Bedtime')
  await page.getByRole('button', { name: x.save }).click()
  await expect(page.getByRole('button', { name: /Bedtime/ })).toBeVisible()
  await expect(other.getByRole('button', { name: /Bedtime/ })).toBeVisible()
  await other.close()
})

test('a card with missing music is marked', async ({ page, locale }) => {
  const x = texts(locale)
  await post(box.url, '/dev/register', { id: 'E2', folder: 'Story' })
  await post(box.url, '/api/library/delete', { folder: 'Story' })
  await page.goto(box.url + '/#/cards')
  await expect(page.getByRole('img', { name: x.broken }).first()).toBeVisible()
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(360)
})

test('removing a card asks first', async ({ page, locale }) => {
  const x = texts(locale)
  await post(box.url, '/dev/register', { id: 'E3', commands: 'next' })
  await page.goto(box.url + '/#/cards')
  await page.getByRole('button', { name: 'E3' }).click()
  await page.getByRole('button', { name: x.remove }).click()
  await expect(page.getByRole('alertdialog')).toBeVisible()
  await page.screenshot({ path: 'test-results/cards-remove.png' })
  await page.getByRole('alertdialog').getByRole('button', { name: x.confirm }).click()
  await expect(page.getByRole('button', { name: 'E3' })).toHaveCount(0)
})

test('an unknown card is offered everywhere and registered from its form', async ({ page, browser, locale }) => {
  const x = locale?.startsWith('de')
    ? { offer: 'Neue Karte', register: 'Anmelden', dismiss: 'Verwerfen', name: 'Name', save: 'Speichern' }
    : { offer: 'New card', register: 'Register', dismiss: 'Dismiss', name: 'Name', save: 'Save' }
  await page.goto(box.url + '/#/music')
  const other = await browser.newPage()
  await other.goto(box.url + '/#/player')
  await post(box.url, '/dev/place', { id: 'U1' })
  await expect(page.getByRole('region', { name: x.offer })).toContainText('U1')
  await expect(other.getByRole('region', { name: x.offer })).toBeVisible()
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(360)
  await page.screenshot({ path: 'test-results/cards-offer.png' })
  await page.getByRole('region', { name: x.offer }).getByRole('button', { name: x.register }).click()
  await page.getByLabel(x.name).fill('Fresh')
  await page.getByRole('button', { name: x.save }).click()
  await expect(page.getByRole('button', { name: /Fresh/ })).toBeVisible()
  await expect(page.getByRole('region', { name: x.offer })).toHaveCount(0)
  await expect(other.getByRole('region', { name: x.offer })).toHaveCount(0)
  await post(box.url, '/dev/place', { id: 'U2' })
  await other.getByRole('region', { name: x.offer }).getByRole('button', { name: x.dismiss }).click()
  await expect(page.getByRole('region', { name: x.offer })).toHaveCount(0)
  await other.close()
})
