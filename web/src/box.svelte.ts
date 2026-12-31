// The box's state, pushed by the server, and the requests that change it.

import { useLanguage } from './i18n'
import { accentsOf, purple, type Accents } from './colour'

export interface Song {
  file: string
  title: string
  artist: string
  album: string
  album_artist?: string
  duration: number
}

/** A running or finished update or going back. */
export interface UpdateRun {
  operation: 'update' | 'rollback'
  from?: string
  /** The version to switch to, once known. */
  to?: string
  /** Empty when the run has ended, or has only just started. */
  phase?: '' | 'downloading' | 'installing' | 'restarting' | 'going_back'
  result?: 'updated' | 'already_running' | 'rolled_back' | 'no_connection' | 'damaged_download' | 'start_failed' | 'failed'
}

export interface State {
  playback: 'play' | 'pause' | 'stop'
  volume: number
  max_volume: number
  muted: boolean
  shuffled: boolean
  repeat: 'off' | 'all' | 'one'
  /** The running sleep timer: seconds left as of this state. */
  sleep_timer: { left: number } | null
  song: { file: string; title?: string } | null
  elapsed: number
  duration: number
  queue: Song[]
  song_index: number
  scanning: boolean
  card_mode: 'hold' | 'tap'
  startup_volume: number
  startup_sound: boolean
  idle_shutdown_minutes: number
  /** "de", "en" or empty for the browser's language. */
  language: string
  /** Why the settings file wasn't used, if so. */
  settings_error?: string
  /** Unknown fields and commands of the settings file that were ignored. Not an error: saving works. */
  settings_ignored?: {
    fields?: { button?: string; combination?: string; name: string }[]
    commands?: { button?: string; combination?: string; press: 'short' | 'long'; command: string }[]
  }
  pin_set?: boolean
  cards_version: number
  /** The box's software: the running version and the one to go back to. */
  update: { available: boolean; version: string; previous: string; operation: UpdateRun | null; result: UpdateRun | null }
  /** The Wi-Fi radio: never has a password. Missing from versions before it existed. */
  wifi?: { manageable: boolean; connection: 'connected' | 'hotspot' | 'none'; network: string; hotspot: { available: boolean; enabled: boolean; password_set: boolean }; join?: { network: string; status: 'trying' | 'failed' | 'joined'; error?: string } }
  /** The last placed card that isn't registered: the offer to register it. */
  unknown_card: string
  /** Set while a card is being assigned from the music screen. */
  assign: { status: 'waiting' | 'confirm' | 'done'; card?: string; current?: { title: string; music?: { type: string; path?: string; album?: string } } } | null
  /** Set while placed cards only show their assignment. */
  checking: { card?: string; info?: { id: string; title: string; name?: string; broken: boolean; music?: { type: string; path?: string; album?: string }; shuffle?: boolean; from_beginning?: boolean; volume?: number; commands?: string[] } } | null
}

const empty: State = {
  playback: 'stop', volume: 0, muted: false, shuffled: false, repeat: 'off', sleep_timer: null, max_volume: 100, song: null, elapsed: 0, duration: 0, queue: [], song_index: -1, scanning: false, card_mode: 'hold', startup_volume: 0, startup_sound: true, idle_shutdown_minutes: 30, language: '', cards_version: 0, unknown_card: '', assign: null, checking: null,
  update: { available: false, version: '', previous: '', operation: null, result: null },
}

class Box {
  state = $state<State>(empty)
  connected = $state(false)
  /** A card the user accepted to register: the Cards screen opens its form. */
  registering = $state<string | null>(null)
  /** The elapsed seconds of the song now: counts on between two states. */
  elapsed = $state(0)
  /** The seconds the sleep timer has left now, or null without a timer. */
  sleepLeft = $state<number | null>(null)
  private receivedAt = 0
  /** The version of the box that this page came from. */
  private version = ''
  /** The reload that waits until a version from before updating has kept running. */
  private settling: ReturnType<typeof setTimeout> | undefined
  /** The cover of the current song as an object URL, or null if it has none. */
  cover = $state<string | null>(null)
  /** The colours of the player, from the cover. */
  accents = $state<Accents>(purple)
  private coverOf: string | null = null

