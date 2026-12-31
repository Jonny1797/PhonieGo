import { test, expect, type Locator, type Page } from '@playwright/test'
import { hostname } from 'node:os'
import { startBox, post, currentState, expectFits, words, type RunningBox } from './box'

let box: RunningBox
// A box of its own for each test: the hotspot's settings stay on a box.
test.beforeEach(async () => { box = await startBox() })
test.afterEach(() => box.stop())

/** Where a screenshot goes, one for each language and colour. */
const shot = (name: string) => `test-results/${test.info().project.name}-${name}`

type T = ReturnType<typeof words>

/** Checks that all of an opened part can be seen and tapped: the player bar floats above the page. */
async function expectUncovered(part: Locator) {
  await expect(part).toBeInViewport({ ratio: 1 })
  await expect.poll(() => part.getByRole('button').evaluateAll((all) => all.filter((b) => {
    const r = b.getBoundingClientRect()
    return !b.contains(document.elementFromPoint(r.x + r.width / 2, r.bottom - 2))
  }).map((b) => b.textContent))).toEqual([])
}

const wifiSection = (page: Page, t: T) => page.getByRole('region', { name: t('wifi.title') })
const card = (page: Page, t: T, key: string) => wifiSection(page, t).getByRole('group', { name: t(key) })
/** The row of a network in a card, with what unfolds below it. */
const row = (card: Locator, network: string) => card.getByRole('listitem').filter({ hasText: network })

/** Opens the hotspot of a box without a known Wi-Fi: it needs a password. */
async function openHotspot(nearby: string) {
  await post(box.url, '/dev/wifi', { nearby })
  await post(box.url, '/api/wifi/hotspot', { password: 'Green-Tree-77', enabled: 'false' })
  await post(box.url, '/api/wifi/hotspot', { enabled: 'true' })
  await expect.poll(async () => (await currentState(box.url)).wifi.connection).toBe('hotspot')
}

test('every known network asks before it is removed, and says that its password is lost', async ({ page, locale }) => {
  const t = words(locale)
  await post(box.url, '/dev/wifi', { known: 'Home,Grandma', nearby: 'Grandma' })
  await page.goto(box.url + '/#/settings')
  // The player bar floats above the page: what opens must not hide below it.
  await post(box.url, '/api/play', { folder: 'Story' })
  await expect(page.getByTestId('bar')).toBeVisible()
  const section = wifiSection(page, t)
  await expect(section.getByText(t('wifi.connectedTo', { network: 'Grandma' }))).toBeVisible()
  const known = card(page, t, 'wifi.known')
  await expect(row(known, 'Grandma')).toContainText(t('wifi.inUse'))
  await expectFits(page)
  await section.scrollIntoViewIfNeeded()
  await page.screenshot({ path: shot('wifi.png'), fullPage: true })

  // Another one asks too, next to the network.
  await known.getByRole('button', { name: t('wifi.edit', { network: 'Home' }) }).click()
  await known.getByRole('button', { name: t('wifi.remove', { network: 'Home' }) }).click()
  const other = row(known, 'Home').getByRole('alertdialog')
  await expect(other).toContainText(t('wifi.removeKnown'))
  await expect(other).not.toContainText(t('wifi.removeInUse'))
  await expectUncovered(other)
  await other.getByRole('button', { name: t('settings.cancel') }).click()
  await expect(row(known, 'Home')).toBeVisible()
  // Cancelling closed the buttons of the row, too.
  await known.getByRole('button', { name: t('wifi.edit', { network: 'Home' }) }).click()
  await known.getByRole('button', { name: t('wifi.remove', { network: 'Home' }) }).click()
  await other.getByRole('button', { name: t('wifi.removeConfirm') }).click()
  await expect(known.getByText('Home', { exact: true })).toHaveCount(0)

  // For the one in use, it says that the connection is lost.
  await known.getByRole('button', { name: t('wifi.edit', { network: 'Grandma' }) }).click()
  await known.getByRole('button', { name: t('wifi.remove', { network: 'Grandma' }) }).click()
  const dialog = page.getByRole('alertdialog', { name: t('wifi.removeQuestion', { network: 'Grandma' }) })
  await expect(dialog).toContainText(t('wifi.removeInUse'))
  await expectUncovered(dialog)
  await expectFits(page)
  await page.screenshot({ path: shot('wifi-confirm.png'), fullPage: true })
  await dialog.getByRole('button', { name: t('wifi.removeConfirm') }).click()
  await expect(section.getByText(t('wifi.notConnected'))).toBeVisible()
  await expect(section.getByText(t('wifi.noneKnown'))).toBeVisible()
  expect((await currentState(box.url)).wifi).toMatchObject({ manageable: true, connection: 'none', network: '' })
})

