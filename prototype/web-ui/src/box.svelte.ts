// The fake box: stands in for the backend, the reader and the music. State only lives in memory.
import { get, samples, type Item } from './library'

export type Screen = 'player' | 'music' | 'cards' | 'settings'
export type Variant = 'A' | 'B' | 'C' | 'D'
export type Options = { shuffle: boolean; resume: boolean; volume: number | null }
export type Assign = {
  item: Item
  name: string // the card's own name, empty = named after its music
  opts: Options
  step: 'options' | 'waiting' | 'conflict' | 'timeout' | 'done'
  card: null | 'new' | 'known'
  left: number
}

export const variants: Record<Variant, string> = { A: 'Regal', B: 'Liste', C: 'Bühne', D: 'Bühne + Raster' }
// The open question of the assign flow: each variant answers it differently.
const order = { A: 'options-first', B: 'card-first', C: 'together', D: 'together' } as const

export const MAX_VOLUME = 70
export const knownCard = { name: 'Rote Drachenkarte', item: samples.drache, opts: { shuffle: false, resume: true, volume: 35 } as Options }

class Box {
  variant = $state<Variant>('A')
  theme = $state<'auto' | 'light' | 'dark'>('auto')
  screen = $state<Screen>('player')

  // Player
  item = $state.raw<Item | null>(null)
  list = $state.raw<Item[]>([])
  idx = $state(0)
  pos = $state(0)
  playing = $state(false)
  volume = $state(30)
  source = $state<'card' | 'web' | null>(null)
  cardOn = $state(false)
  heldPause = $state(false) // paused because the card was removed (hold mode)

  // Music
  empty = $state(false)
  tab = $state<'folders' | 'albums'>('folders')
  stack = $state<string[]>([])
  q = $state('')

  // Cards
  assign = $state<Assign | null>(null)
  unknown = $state(false) // offer to register
  picking = $state(false) // offer accepted, music still to be chosen
  toast = $state('')

  song = $derived(this.list[this.idx] ?? null)
  cover = $derived(this.song?.cover ?? null)
  open = $derived(this.stack.length ? get(this.stack[this.stack.length - 1]) : null)

