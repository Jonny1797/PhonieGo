// The box's state, pushed by the server, and the requests that change it.

export interface Song {
  file: string
  title: string
  artist: string
  album: string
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
}

const empty: State = {
  playback: 'stop', volume: 0, max_volume: 100, song: null, elapsed: 0, duration: 0, queue: [], song_index: -1,
}

class Box {
  state = $state<State>(empty)
  connected = $state(false)
  /** The elapsed seconds of the song now: counts on between two states. */
  elapsed = $state(0)
  private receivedAt = 0

  constructor() {
    const es = new EventSource('api/events')
    es.addEventListener('state', (e) => {
      this.state = { ...empty, ...JSON.parse((e as MessageEvent).data) }
      this.receivedAt = performance.now()
      this.elapsed = this.state.elapsed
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
}

export const box = new Box()