test('Settings is separated into five sections, and the PIN button is on the row of its field', async ({ page, locale }) => {
  const t = words(locale)
  await page.goto(box.url + '/#/settings')
  for (const title of ['settings.playback', 'wifi.title', 'settings.pin', 'software.title', 'settings.other']) {
    await expect(page.getByRole('heading', { name: t(title), exact: true })).toBeVisible()
  }
  const field = page.getByLabel(t('settings.pinNew'))
  const button = page.getByRole('button', { name: t('settings.pinSet') })
  const [f, b] = [await field.boundingBox(), await button.boundingBox()]
  expect(Math.abs(f!.y + f!.height / 2 - (b!.y + b!.height / 2))).toBeLessThan(f!.height / 2)
  await expectFits(page)
})

test('tapping a known Wi-Fi connects to it after a warning, with its stored password', async ({ page, locale }) => {
  const t = words(locale)
  await post(box.url, '/dev/wifi', { known: 'Home=home-password,Office=office-password', nearby: 'Home|80|wpa2,Office|40|wpa2' })
  await page.goto(box.url + '/#/settings')
  const section = wifiSection(page, t)
  await expect(section.getByText(t('wifi.connectedTo', { network: 'Home' }), { exact: true })).toBeVisible()
  const known = card(page, t, 'wifi.known')
  await known.getByRole('button', { name: /Office/, expanded: false }).click()
  const ask = known.getByRole('group', { name: t('wifi.connectQuestion', { network: 'Office' }) })
  await expect(ask.getByText(t('wifi.connectNote'))).toBeVisible()
  await expectFits(page)
  await page.screenshot({ path: shot('wifi-connect.png'), fullPage: true })
  await ask.getByRole('button', { name: t('wifi.connect') }).click()
  await expect(section.getByText(t('wifi.connectedTo', { network: 'Office' }))).toBeVisible()
  const res = await fetch(box.url + '/dev/wifi')
  expect(await res.json()).toEqual(['Home=home-password', 'Office=office-password'])
})

test('a failed attempt goes back to the Wi-Fi before, shows the error and can be tried again', async ({ page, locale }) => {
  const t = words(locale)
  await post(box.url, '/dev/wifi', { known: 'Home=home-password', nearby: 'Home|80|wpa2,Trip|70|wpa2', join: 'wrong_password' })
  await page.goto(box.url + '/#/settings')
  const section = wifiSection(page, t)
  await expect(section.getByText(t('wifi.connectedTo', { network: 'Home' }), { exact: true })).toBeVisible()
  const nearby = card(page, t, 'wifi.nearby')
  await nearby.getByRole('button', { name: /Trip/ }).click()
  await nearby.getByRole('textbox', { name: t('wifi.password') }).fill('trip-password')
  await nearby.getByRole('button', { name: t('wifi.connect'), exact: true }).click()
  const alert = section.getByRole('alert').filter({ hasText: t('wifi.join.error.wrong_password', { network: 'Trip' }) })
  await expect(alert).toBeVisible()
  await expect(alert).toContainText(t('wifi.backTo', { network: 'Home' }))
  await expect(section.getByText(t('wifi.connectedTo', { network: 'Home' }), { exact: true })).toBeVisible()
  expect(await (await fetch(box.url + '/dev/wifi')).json()).toEqual(['Home=home-password'])
  await expectFits(page)
  await page.screenshot({ path: shot('wifi-join-failed.png'), fullPage: true })

  // "Try again" opens the password field of that network.
  await post(box.url, '/dev/wifi', { join: '' })
  await section.getByRole('button', { name: t('wifi.again') }).click()
  await nearby.getByRole('textbox', { name: t('wifi.password') }).fill('trip-password')
  await nearby.getByRole('button', { name: t('wifi.connect'), exact: true }).click()
  await expect(section.getByText(t('wifi.connectedTo', { network: 'Trip' }))).toBeVisible()
})

test('a changed password of a known network can be entered after a failed attempt', async ({ page, locale }) => {
  const t = words(locale)
  await post(box.url, '/dev/wifi', { known: 'Home=home-password,Office=old-password', nearby: 'Home|80|wpa2,Office|40|wpa2', join: 'wrong_password' })
  await page.goto(box.url + '/#/settings')
  const section = wifiSection(page, t)
  const known = card(page, t, 'wifi.known')
  await known.getByRole('button', { name: /Office/, expanded: false }).click()
  await known.getByRole('button', { name: t('wifi.connect'), exact: true }).click()
  await expect(section.getByRole('alert')).toContainText(t('wifi.join.error.wrong_password', { network: 'Office' }))
  await post(box.url, '/dev/wifi', { join: '' })
  await section.getByRole('button', { name: t('wifi.again') }).click()
  await known.getByRole('textbox', { name: t('wifi.password') }).fill('new-office-password')
  await expectFits(page)
  await known.getByRole('button', { name: t('wifi.connect'), exact: true }).click()
  await expect(section.getByText(t('wifi.connectedTo', { network: 'Office' }))).toBeVisible()
  expect(await (await fetch(box.url + '/dev/wifi')).json()).toContain('Office=new-office-password')
})

