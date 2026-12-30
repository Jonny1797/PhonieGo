import { test, expect } from '@playwright/test'
import { startBox, post, type RunningBox } from './box'

let box: RunningBox
test.beforeAll(async () => { box = await startBox() })
test.afterAll(() => box.stop())

function texts(locale: string | undefined) {
  return locale?.startsWith('de')
    ? { start: 'Karten prüfen', stop: 'Prüfen beenden', register: 'Registrieren', broken: 'Musik fehlt' }
    : { start: 'Check cards', stop: 'End checking', register: 'Register', broken: 'Music missing' }
}

test('placed cards are shown, and leaving the screen ends checking', async ({ page, locale }) => {
  const x = texts(locale)
  await post(box.url, '/dev/register', { id: 'C1', folder: 'Story', name: 'Bedtime' })
  await page.goto(box.url + '/#/cards')
  await page.getByRole('button', { name: x.start }).click()
  await post(box.url, '/dev/place', { id: 'C1' })
  await expect(page.getByRole('status').getByText('Bedtime')).toBeVisible()
  await post(box.url, '/dev/place', { id: 'NOPE' })
  await expect(page.getByRole('status').getByRole('button', { name: x.register })).toBeVisible()
  await page.goto(box.url + '/#/settings')
  await page.goto(box.url + '/#/cards')
  await expect(page.getByRole('button', { name: x.start })).toBeVisible()
  await expect(page.getByRole('status')).toHaveCount(0)
})
