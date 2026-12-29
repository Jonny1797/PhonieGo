import { test, expect, type Page } from '@playwright/test'
import { execFileSync } from 'node:child_process'
import { createHash } from 'node:crypto'
import { copyFileSync, mkdirSync, mkdtempSync, readdirSync, readFileSync, symlinkSync, writeFileSync } from 'node:fs'
import { createServer, request, type Server } from 'node:http'
import type { AddressInfo } from 'node:net'
import { tmpdir } from 'node:os'
import { join, resolve } from 'node:path'
import { expectFits, words } from './box'

// A whole installed box that updates itself for real. systemd is two small
// scripts, and GitHub a server with the releases of this test.

let dir: string
let url: string
let releases: Server
/** The files of each release, and the download that is held back. */
const published = new Map<string, string>()
let held: Promise<void> | null = null

const script = (path: string, text: string) => writeFileSync(path, text, { mode: 0o755 })

const listen = (s: Server) => new Promise<number>((ok) => s.listen(0, '127.0.0.1', () => ok((s.address() as AddressInfo).port)))

/** Makes a release of version whose PhonieGo is the file program. */
function release(version: string, program: string) {
  const files = join(dir, 'releases', version)
  mkdirSync(files, { recursive: true })
  const binary = `phoniego-${version}_linux_arm64`, mpd = 'mpd-0.24-abc123_linux_arm64.tar.xz'
  copyFileSync(program, join(files, binary))
  execFileSync('tar', ['cJf', join(files, mpd), '-C', join(dir, 'app/releases/v1.2.0'), 'mpd'])
  writeFileSync(join(files, 'SHA256SUMS'), [binary, mpd]
    .map((f) => `${createHash('sha256').update(readFileSync(join(files, f))).digest('hex')}  ${f}\n`).join(''))
  published.set(version, files)
  published.set('latest', files)
}

test.beforeAll(async () => {
  dir = mkdtempSync(join(tmpdir(), 'phoniego-install-'))
  const app = join(dir, 'app'), data = join(dir, 'data')
  const first = join(app, 'releases/v1.2.0')
  mkdirSync(first, { recursive: true }); mkdirSync(data)
  symlinkSync('releases/v1.2.0', join(app, 'current'))
  execFileSync('go', ['build', '-o', join(first, 'phoniego'), './cmd/phoniego'], { cwd: resolve(import.meta.dirname, '../..') })
  script(join(first, 'mpd'), `#!/bin/sh\nexec ${execFileSync('which', ['mpd']).toString().trim()} "$@"\n`)
  writeFileSync(join(data, 'settings.json'), '{"version":1,"startup_volume":30,"max_volume":80,"startup_sound":false}')

  releases = createServer((req, res) => {
    const m = req.url!.match(/^\/releases\/(?:download\/([^/]+)|(latest)\/download)\/([^/]+)$/)
    const files = m && published.get(m[1] ?? m[2])
    if (!files) { res.writeHead(404).end(); return }
    const send = () => res.end(readFileSync(join(files, m[3])))
    if (held && m[3].startsWith('phoniego-')) held.then(send); else send()
  })
  const releaseUrl = `http://127.0.0.1:${await listen(releases)}/releases`
  const probe = createServer()
  const port = await listen(probe)
  await new Promise((ok) => probe.close(ok))
  url = `http://127.0.0.1:${port}`

  const systemctl = join(dir, 'systemctl'), starter = join(dir, 'systemd-run')
  const updaterFlags = `-systemctl ${systemctl} -health-url ${url}/ -health-wait 10s -stable 1s -mount true -proc-mounts /dev/null`
  // "restart" leaves the box down for a moment, as a slow Pi does.
  script(systemctl, `#!/bin/bash
pid=${dir}/pid
alive() { s=$(ps -o stat= -p "$(cat $pid 2>/dev/null)" 2>/dev/null) && [ "\${s:0:1}" != Z ]; }
case $1 in
restart)
  if alive; then kill -- -$(cat $pid); while alive; do sleep 0.05; done; sleep 2; fi
  setsid ${app}/current/phoniego -data ${data} -listen 127.0.0.1:${port} -mpd ${app}/current/mpd \\
    -status-dir ${dir}/run -systemd-run ${starter} -release-url ${releaseUrl} >/dev/null 2>&1 </dev/null &
  echo $! >$pid ;;
is-active) alive ;;
esac
`)
  script(starter, `#!/bin/bash
while [ "$1" != -- ]; do shift; done
shift
setsid "$@" ${updaterFlags} >/dev/null 2>&1 </dev/null &
`)
  execFileSync(systemctl, ['restart'])
  await expect.poll(() => fetch(url).then((r) => r.status, () => 0)).toBe(200)
})