test('a typed network keeps its name for another try', async ({ page, locale }) => {
  const t = words(locale)
  await openHotspot('Home|80|wpa2')
  await post(box.url, '/dev/wifi', { join: 'not_found' })
  await page.goto(box.url + '/#/settings')
  const section = wifiSection(page, t)
  const nearby = card(page, t, 'wifi.nearby')
  await nearby.getByRole('button', { name: t('wifi.other') }).click()
  await nearby.getByRole('textbox', { name: t('wifi.name') }).fill('Hidden')
  await nearby.getByRole('textbox', { name: t('wifi.passwordOptional') }).fill('hidden-password')
  await nearby.getByRole('button', { name: t('wifi.join.go'), exact: true }).click()
  await expect(section.getByRole('alert')).toContainText(t('wifi.join.error.not_found', { network: 'Hidden' }))
  await section.getByRole('button', { name: t('wifi.again') }).click()
  await expect(nearby.getByRole('textbox', { name: t('wifi.name') })).toHaveValue('Hidden')
})

test('"Other network …" saves a login without connecting, and a short password is only refused after submitting', async ({ page, locale }) => {
  const t = words(locale)
  await post(box.url, '/dev/wifi', { known: 'Home=home-password', nearby: 'Home|80|wpa2' })
  await page.goto(box.url + '/#/settings')
  const section = wifiSection(page, t)
  await expect(section.getByText(t('wifi.connectedTo', { network: 'Home' }), { exact: true })).toBeVisible()
  const nearby = card(page, t, 'wifi.nearby')
  await nearby.getByRole('button', { name: t('wifi.other') }).click()
  await nearby.getByRole('textbox', { name: t('wifi.name') }).fill('Hidden')
  const password = nearby.getByLabel(t('wifi.passwordOptional'))
  await password.fill('short')
  await expect(section.getByText(t('wifi.refused.password_too_short'))).toHaveCount(0)
  await nearby.getByRole('button', { name: t('wifi.save'), exact: true }).click()
  await expect(section.getByRole('alert').filter({ hasText: t('wifi.refused.password_too_short') })).toBeVisible()
  // The password can be made visible while typing.
  await expect(password).toHaveAttribute('type', 'password')
  await nearby.getByRole('button', { name: t('wifi.show') }).click()
  await expect(password).toHaveAttribute('type', 'text')
  await password.fill('hidden-password')
  await expectFits(page)
  await page.screenshot({ path: shot('wifi-add.png'), fullPage: true })
  await nearby.getByRole('button', { name: t('wifi.save'), exact: true }).click()
  await expect(section.getByText(t('wifi.saved', { network: 'Hidden' }))).toBeVisible()
  await expect(section.getByText(t('wifi.connectedTo', { network: 'Home' }), { exact: true })).toBeVisible()
  expect(await (await fetch(box.url + '/dev/wifi')).json()).toEqual(['Home=home-password', 'Hidden=hidden-password'])
})

test('the password of a known network is replaced', async ({ page, locale }) => {
  const t = words(locale)
  await post(box.url, '/dev/wifi', { known: 'Home=home-password', nearby: 'Home|80|wpa2' })
  await page.goto(box.url + '/#/settings')
  const known = card(page, t, 'wifi.known')
  await known.getByRole('button', { name: t('wifi.edit', { network: 'Home' }) }).click()
  await known.getByRole('button', { name: t('wifi.change', { network: 'Home' }) }).click()
  await known.getByRole('textbox', { name: t('wifi.password') }).fill('new-home-password')
  await known.getByRole('button', { name: t('wifi.save'), exact: true }).click()
  await expect(known.getByText(t('wifi.saved', { network: 'Home' }))).toBeVisible()
  expect(await (await fetch(box.url + '/dev/wifi')).json()).toEqual(['Home=new-home-password'])
})

