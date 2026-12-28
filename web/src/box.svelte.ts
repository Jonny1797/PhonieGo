// The box's state, pushed by the server, and the requests that change it.

import { accentsOf, purple, type Accents } from './colour'

export interface Song {
  file: string
  title: string
  artist: string
  album: string
  album_artist?: string
  duration: number
}

export interface State {
  playback: 'play' | 'pause' | 'stop'
  volume: number
  max_volume: number
  song: { file: string; title?: string } | null
  elapsed: number
  duration: number
  queue: Song[]
  song_index: number
  scanning: boolean
  cards_version: number
  /** The last placed card that isn't registered: the offer to register it. */
  unknown_card: string
  /** Set while a card is being assigned from the music screen. */
  assign: { status: 'waiting' | 'confirm' | 'done'; card?: string; current?: { title: string; music?: { type: string; path?: string; album?: string } } } | null
}

const empty: State = {
  playback: 'stop', volume: 0, max_volume: 100, song: null, elapsed: 0, duration: 0, queue: [], song_index: -1, scanning: false, cards_version: 0, unknown_card: '', assign: null,
}

class Box {
  state = $state<State>(empty)
  connected = $state(false)
  /** A card the user accepted to register: the Cards screen opens its form. */
  registering = $state<string | null>(null)
  /** The elapsed seconds of the song now: counts on between two states. */
  elapsed = $state(0)
  private receivedAt = 0
  /** The cover of the current song as an object URL, or null if it has none. */
  cover = $state<string | null>(null)
  /** The colours of the player, from the cover. */
  accents = $state<Accents>(purple)
  private coverOf: string | null = null

  constructor() {
    const es = new EventSource('api/events')
    es.addEventListener('state', (e) => {
      this.state = { ...empty, ...JSON.parse((e as MessageEvent).data) }
      this.receivedAt = performance.now()
      this.elapsed = this.state.elapsed
      this.loadCover(this.state.song?.file ?? null)
    })
    // The browser reconnects by itself and then gets the full state again.
    es.onopen = () => (this.connected = true)
    es.onerror = () => (this.connected = false)
    setInterval(() => {
      if (this.state.playback === 'play') {
        const now = this.state.elapsed + (performance.now() - this.receivedAt) / 1000
        this.elapsed = this.state.duration ? Math.min(now, this.state.duration) : now
      }
    }, 250)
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
  playSong = (index: number) => this.post('api/play-song', { index })
  dismissUnknown = () => this.post('api/unknown/dismiss', {})
  /** Plays a folder or album (and from a song of it) of the music screen. */
  play = (params: Record<string, string>) => this.post('api/play', params)
}

export const box = new Box()
