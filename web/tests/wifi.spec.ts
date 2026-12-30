import { test, expect } from '@playwright/test'
import { hostname } from 'node:os'
import { startBox, post, currentState, expectFits, words, type RunningBox } from './box'

let box: RunningBox
// A box of its own for each test: the hotspot's settings stay on a box.
test.beforeEach(async () => { box = await startBox() })
test.afterEach(() => box.stop())

/** Where a screenshot goes, one for each language and colour. */
const shot = (name: string) => `test-results/${test.info().project.name}-${name}`

type T = ReturnType<typeof words>
/** The label of a password field includes the hint below it. */
const withHint = (t: T, label: string) => new RegExp(`^${t(label)}\\s*(${t('wifi.passwordHint')}|${t('wifi.passwordOpen')})$`)

/** Opens the hotspot of a box without a known Wi-Fi: it needs a password. */
async function openHotspot(nearby: string) {
  await post(box.url, '/dev/wifi', { nearby })
  await post(box.url, '/api/wifi/hotspot', { password: 'Green-Tree-77', enabled: 'false' })
  await post(box.url, '/api/wifi/hotspot', { enabled: 'true' })
  await expect.poll(async () => (await currentState(box.url)).wifi.connection).toBe('hotspot')
}

test('known networks are shown, the one in use can only be removed after confirming', async ({ page, locale }) => {
  const t = words(locale)
  await post(box.url, '/dev/wifi', { known: 'Home,Grandma', nearby: 'Grandma' })
  await page.goto(box.url + '/#/settings')
  const section = page.getByRole('region', { name: t('wifi.title') })
  await expect(section.getByText(t('wifi.connected', { network: 'Grandma' }))).toBeVisible()
  await expect(section.getByText(`(${t('wifi.inUse')})`)).toBeVisible()
  await expectFits(page)
  await section.scrollIntoViewIfNeeded()
  await page.screenshot({ path: shot('wifi.png'), fullPage: true })

  // Another one goes at once.
  await section.getByRole('button', { name: t('wifi.remove', { network: 'Home' }) }).click()
  await expect(section.getByText('Home')).toHaveCount(0)

  // The one in use asks first.
  await section.getByRole('button', { name: t('wifi.remove', { network: 'Grandma' }) }).click()
  const dialog = page.getByRole('alertdialog', { name: t('wifi.removeQuestion', { network: 'Grandma' }) })
  await expect(dialog).toBeInViewport({ ratio: 1 })
  await expectFits(page)
  await page.screenshot({ path: shot('wifi-confirm.png'), fullPage: true })
  await dialog.getByRole('button', { name: t('settings.cancel') }).click()
  await expect(section.getByRole('listitem').filter({ hasText: 'Grandma' })).toBeVisible()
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
  const password = section.getByLabel(withHint(t, 'wifi.password'))
  await password.fill('short')
  await section.getByRole('button', { name: t('wifi.save'), exact: true }).click()
  await expect(section.getByRole('alert').filter({ hasText: t('wifi.refused.password_too_short') })).toBeVisible()

  // The password can be made visible while typing.
  await expect(password).toHaveAttribute('type', 'password')
  await section.locator('form').filter({ hasText: t('wifi.notTried') }).getByLabel(t('wifi.show')).check()
  await expect(password).toHaveAttribute('type', 'text')
  await password.fill('trip-password')
  await expectFits(page)
  await page.screenshot({ path: shot('wifi-add.png'), fullPage: true })
  await section.getByRole('button', { name: t('wifi.save'), exact: true }).click()
  await expect(section.getByText(t('wifi.saved', { network: 'Trip' }))).toBeVisible()
  await expect(section.getByText(t('wifi.connected', { network: 'Home' }))).toBeVisible()
  await expect(section.getByRole('listitem').filter({ hasText: 'Trip' })).toBeVisible()

  // A hidden network is typed by hand.
  await section.getByRole('button', { name: t('wifi.add') }).click()
  await section.getByRole('textbox', { name: t('wifi.name') }).fill('Hidden')
  await section.getByLabel(withHint(t, 'wifi.password')).fill('hidden-password')
  await section.getByRole('button', { name: t('wifi.save'), exact: true }).click()
  await expect(section.getByText(t('wifi.saved', { network: 'Hidden' }))).toBeVisible()

  // The password of a known network is replaced.
  await section.getByRole('button', { name: t('wifi.change', { network: 'Home' }) }).click()
  await section.getByLabel(withHint(t, 'wifi.password')).fill('new-home-password')
  await section.getByRole('button', { name: t('wifi.save'), exact: true }).click()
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
  await hotspot.getByLabel(withHint(t, 'wifi.hotspot.password')).fill('short')
  await hotspot.getByRole('button', { name: t('wifi.hotspot.savePassword') }).click()
  await expect(hotspot.getByRole('alert').filter({ hasText: t('wifi.refused.password_too_short') })).toBeVisible()
  await hotspot.getByLabel(withHint(t, 'wifi.hotspot.password')).fill('Green-Tree-77')
  await hotspot.getByRole('button', { name: t('wifi.hotspot.savePassword') }).click()
  await expect(hotspot.getByText(t('wifi.hotspot.passwordSaved'))).toBeVisible()
  await expectFits(page)
  await section.scrollIntoViewIfNeeded()
  await page.screenshot({ path: shot('wifi-hotspot.png'), fullPage: true })

  await hotspot.getByRole('button', { name: t('wifi.hotspot.turnOff') }).click()
  const dialog = page.getByRole('alertdialog', { name: t('wifi.hotspot.offQuestion') })
  await expect(dialog.getByText(t('wifi.hotspot.offWarning'))).toBeVisible()
  await expect(dialog).toBeInViewport({ ratio: 1 })
  await expectFits(page)
  await page.screenshot({ path: shot('wifi-hotspot-off.png'), fullPage: true })
  await dialog.getByRole('button', { name: t('settings.cancel') }).click()
  await expect(hotspot.getByText(t('wifi.hotspot.on'))).toBeVisible()
  await hotspot.getByRole('button', { name: t('wifi.hotspot.turnOff') }).click()
  await dialog.getByRole('button', { name: t('wifi.hotspot.turnOff') }).click()
  await expect(hotspot.getByText(t('wifi.hotspot.off'))).toBeVisible()
  expect((await currentState(box.url)).wifi.hotspot).toEqual({ available: true, enabled: false, password_set: true })
})

