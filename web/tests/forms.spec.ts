import { test, expect } from '@playwright/test'
import { execFileSync } from 'node:child_process'
import { mkdirSync } from 'node:fs'
import { join } from 'node:path'
import { startBox, post, currentState, expectFits, words, type RunningBox } from './box'

let box: RunningBox
test.beforeAll(async () => { box = await startBox() })
test.afterAll(() => box.stop())

const cardOf = async (id: string) => (await (await fetch(box.url + '/api/cards')).json()).find((c: any) => c.id === id)

test('the card form changes music, play options and commands', async ({ page, locale }) => {
  const t = words(locale)
  execFileSync('ffmpeg', ['-loglevel', 'error', '-y', '-f', 'lavfi', '-i', 'color=c=red:s=64x64', '-frames:v', '1', join(box.music, 'Story', 'cover.jpg')])
  await post(box.url, '/dev/register', { id: 'F1', folder: 'Story', name: 'Form' })
  await page.goto(box.url + '/#/cards')
  const row = page.getByRole('button', { name: 'Form' })
  await expect(row.locator('img')).toBeVisible()
  await row.click()

  await page.getByRole('button', { name: t('cards.chooseMusic') }).click()
  await page.getByRole('searchbox').fill('song 02')
  await page.getByRole('button', { name: /^Song 02/ }).click()
  await page.getByLabel(t('cards.shuffle')).check()
  await page.getByLabel(t('cards.fromBeginning')).check()
  await page.getByLabel(t('cards.setVolume')).check()
  await page.getByLabel(t('cards.command.volume_down')).check()
  await expectFits(page)
  await page.getByRole('button', { name: t('cards.save') }).click()
  await expect(row).toBeVisible()
  expect(await cardOf('F1')).toMatchObject({
    name: 'Form', music: { type: 'song', path: 'Story/02.flac' }, shuffle: true, from_beginning: true, volume: 30, commands: ['volume_down'],
  })
})

test('choosing music for a card looks like the Music screen and keeps the form', async ({ page, locale }) => {
  const t = words(locale)
  await post(box.url, '/dev/register', { id: 'F4', folder: 'Story', name: 'Chooser' })
  await page.goto(box.url + '/#/cards')
  await page.getByRole('button', { name: 'Chooser' }).click()
  await page.getByLabel(t('cards.name')).fill('Kept')
  await page.getByRole('button', { name: t('cards.chooseMusic') }).click()
  // The Music screen's tabs and tiles, but nothing that changes the library.
  await expect(page.getByRole('tab', { name: t('music.albums') })).toBeVisible()
  await expect(page.getByRole('button', { name: t('music.rescan') })).toHaveCount(0)
  await expect(page.getByRole('button', { name: t('upload.open') })).toHaveCount(0)
  await expectFits(page)
  // Cancelling keeps the card's music and the entries.
  await page.getByRole('button', { name: t('delete.cancel') }).click()
  await expect(page.getByLabel(t('cards.name'))).toHaveValue('Kept')
  await page.getByRole('button', { name: t('cards.chooseMusic') }).click()
  // Opening a folder shows its songs; a song chooses itself.
  await page.getByRole('button', { name: t('music.chooseFolder', { name: 'Story' }) }).waitFor()
  await page.locator('.grid .tile').first().locator('.open').click()
  await expect(page.getByRole('button', { name: t('music.assignName', { name: 'Song 01' }) })).toHaveCount(0)
  await page.getByRole('button', { name: /^Song 02/ }).click()
  await expect(page.getByLabel(t('cards.name'))).toHaveValue('Kept')
  await page.getByRole('button', { name: t('cards.save') }).click()
  await expect(page.getByRole('button', { name: 'Kept' })).toBeVisible()
  expect(await cardOf('F4')).toMatchObject({ name: 'Kept', music: { type: 'song', path: 'Story/02.flac' } })
})

