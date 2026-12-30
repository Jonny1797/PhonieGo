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
  expect((await currentState(box.url)).wifi).toMatchObject({ manageable: true, connection: 'none', network: '' })
})

test('a Wi-Fi is added while connected and a known one gets a new password', async ({ page, locale }) => {
  const t = words(locale)
  await post(box.url, '/dev/wifi', {
    known: 'Home=home-password',
    nearby: 'Home|80|wpa2,Home|60|wpa2,Trip|70|wpa2,Office|50|enterprise',
  })
  await page.goto(box.url + '/#/settings')
  const section = page.getByRole('region', { name: t('wifi.title') })
  await expect(section.getByText(t('wifi.connected', { network: 'Home' }))).toBeVisible()

  await section.getByRole('button', { name: t('wifi.add') }).click()
  // Each name once, and a kind that can't be joined can't be chosen.
  await expect(section.getByRole('radio', { name: /^Home/ })).toHaveCount(1)
  await expect(section.getByRole('radio', { name: /^Office/ })).toBeDisabled()
  await expect(section.getByText(t('wifi.unsupported'))).toBeVisible()
  await section.getByRole('radio', { name: /^Trip/ }).check()
  const password = section.getByLabel(t('wifi.password'), { exact: true })
  await password.fill('short')
  await section.getByRole('button', { name: t('wifi.save') }).click()
  await expect(section.getByRole('alert')).toHaveText(t('wifi.refused.password_too_short'))

  // The password can be made visible while typing.
  await expect(password).toHaveAttribute('type', 'password')
  await section.getByLabel(t('wifi.show')).check()
  await expect(password).toHaveAttribute('type', 'text')
  await password.fill('trip-password')
  await expectFits(page)
  await page.screenshot({ path: 'test-results/wifi-add.png', fullPage: true })
  await section.getByRole('button', { name: t('wifi.save') }).click()
  await expect(section.getByText(t('wifi.saved', { network: 'Trip' }))).toBeVisible()
  await expect(section.getByText(t('wifi.connected', { network: 'Home' }))).toBeVisible()
  await expect(section.getByText('Trip')).toBeVisible()

  // A hidden network is typed by hand.
  await section.getByRole('button', { name: t('wifi.add') }).click()
  await section.getByLabel(t('wifi.name'), { exact: true }).fill('Hidden')
  await section.getByLabel(t('wifi.password'), { exact: true }).fill('hidden-password')
  await section.getByRole('button', { name: t('wifi.save') }).click()
  await expect(section.getByText(t('wifi.saved', { network: 'Hidden' }))).toBeVisible()

  // The password of a known network is replaced.
  await section.getByRole('button', { name: t('wifi.change', { network: 'Home' }) }).click()
  await section.getByLabel(t('wifi.password'), { exact: true }).fill('new-home-password')
  await section.getByRole('button', { name: t('wifi.save') }).click()
  await expect(section.getByText(t('wifi.saved', { network: 'Home' }))).toBeVisible()
  const res = await fetch(box.url + '/dev/wifi')
  expect(await res.json()).toEqual(['Home=new-home-password', 'Trip=trip-password', 'Hidden=hidden-password'])
})

test('the hotspot is turned off after a warning, and gets a new password', async ({ page, locale }) => {
  const t = words(locale)
  await post(box.url, '/dev/wifi', { known: '', nearby: '' })
  await page.goto(box.url + '/#/settings')
  const section = page.getByRole('region', { name: t('wifi.title') })
  const hotspot = section.getByRole('group', { name: t('wifi.hotspot.title') })
  await expect(hotspot.getByText(t('wifi.hotspot.mobileData'))).toBeVisible()
  await expect(hotspot.getByText(t('wifi.hotspot.noPassword'))).toBeVisible()
  await hotspot.getByLabel(t('wifi.hotspot.password'), { exact: true }).fill('short')
  await hotspot.getByRole('button', { name: t('wifi.hotspot.savePassword') }).click()
  await expect(hotspot.getByRole('alert')).toHaveText(t('wifi.refused.password_too_short'))
  await hotspot.getByLabel(t('wifi.hotspot.password'), { exact: true }).fill('Green-Tree-77')
  await hotspot.getByRole('button', { name: t('wifi.hotspot.savePassword') }).click()
  await expect(hotspot.getByText(t('wifi.hotspot.passwordSaved'))).toBeVisible()
  await expectFits(page)
  await section.scrollIntoViewIfNeeded()
  await page.screenshot({ path: 'test-results/wifi-hotspot.png', fullPage: true })

  await hotspot.getByRole('button', { name: t('wifi.hotspot.turnOff') }).click()
  const dialog = page.getByRole('alertdialog', { name: t('wifi.hotspot.offQuestion') })
  await expect(dialog.getByText(t('wifi.hotspot.offWarning'))).toBeVisible()
  await expectFits(page)
  await page.screenshot({ path: 'test-results/wifi-hotspot-off.png', fullPage: true })
  await dialog.getByRole('button', { name: t('settings.cancel') }).click()
  await expect(hotspot.getByText(t('wifi.hotspot.on'))).toBeVisible()
  await hotspot.getByRole('button', { name: t('wifi.hotspot.turnOff') }).click()
  await dialog.getByRole('button', { name: t('wifi.hotspot.turnOff') }).click()
  await expect(hotspot.getByText(t('wifi.hotspot.off'))).toBeVisible()
  expect((await currentState(box.url)).wifi.hotspot).toEqual({ enabled: false, password_set: true })
})

test('a Wi-Fi is joined from the hotspot, and a wrong password shows its error', async ({ page, locale }) => {
  const t = words(locale)
  // Open the hotspot: it needs a password, and a minute without Wi-Fi.
  await post(box.url, '/dev/wifi', { known: '', nearby: 'Home|80|wpa2,Cafe|50|open', join: 'wrong_password' })
  await post(box.url, '/api/wifi/hotspot', { enabled: 'true', password: 'Green-Tree-77' })
  await post(box.url, '/dev/clock', { advance: '1m' })
  await page.goto(box.url + '/#/settings')
  const section = page.getByRole('region', { name: t('wifi.title') })
  await expect(section.getByText(/Hotspot|hotspot/).first()).toBeVisible()

  await section.getByRole('button', { name: t('wifi.join.button') }).click()
  await expect(section.getByText(t('wifi.join.outdated'))).toBeVisible()
  await expect(section.getByText(t('wifi.join.explain'))).toBeVisible()
  await section.getByRole('radio', { name: /^Home/ }).check()
  await section.getByLabel(t('wifi.password'), { exact: true }).fill('wrong-password')
  await expectFits(page)
  await page.screenshot({ path: 'test-results/wifi-join.png', fullPage: true })
  await section.getByRole('button', { name: t('wifi.join.go') }).click()

  // The box answers first; the hotspot comes back with the reason.
  const alert = section.getByRole('alert').filter({ hasText: t('wifi.join.error.wrong_password', { network: 'Home' }) })
  await expect(alert).toBeVisible()
  await expectFits(page)
  await page.screenshot({ path: 'test-results/wifi-join-failed.png', fullPage: true })
  await alert.locator('xpath=..').getByRole('button', { name: t('wifi.join.dismiss') }).click()
  await expect(alert).toHaveCount(0)
})