test.afterAll(() => {
  execFileSync('sh', ['-c', `kill -- -$(cat ${dir}/pid)`])
  releases.closeAllConnections()
  releases.close()
})

const software = (page: Page, t: ReturnType<typeof words>) => page.getByRole('region', { name: t('software.title') })

/** Checks, installs what is offered and confirms it. */
async function install(page: Page, t: ReturnType<typeof words>, version: string) {
  await software(page, t).getByRole('button', { name: t('software.check') }).click()
  await software(page, t).getByRole('button', { name: t('software.install', { version }) }).click()
  const sheet = page.getByRole('alertdialog')
  await expect(sheet).toContainText(t('software.installQuestion', { version }))
  await expect(sheet).toContainText(t('software.installWarning'))
  await expectFits(page)
  await sheet.getByRole('button', { name: t('software.installConfirm'), exact: true }).click()
}

/** Starts an upload that doesn't end until the returned function cuts it off. */
function startUpload() {
  const req = request(url + '/api/upload', { method: 'POST', headers: { 'Content-Type': 'multipart/form-data; boundary=x' } })
  req.on('error', () => {})
  req.write('--x\r\nContent-Disposition: form-data; name="files"; filename="a.flac"\r\n\r\nhalf')
  return () => req.destroy()
}

test('an update is confirmed, followed and reported after the restart', async ({ page, locale }) => {
  const t = words(locale)
  release('v1.3.0', join(dir, 'app/releases/v1.2.0/phoniego'))
  let open = () => {}
  held = new Promise((ok) => (open = ok))
  await page.goto(url + '/#/settings')
  await page.evaluate(() => ((window as any).loadedBefore = true))
  // Nothing to go back to yet.
  await expect(software(page, t).getByRole('button', { name: t('software.goBack', { version: '' }).trim() })).toHaveCount(0)
  // Refused while someone uploads music.
  const stopUpload = startUpload()
  await expect.poll(() => readdirSync(join(dir, 'data/uploads')).length).toBe(1)
  await install(page, t, 'v1.3.0')
  await expect(software(page, t).getByRole('alert')).toHaveText(t('software.uploadRunning'))
  await expectFits(page)
  stopUpload()
  await expect.poll(() => readdirSync(join(dir, 'data/uploads')).length).toBe(0)
  await install(page, t, 'v1.3.0')
  const progress = page.getByRole('status').filter({ hasText: t('software.updatingTo', { version: 'v1.3.0' }) })
  await expect(progress).toContainText(t('software.phase.downloading'))
  await expect(software(page, t).getByRole('button', { name: t('software.check') })).toBeDisabled()
  await expectFits(page)
  await page.screenshot({ path: 'test-results/update-running.png' })
  // Uploading has to wait.
  await page.goto(url + '/#/music')
  await page.getByRole('button', { name: t('upload.open') }).click()
  await page.getByTestId('pick-files').setInputFiles([{ name: 'a.flac', mimeType: 'audio/flac', buffer: Buffer.from('x') }])
  await expect(page.getByRole('alert')).toHaveText(t('upload.error.update_running'))
  await expect(page.getByRole('button', { name: t('upload.start') })).toBeDisabled()
  await expectFits(page)
  // Another screen shows it too.
  await page.goto(url + '/#/player')
  await expect(progress).toBeVisible()
  await page.goto(url + '/#/settings')
  held = null
  open()
  await expect(page.getByText(t('software.reconnecting'))).toBeVisible({ timeout: 20_000 })
  await expect(page.getByText(t('offline'))).toBeHidden()

  const result = page.getByRole('region', { name: t('software.resultTitle') })
  await expect(result).toContainText(t('software.result.updated', { version: 'v1.3.0' }), { timeout: 30_000 })
  await expect(software(page, t)).toContainText(t('software.version', { version: 'v1.3.0' }))
  // The page of the new version.
  await expect.poll(() => page.evaluate(() => (window as any).loadedBefore)).toBeUndefined()
  await expectFits(page)
  await page.screenshot({ path: 'test-results/update-done.png' })
  await result.getByRole('button', { name: t('software.dismiss') }).click()
  await expect(result).toBeHidden()
})

