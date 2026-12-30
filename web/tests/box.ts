import { spawn, execFileSync, type ChildProcess } from 'node:child_process'
import { copyFileSync, mkdtempSync, mkdirSync, readFileSync, symlinkSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { dirname, join, resolve } from 'node:path'
import { expect, type Page } from '@playwright/test'

export interface RunningBox { url: string; data: string; music: string; stop(): void }

/** Runs the program as an installed box of this version, looking for releases at releaseUrl. */
export interface Installed { version: string; previous?: string; releaseUrl: string }

let built = ''
/** The program, built once for all tests of this process. */
function program(root: string): string {
  if (!built) {
    const out = join(mkdtempSync(join(tmpdir(), 'phoniego-build-')), 'phoniego')
    execFileSync('go', ['build', '-o', out, './cmd/phoniego'], { cwd: root })
    built = out
  }
  return built
}

/** Builds and starts the whole program with a real MPD (silent) and two 20 s songs in the folder Story. */
export async function startBox(settings = '{"version":1,"startup_volume":30,"max_volume":80,"startup_sound":false}', installed?: Installed, flags: string[] = []): Promise<RunningBox> {
  const dir = mkdtempSync(join(tmpdir(), 'phoniego-web-'))
  const data = join(dir, 'data'), music = join(dir, 'music')
  mkdirSync(data); mkdirSync(join(music, 'Story'), { recursive: true })
  for (const n of ['01', '02']) {
    execFileSync('ffmpeg', ['-loglevel', 'error', '-f', 'lavfi', '-i', 'sine=frequency=440:duration=20',
      '-metadata', `title=Song ${n}`, '-metadata', 'artist=The Band', join(music, 'Story', `${n}.flac`)])
  }
  writeFileSync(join(data, 'settings.json'), settings)
  const root = resolve(import.meta.dirname, '../..')
  // An installed program lies in releases/<version> of the program folder.
  const app = join(dir, 'app')
  const bin = installed ? join(app, 'releases', installed.version, 'phoniego') : join(dir, 'phoniego')
  mkdirSync(dirname(bin), { recursive: true })
  copyFileSync(program(root), bin)
  const args = ['-data', data, '-music', music, '-listen', '127.0.0.1:0', ...flags]
  if (installed) {
    symlinkSync(`releases/${installed.version}`, join(app, 'current'))
    if (installed.previous) {
      mkdirSync(join(app, 'releases', installed.previous))
      symlinkSync(`releases/${installed.previous}`, join(app, 'previous'))
    }
    args.push('-release-url', installed.releaseUrl)
  }
  const child: ChildProcess = spawn(bin, args, { stdio: ['ignore', 'pipe', 'inherit'] })
  const url = await new Promise<string>((ok, fail) => {
    child.stdout!.once('data', (d) => ok(String(d).split(/\s+/)[2]))
    child.once('exit', () => fail(new Error('the program ended')))
  })
  return { url, data, music, stop: () => child.kill('SIGINT') }
}

export async function post(url: string, path: string, params: Record<string, string>) {
  const r = await fetch(url + path, { method: 'POST', body: new URLSearchParams(params) })
  if (!r.ok) throw new Error(`${path}: ${r.status}`)
}

/** Reads the state the box pushes first, the way a browser would. */
export async function currentState(url: string): Promise<any> {
  const ctl = new AbortController()
  const r = await fetch(url + '/api/events', { signal: ctl.signal })
  const reader = r.body!.getReader()
  let text = ''
  for (;;) {
    const { value, done } = await reader.read()
    if (done) break
    text += new TextDecoder().decode(value)
    const m = text.match(/data: (.*)\n\n/)
    if (m) {
      ctl.abort()
      return JSON.parse(m[1])
    }
  }
}

/**
 * Checks that nothing on the screen is wider than the phone. The page itself
 * never scrolls (its overflow is hidden), so the parts in it are measured.
 */
export async function expectFits(page: Page) {
  const wide = await page.evaluate(() => [...document.querySelectorAll('body *')]
    .filter((e) => {
      const r = e.getBoundingClientRect()
      return r.width > 0 && r.height > 0 && (r.right > innerWidth + 1 || r.left < -1)
    })
    .map((e) => `${e.tagName.toLowerCase()}.${e.className} "${(e.textContent ?? '').trim().slice(0, 40)}"`))
  expect(wide).toEqual([])
}

/** The texts of the web UI in the language of the test. */
export function words(locale: string | undefined): (key: string, values?: Record<string, string>) => string {
  const file = resolve(import.meta.dirname, `../src/i18n/${locale?.startsWith('de') ? 'de' : 'en'}.json`)
  const all = JSON.parse(readFileSync(file, 'utf8'))
  return (key, values = {}) => {
    if (!(key in all)) throw new Error(`no text ${key}`)
    return Object.entries(values).reduce((text, [k, v]) => text.replaceAll(`{${k}}`, v), all[key])
  }
}