test('a Wi-Fi is joined from the hotspot, and a wrong password shows its error', async ({ page, locale }) => {
  const t = words(locale)
  await openHotspot('Home|80|wpa2,Cafe|50|open')
  await post(box.url, '/dev/wifi', { join: 'wrong_password' })
  await page.goto(box.url + '/#/settings')
  const section = page.getByRole('region', { name: t('wifi.title') })
  await expect(section.getByText(/Hotspot|hotspot/).first()).toBeVisible()

  await section.getByRole('button', { name: t('wifi.join.button') }).click()
  await expect(section.getByText(t('wifi.join.outdated'))).toBeVisible()
  await expect(section.getByText(t('wifi.join.explain'))).toBeVisible()
  await section.getByRole('radio', { name: /^Home/ }).check()
  await section.getByLabel(withHint(t, 'wifi.password')).fill('wrong-password')
  await expectFits(page)
  await page.screenshot({ path: shot('wifi-join.png'), fullPage: true })
  await section.getByRole('button', { name: t('wifi.join.go') }).click()

  // The box answers first; the hotspot comes back with the reason.
  const alert = section.getByRole('alert').filter({ hasText: t('wifi.join.error.wrong_password', { network: 'Home' }) })
  await expect(alert).toBeVisible()
  // The phone stays in the hotspot: nothing sends it to the other network.
  await expect(section.getByText(t('wifi.join.next', { network: 'Home', address: `${hostname()}.local` }))).toHaveCount(0)
  await expectFits(page)
  await page.screenshot({ path: shot('wifi-join-failed.png'), fullPage: true })
  await alert.locator('xpath=..').getByRole('button', { name: t('wifi.join.dismiss') }).click()
  await expect(alert).toHaveCount(0)
})

