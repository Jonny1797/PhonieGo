import { spawn, execFileSync, type ChildProcess } from 'node:child_process'
import { mkdtempSync, mkdirSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join, resolve } from 'node:path'

export interface RunningBox { url: string; data: string; music: string; stop(): void }

/** Builds and starts the whole program with a real MPD (silent) and two 20 s songs in the folder Story. */
export async function startBox(settings = '{"version":1,"startup_volume":30,"max_volume":80,"startup_sound":false}'): Promise<RunningBox> {
  const dir = mkdtempSync(join(tmpdir(), 'phoniego-web-'))
  const data = join(dir, 'data'), music = join(dir, 'music')
  mkdirSync(data); mkdirSync(join(music, 'Story'), { recursive: true })
  for (const n of ['01', '02']) {
    execFileSync('ffmpeg', ['-loglevel', 'error', '-f', 'lavfi', '-i', 'sine=frequency=440:duration=20',
      '-metadata', `title=Song ${n}`, '-metadata', 'artist=The Band', join(music, 'Story', `${n}.flac`)])
  }
  writeFileSync(join(data, 'settings.json'), settings)
  const root = resolve(import.meta.dirname, '../..')
  const bin = join(dir, 'phoniego')
  execFileSync('go', ['build', '-o', bin, './cmd/phoniego'], { cwd: root })
  const child: ChildProcess = spawn(bin, ['-data', data, '-music', music, '-listen', '127.0.0.1:0'], { stdio: ['ignore', 'pipe', 'inherit'] })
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
