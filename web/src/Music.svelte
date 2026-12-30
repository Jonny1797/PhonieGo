<script lang="ts" module>
  export interface ChosenMusic { type: 'folder' | 'album' | 'song'; path?: string; album?: string; album_artist?: string }
</script>

<script lang="ts">
  import { box, type Song } from './box.svelte'
  import { t } from './i18n'
  import Icon from './Icon.svelte'
  import Tile from './Tile.svelte'
  import Upload from './Upload.svelte'
  import Delete from './Delete.svelte'
  import Assign from './Assign.svelte'

  // With `choosing`, the screen picks music for a card instead of playing it:
  // no upload, rescan, delete or assign, and "Choose" replaces playing.
  let { choosing = false, onchoose, oncancel }: {
    choosing?: boolean; onchoose?: (m: ChosenMusic) => void; oncancel?: () => void
  } = $props()

  interface Folder { path: string; name: string; file: string }
  interface Album { album: string; album_artist: string; songs: number; file: string }
  interface Search { folders: Folder[]; albums: Album[]; songs: Song[] }

  // Where the screen is: a folder (or the top), the songs of an album, or the search results.
  type Place = { kind: 'folder'; path: string } | { kind: 'album'; album: Album }
  let tab = $state<'folders' | 'albums'>('folders')
  let place = $state<Place>({ kind: 'folder', path: '' })
  // The place asked for last: it becomes the place once it has loaded.
  let going: Place = { kind: 'folder', path: '' }
  let folders = $state<Folder[]>([])
  let songs = $state<Song[]>([])
  let albums = $state<Album[]>([])
  let query = $state('')
  let found = $state<Search | null>(null)
  let failed = $state(false)
  let uploading = $state(false)
  // What the open question asks to delete.
  let deleting = $state<{ target: Record<string, string>; name: string } | null>(null)
  // What is being assigned to a card.
  let assigning = $state<{ target: Record<string, string>; name: string } | null>(null)
  let rescanning = $state(false)
  const scanning = $derived(rescanning || box.state.scanning)

  async function rescan() {
    rescanning = true
    try { await fetch('api/rescan', { method: 'POST' }) } finally { rescanning = false }
    await refresh()
  }
  const refresh = async () => {
    await show(going)
    await showAlbums()
    if (found) onInput()
  }
  // After deleting, the screen goes up to the nearest folder that still exists.
  async function deleted() {
    deleting = null
    if (place.kind === 'folder' && place.path) {
      const r = await fetch('api/library/browse?folder=' + encodeURIComponent(place.path))
      const left = r.ok ? await r.json() : { folders: [], songs: [] }
      if (!left.folders.length && !left.songs.length) place = { kind: 'folder', path: parent(place.path) }
      going = place
    } else if (place.kind === 'album') {
      place = going = { kind: 'folder', path: '' }
    }
    await refresh()
  }

  async function load<T>(url: string): Promise<T | null> {
    try {
      const r = await fetch(url)
      if (!r.ok) throw new Error(r.statusText)
      failed = false
      return await r.json()
    } catch {
      failed = true
      return null
    }
  }

  // Each load carries a number so that a late answer for an earlier place is dropped.
  let seq = 0
  async function show(p: Place) {
    const mine = ++seq
    going = p
    if (p.kind === 'folder') {
      const r = await load<{ folders: Folder[]; songs: Song[] }>('api/library/browse?folder=' + encodeURIComponent(p.path))
      if (r && mine === seq) { place = p; folders = r.folders; songs = r.songs }
    } else {
      const q = new URLSearchParams({ album: p.album.album, album_artist: p.album.album_artist })
      const r = await load<Song[]>('api/library/songs?' + q)
      if (r && mine === seq) { place = p; folders = []; songs = r }
    }
  }
  async function showAlbums() {
    const r = await load<Album[]>('api/library/albums')
    if (r) albums = r
  }
  $effect(() => { show({ kind: 'folder', path: '' }); showAlbums() })

  // Searching waits until typing pauses, and drops answers for earlier words.
  let timer: ReturnType<typeof setTimeout>
  let searchSeq = 0
  function onInput() {
    clearTimeout(timer)
    const q = query.trim()
    if (!q) { found = null; searchSeq++; return }
    timer = setTimeout(async () => {
      const mine = ++searchSeq
      const r = await load<Search>('api/library/search?q=' + encodeURIComponent(q))
      if (r && mine === searchSeq) found = r
    }, 250)
  }

  const parent = (path: string) => path.split('/').slice(0, -1).join('/')
  const nameOf = (path: string) => path.split('/').pop() ?? ''
  const folderOfFile = (file: string) => parent(file)

  // Playing, or choosing in the card form: the same parameters name the music.
  async function play(params: Record<string, string>) {
    if (!choosing) return box.play(params)
    if (params.album !== undefined) onchoose?.({ type: 'album', album: params.album, album_artist: params.album_artist })
    else onchoose?.({ type: 'folder', path: params.folder })
  }
  // A song in a folder or album is chosen by itself, not played from.
  const pickSong = (s: Song) => onchoose?.({ type: 'song', path: s.file })
  const playPlace = () =>
    place.kind === 'folder' ? play({ folder: place.path }) : play({ album: place.album.album, album_artist: place.album.album_artist })
  // A song plays its folder or album from itself on.
  const playFrom = (s: Song) =>
    choosing ? pickSong(s) : place.kind === 'folder' ? play({ folder: place.path, song: s.file }) : play({ album: place.album.album, album_artist: place.album.album_artist, song: s.file })
  const playFoundSong = (s: Song) => (choosing ? pickSong(s) : box.play({ folder: folderOfFile(s.file), song: s.file }))
  const playAlbum = (a: Album) => play({ album: a.album, album_artist: a.album_artist })

  const heading = $derived(place.kind === 'album' ? place.album.album : place.path ? nameOf(place.path) : '')
  const subtitle = (s: Song) => s.artist || s.album
  const label = (s: Song) => s.title || s.file.split('/').pop()!.replace(/\.[^.]+$/, '')
