import { test, expect } from '@playwright/test'
import { startBox, post, currentState, type RunningBox } from './box'

let box: RunningBox
test.beforeAll(async () => { box = await startBox() })
test.afterAll(() => box.stop())
test.beforeEach(async () => { await post(box.url, '/dev/register', { id: 'S', folder: 'Story' }) })

// What the translation files say, per language.
function texts(locale: string | undefined) {
  return locale?.startsWith('de')
    ? { play: 'Abspielen', pause: 'Pause', next: 'Nächstes Lied', songs: 'Lieder', nothing: 'Es läuft nichts', volume: 'Lautstärke', progress: 'Stelle im Lied', music: 'Musik', offline: /Keine Verbindung/, open: 'Player öffnen' }
    : { play: 'Play', pause: 'Pause', next: 'Next song', songs: 'Songs', nothing: 'Nothing is playing', volume: 'Volume', progress: 'Position in the song', music: 'Music', offline: /No connection/, open: 'Open the player' }
}

test('an idle box shows that nothing plays, and a card starts the music', async ({ page, locale }) => {
  const x = texts(locale)
  await page.goto(box.url)
  await expect(page.getByRole('heading', { name: x.nothing })).toBeVisible()
  await post(box.url, '/dev/place', { id: 'S' })
  await expect(page.getByTestId('title')).toHaveText('Song 01')
  await expect(page.getByRole('button', { name: x.pause })).toBeVisible()
  await post(box.url, '/dev/lift', { id: 'S' })
})

test('the controls play, pause, skip, seek, set the volume and choose a song', async ({ page, locale }) => {
  const x = texts(locale)
  await post(box.url, '/dev/place', { id: 'S' })
  await page.goto(box.url)
  await expect(page.getByTestId('title')).toHaveText('Song 01')

  await page.getByRole('button', { name: x.pause }).click()
  await expect(page.getByRole('button', { name: x.play })).toBeVisible()
  await page.getByRole('button', { name: x.play }).click()
  await expect(page.getByRole('button', { name: x.pause })).toBeVisible()

  await page.getByRole('button', { name: x.next }).click()
  await expect(page.getByTestId('title')).toHaveText('Song 02')

  // The progress follows the song by itself, and seeking moves it.
  const progress = page.getByRole('slider', { name: x.progress })
  await expect.poll(async () => +(await progress.inputValue())).toBeGreaterThanOrEqual(1)
  await progress.fill('15')
  await expect.poll(async () => (await currentState(box.url)).elapsed).toBeGreaterThanOrEqual(15)

  // The volume slider ends at the box's maximum volume (80).
  const volume = page.getByRole('slider', { name: x.volume })
  await expect(volume).toHaveAttribute('max', '80')
  await volume.fill('40')
  await expect.poll(async () => (await currentState(box.url)).volume).toBe(40)

  await page.getByRole('button', { name: x.songs }).click()
  await page.getByRole('dialog').getByRole('button', { name: /Song 01/ }).click()
  await expect(page.getByTestId('title')).toHaveText('Song 01')
  await post(box.url, '/dev/lift', { id: 'S' })
})

test('changes from other browsers and buttons show at once', async ({ page, browser, locale }) => {
  const x = texts(locale)
  await post(box.url, '/dev/place', { id: 'S' })
  await page.goto(box.url)
  await expect(page.getByRole('button', { name: x.pause })).toBeVisible()

  const other = await (await browser.newContext({ locale })).newPage()
  await other.goto(box.url)
  await other.getByRole('button', { name: x.pause }).click()
  await expect(page.getByRole('button', { name: x.play })).toBeVisible()

  // What a button of the box does is the same command.
  await post(box.url, '/api/command', { name: 'play_pause' })
  await expect(page.getByRole('button', { name: x.pause })).toBeVisible()
})

test('the page reconnects by itself', async ({ page, locale }) => {
  const x = texts(locale)
  await page.route('**/api/events', (route) => route.abort())
  await page.goto(box.url)
  await expect(page.getByText(x.offline)).toBeVisible()
  await page.unroute('**/api/events')
  await expect(page.getByText(x.offline)).toBeHidden({ timeout: 15_000 })
})

test('other screens have the player bar and a placeholder', async ({ page, locale }) => {
  const x = texts(locale)
  await post(box.url, '/dev/place', { id: 'S' })
  await page.goto(box.url + '/#/music')
  await expect(page.getByTestId('bar')).toContainText('Song')
  await page.getByRole('link', { name: x.open }).click()
  await expect(page.getByTestId('title')).toBeVisible()
  await expect(page.getByTestId('bar')).toBeHidden()
})

test('the layout fits 360 px wide in both languages and colour modes', async ({ page }, info) => {
  await post(box.url, '/dev/place', { id: 'S' })
  await page.goto(box.url)
  await expect(page.getByTestId('title')).toBeVisible()
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(360)
  // Screenshots go to the test results (look at them when changing the layout).
  await page.screenshot({ path: `test-results/player-${info.project.name}.png` })
  await page.goto(box.url + '/#/settings')
  await expect(page.getByTestId('bar')).toBeVisible()
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(360)
  await page.screenshot({ path: `test-results/other-${info.project.name}.png` })
})