test('a new card gets a folder or an album, chosen like in the Music screen', async ({ page, locale }) => {
  const t = words(locale)
  mkdirSync(join(box.music, 'Tales'), { recursive: true })
  execFileSync('ffmpeg', ['-loglevel', 'error', '-y', '-f', 'lavfi', '-i', 'sine=duration=2', '-metadata', 'title=Tale', '-metadata', 'artist=Teller',
    '-metadata', 'album=Night Tales', '-metadata', 'album_artist=Teller', join(box.music, 'Tales', 'tale.flac')])
  await post(box.url, '/api/rescan', {})
  await expect.poll(async () => (await (await fetch(box.url + '/api/library/albums')).json()).length).toBeGreaterThan(0)
  for (const kind of ['folder', 'album'] as const) {
    const id = kind === 'folder' ? 'F5' : 'F6'
    await post(box.url, '/api/cards/remove', { id }).catch(() => {}) // from the other language
    await page.goto(box.url)
    await expect(page.getByRole('navigation')).toBeVisible()
    await post(box.url, '/dev/place', { id })
    const offer = page.getByRole('region', { name: t('offer.title') })
    await expect(offer).toContainText(id)
    await offer.getByRole('button', { name: t('offer.register') }).click()
    await page.getByLabel(t('cards.name')).fill('New ' + kind)
    await page.getByRole('button', { name: t('cards.chooseMusic') }).click()
    if (kind === 'folder') {
      // Going into a folder and back, then the button on its tile.
      await page.locator('.grid .tile').filter({ hasText: 'Tales' }).locator('.open').click()
      await expect(page.getByRole('heading', { name: 'Tales' })).toBeVisible()
      await page.getByRole('button', { name: t('music.back') }).click()
      await page.getByRole('button', { name: t('music.chooseFolder', { name: 'Tales' }) }).click()
    } else {
      await page.getByRole('tab', { name: t('music.albums') }).click()
      await expectFits(page)
      await page.screenshot({ path: 'test-results/cards-choose.png' })
      await page.locator('.grid .tile').filter({ hasText: 'Night Tales' }).locator('.open').click()
      await page.getByRole('button', { name: t('music.choose'), exact: true }).click()
    }
    await expect(page.getByLabel(t('cards.name'))).toHaveValue('New ' + kind)
    await page.getByRole('button', { name: t('cards.save') }).click()
    await expect(page.getByRole('button', { name: 'New ' + kind })).toBeVisible()
    expect((await cardOf(id)).music).toMatchObject(kind === 'folder' ? { type: 'folder', path: 'Tales' } : { type: 'album', album: 'Night Tales' })
    await post(box.url, '/dev/lift', { id })
  }
})

test('the card form keeps shutdown and music apart', async ({ page, locale }) => {
  const t = words(locale)
  await post(box.url, '/dev/register', { id: 'F2', folder: 'Story', name: 'Apart' })
  await page.goto(box.url + '/#/cards')
  await page.getByRole('button', { name: 'Apart' }).click()
  const shutdown = page.getByLabel(t('cards.command.shutdown'), { exact: true })
  await expect(shutdown).toBeDisabled()
  await page.getByRole('button', { name: t('cards.noMusicButton') }).click()
  await shutdown.check()
  await expect(page.getByRole('button', { name: t('cards.chooseMusic') })).toBeDisabled()
  await page.getByRole('button', { name: t('cards.save') }).click()
  await expect(page.getByRole('button', { name: 'Apart' })).toBeVisible()
  const card = await cardOf('F2')
  expect(card.commands).toEqual(['shutdown'])
  expect(card.music).toBeUndefined()
})

test('the entries stay in the form when no card is placed in time', async ({ page, locale }) => {
  const t = words(locale)
  await page.goto(box.url + '/#/music')
  await page.locator('.grid .tile').first().getByRole('button').first().click()
  await page.getByRole('button', { name: t('music.assignName', { name: 'Story' }) }).click()
  await expect(page.getByText(t('assign.waiting'))).toBeVisible()
  await expect.poll(async () => (await currentState(box.url)).assign?.status).toBe('waiting')
  await page.getByLabel(t('cards.name')).fill('Patient')
  await page.getByLabel(t('cards.shuffle')).check()
  await post(box.url, '/dev/clock', { advance: '61s' })
  await expect(page.getByText(t('assign.timeout'))).toBeVisible()
  await expect(page.getByLabel(t('cards.name'))).toHaveValue('Patient')
  await expect(page.getByLabel(t('cards.shuffle'))).toBeChecked()

  await page.getByRole('button', { name: t('assign.again') }).click()
  await expect(page.getByText(t('assign.waiting'))).toBeVisible()
  await expect.poll(async () => (await currentState(box.url)).assign?.status).toBe('waiting')
  await post(box.url, '/dev/place', { id: 'F3' })
  await expect(page.getByText(t('assign.done', { id: 'F3' }))).toBeVisible()
  expect(await cardOf('F3')).toMatchObject({ name: 'Patient', shuffle: true })
  // Changes now go to the card at once, and don't start over.
  await page.getByLabel(t('cards.name')).fill('Later')
  await expect.poll(async () => (await cardOf('F3')).name).toBe('Later')
  expect((await currentState(box.url)).assign.status).toBe('done')
  await page.getByRole('button', { name: t('assign.close') }).click()
  await post(box.url, '/dev/lift', { id: 'F3' })
})

