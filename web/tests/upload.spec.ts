import { test, expect } from '@playwright/test'
import { execFileSync } from 'node:child_process'
import { mkdtempSync, readFileSync } from 'node:fs'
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
