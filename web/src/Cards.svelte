<script lang="ts">
  import { box } from './box.svelte'
  import { t } from './i18n'
  import Icon from './Icon.svelte'

  interface Music { type: 'folder' | 'album' | 'song'; path?: string; album?: string; album_artist?: string }
  interface Card {
    id: string; name?: string; title: string; file?: string; broken: boolean; music?: Music
    shuffle?: boolean; from_beginning?: boolean; volume?: number; commands?: string[]
  }
  interface Hit { music: Music; title: string; sub: string; file: string }

  const commandNames = ['play_pause', 'next', 'previous', 'volume_up', 'volume_down', 'shutdown'] as const
  const maxName = 60

  let cards = $state<Card[]>([])
  let failed = $state(false)
  // The card in the form, and what the form holds.
  let editing = $state<Card | null>(null)
  // True while the form registers a card the box doesn't know yet.
  let isNew = $state(false)
  let name = $state('')
  let music = $state<Music | null>(null)
  let shuffle = $state(false)
  let fromBeginning = $state(false)
  let volume = $state<number | null>(null)
  let commands = $state<string[]>([])
  let choosing = $state(false)
  let error = $state('')
  let removing = $state(false)
  let busy = $state(false)

  // Every open page loads again when the box says that cards changed.
  $effect(() => {
    box.state.cards_version
    load()
  })

  async function load() {
    try {
      const r = await fetch('api/cards')
      if (!r.ok) throw new Error(r.statusText)
      cards = await r.json()
      failed = false
      // A card that was removed elsewhere closes its form.
      if (editing && !isNew && !cards.some((c) => c.id === editing!.id)) editing = null
    } catch {
      failed = true
    }
  }

  // An accepted offer opens the form for that card. A form that is open
  // already isn't touched by further unknown cards, only by accepting.
  $effect(() => {
    const id = box.registering
    if (!id) return
    box.registering = null
    edit({ id, title: id, broken: false })
    isNew = true
  })

  function edit(c: Card) {
    editing = c
    isNew = false
    name = c.name ?? ''
    music = c.music ?? null
    shuffle = !!c.shuffle
    fromBeginning = !!c.from_beginning
    volume = c.volume ?? null
    commands = [...(c.commands ?? [])]
    choosing = removing = false
    error = ''
  }

  const musicName = (m: Music) => (m.type === 'album' ? m.album! : m.path!.split('/').pop()!)
  const hasShutdown = $derived(commands.includes('shutdown'))

  function toggle(cmd: string) {
    commands = commands.includes(cmd) ? commands.filter((c) => c !== cmd) : [...commands, cmd]
  }

  async function save() {
    if (!editing) return
    busy = true
    error = ''
    const body = new URLSearchParams({ id: editing.id, name: name.trim() })
    if (music?.type === 'album') { body.set('album', music.album!); body.set('album_artist', music.album_artist ?? '') }
    else if (music) body.set(music.type, music.path!)
    if (shuffle) body.set('shuffle', 'true')
    if (fromBeginning) body.set('from_beginning', 'true')
    if (volume !== null) body.set('volume', String(volume))
    for (const c of commands) body.append('commands', c)
    try {
      const r = await fetch('api/cards/' + (isNew ? 'register' : 'save'), { method: 'POST', body })
      if (!r.ok) throw new Error(r.statusText)
      editing = null
      isNew = false
      await load()
    } catch {
      error = t('cards.failed')
    } finally {
      busy = false
    }
  }

  async function remove() {
    if (!editing) return
    busy = true
    try {
      const r = await fetch('api/cards/remove', { method: 'POST', body: new URLSearchParams({ id: editing.id }) })
      if (!r.ok && r.status !== 404) throw new Error(r.statusText)
      editing = null
      removing = false
      await load()
    } catch {
      error = t('cards.failed')
    } finally {
      busy = false
    }
  }

  // Choosing music: search, or everything when the box is empty.
  let query = $state('')
  let hits = $state<{ folders: Hit[]; albums: Hit[]; songs: Hit[] }>({ folders: [], albums: [], songs: [] })
  let seq = 0
  $effect(() => {
    if (!choosing) return
    const q = query.trim()
    const mine = ++seq
    const timer = setTimeout(async () => {
      try {
        const r = await fetch('api/library/search?q=' + encodeURIComponent(q))
        const v = await r.json()
        if (mine !== seq) return
        hits = {
          folders: v.folders.map((f: any) => ({ music: { type: 'folder', path: f.path }, title: f.name, sub: f.path, file: f.file })),
          albums: v.albums.map((a: any) => ({ music: { type: 'album', album: a.album, album_artist: a.album_artist }, title: a.album, sub: a.album_artist, file: a.file })),
          songs: v.songs.map((s: any) => ({ music: { type: 'song', path: s.file }, title: s.title || s.file.split('/').pop(), sub: s.artist, file: s.file })),
        }
      } catch {
        error = t('cards.failed')
      }
    }, 200)
    return () => clearTimeout(timer)
  })
  const pick = (h: Hit) => { music = h.music; choosing = false; query = '' }
</script>