test('a failed update is reported until it is dismissed', async ({ page, context, locale }) => {
  const t = words(locale)
  const broken = join(dir, 'broken')
  script(broken, '#!/bin/sh\nexit 1\n')
  release('v1.4.0', broken)
  await page.goto(url + '/#/settings')
  await install(page, t, 'v1.4.0')
  const message = t('software.result.start_failed', { to: 'v1.4.0', version: 'v1.3.0' })
  const result = page.getByRole('region', { name: t('software.resultTitle') })
  await expect(result).toContainText(message, { timeout: 45_000 })
  // Also a browser that only connects now.
  const later = await context.newPage()
  await later.goto(url + '/#/music')
  await expect(later.getByRole('region', { name: t('software.resultTitle') })).toContainText(message)
  await expectFits(page)
  await page.screenshot({ path: 'test-results/update-failed.png' })
  await result.getByRole('button', { name: t('software.dismiss') }).click()
  await expect(result).toBeHidden()
  await expect(later.getByRole('region', { name: t('software.resultTitle') })).toBeHidden()
  // And another try is offered.
  await software(page, t).getByRole('button', { name: t('software.check') }).click()
  await expect(software(page, t).getByRole('button', { name: t('software.install', { version: 'v1.4.0' }) })).toBeVisible()
})

/** Goes back to version and confirms it. */
async function goBack(page: Page, t: ReturnType<typeof words>, version: string) {
  await software(page, t).getByRole('button', { name: t('software.goBack', { version }) }).click()
  const sheet = page.getByRole('alertdialog')
  await expect(sheet).toContainText(t('software.goBackQuestion', { version }))
  await expect(sheet).toContainText(t('software.installWarning'))
  await expectFits(page)
  await sheet.scrollIntoViewIfNeeded()
  await page.screenshot({ path: 'test-results/go-back-confirm.png' })
  await sheet.getByRole('button', { name: t('software.goBackConfirm'), exact: true }).click()
}

// Follows the tests above: v1.3.0 runs, and v1.2.0 came before it.
test('going back is confirmed, followed and reported, also when it fails', async ({ page, locale }) => {
  const t = words(locale)
  await page.goto(url + '/#/settings')
  await page.evaluate(() => ((window as any).loadedBefore = true))
  // Refused while someone uploads music.
  const stopUpload = startUpload()
  await expect.poll(() => readdirSync(join(dir, 'data/uploads')).length).toBe(1)
  await goBack(page, t, 'v1.2.0')
  await expect(software(page, t).getByRole('alert')).toHaveText(t('software.uploadRunning'))
  await expectFits(page)
  stopUpload()
  await expect.poll(() => readdirSync(join(dir, 'data/uploads')).length).toBe(0)
  await goBack(page, t, 'v1.2.0')
  const progress = page.getByRole('status').filter({ hasText: t('software.goingBackTo', { version: 'v1.2.0' }) })
  await expect(progress).toBeVisible()
  await expect(page.getByText(t('software.reconnecting'))).toBeVisible({ timeout: 20_000 })

  const result = page.getByRole('region', { name: t('software.back.resultTitle') })
  await expect(result).toContainText(t('software.back.rolled_back', { version: 'v1.2.0' }), { timeout: 30_000 })
  await expect(software(page, t)).toContainText(t('software.version', { version: 'v1.2.0' }))
  await expect.poll(() => page.evaluate(() => (window as any).loadedBefore)).toBeUndefined()
  await expectFits(page)
  await page.screenshot({ path: 'test-results/go-back-done.png' })
  await result.getByRole('button', { name: t('software.dismiss') }).click()
  await expect(result).toBeHidden()

  // The newer version doesn't start any more.
  script(join(dir, 'app/releases/v1.3.0/phoniego'), '#!/bin/sh\nexit 1\n')
  await goBack(page, t, 'v1.3.0')
  await expect(result).toContainText(t('software.back.start_failed', { to: 'v1.3.0', version: 'v1.2.0' }), { timeout: 45_000 })
  await expectFits(page)
  await result.getByRole('button', { name: t('software.dismiss') }).click()
  await expect(result).toBeHidden()
})