test('nearby networks are searched again, except while the hotspot is open', async ({ page, locale }) => {
  const t = words(locale)
  await post(box.url, '/dev/wifi', { known: 'Home=home-password', nearby: 'Home|80|wpa2,Trip|70|wpa2,Office|50|enterprise' })
  await page.goto(box.url + '/#/settings')
  const nearby = card(page, t, 'wifi.nearby')
  await expect(nearby.getByRole('button', { name: /Trip/ })).toBeVisible()
  // Each name once, a known one is in the other list, and a kind that can't be joined can't be chosen.
  await expect(nearby.getByRole('button', { name: /Home/ })).toHaveCount(0)
  await expect(nearby.getByRole('button', { name: /Office/ })).toBeDisabled()
  await expect(nearby.getByText(t('wifi.unsupported'))).toBeVisible()
  await post(box.url, '/dev/wifi', { nearby: 'Home|80|wpa2,Trip|70|wpa2,Garden|60|wpa2' })
  await expect(nearby.getByRole('button', { name: /Garden/ })).toHaveCount(0)
  await nearby.getByRole('button', { name: t('wifi.rescan') }).click()
  await expect(nearby.getByRole('button', { name: /Garden/ })).toBeVisible()

  await post(box.url, '/dev/wifi', { known: '' })
  // A lost Wi-Fi gets 5 minutes before the hotspot opens, counted from when the box noticed.
  await expect.poll(async () => (await currentState(box.url)).wifi.connection).toBe('none')
  await post(box.url, '/api/wifi/hotspot', { password: 'Green-Tree-77' })
  await post(box.url, '/dev/clock', { advance: '301s' })
  await expect(card(page, t, 'wifi.nearby').getByText(t('wifi.join.outdated'))).toBeVisible()
  await expect(nearby.getByRole('button', { name: t('wifi.rescan') })).toHaveCount(0)
})

test('the hotspot is turned off after a warning, and gets a new password', async ({ page, locale }) => {
  const t = words(locale)
  await post(box.url, '/dev/wifi', { known: '', nearby: '' })
  await page.goto(box.url + '/#/settings')
  const hotspot = card(page, t, 'wifi.hotspot.title')
  await expect(hotspot.getByText(t('wifi.hotspot.mobileData'))).toBeVisible()
  await expect(hotspot.getByText(t('wifi.hotspot.stateNoPassword'))).toBeVisible()
  // The password field appears only when asked for, and goes away again.
  const field = hotspot.getByRole('textbox')
  const setPassword = hotspot.getByRole('button', { name: t('wifi.hotspot.setPassword') })
  await expect(field).toHaveCount(0)
  await setPassword.click()
  await expect(hotspot.getByLabel(t('wifi.hotspot.password'))).toBeVisible()
  await expectUncovered(hotspot.locator('form'))
  await expectFits(page)
  await page.screenshot({ path: shot('wifi-hotspot-password.png'), fullPage: true })
  await hotspot.getByRole('button', { name: t('settings.cancel') }).click()
  await expect(field).toHaveCount(0)
  await setPassword.click()
  await field.fill('short')
  await hotspot.getByRole('button', { name: t('wifi.save') }).click()
  await expect(hotspot.getByRole('alert').filter({ hasText: t('wifi.refused.password_too_short') })).toBeVisible()
  // The question of the switch takes the place of the field, and the refusal is gone.
  await hotspot.getByRole('switch').click()
  await expect(page.getByRole('alertdialog', { name: t('wifi.hotspot.offQuestion') })).toBeVisible()
  await expect(field).toHaveCount(0)
  await expect(hotspot.getByRole('alert')).toHaveCount(0)
  await setPassword.click()
  await expect(field).toHaveValue('')
  await field.fill('Green-Tree-77')
  await hotspot.getByRole('button', { name: t('wifi.save') }).click()
  await expect(hotspot.getByText(t('wifi.hotspot.passwordSaved'))).toBeVisible()
  await expect(field).toHaveCount(0)
  await expect(hotspot.getByRole('button', { name: t('wifi.hotspot.changePassword') })).toBeVisible()
  await expectFits(page)
  await wifiSection(page, t).scrollIntoViewIfNeeded()
  await page.screenshot({ path: shot('wifi-hotspot.png'), fullPage: true })

  const toggle = hotspot.getByRole('switch', { name: new RegExp(t('wifi.hotspot.allow')) })
  await expect(toggle).toBeChecked()
  await toggle.click()
  const dialog = page.getByRole('alertdialog', { name: t('wifi.hotspot.offQuestion') })
  await expect(dialog.getByText(t('wifi.hotspot.offWarning'))).toBeVisible()
  await expectUncovered(dialog)
  await expectFits(page)
  await page.screenshot({ path: shot('wifi-hotspot-off.png'), fullPage: true })
  await dialog.getByRole('button', { name: t('settings.cancel') }).click()
  await expect(toggle).toBeChecked()
  await toggle.click()
  await dialog.getByRole('button', { name: t('wifi.hotspot.turnOff') }).click()
  await expect(hotspot.getByText(t('wifi.hotspot.stateOff'))).toBeVisible()
  expect((await currentState(box.url)).wifi.hotspot).toEqual({ available: true, enabled: false, password_set: true })
})