<div class="cards">
  {#if failed}<p class="placeholder" role="alert">{t('cards.loadFailed')}</p>{/if}

  {#if editing}
    <form class="form" onsubmit={(e) => { e.preventDefault(); save() }} aria-label={isNew ? t('cards.new') : t('cards.edit')}>
      <h2 class="cut">{isNew ? t('cards.new') : editing.title}</h2>
      <small class="id">{t('cards.id', { id: editing.id })}</small>
      <label class="field">{t('cards.name')}
        <input bind:value={name} maxlength={maxName} placeholder={music ? musicName(music) : ''} />
        <small>{name.length} / {maxName}</small>
      </label>

      <div class="field">{t('cards.music')}
        {#if choosing}
          <input type="search" bind:value={query} placeholder={t('music.search')} aria-label={t('music.search')} />
          {#each [['music.folders', hits.folders], ['music.albums', hits.albums], ['music.songs', hits.songs]] as [heading, list] (heading)}
            {#if (list as Hit[]).length}
              <h3>{t(heading as 'music.folders')}</h3>
              <ul class="picks">
                {#each list as Hit[] as h (h.music.type + h.title + h.sub + h.music.path)}
                  <li><button type="button" onclick={() => pick(h)}><span class="cut">{h.title}</span>{#if h.sub}<small class="cut">{h.sub}</small>{/if}</button></li>
                {/each}
              </ul>
            {/if}
          {/each}
          <button type="button" class="btn" onclick={() => (choosing = false)}>{t('delete.cancel')}</button>
        {:else}
          <div class="chosen">
            <span class="cut">{music ? `${t(`cards.type.${music.type}`)}: ${musicName(music)}` : t('cards.noMusic')}</span>
            <button type="button" class="btn" disabled={hasShutdown} onclick={() => { choosing = true; query = '' }}>{t('cards.chooseMusic')}</button>
            {#if music}<button type="button" class="btn" onclick={() => (music = null)}>{t('cards.noMusicButton')}</button>{/if}
          </div>
        {/if}
      </div>

      {#if music}
        <fieldset class="field">
          <legend>{t('cards.options')}</legend>
          <label class="check"><input type="checkbox" bind:checked={shuffle} />{t('cards.shuffle')}</label>
          <label class="check"><input type="checkbox" bind:checked={fromBeginning} />{t('cards.fromBeginning')}</label>
          <label class="check"><input type="checkbox" checked={volume !== null} onchange={(e) => (volume = e.currentTarget.checked ? Math.min(30, box.state.max_volume) : null)} />{t('cards.setVolume')}</label>
          {#if volume !== null}
            <input type="range" min="0" max={box.state.max_volume} bind:value={volume} aria-label={t('player.volume')} />
          {/if}
        </fieldset>
      {/if}

      <fieldset class="field">
        <legend>{t('cards.commands')}</legend>
        {#each commandNames as cmd}
          <label class="check">
            <input type="checkbox" checked={commands.includes(cmd)} disabled={cmd === 'shutdown' && !!music} onchange={() => toggle(cmd)} />
            {t(`cards.command.${cmd}`)}
          </label>
        {/each}
        {#if music}<small>{t('cards.shutdownAlone')}</small>{/if}
      </fieldset>

      {#if error}<p role="alert" class="problem">{error}</p>{/if}
      {#if removing}
        <div class="sheet" role="alertdialog" aria-label={t('cards.remove')}>
          <p><strong>{t('cards.removeQuestion', { name: editing.title })}</strong></p>
          <div class="actions">
            <button type="button" class="btn" onclick={() => (removing = false)} disabled={busy}>{t('delete.cancel')}</button>
            <button type="button" class="btn danger" onclick={remove} disabled={busy}>{t('cards.removeConfirm')}</button>
          </div>
        </div>
      {:else}
        <div class="actions">
          {#if !isNew}<button type="button" class="btn danger" onclick={() => (removing = true)}>{t('cards.remove')}</button>{/if}
          <button type="button" class="btn" onclick={() => (editing = null)}>{t('delete.cancel')}</button>
          <button type="submit" class="btn primary" disabled={busy}>{t('cards.save')}</button>
        </div>
      {/if}
    </form>
  {:else}
    {#if !cards.length && !failed}<p class="placeholder">{t('cards.empty')}</p>{/if}
    <ul class="cardlist">
      {#each cards as c (c.id)}
        <li>
          <button class="row" onclick={() => edit(c)} aria-label={c.broken ? `${c.title}, ${t('cards.broken')}` : c.title}>
            <span class="thumb">
              {#if c.file && !c.broken}<img loading="lazy" alt="" src={'api/cover?file=' + encodeURIComponent(c.file)} onerror={(e) => e.currentTarget.remove()} />{/if}
              <Icon name="music" size={24} />
            </span>
            <span class="text"><span class="cut">{c.title}</span><small class="cut">{c.id}</small></span>
            {#if c.broken}<span class="badge" role="img" aria-label={t('cards.broken')}>{t('cards.broken')}</span>{/if}
          </button>
        </li>
      {/each}
    </ul>
  {/if}
</div>
