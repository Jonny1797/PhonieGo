// PROTOTYPE, throwaway. Three variants of the Wi-Fi section on #/settings, switchable via ?variant=A|B|C.
// This is what the variants share: data and requests to the (simulated) box. No layout in here.
import { box } from '../box.svelte'
import { t } from '../i18n'
import { pin } from '../pin.svelte'

export type Known = { name: string; in_use: boolean }
export type Nearby = { name: string; signal: number; security: string; secured: boolean; supported: boolean }

const post = (path: string, body: Record<string, string> = {}) =>
  fetch(path, { method: 'POST', body: new URLSearchParams(body) })
const sleep = (ms: number) => new Promise((r) => setTimeout(r, ms))

const crowd = [
  'Home|88|wpa2', 'Grandma|81|wpa2', 'Trip|74|wpa2', 'Cafe Sunshine|66|open', 'Office|61|enterprise', 'Neighbour 5G|55|wpa3',
  'Printer-Setup|48|open', 'A-very-long-network-name-2.4GHz|43|wpa2', 'Garden|37|wpa2', 'Upstairs|29|wpa2', 'Guest|22|open', 'Workshop|14|wpa2', 'Bus stop|8|open',
].join(',')

export const presets = {
  connected: 'Verbunden, 13 Netze',
  connectfail: 'Nächster Wechsel scheitert (A)',
  nopassword: 'Hotspot ohne Passwort',
  off: 'Hotspot aus',
  hotspot: 'Im Hotspot',
  failed: 'Verbinden: Passwort falsch',
  notfound: 'Verbinden: nicht gefunden',
  trying: 'Verbinden läuft',
  joined: 'Verbinden geklappt',
  none: 'Kein WLAN',
  locked: 'Mit PIN gesperrt (1234)',
  unmanageable: 'Box ohne WLAN-Funk',
} as const
export type Preset = keyof typeof presets

class Store {
  known = $state<Known[]>([])
  nearby = $state<Nearby[]>([])
  loading = $state(false)
  /** What the box answered to a join: the network to change to and the box's address. */
  moving = $state<{ network: string; address: string } | null>(null)
  /** An imitated change of Wi-Fi while connected: the real box only joins from its hotspot. */
  private change = $state<{ network: string; status: 'trying' | 'failed' | 'joined'; error?: string } | null>(null)
  /** The Wi-Fi the box went back to after a failed change. */
  wentBack = $state('')
  private failNext = ''
  private run = 0
  /** Counts up when a state is set from the switcher, so that the variants start afresh. */
  epoch = $state(0)
  /** States the simulated box can't go back to. */
  private fakeNoPassword = $state(false)
  private fakeUnmanageable = $state(false)

  get wifi() {
    const w = box.state.wifi
    if (!w || this.fakeUnmanageable) return undefined
    if (this.fakeNoPassword) return { ...w, hotspot: { ...w.hotspot, password_set: false } }
    return w
  }
  get manageable() { return !!this.wifi?.manageable }
  get locked() { return pin.status.set && !pin.status.unlocked }
  get inHotspot() { return this.wifi?.connection === 'hotspot' }
  get result() { return this.change ?? this.wifi?.join }
  signal(name: string) { return this.nearby.find((n) => n.name === name) }

  async load() {
    const r = await fetch('api/wifi/known', { cache: 'no-store' })
    if (r.ok) this.known = await r.json()
  }
  async scan() {
    this.loading = true
    const r = await fetch('api/wifi/nearby', { cache: 'no-store' }).catch(() => null)
    if (r?.ok) this.nearby = ((await r.json()) as Nearby[]).sort((a, b) => b.signal - a.signal)
    this.loading = false
  }
  private async send(path: string, body: Record<string, string>): Promise<{ error?: string; body?: any }> {
    try {
      const r = await post(path, body)
      const answer = await r.json().catch(() => ({}))
      return r.ok ? { body: answer } : { error: answer.error ?? 'failed' }
    } catch {
      return { error: 'failed' }
    }
  }
  /** In the hotspot the box joins at once, otherwise it only saves. Returns the reason for a refusal. */
  async use(name: string, password: string): Promise<string | undefined> {
    if (!this.inHotspot) return this.save(name, password)
    const { error, body } = await this.send('api/wifi/join', { name, password })
    if (!error) this.moving = body
    return error
  }
  /** Connects now, from the hotspot (real request) or from another Wi-Fi (imitated). */
  async connect(name: string, password = 'stored-password'): Promise<string | undefined> {
    if (this.inHotspot) return this.use(name, password)
    const run = ++this.run
    const before = this.wifi?.network ?? ''
    const names = this.known.map((k) => k.name)
    const fail = this.failNext
    this.failNext = ''
    this.wentBack = ''
    this.moving = { network: name, address: 'phoniego.local' }
    this.change = { network: name, status: 'trying' }
    await post('dev/wifi', { drop: 'true' })
    await sleep(2500)
    if (run !== this.run) return
    if (!fail) await post('dev/wifi', { known: [name, ...names.filter((n) => n !== name)].join(',') })
    await post('dev/wifi', { drop: 'false' })
    await this.load()
    if (run !== this.run) return
    if (fail) { this.moving = null; this.wentBack = before }
    this.change = fail ? { network: name, status: 'failed', error: fail } : { network: name, status: 'joined' }
  }
  /** Searches again. The simulated box finds one more network each time and other signals. */
  async rescan() {
    this.loading = true
    await sleep(1200)
    const list = this.nearby.map((n) => `${n.name}|${Math.max(5, Math.min(95, n.signal + Math.round(Math.random() * 30 - 15)))}|${n.security}`)
    await post('dev/wifi', { nearby: [...list, `New network ${list.length - 12}|72|wpa2`].join(',') })
    await this.scan()
  }
  async save(name: string, password: string) {
    const { error } = await this.send('api/wifi/save', { name, password })
    await this.load()
    return error
  }
  async forget(name: string) {
    await this.send('api/wifi/forget', { name })
    await this.load()
  }
  async turn(on: boolean) { await this.send('api/wifi/hotspot', { enabled: String(on) }) }
  async hotspotPassword(password: string) {
    const { error } = await this.send('api/wifi/hotspot', { password })
    if (!error) this.fakeNoPassword = false
    return error
  }
  async dismiss() {
    this.moving = null
    this.change = null
    this.wentBack = ''
    await post('api/wifi/join/dismiss')
  }

