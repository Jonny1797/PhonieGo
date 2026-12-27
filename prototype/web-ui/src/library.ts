// Invented German sample music. Titles, people and covers are all made up.
export type CoverArt = { motif: string; c: [string, string, string] }
export type Item = {
  id: string
  kind: 'folder' | 'album' | 'song'
  title: string
  sub: string
  cover: CoverArt | null
  dur: number
  songs: Item[] // everything that plays, subfolders included
  own: Item[] // only the songs directly inside
  folders: Item[] // subfolders
  parent?: Item
}

const pal: Record<string, [string, string, string]> = {
  nacht: ['#1f2a6b', '#ffd95a', '#5d73d9'],
  meer: ['#0f7c8f', '#ffffff', '#ff7a4d'],
  mohn: ['#d8432f', '#ffe3b8', '#7a1420'],
  wiese: ['#2f8f4e', '#fff3a6', '#125a34'],
  sonne: ['#f2a413', '#7a2a12', '#fff0c2'],
  beere: ['#8a2a78', '#ffc3dd', '#f2653a'],
  himmel: ['#4aa3e0', '#ffffff', '#ffcf3f'],
  rost: ['#a34b1f', '#ffd9a0', '#3d1a10'],
  tinte: ['#2b2f3a', '#f25f5c', '#9fd8cb'],
  rosa: ['#ef7f9b', '#fff4e8', '#7d2150'],
}
const art = (motif: string, p: string): CoverArt => ({ motif, c: pal[p] })

let n = 0
const all = new Map<string, Item>()
const albumMap = new Map<string, Item>()

const add = (i: Item) => (all.set(i.id, i), i)

function songs(titles: string[], artist: string, album: string | null, cover: CoverArt | null): Item[] {
  return titles.map((title) => {
    n++
    const s = add({ id: 's' + n, kind: 'song', title, sub: artist, cover, dur: 95 + ((n * 47) % 260), songs: [], own: [], folders: [] })
    s.songs = [s]
    if (album) {
      const key = album + '|' + artist
      let a = albumMap.get(key)
      if (!a) {
        a = add({ id: 'a' + (albumMap.size + 1), kind: 'album', title: album, sub: artist, cover, dur: 0, songs: [], own: [], folders: [] })
        albumMap.set(key, a)
      }
      a.songs.push(s)
      a.own.push(s)
      a.dur += s.dur
    }
    return s
  })
}

function folder(title: string, folders: Item[], own: Item[] = []): Item {
  const flat = [...folders.flatMap((f) => f.songs), ...own]
  const f = add({
    id: 'f' + ++n, kind: 'folder', title, sub: '', own, folders, songs: flat,
    cover: own[0]?.cover ?? folders.find((x) => x.cover)?.cover ?? null,
    dur: flat.reduce((t, s) => t + s.dur, 0),
  })
  f.sub = folders.length ? `${folders.length} Ordner · ${flat.length} Titel` : `${flat.length} Titel`
  for (const c of folders) c.parent = f
  for (const s of own) s.parent = f
  return f
}

const parts = (k: number, word = 'Teil') => Array.from({ length: k }, (_, i) => `${word} ${i + 1}`)
const simple = (title: string, artist: string, cover: CoverArt | null, t: string[]) => folder(title, [], songs(t, artist, title, cover))

const knopf = 'Käpt’n Knopfloch'
const flunker = 'Fuchs & Flunker'
const LONG = 'Käpt’n Knopfloch und die sagenhafte Reise zum allerletzten Leuchtturm hinter dem Nebelmeer (ungekürzte Fassung mit Musik)'

const audiobook = simple('Das Haus am Ende der Milchstraße', 'Gelesen von Henrike Sommerfeld', art('rocket', 'nacht'),
  Array.from({ length: 124 }, (_, i) => `Kapitel ${Math.floor(i / 4) + 1}, Abschnitt ${(i % 4) + 1}`))
const longAlbum = simple(LONG, knopf, art('lighthouse', 'mohn'), [
  'Wie alles mit einem ziemlich nassen Brief in einer noch viel nasseren Flasche begann',
  'Der Nebel, der nach Pfefferminz und alten Socken roch', ...parts(6, 'Kapitel')])
const drache = simple('Der Drache im Briefkasten', 'Das Pusteblumen-Ensemble', art('dragon', 'wiese'),
  ['Post für niemanden', 'Es raucht im Schlitz', 'Frau Ohm ruft die Feuerwehr', 'Ein Name für den Drachen', 'Die Marke mit dem Feuer', 'Luftpost'])
const oma = folder('Aufnahmen von Oma', [], songs(['Aufnahme 2024-11-03', 'Aufnahme 2024-12-24', 'Gutenachtgeschichte Igel', 'Rezept Pfannkuchen'], 'Unbekannt', null, null))
const schlaf = simple('Mond an Bord', 'Lina Halbschlaf', art('moon', 'nacht'),
  ['Leinen los', 'Mond an Bord', 'Das Kissen treibt', 'Flüsterwind', 'Sieben müde Möwen', 'Anker im Bett', 'Leise Wellen'])