</script>

<div class="music">
  {#if uploading && !choosing}
    <Upload folder={place.kind === 'folder' ? place.path : ''}
      ondone={() => { show({ kind: 'folder', path: place.kind === 'folder' ? place.path : '' }); showAlbums() }}
      onclose={() => (uploading = false)} />
  {:else if assigning && !choosing}
    <Assign target={assigning.target} title={assigning.name} onclose={() => (assigning = null)} />
  {:else}
  {#if choosing}
    <div class="choosebar"><strong class="cut">{t('music.choosing')}</strong><button type="button" class="btn" onclick={oncancel}>{t('delete.cancel')}</button></div>
  {/if}
  {#if deleting && !choosing}
    <Delete target={deleting.target} name={deleting.name} ondone={deleted} onclose={() => (deleting = null)} />
  {/if}
  <div class="search">
    <input type="search" bind:value={query} oninput={onInput} placeholder={t('music.search')} aria-label={t('music.search')} />
    {#if !choosing}
      <button class="add" onclick={() => (uploading = true)}>{t('upload.open')}</button>
      <button class="add" onclick={rescan} disabled={scanning}>{t('music.rescan')}</button>
    {/if}
  </div>
  {#if scanning}
    <progress aria-label={t('music.rescanning')}></progress>
    <p role="status">{t('music.rescanning')}</p>
  {/if}

  {#if failed}<p class="placeholder" role="alert">{t('music.failed')}</p>{/if}

  {#if found}
    <section aria-label={t('music.results')}>
      {#if !found.folders.length && !found.albums.length && !found.songs.length}
        <p class="placeholder">{t('music.nothingFound')}</p>
      {/if}
      {#if found.folders.length}
        <h2>{t('music.folders')}</h2>
        <ul class="grid">
          {#each found.folders as f (f.path)}
            <li><Tile choose={choosing} file={f.file} title={f.name} sub={f.path} playLabel={t(choosing ? 'music.chooseFolder' : 'music.playFolder', { name: f.name })}
              onopen={() => { query = ''; found = null; tab = 'folders'; show({ kind: 'folder', path: f.path }) }}
              onplay={() => play({ folder: f.path })} /></li>
          {/each}
        </ul>
      {/if}
      {#if found.albums.length}
        <h2>{t('music.albums')}</h2>
        <ul class="grid">
          {#each found.albums as a (a.album + '\u0000' + a.album_artist)}
            <li><Tile choose={choosing} file={a.file} title={a.album} sub={a.album_artist} playLabel={t(choosing ? 'music.chooseAlbum' : 'music.playAlbum', { name: a.album })}
              onopen={() => { query = ''; found = null; tab = 'albums'; show({ kind: 'album', album: a }) }}
              onplay={() => playAlbum(a)} /></li>
          {/each}
        </ul>
      {/if}
      {#if found.songs.length}
        <h2>{t('music.songs')}</h2>
        <ul class="songlist">
          {#each found.songs as s (s.file)}
            <li><button type="button" onclick={() => playFoundSong(s)}>
              <span class="cut">{label(s)}</span><small class="cut">{subtitle(s) || folderOfFile(s.file)}</small>
            </button></li>
          {/each}
        </ul>
      {/if}
    </section>
  {:else}
    <div class="seg" role="tablist">
      <button type="button" role="tab" aria-selected={tab === 'folders'} onclick={() => { tab = 'folders'; show({ kind: 'folder', path: '' }) }}>{t('music.folders')}</button>
      <button type="button" role="tab" aria-selected={tab === 'albums'} onclick={() => { tab = 'albums'; showAlbums() }}>{t('music.albums')}</button>
    </div>

    {#if tab === 'albums' && place.kind !== 'album'}
      <ul class="grid">
        {#each albums as a (a.album + '\u0000' + a.album_artist)}
          <li><Tile choose={choosing} file={a.file} title={a.album} sub={a.album_artist} playLabel={t(choosing ? 'music.chooseAlbum' : 'music.playAlbum', { name: a.album })}
            onopen={() => show({ kind: 'album', album: a })} onplay={() => playAlbum(a)} /></li>
        {:else}
          <p class="placeholder">{t('music.empty')}</p>
        {/each}
      </ul>
    {:else}
      {#if heading}
        <div class="here">
          <button type="button" class="back" aria-label={t('music.back')}
            onclick={() => show(place.kind === 'album' ? { kind: 'folder', path: '' } : { kind: 'folder', path: parent(place.path) })}>
            <Icon name="back" />
          </button>
          <h2 class="cut">{heading}</h2>
          {#if choosing}
            <button type="button" class="playall" onclick={playPlace}>{t('music.choose')}</button>
          {:else}
          <button class="playall" onclick={playPlace}><Icon name="play" size={18} />{t('music.playAll')}</button>
          <button class="btn" aria-label={t('music.assignName', { name: heading })}
            onclick={() => (assigning = { target: place.kind === 'folder' ? { folder: place.path } : { album: place.album.album, album_artist: place.album.album_artist }, name: heading })}>{t('music.assign')}</button>
          <button class="btn danger" aria-label={t('music.deleteName', { name: heading })}
            onclick={() => (deleting = { target: place.kind === 'folder' ? { folder: place.path } : { album: place.album.album, album_artist: place.album.album_artist }, name: heading })}>{t('music.delete')}</button>
          {/if}
        </div>
      {/if}
      {#if folders.length}
        <ul class="grid">
          {#each folders as f (f.path)}
            <li><Tile choose={choosing} file={f.file} title={f.name} sub="" playLabel={t(choosing ? 'music.chooseFolder' : 'music.playFolder', { name: f.name })}
              onopen={() => show({ kind: 'folder', path: f.path })} onplay={() => play({ folder: f.path })} /></li>
          {/each}
        </ul>
      {/if}
      {#if songs.length}
        <ul class="songlist">
          {#each songs as s (s.file)}
            <li class="row"><button type="button" onclick={() => playFrom(s)}>
              <span class="cut">{label(s)}</span>{#if subtitle(s)}<small class="cut">{subtitle(s)}</small>{/if}
            </button>
            {#if !choosing}
            <button class="del" aria-label={t('music.assignName', { name: label(s) })}
              onclick={() => (assigning = { target: { song: s.file }, name: label(s) })}>{t('music.assign')}</button>
            <button class="del" aria-label={t('music.deleteName', { name: label(s) })}
              onclick={() => (deleting = { target: { song: s.file }, name: label(s) })}>{t('music.delete')}</button>
            {/if}</li>
          {/each}
        </ul>
      {/if}
      {#if !folders.length && !songs.length && !failed}
        <p class="placeholder">{t('music.empty')}</p>
      {/if}
    {/if}
  {/if}
  {/if}
</div>