test('each kind of failure has its own message', async ({ page, locale }) => {
  const t = words(locale)
  await openHotspot('Home|80|wpa2')
  await page.goto(box.url + '/#/settings')
  const section = page.getByRole('region', { name: t('wifi.title') })
  for (const kind of ['not_found', 'no_address', 'other']) {
    await post(box.url, '/dev/wifi', { join: kind })
    await post(box.url, '/api/wifi/join', { name: 'Home', password: 'home-password' })
    await expect(section.getByRole('alert')).toContainText(t(`wifi.join.error.${kind}`, { network: 'Home' }))
  }
})

test('after joining, the page says where the box is and goes there by itself', async ({ page, locale }) => {
  const t = words(locale)
  await openHotspot('Home|80|wpa2')
  // The address of the box in the new network: out of reach at first.
  let reachable = false
  await page.route(/^http:\/\/[^/]+\.local\//, (route) =>
    reachable ? route.fulfill({ contentType: 'text/html', body: '<h1>The box in its new network</h1>' }) : route.abort())
  await page.goto(box.url + '/#/settings')
  const section = page.getByRole('region', { name: t('wifi.title') })
  await section.getByRole('button', { name: t('wifi.join.button') }).click()
  await section.getByRole('radio', { name: /^Home/ }).check()
  await section.getByLabel(withHint(t, 'wifi.password')).fill('home-password')
  await section.getByRole('button', { name: t('wifi.join.go') }).click()
  await expect(section.getByText(t('wifi.join.next', { network: 'Home', address: `${hostname()}.local` }))).toBeVisible()
  await expect(section.getByText(t('wifi.join.joined', { network: 'Home' }))).toBeVisible()
  await expect(section.getByRole('listitem').filter({ hasText: 'Home' })).toContainText(t('wifi.inUse'))
  await expectFits(page)
  await page.screenshot({ path: shot('wifi-joined.png'), fullPage: true })
  await page.waitForTimeout(3500) // one try that fails
  await expect(section).toBeVisible()
  reachable = true
  await expect(page.getByRole('heading', { name: 'The box in its new network' })).toBeVisible({ timeout: 10_000 })
})

test('a new password for the open hotspot is confirmed first', async ({ page, locale }) => {
  const t = words(locale)
  await openHotspot('')
  await page.goto(box.url + '/#/settings')
  const hotspot = page.getByRole('group', { name: t('wifi.hotspot.title') })
  await expect(hotspot.getByText(t('wifi.hotspot.restartNote'))).toBeVisible()
  await hotspot.getByLabel(withHint(t, 'wifi.hotspot.newPassword')).fill('Blue-River-88')
  await hotspot.getByRole('button', { name: t('wifi.hotspot.savePassword') }).click()
  const dialog = page.getByRole('alertdialog', { name: t('wifi.hotspot.restartQuestion') })
  await expect(dialog.getByText(t('wifi.hotspot.restartWarning'))).toBeVisible()
  await expect(dialog).toBeInViewport({ ratio: 1 })
  await expectFits(page)
  await page.screenshot({ path: shot('wifi-hotspot-restart.png'), fullPage: true })
  await dialog.getByRole('button', { name: t('wifi.hotspot.savePassword') }).click()
  await expect.poll(async () => (await (await fetch(box.url + '/dev/wifi/radio')).json()).password).toBe('Blue-River-88')
})

test('without a radio that can open a hotspot, its controls are left out', async ({ page, locale }) => {
  const t = words(locale)
  await page.goto(box.url + '/#/settings')
  const hotspot = page.getByRole('group', { name: t('wifi.hotspot.title') })
  await expect(hotspot).toBeVisible()
  await post(box.url, '/dev/wifi', { hotspot: 'unsupported' })
  await expect(hotspot).toHaveCount(0)
})

test('a box without a radio says that Wi-Fi can not be managed', async ({ page, locale }) => {
  const t = words(locale)
  const plain = await startBox(undefined, undefined, ['-spi', '/nonexistent'])
  try {
    await page.goto(plain.url + '/#/settings')
    const section = page.getByRole('region', { name: t('wifi.title') })
    await expect(section.getByText(t('wifi.unmanageable'))).toBeVisible()
    await expect(section.getByRole('button')).toHaveCount(0)
  } finally {
    plain.stop()
  }
})