  constructor() {
    const es = new EventSource('api/events')
    es.addEventListener('state', (e) => {
      // A version from before updating sends no `update`: the last one stays.
      const sent = JSON.parse((e as MessageEvent).data)
      this.state = { ...empty, update: this.state.update, ...sent }
      this.receivedAt = performance.now()
      this.reloadAfterUpdate(!sent.update)
      this.elapsed = this.state.elapsed
      this.sleepLeft = this.state.sleep_timer?.left ?? null
      useLanguage(this.state.language)
      this.loadCover(this.state.song?.file ?? null)
    })
    // The browser reconnects by itself and then gets the full state again.
    es.onopen = () => (this.connected = true)
    es.onerror = () => {
      this.connected = false
      this.stopSettling()
    }
    setInterval(() => {
      if (this.state.sleep_timer) this.sleepLeft = Math.max(0, this.state.sleep_timer.left - (performance.now() - this.receivedAt) / 1000)
      if (this.state.playback === 'play') {
        const now = this.state.elapsed + (performance.now() - this.receivedAt) / 1000
        this.elapsed = this.state.duration ? Math.min(now, this.state.duration) : now
      }
    }, 250)
  }

  /**
   * Loads the page of the new version after an update or going back. It waits
   * for the end of the run: a version that stops again would leave the browser
   * with its own error page, which never reconnects. A version from before
   * updating can't say when the run ends, so it has to stay connected for
   * longer than the updater checks it (5 s).
   */
  private reloadAfterUpdate(older: boolean) {
    if (older) {
      // Without a version of its own, this page is the older one already.
      if (this.version) this.settling ??= setTimeout(() => location.reload(), 10_000)
      return
    }
    this.stopSettling()
    const { version, operation } = this.state.update
    this.version ||= version
    if (version !== this.version && !operation) location.reload()
  }

  private stopSettling() {
    clearTimeout(this.settling)
    this.settling = undefined
  }

  /**
   * Loads the cover when the song changes. The browser asks the box again
   * each time (a picture that didn't change comes back as "not modified"),
   * and a late answer for an earlier song is dropped.
   */
  private async loadCover(file: string | null) {
    if (file === this.coverOf) return
    this.coverOf = file
    if (!file) return this.setCover(null, null)
    try {
      const r = await fetch('api/cover?file=' + encodeURIComponent(file))
      if (file !== this.coverOf) return
      if (!r.ok) return this.setCover(null, null)
      const blob = await r.blob()
      const bitmap = await createImageBitmap(blob)
      const canvas = document.createElement('canvas')
      canvas.width = canvas.height = 32
      const ctx = canvas.getContext('2d', { willReadFrequently: true })!
      ctx.drawImage(bitmap, 0, 0, 32, 32)
      const accents = accentsOf(ctx.getImageData(0, 0, 32, 32).data)
      if (file === this.coverOf) this.setCover(URL.createObjectURL(blob), accents)
    } catch {
      if (file === this.coverOf) this.setCover(null, null)
    }
  }

  private setCover(url: string | null, accents: Accents | null) {
    if (this.cover) URL.revokeObjectURL(this.cover)
    this.cover = url
    this.accents = accents ?? purple
  }

  /** The current song's title, or its file name without folder and extension. */
  title(s: State['song'], queue: Song[] = [], index = -1): string {
    if (!s) return ''
    return queue[index]?.title || s.title || s.file.split('/').pop()!.replace(/\.[^.]+$/, '')
  }

  private async post(path: string, params: Record<string, string | number>) {
    const body = new URLSearchParams(Object.entries(params).map(([k, v]) => [k, String(v)]))
    await fetch(path, { method: 'POST', body })
  }

  command = (name: string) => this.post('api/command', { name })
  seek = (seconds: number) => {
    this.elapsed = seconds
    return this.post('api/seek', { value: seconds })
  }
  setVolume = (value: number) => this.post('api/volume', { value })
  setMuted = (on: boolean) => this.post('api/mute', { value: String(on) })
  setShuffle = (on: boolean) => this.post('api/shuffle', { value: String(on) })
  setRepeat = (mode: 'off' | 'all' | 'one') => this.post('api/repeat', { value: mode })
  startSleepTimer = (minutes: number) => this.post('api/sleep-timer', { minutes })
  cancelSleepTimer = () => this.post('api/sleep-timer/cancel', {})
  playSong = (index: number) => this.post('api/play-song', { index })
  /** Saves settings (only the given ones change); returns whether the box accepted them. */
  saveSettings = async (params: Record<string, string | number | boolean>) => {
    const body = new URLSearchParams(Object.entries(params).map(([k, v]) => [k, String(v)]))
    try {
      return (await fetch('api/settings', { method: 'POST', body })).ok
    } catch {
      return false
    }
  }
  dismissUnknown = () => this.post('api/unknown/dismiss', {})
  dismissUpdate = () => this.post('api/update/dismiss', {})
  /** Plays a folder or album (and from a song of it) of the music screen. */
  play = (params: Record<string, string>) => this.post('api/play', params)
}

export const box = new Box()