export const root: Item[] = [
  folder('Hörspiele', [
    folder(knopf, [
      simple('Folge 1: Der Schatz im Wäschekorb', knopf, art('boat', 'meer'), parts(9, 'Kapitel')),
      simple('Folge 2: Sturm in der Badewanne', knopf, art('whale', 'himmel'), parts(8, 'Kapitel')),
      simple('Folge 3: Die Insel der Socken', knopf, art('mountain', 'sonne'), parts(11, 'Kapitel')),
      longAlbum,
    ]),
    folder(flunker, [
      simple('Der gestohlene Dienstag', flunker, art('fox', 'rost'), parts(7, 'Spur')),
      simple('Wer hat die Kirchturmuhr gegessen?', flunker, art('owl', 'tinte'), parts(7, 'Spur')),
      simple('Pfoten weg vom Kuchen', flunker, art('fox', 'rosa'), parts(6, 'Spur')),
    ]),
    drache,
    simple('Oma Elfriede fliegt zum Mars', 'Das Pusteblumen-Ensemble', art('rocket', 'beere'), parts(8, 'Teil')),
  ]),
  folder('Hörbücher', [
    audiobook,
    simple('Der Wal, der nicht nass werden wollte', 'Gelesen von Jonte Brandt', art('whale', 'meer'), parts(18, 'Kapitel')),
    simple('Eule Ulrikes Nachtschicht', 'Gelesen von Henrike Sommerfeld', art('owl', 'beere'), parts(22, 'Kapitel')),
  ]),
  folder('Kinderlieder', [
    simple('Gummistiefel-Hits', 'Die Pfützenspringer', art('drum', 'himmel'),
      ['Pfützenpolka', 'Regen macht nur nass', 'Links, rechts, platsch', 'Matschkönigin', 'Der Schirm hat ein Loch', 'Sonne hinterm Wolkenrand']),
    simple('Zähneputz-Boogie', 'Die Pfützenspringer', art('drum', 'mohn'), ['Zähneputz-Boogie', 'Schaumbart', 'Zwei Minuten', 'Zahnfee im Stau']),
    simple('Bahnsteig 3', 'Tuten & Blasen', art('train', 'wiese'), ['Bahnsteig 3', 'Der Schaffner tanzt', 'Tunnelgespenst', 'Endstation Eis']),
    simple('Sternenstaub zum Frühstück', 'Milla Morgen', art('star', 'rosa'), ['Aufstehn!', 'Haferflockenlied', 'Sternenstaub', 'Schuhe suchen', 'Bis später']),
  ]),
  folder('Einschlafen', [
    schlaf,
    simple('Regen auf dem Zeltdach', 'Waldgeräusche', art('tree', 'wiese'), ['Leichter Regen', 'Regen mit Wind', 'Fernes Gewitter']),
    simple('Schnecken haben keine Eile', 'Lina Halbschlaf', art('snail', 'beere'), ['Schneckenpost', 'Langsam', 'Noch langsamer', 'Gute Nacht, Haus']),
  ]),
  folder('Für die Großen', [
    simple('Nachtbus nach Norden', 'Kabelbrand', art('train', 'tinte'), ['Haltestelle', 'Nachtbus nach Norden', 'Neonregen', 'Letzte Bank', 'Morgenrot']),
    simple('Hochsommer', 'Die Balkonpflanzen', art('star', 'sonne'), ['Liegestuhl', 'Hochsommer', 'Eis am Kabel', 'Grillenzirpen']),
    simple('Bergfest', 'Trio Almdudel', art('mountain', 'himmel'), ['Aufstieg', 'Brotzeit', 'Gipfelkreuzer', 'Abstieg mit Blasen']),
  ]),
  oma,
]

export const albums = [...albumMap.values()].sort((a, b) => a.title.localeCompare(b.title, 'de'))
export const get = (id: string) => all.get(id)!
export const samples = { audiobook, longAlbum, drache, oma, schlaf, nested: get(audiobook.id), knopf: root[0].folders[0] }

export function search(q: string) {
  const s = q.trim().toLocaleLowerCase('de')
  const hit = (i: Item) => (i.title + ' ' + (i.kind === 'folder' ? '' : i.sub)).toLocaleLowerCase('de').includes(s)
  const v = [...all.values()]
  const pick = (k: Item['kind']) => v.filter((i) => i.kind === k && hit(i))
  const songHits = pick('song')
  return { folders: pick('folder'), albums: pick('album'), songs: songHits.slice(0, 30), moreSongs: Math.max(0, songHits.length - 30) }
}

export const time = (s: number) => {
  s = Math.floor(s)
  const h = Math.floor(s / 3600), m = Math.floor((s % 3600) / 60), r = String(s % 60).padStart(2, '0')
  return h ? `${h}:${String(m).padStart(2, '0')}:${r}` : `${m}:${r}`
}
export const length = (s: number) => {
  const h = Math.floor(s / 3600), m = Math.max(1, Math.round((s % 3600) / 60))
  return h ? `${h} Std. ${m} Min.` : `${m} Min.`
}