  /** Puts the simulated box into a state. */
  async preset(p: Preset) {
    await pin.refresh()
    if (pin.status.set) {
      if (!pin.status.unlocked) await pin.unlock('1234')
      await pin.remove()
    }
    // The simulated clock ends an attempt that is still running.
    if (box.state.wifi?.join?.status === 'trying') {
      await post('dev/clock', { advance: '60s' })
      for (let i = 0; i < 30 && box.state.wifi?.join?.status === 'trying'; i++) await sleep(100)
    }
    await this.dismiss()
    this.fakeNoPassword = p === 'nopassword'
    this.fakeUnmanageable = p === 'unmanageable'
    const hotspot = ['hotspot', 'failed', 'notfound', 'trying', 'joined'].includes(p)
    this.run++
    this.failNext = p === 'connectfail' ? 'wrong_password' : ''
    await post('dev/wifi', { join: '', drop: 'false', known: '', nearby: crowd })
    await post('api/wifi/hotspot', { password: 'Green-Tree-77', enabled: 'false' })
    if (hotspot) {
      await post('api/wifi/hotspot', { enabled: 'true' })
      for (let i = 0; i < 20 && box.state.wifi?.connection !== 'hotspot'; i++) await sleep(100)
      const fail = { failed: 'wrong_password', notfound: 'not_found', trying: 'hang' }[p as string]
      if (fail) await post('dev/wifi', { join: fail })
      if (p !== 'hotspot') {
        await this.use(p === 'notfound' ? 'Holiday flat' : 'Home', 'home-password')
        if (!fail) for (let i = 0; i < 30 && box.state.wifi?.connection !== 'connected'; i++) await sleep(100)
        if (fail && fail !== 'hang') {
          for (let i = 0; i < 30 && box.state.wifi?.join?.status !== 'failed'; i++) await sleep(100)
          await post('dev/wifi', { join: '' }) // the next attempt works
        }
      }
    } else {
      if (p !== 'none') await post('dev/wifi', { known: 'Grandma,Home' })
      if (p !== 'off') await post('api/wifi/hotspot', { enabled: 'true' })
      if (p === 'none') {
        await post('api/wifi/hotspot', { enabled: 'false' })
      }
      if (p === 'locked') { await pin.set('1234'); await pin.lock() }
    }
    if (p !== 'locked') { await this.load(); await this.scan() }
    this.epoch++
  }
}
export const store = new Store()

/** Scrolls just far enough to show what was opened, clear of the prototype bar. */
export function reveal(node: HTMLElement) {
  requestAnimationFrame(() => node.scrollIntoView({ block: 'nearest' }))
}

export function reason(code: string): string {
  switch (code) {
    case 'name_required': return t('wifi.refused.name_required')
    case 'name_too_long': return t('wifi.refused.name_too_long')
    case 'password_required': return t('wifi.refused.password_required')
    case 'password_too_short': return t('wifi.refused.password_too_short')
    case 'password_too_long': return t('wifi.refused.password_too_long')
    case 'unsupported_network': return t('wifi.refused.unsupported_network')
    case 'not_in_hotspot': return t('wifi.join.notInHotspot')
    case 'busy': return t('wifi.join.busy')
    default: return t('wifi.refused.failed')
  }
}
export function joinError(kind: string | undefined, network: string): string {
  switch (kind) {
    case 'wrong_password': return t('wifi.join.error.wrong_password', { network })
    case 'not_found': return t('wifi.join.error.not_found', { network })
    case 'no_address': return t('wifi.join.error.no_address', { network })
    default: return t('wifi.join.error.other', { network })
  }
}
