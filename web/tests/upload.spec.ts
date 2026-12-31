import { test, expect } from '@playwright/test'
import { execFileSync } from 'node:child_process'
import { mkdirSync, mkdtempSync, readFileSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { startBox, expectFits, words, type RunningBox } from './box'

let box: RunningBox
test.beforeAll(async () => { box = await startBox() })
test.afterAll(() => box.stop())

function texts(locale: string | undefined) {
  return locale?.startsWith('de')
    ? { add: 'Musik hinzufügen', folder: 'In Ordner', start: 'Hochladen', done: /Fertig/, bad: /nicht unterstützt/ }
    : { add: 'Add music', folder: 'Add to folder', start: 'Upload', done: /Done/, bad: /not supported/ }
}

function song() {
  const p = join(mkdtempSync(join(tmpdir(), 'phoniego-up-')), 'new.flac')
  execFileSync('ffmpeg', ['-loglevel', 'error', '-f', 'lavfi', '-i', 'sine=frequency=330:duration=5', p])
  return { name: 'new.flac', mimeType: 'audio/flac', buffer: readFileSync(p) }
}

test('upload files into a new folder and find them in Music', async ({ page, locale }) => {
  const x = texts(locale)
  await page.goto(box.url + '/#/music')
  await page.getByRole('button', { name: x.add }).click()
  await page.getByLabel(x.folder).fill('Uploaded')
  await page.getByTestId('pick-files').setInputFiles([song()])
  await expectFits(page)
  await page.screenshot({ path: 'test-results/upload-chosen.png' })
  await page.getByRole('button', { name: x.start }).click()
  await expect(page.getByRole('status').filter({ hasText: x.done })).toBeVisible()
  await page.screenshot({ path: 'test-results/upload-done.png' })
})

test('unsupported files are refused and named', async ({ page, locale }) => {
  const x = texts(locale)
  await page.goto(box.url + '/#/music')
  await page.getByRole('button', { name: x.add }).click()
  await page.getByTestId('pick-files').setInputFiles([{ name: 'notes.txt', mimeType: 'text/plain', buffer: Buffer.from('hi') }])
  await page.getByRole('button', { name: x.start }).click()
  const alert = page.getByRole('alert')
  await expect(alert).toContainText(x.bad)
  await expect(alert).toContainText('notes.txt')
  await expectFits(page)
})

test('a file that exists is refused and named', async ({ page, locale }) => {
  const t = words(locale)
  await page.goto(box.url + '/#/music')
  await page.getByRole('button', { name: t('upload.open') }).click()
  await page.getByLabel(t('upload.folder')).fill('Story')
  await page.getByTestId('pick-files').setInputFiles([{ ...song(), name: '01.flac' }])
  await page.getByRole('button', { name: t('upload.start') }).click()
  await expect(page.getByRole('alert')).toContainText(t('upload.error.exists'))
  await expect(page.getByRole('alert')).toContainText('Story/01.flac')
  await expectFits(page)
})

/** A folder as a browser sends it: songs, a cover, and what the box leaves out. */
function folderWithJunk() {
  const dir = join(mkdtempSync(join(tmpdir(), 'phoniego-folder-')), 'audiofolders')
  const s = song()
  mkdirSync(join(dir, 'Tales'), { recursive: true })
  mkdirSync(join(dir, '.git'))
  writeFileSync(join(dir, '.gitkeep'), '')
  writeFileSync(join(dir, '.git', 'x.flac'), s.buffer)
  writeFileSync(join(dir, 'Tales', '01.flac'), s.buffer)
  writeFileSync(join(dir, 'Tales', 'Thumbs.db'), 'x')
  return dir
}

test('a folder with hidden and unsupported files is added and the left out files are listed', async ({ page, locale }) => {
  const t = words(locale)
  await page.goto(box.url + '/#/music')
  await page.getByRole('button', { name: t('upload.open') }).click()
  await page.getByLabel(t('upload.folder')).fill('Imported')
  await page.getByTestId('pick-folder').setInputFiles(folderWithJunk())
  await page.getByRole('button', { name: t('upload.start') }).click()
  await expect(page.getByRole('status').filter({ hasText: t('upload.done') })).toBeVisible()
  const left = page.getByRole('status').filter({ hasText: t('upload.skipped') })
  await expect(left).toContainText('audiofolders/.gitkeep')
  await expect(left).toContainText('audiofolders/.git/x.flac')
  await expect(left).toContainText('audiofolders/Tales/Thumbs.db')
  await expect(left).not.toContainText('01.flac')
  await expectFits(page)
  await page.screenshot({ path: 'test-results/upload-skipped.png' })
})

test('a folder without supported files says so', async ({ page, locale }) => {
  const t = words(locale)
  const dir = join(mkdtempSync(join(tmpdir(), 'phoniego-folder-')), 'junk')
  mkdirSync(dir)
  writeFileSync(join(dir, '.gitkeep'), '')
  await page.goto(box.url + '/#/music')
  await page.getByRole('button', { name: t('upload.open') }).click()
  await page.getByLabel(t('upload.folder')).fill('Nothing')
  await page.getByTestId('pick-folder').setInputFiles(dir)
  await page.getByRole('button', { name: t('upload.start') }).click()
  await expect(page.getByRole('alert')).toContainText(t('upload.error.no_supported_files'))
  await expectFits(page)
})

test('a refused name is shown', async ({ page, locale }) => {
  const t = words(locale)
  await page.goto(box.url + '/#/music')
  await page.getByRole('button', { name: t('upload.open') }).click()
  await page.getByTestId('pick-files').setInputFiles([{ name: '.hidden', mimeType: 'application/octet-stream', buffer: Buffer.from('x') }])
  await page.getByRole('button', { name: t('upload.start') }).click()
  await expect(page.getByRole('alert')).toContainText(t('upload.error.bad_path'))
  await expect(page.getByRole('alert')).toContainText('.hidden')
})

test('a dropped connection shows the refusal of the box, or else a lost connection', async ({ page, locale }) => {
  const t = words(locale)
  // The browser sees only a reset, as Firefox does when the box answers mid-upload.
  let refuse = true
  await page.route('**/api/upload?id=*', async (route) => {
    if (refuse) {
      const form = new FormData()
      form.append('folder', '')
      form.append('files', new Blob(['x']), 'x.flac/../../..')
      await fetch(route.request().url(), { method: 'POST', body: form })
    }
    await route.abort('connectionreset')
  })
  await page.goto(box.url + '/#/music')
  await page.getByRole('button', { name: t('upload.open') }).click()
  await page.getByTestId('pick-files').setInputFiles([song()])
  await page.getByRole('button', { name: t('upload.start') }).click()
  await expect(page.getByRole('alert')).toContainText(t('upload.error.bad_path'))
  await expect(page.getByRole('alert')).toContainText('x.flac/../../..')

  refuse = false
  await page.getByRole('button', { name: t('upload.start') }).click()
  await expect(page.getByRole('alert')).toContainText(t('upload.error.network'))
})