test('another unknown card does not change a form that is open', async ({ page, locale }) => {
  const t = words(locale)
  await page.goto(box.url)
  await expect(page.getByRole('navigation')).toBeVisible()
  await post(box.url, '/dev/place', { id: 'F8' })
  const offer = page.getByRole('region', { name: t('offer.title') })
  await expect(offer).toContainText('F8')
  await offer.getByRole('button', { name: t('offer.register') }).click()
  await page.getByLabel(t('cards.name')).fill('Eighth')
  await post(box.url, '/dev/place', { id: 'F9' })
  await expect(offer).toContainText('F9')
  await expect(page.getByText(t('cards.id', { id: 'F8' }))).toBeVisible()
  await expect(page.getByLabel(t('cards.name'))).toHaveValue('Eighth')
  await page.getByRole('button', { name: t('cards.save') }).click()
  await expect(page.getByRole('button', { name: 'Eighth' })).toBeVisible()
  expect(await cardOf('F9')).toBeUndefined()
})

test('upload and rescan show their progress', async ({ page, locale }) => {
  const t = words(locale)
  await page.goto(box.url + '/#/music')
  let release = () => {}
  const held = new Promise<void>((ok) => (release = ok))
  await page.route('**/api/rescan', async (route) => { await held; await route.continue() })
  await page.getByRole('button', { name: t('music.rescan') }).click()
  const scanning = page.getByRole('progressbar', { name: t('music.rescanning') })
  await expect(scanning).toBeVisible()
  release()
  await expect(scanning).toBeHidden()

  await page.getByRole('button', { name: t('upload.open') }).click()
  await page.getByLabel(t('upload.folder')).fill('Slow')
  await page.getByTestId('pick-files').setInputFiles([{ name: 'big.flac', mimeType: 'audio/flac', buffer: Buffer.alloc(3 << 20) }])
  const net = await page.context().newCDPSession(page)
  await net.send('Network.enable')
  await net.send('Network.emulateNetworkConditions', { offline: false, latency: 0, downloadThroughput: -1, uploadThroughput: 1 << 20 })
  await page.getByRole('button', { name: t('upload.start') }).click()
  const bar = page.getByRole('progressbar', { name: t('upload.progress') })
  await expect.poll(async () => +((await bar.getAttribute('value')) ?? 0), { intervals: [50] }).toBeGreaterThan(0.1)
  expect(+((await bar.getAttribute('value')) ?? 1)).toBeLessThan(1)
  await expect(page.getByText(t('upload.done'))).toBeVisible()
})

test('a PIN is set, changed and removed in the settings', async ({ page, locale }) => {
  const t = words(locale)
  await page.goto(box.url + '/#/settings')
  const status = async (pin: string) => (await fetch(box.url + '/api/pin/unlock', { method: 'POST', body: new URLSearchParams({ pin }) })).status
  const entry = page.getByLabel(t('settings.pinNew'))
  await entry.fill('2468')
  await page.getByRole('button', { name: t('settings.pinSet') }).click()
  await expect(page.getByText(t('settings.pinOn'))).toBeVisible()
  expect(await status('2468')).toBe(200)
  await entry.fill('13579')
  await page.getByRole('button', { name: t('settings.pinChange') }).click()
  await expect(entry).toHaveValue('')
  expect(await status('13579')).toBe(200)
  expect(await status('2468')).not.toBe(200)
  await page.getByRole('button', { name: t('settings.pinRemove') }).click()
  await expect(page.getByText(t('settings.pinOff'))).toBeVisible()
  expect((await currentState(box.url)).pin_set).toBe(false)
})
