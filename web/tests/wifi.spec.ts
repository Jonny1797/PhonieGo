import { test, expect } from '@playwright/test'
import { startBox, post, currentState, expectFits, words, type RunningBox } from './box'

let box: RunningBox
test.beforeAll(async () => { box = await startBox() })
test.afterAll(() => box.stop())

test('known networks are shown, the one in use can only be removed after confirming', async ({ page, locale }) => {
  const t = words(locale)
  await post(box.url, '/dev/wifi', { known: 'Home,Grandma', nearby: 'Grandma' })
  await page.goto(box.url + '/#/settings')
  const section = page.getByRole('region', { name: t('wifi.title') })
  await expect(section.getByText(t('wifi.connected', { network: 'Grandma' }))).toBeVisible()
  await expect(section.getByText(`(${t('wifi.inUse')})`)).toBeVisible()
  await expectFits(page)
  await section.scrollIntoViewIfNeeded()
  await page.screenshot({ path: 'test-results/wifi.png', fullPage: true })

  // Another one goes at once.
  await section.getByRole('button', { name: t('wifi.remove', { network: 'Home' }) }).click()
  await expect(section.getByText('Home')).toHaveCount(0)

  // The one in use asks first.
  await section.getByRole('button', { name: t('wifi.remove', { network: 'Grandma' }) }).click()
  const dialog = page.getByRole('alertdialog', { name: t('wifi.removeQuestion', { network: 'Grandma' }) })
  await expect(dialog).toBeVisible()
  await expectFits(page)
  await page.screenshot({ path: 'test-results/wifi-confirm.png', fullPage: true })
  await dialog.getByRole('button', { name: t('settings.cancel') }).click()
  await expect(section.getByText('Grandma')).toBeVisible()
  await section.getByRole('button', { name: t('wifi.remove', { network: 'Grandma' }) }).click()
  await dialog.getByRole('button', { name: t('wifi.removeConfirm') }).click()
  await expect(section.getByText(t('wifi.none'))).toBeVisible()
  await expect(section.getByText(t('wifi.noneKnown'))).toBeVisible()
  expect((await currentState(box.url)).wifi).toEqual({ manageable: true, connection: 'none', network: '' })
})