test('a Wi-Fi is joined from the hotspot, and a wrong password shows its error', async ({ page, locale }) => {
  const t = words(locale)
  await openHotspot('Home|80|wpa2,Cafe|50|open')
  await post(box.url, '/dev/wifi', { join: 'wrong_password' })
  await page.goto(box.url + '/#/settings')
  const section = wifiSection(page, t)
  await expect(section.getByText(t('wifi.inHotspot'))).toBeVisible()
  const nearby = card(page, t, 'wifi.nearby')
  await expect(nearby.getByText(t('wifi.join.outdated'))).toBeVisible()
  await nearby.getByRole('button', { name: /Home/ }).click()
  await expect(nearby.getByText(t('wifi.join.explain'))).toBeVisible()
  await nearby.getByRole('textbox', { name: t('wifi.password') }).fill('wrong-password')
  await expectFits(page)
  await page.screenshot({ path: shot('wifi-join.png'), fullPage: true })
  await nearby.getByRole('button', { name: t('wifi.connect'), exact: true }).click()

  // The box answers first; the hotspot comes back with the reason.
  const alert = section.getByRole('alert').filter({ hasText: t('wifi.join.error.wrong_password', { network: 'Home' }) })
  await expect(alert).toBeVisible()
  // The phone stays in the hotspot: nothing sends it to the other network.
  await expect(section.getByText(t('wifi.join.next', { network: 'Home', address: `${hostname()}.local` }))).toHaveCount(0)
  await expectFits(page)
  await page.screenshot({ path: shot('wifi-join-failed.png'), fullPage: true })
  await card(page, t, 'wifi.join.title').getByRole('button', { name: t('wifi.join.dismiss') }).click()
  await expect(alert).toHaveCount(0)
})

test('each kind of failure has its own message', async ({ page, locale }) => {
  const t = words(locale)
  await openHotspot('Home|80|wpa2')
  await page.goto(box.url + '/#/settings')
  const section = wifiSection(page, t)
  for (const kind of ['not_found', 'no_address', 'other']) {
    await post(box.url, '/dev/wifi', { join: kind })
    await post(box.url, '/api/wifi/join', { name: 'Home', password: 'home-password' })
    await expect(section.getByRole('alert')).toContainText(t(`wifi.join.error.${kind}`, { network: 'Home' }))
  }
})

test('after joining from the hotspot, the page says where the box is and goes there by itself', async ({ page, locale }) => {
  const t = words(locale)
  await openHotspot('Home|80|wpa2')
  // The address of the box in the new network: out of reach at first.
  let reachable = false
  await page.route(/^http:\/\/[^/]+\.local\//, (route) =>
    reachable ? route.fulfill({ contentType: 'text/html', body: '<h1>The box in its new network</h1>' }) : route.abort())
  await page.goto(box.url + '/#/settings')
  const section = wifiSection(page, t)
  const nearby = card(page, t, 'wifi.nearby')
  await nearby.getByRole('button', { name: /Home/ }).click()
  await nearby.getByRole('textbox', { name: t('wifi.password') }).fill('home-password')
  await nearby.getByRole('button', { name: t('wifi.connect'), exact: true }).click()
  await expect(section.getByText(t('wifi.join.next', { network: 'Home', address: `${hostname()}.local` }))).toBeVisible()
  await expect(section.getByText(t('wifi.join.joined', { network: 'Home' }))).toBeVisible()
  await expect(row(card(page, t, 'wifi.known'), 'Home')).toContainText(t('wifi.inUse'))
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
  const hotspot = card(page, t, 'wifi.hotspot.title')
  await hotspot.getByRole('button', { name: t('wifi.hotspot.changePassword') }).click()
  await expect(hotspot.getByText(t('wifi.hotspot.restartNote'))).toBeVisible()
  await hotspot.getByLabel(t('wifi.hotspot.newPassword')).fill('Blue-River-88')
  await hotspot.getByRole('button', { name: t('wifi.save') }).click()
  const dialog = page.getByRole('alertdialog', { name: t('wifi.hotspot.restartQuestion') })
  await expect(dialog.getByText(t('wifi.hotspot.restartWarning'))).toBeVisible()
  await expectUncovered(dialog)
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
