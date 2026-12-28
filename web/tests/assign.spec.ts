import { test, expect } from '@playwright/test'
import { startBox, post, type RunningBox } from './box'

let box: RunningBox
test.beforeAll(async () => { box = await startBox() })
test.afterAll(() => box.stop())

function texts(locale: string | undefined) {
  return locale?.startsWith('de')
    ? { open: /Story einer Karte zuweisen/, waiting: 'Lege jetzt eine Karte auf die Box.', done: /Karte A1 ist zugewiesen/, name: 'Name', replace: 'Ersetzen', close: 'Fertig', question: /Karte B1 ist schon als „Old“ eingetragen/ }
    : { open: /Assign Story to a card/, waiting: 'Place a card on the box now.', done: /Card A1 is assigned/, name: 'Name', replace: 'Replace', close: 'Done', question: /Card B1 is already registered as “Old”/ }
}

async function openAssign(page: import('@playwright/test').Page, x: ReturnType<typeof texts>) {
  await page.goto(box.url + '/#/music')
  await page.locator('.grid .tile').first().getByRole('button').first().click()
  await page.getByRole('button', { name: x.open }).click()
}

test('a card is assigned with a name entered while waiting', async ({ page, locale }) => {
  const x = texts(locale)
  await openAssign(page, x)
  await expect(page.getByText(x.waiting)).toBeVisible()
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(360)
  await page.screenshot({ path: 'test-results/assign-waiting.png' })
  await page.getByLabel(x.name).fill('Bedtime')
  await page.waitForTimeout(500)
  await post(box.url, '/dev/place', { id: 'A1' })
  await expect(page.getByText(x.done)).toBeVisible()
  await page.screenshot({ path: 'test-results/assign-done.png' })
  await page.getByRole('button', { name: x.close }).click()
  await page.goto(box.url + '/#/cards')
  await expect(page.getByRole('button', { name: /Bedtime/ })).toBeVisible()
})

test('a registered card shows its assignment and is replaced only after confirming', async ({ page, locale }) => {
  const x = texts(locale)
  await post(box.url, '/dev/register', { id: 'B1', folder: 'Story', name: 'Old' })
  await openAssign(page, x)
  await post(box.url, '/dev/place', { id: 'B1' })
  await expect(page.getByText(x.question)).toBeVisible()
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(360)
  await page.screenshot({ path: 'test-results/assign-replace.png' })
  await page.getByLabel(x.name).fill('New')
  await page.waitForTimeout(500)
  await page.getByRole('button', { name: x.replace }).click()
  await page.getByRole('button', { name: x.close }).click()
  await page.goto(box.url + '/#/cards')
  await expect(page.getByRole('button', { name: /New/ })).toBeVisible()
})