  #toastTimer = 0
  say(t: string) {
    this.toast = t
    clearTimeout(this.#toastTimer)
    this.#toastTimer = window.setTimeout(() => (this.toast = ''), 2600)
  }

  tick() {
    if (this.playing && this.song && ++this.pos >= this.song.dur) this.next(true)
    const a = this.assign
    if (a?.step === 'waiting' && --a.left <= 0) a.step = 'timeout'
  }

  play(item: Item, from: Item | null = null, source: 'card' | 'web' = 'web', shuffle = false) {
    this.item = item
    this.list = shuffle ? [...item.songs].sort(() => Math.random() - 0.5) : item.songs
    this.idx = from ? Math.max(0, this.list.indexOf(from)) : 0
    this.pos = 0
    this.playing = true
    this.source = source
    this.heldPause = false
    if (source === 'card') this.cardOn = true
  }
  jump(i: number) { this.idx = i; this.pos = 0; this.playing = true; this.heldPause = false }
  toggle() { if (this.song) { this.playing = !this.playing; this.heldPause = false } }
  next(auto = false) {
    if (this.idx < this.list.length - 1) { this.idx++; this.pos = 0 }
    else if (auto) { this.playing = false; this.pos = 0; this.idx = 0 }
  }
  prev() { if (this.pos <= 3 && this.idx > 0) this.idx--; this.pos = 0 }

  // ---- the reader
  placeCard(kind: 'new' | 'known') {
    const a = this.assign
    if (a?.step === 'waiting') {
      a.card = kind
      if (kind === 'known') a.step = 'conflict'
      else this.accepted()
    } else if (a) this.say('Prototyp: gerade wird auf keine Karte gewartet')
    else if (kind === 'new') this.unknown = true
    else if (this.source === 'card' && this.item === knownCard.item) { this.playing = true; this.heldPause = false; this.cardOn = true }
    else { this.play(knownCard.item, null, 'card'); this.volume = knownCard.opts.volume! }
  }
  removeCard() {
    this.cardOn = false
    if (this.source === 'card' && this.playing) { this.playing = false; this.heldPause = true }
  }

  // ---- assign to card
  startAssign(item: Item) {
    const has = this.picking
    this.picking = false
    const step = order[this.variant] === 'options-first' ? 'options' : !has ? 'waiting' : order[this.variant] === 'together' ? 'done' : 'options'
    this.assign = { item, name: '', opts: { shuffle: false, resume: true, volume: null }, step, card: has ? 'new' : null, left: 60 }
  }
  confirmOptions() {
    const a = this.assign!
    if (a.card) a.step = 'done'
    else this.wait()
  }
  wait() { const a = this.assign!; a.step = 'waiting'; a.card = null; a.left = 60 }
  accepted() { this.assign!.step = order[this.variant] === 'card-first' ? 'options' : 'done' }
  cancelAssign() { this.assign = null }
  register() { this.unknown = false; this.picking = true; this.screen = 'music' }

  setVariant(v: Variant) {
    this.variant = v
    if (this.assign) this.startAssign(this.assign.item) // same music, this variant's order of steps
  }
}
export const box = new Box()

// ---- scenes: jump straight to a state
const reset = () => {
  Object.assign(box, { empty: false, tab: 'folders', stack: [], q: '', assign: null, unknown: false, picking: false, toast: '', volume: 30 })
}
const playAt = (item: Item, idx: number, pos: number, source: 'card' | 'web') => {
  box.play(item, item.songs[idx], source)
  box.pos = pos
  box.cardOn = source === 'card'
}
const assignTo = (step: Assign['step']) => {
  box.screen = 'music'
  box.stack = [samples.schlaf.parent!.id, samples.schlaf.id]
  box.startAssign(samples.schlaf)
  if (step === 'options') return
  if (box.assign!.step === 'options') box.confirmOptions()
  if (step === 'conflict') box.placeCard('known')
  if (step === 'timeout') { box.assign!.left = 0; box.assign!.step = 'timeout' }
  if (step === 'done') { box.placeCard('new'); if (box.assign!.step === 'options') box.confirmOptions() }
}

export const scenes: { group: string; id: string; name: string; run: () => void }[] = [
  { group: 'Player', id: 'card', name: 'Karte spielt', run: () => { box.screen = 'player'; playAt(samples.schlaf, 1, 74, 'card') } },
  { group: 'Player', id: 'web', name: 'Hier gestartet', run: () => { box.screen = 'player'; playAt(samples.drache, 2, 31, 'web') } },
  { group: 'Player', id: 'removed', name: 'Karte weggenommen', run: () => { box.screen = 'player'; playAt(samples.schlaf, 1, 74, 'card'); box.removeCard() } },
  { group: 'Player', id: 'nothing', name: 'Nichts läuft', run: () => { box.screen = 'player'; Object.assign(box, { item: null, list: [], idx: 0, pos: 0, playing: false, source: null, cardOn: false, heldPause: false }) } },
  { group: 'Player', id: 'nocover', name: 'Ohne Cover', run: () => { box.screen = 'player'; playAt(samples.oma, 2, 12, 'web') } },
  { group: 'Player', id: 'long', name: 'Lange Titel', run: () => { box.screen = 'player'; playAt(samples.longAlbum, 0, 40, 'card') } },
  { group: 'Player', id: 'audiobook', name: '124 Titel', run: () => { box.screen = 'player'; playAt(samples.audiobook, 57, 88, 'card') } },
  { group: 'Musik', id: 'music', name: 'Ordner', run: () => { box.screen = 'music' } },
  { group: 'Musik', id: 'nested', name: 'Unterordner', run: () => { box.screen = 'music'; box.stack = [samples.knopf.parent!.id, samples.knopf.id] } },
  { group: 'Musik', id: 'detail', name: 'Ordner mit Titeln', run: () => { box.screen = 'music'; box.stack = [samples.schlaf.parent!.id, samples.schlaf.id] } },
  { group: 'Musik', id: 'albums', name: 'Alben', run: () => { box.screen = 'music'; box.tab = 'albums' } },
  { group: 'Musik', id: 'search', name: 'Suche', run: () => { box.screen = 'music'; box.q = 'mond' } },
  { group: 'Musik', id: 'noresults', name: 'Keine Treffer', run: () => { box.screen = 'music'; box.q = 'Dinosaurier' } },
  { group: 'Musik', id: 'empty', name: 'Leere Box', run: () => { box.screen = 'music'; scenes.find((s) => s.id === 'nothing')!.run(); box.screen = 'music'; box.empty = true } },
  { group: 'Karte zuweisen', id: 'assign', name: 'Start', run: () => assignTo('options') },
  { group: 'Karte zuweisen', id: 'conflict', name: 'Schon registriert', run: () => assignTo('conflict') },
  { group: 'Karte zuweisen', id: 'timeout', name: 'Zeit abgelaufen', run: () => assignTo('timeout') },
  { group: 'Karte zuweisen', id: 'done', name: 'Fertig', run: () => assignTo('done') },
  { group: 'Karte zuweisen', id: 'unknown', name: 'Unbekannte Karte', run: () => { box.screen = 'player'; playAt(samples.drache, 2, 31, 'web'); box.unknown = true } },
]
export function runScene(id: string) {
  const s = scenes.find((x) => x.id === id)
  if (!s) return
  reset()
  if (!box.song) playAt(samples.schlaf, 1, 74, 'card')
  s.run()
}

export const optionText = (o: Options, single = false) =>
  [single ? '' : o.shuffle ? 'Zufällig' : 'Der Reihe nach', o.resume ? 'macht weiter' : 'von vorn', o.volume == null ? 'Lautstärke bleibt' : `Lautstärke ${o.volume}`].filter(Boolean).join(', ')
