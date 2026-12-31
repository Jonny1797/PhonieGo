import { test, expect } from '@playwright/test'
import { startBox, post, currentState, expectFits, type RunningBox } from './box'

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
  await expectFits(page)
  // Screenshots go to the test results (look at them when changing the layout).
  await page.screenshot({ path: `test-results/player-${info.project.name}.png` })
  await page.goto(box.url + '/#/settings')
  await expect(page.getByTestId('bar')).toBeVisible()
  await expectFits(page)
  await page.screenshot({ path: `test-results/other-${info.project.name}.png` })
})

test('mute silences the box, shows it in every open page, and the slider ends it', async ({ page, browser, locale }) => {
  const x = locale?.startsWith('de') ? { mute: 'Stumm', volume: 'Lautstärke' } : { mute: 'Mute', volume: 'Volume' }
  await page.goto(box.url)
  const second = await browser.newPage()
  await second.goto(box.url)
  const volumeBefore = await page.getByTestId('volume-number').textContent()
  const mute = page.getByRole('button', { name: x.mute })
  await expect(mute).toHaveAttribute('aria-pressed', 'false')
  await mute.click()
  await expect(mute).toHaveAttribute('aria-pressed', 'true')
  await expect(second.getByRole('button', { name: x.mute })).toHaveAttribute('aria-pressed', 'true')
  await expect(page.getByTestId('muted')).toBeVisible()
  // The slider and its number show the volume that mute returns to.
  await expect(page.getByTestId('volume-number')).toHaveText(volumeBefore!)
  await expectFits(page)
  await page.getByRole('slider', { name: x.volume }).fill('40')
  await expect(mute).toHaveAttribute('aria-pressed', 'false')
  await expect(second.getByRole('button', { name: x.mute })).toHaveAttribute('aria-pressed', 'false')
  await expect(page.getByTestId('muted')).toHaveCount(0)
  await second.close()
})

test('shuffle shows whether the music is in random order, in every open page', async ({ page, browser, locale }) => {
  const x = locale?.startsWith('de') ? 'Zufällig' : 'Shuffle'
  await page.goto(box.url)
  const second = await browser.newPage()
  await second.goto(box.url)
  const button = page.getByRole('button', { name: x })
  await expect(button).toHaveAttribute('aria-pressed', 'false')
  await button.click()
  await expect(button).toHaveAttribute('aria-pressed', 'true')
  await expect(second.getByRole('button', { name: x })).toHaveAttribute('aria-pressed', 'true')
  await expectFits(page)
  await button.click()
  await expect(button).toHaveAttribute('aria-pressed', 'false')
  await expect(second.getByRole('button', { name: x })).toHaveAttribute('aria-pressed', 'false')
  await second.close()
})

test('repeat steps through off, all and one song, in every open page', async ({ page, browser, locale }) => {
  const x = locale?.startsWith('de') ? 'Wiederholen' : 'Repeat'
  const all = locale?.startsWith('de') ? 'alle Lieder' : 'all songs'
  const one = locale?.startsWith('de') ? 'ein Lied' : 'one song'
  await page.goto(box.url)
  const second = await browser.newPage()
  await second.goto(box.url)
  const button = page.getByRole('button', { name: x })
  await expect(button).toHaveAttribute('aria-pressed', 'false')
  await button.click()
  await expect(button).toHaveAttribute('aria-pressed', 'true')
  await expect(button).toContainText(all)
  await expect(second.getByRole('button', { name: x })).toContainText(all)
  // On the last song, "next" goes to the first one.
  const next = page.getByRole('button', { name: locale?.startsWith('de') ? 'Nächstes Lied' : 'Next song' })
  await post(box.url, '/api/play-song', { index: '1' })
  await expect.poll(async () => (await currentState(box.url)).song_index).toBe(1)
  await next.click()
  await expect.poll(async () => (await currentState(box.url)).song_index).toBe(0)
  await expectFits(page)
  await button.click()
  await expect(button).toContainText(one)
  await expect(second.getByRole('button', { name: x })).toContainText(one)
  await expectFits(page)
  await button.click()
  await expect(button).toHaveAttribute('aria-pressed', 'false')
  await expect(second.getByRole('button', { name: x })).toHaveAttribute('aria-pressed', 'false')
  await second.close()
})

test('the sleep timer shows its time, restarts with another choice and cancels, in every open page', async ({ page, browser, locale }) => {
  const de = locale?.startsWith('de')
  const min = (n: number) => (de ? `${n} Min.` : `${n} min`)
  const cancel = de ? 'Timer abbrechen' : 'Cancel timer'
  await page.goto(box.url)
  const second = await browser.newPage()
  await second.goto(box.url)
  await expect(page.getByTestId('sleep-left')).toHaveCount(0)
  await page.getByRole('button', { name: min(15) }).click()
  await expect(page.getByTestId('sleep-left')).toContainText(/1[45]:\d\d/)
  await expect(second.getByTestId('sleep-left')).toContainText(/1[45]:\d\d/)
  await expectFits(page)
  await page.getByRole('button', { name: min(60) }).click()
  await expect(page.getByTestId('sleep-left')).toContainText(/(59|60):\d\d/)
  await page.getByRole('button', { name: cancel }).click()
  await expect(page.getByTestId('sleep-left')).toHaveCount(0)
  await expect(second.getByTestId('sleep-left')).toHaveCount(0)
  await second.close()
})
