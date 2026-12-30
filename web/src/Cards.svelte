<script lang="ts">
  import { onDestroy } from 'svelte'
  import { box } from './box.svelte'
  import { t } from './i18n'
  import Icon from './Icon.svelte'
  import MusicScreen from './Music.svelte'

  interface Music { type: 'folder' | 'album' | 'song'; path?: string; album?: string; album_artist?: string }
  interface Card {
    id: string; name?: string; title: string; file?: string; broken: boolean; music?: Music
    shuffle?: boolean; from_beginning?: boolean; volume?: number; commands?: string[]
  }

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

  // True if this page started the checking: it ends when the page leaves.
  let checkingStarted = false
  let checkError = $state(false)

  async function startChecking() {
    checkError = false
    try {
      const r = await fetch('api/checking/start', { method: 'POST' })
      if (!r.ok) throw new Error(r.statusText)
      checkingStarted = true
    } catch {
      checkError = true
    }
  }

  async function stopChecking() {
    checkingStarted = false
    try { await fetch('api/checking/stop', { method: 'POST' }) } catch { /* the box ends it after 5 minutes */ }
  }

  // Leaving the Cards screen, or the page, ends checking. The form of a card
  // is part of the screen.
  function leave() {
    if (checkingStarted) { checkingStarted = false; fetch('api/checking/stop', { method: 'POST', keepalive: true }).catch(() => {}) }
  }
  onDestroy(leave)

  const checked = $derived(box.state.checking?.card ? box.state.checking : null)
  const shown = $derived(checked?.info as Card | undefined)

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

  // The Music screen takes the whole screen to choose; the form keeps what was entered.
  function chosen(m: Music) { music = m; choosing = false }
</script>

<svelte:window onpagehide={leave} />

{#snippet checkingNotice()}
  {#if box.state.checking}
    <section class="checking" role="status" aria-label={t('checking.title')}>
      <strong>{t('checking.title')}</strong>
      {#if !checked}
        <span>{t('checking.hint')}</span>
      {:else if shown}
        <div class="shown">
          <strong class="cut">{shown.title}</strong>
          <small>{t('cards.id', { id: shown.id })}</small>
          {#if shown.broken}<span class="badge">{t('cards.broken')}</span>{/if}
          <span>{shown.music ? `${t(`cards.type.${shown.music.type}`)}: ${shown.music.type === 'album' ? shown.music.album : shown.music.path?.split('/').pop()}` : t('checking.noMusic')}</span>
          {#if shown.music}
            <ul class="opts">
              {#if shown.shuffle}<li>{t('cards.shuffle')}</li>{/if}
              {#if shown.from_beginning}<li>{t('cards.fromBeginning')}</li>{/if}
              {#if shown.volume !== undefined && shown.volume !== null}<li>{t('cards.setVolume')}: {shown.volume}</li>{/if}
            </ul>
          {/if}
          {#if shown.commands?.length}<ul class="opts">{#each shown.commands as c}<li>{t(`cards.command.${c as (typeof commandNames)[number]}`)}</li>{/each}</ul>{/if}
          {#if !editing}<button class="btn" onclick={() => edit(shown)}>{t('checking.edit')}</button>{/if}
        </div>
      {:else}
        <div class="shown">
          <span>{t('checking.unregistered', { id: checked.card! })}</span>
          {#if !editing}<button class="btn primary" onclick={() => { edit({ id: checked.card!, title: checked.card!, broken: false }); isNew = true }}>{t('checking.register')}</button>{/if}
        </div>
      {/if}
      <button class="btn" onclick={stopChecking}>{t('checking.stop')}</button>
    </section>
  {/if}
{/snippet}

<div class="cards">
  {@render checkingNotice()}
  {#if failed}<p class="placeholder" role="alert">{t('cards.loadFailed')}</p>{/if}

  {#if editing && choosing}
    <MusicScreen choosing onchoose={chosen} oncancel={() => (choosing = false)} />
  {:else if editing}
    <form class="form" onsubmit={(e) => { e.preventDefault(); save() }} aria-label={isNew ? t('cards.new') : t('cards.edit')}>
      <h2 class="cut">{isNew ? t('cards.new') : editing.title}</h2>
      <small class="id">{t('cards.id', { id: editing.id })}</small>
      <label class="field">{t('cards.name')}
        <input bind:value={name} maxlength={maxName} placeholder={music ? musicName(music) : ''} />
        <small>{name.length} / {maxName}</small>
      </label>

      <div class="field">{t('cards.music')}
        <div class="chosen">
            <span class="cut">{music ? `${t(`cards.type.${music.type}`)}: ${musicName(music)}` : t('cards.noMusic')}</span>
            <button type="button" class="btn" disabled={hasShutdown} onclick={() => (choosing = true)}>{t('cards.chooseMusic')}</button>
            {#if music}<button type="button" class="btn" onclick={() => (music = null)}>{t('cards.noMusicButton')}</button>{/if}
        </div>
      </div>

      {#if music}
        <fieldset class="field">
          <legend>{t('cards.options')}</legend>
          <label class="check"><input type="checkbox" bind:checked={shuffle} />{t('cards.shuffle')}</label>
          <label class="check"><input type="checkbox" bind:checked={fromBeginning} />{t('cards.fromBeginning')}</label>
          <label class="check"><input type="checkbox" checked={volume !== null} onchange={(e) => (volume = e.currentTarget.checked ? Math.min(30, box.state.max_volume) : null)} />{t('cards.setVolume')}</label>
          {#if volume !== null}
            <div class="volrow">
          <input type="range" min="0" max={box.state.max_volume} bind:value={volume} aria-label={t('player.volume')} />
          <span class="volnum" data-testid="volume-number">{volume}</span>
        </div>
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
    {#if !box.state.checking}
      <button class="btn" onclick={startChecking}>{t('checking.start')}</button>
      {#if checkError}<p role="alert" class="problem">{t('checking.startFailed')}</p>{/if}
    {/if}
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
