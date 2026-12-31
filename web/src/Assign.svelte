<script lang="ts">
  import { untrack } from 'svelte'
  import { box } from './box.svelte'
  import { t } from './i18n'

  // What to assign: the request fields of the folder, album or song, and its name.
  let { target, title, onclose }: { target: Record<string, string>; title: string; onclose: () => void } = $props()

  const maxName = 60
  let name = $state('')
  let shuffle = $state(false)
  let fromBeginning = $state(false)
  let volume = $state<number | null>(null)
  let error = $state('')
  let busy = $state(false)
  // The box has been seen assigning: if it stops without a card, the time ran out.
  let seen = $state(false)

  const assign = $derived(box.state.assign)
  $effect(() => { if (assign) seen = true })

  // The entries stay in the form when waiting ends, and are sent again on a new start.
  function body() {
    const b = new URLSearchParams(target)
    b.set('name', name.trim())
    if (shuffle) b.set('shuffle', 'true')
    if (fromBeginning) b.set('from_beginning', 'true')
    if (volume !== null) b.set('volume', String(volume))
    return b
  }

  async function post(path: string, b?: URLSearchParams) {
    const r = await fetch(path, { method: 'POST', body: b })
    if (!r.ok) throw new Error(r.statusText)
  }

  async function begin() {
    seen = false
    error = ''
    try { await post('api/assign/start', body()) } catch { error = t('assign.failed') }
  }
  // Only once: without untrack, every change in the form would start over.
  $effect(() => { untrack(begin) })

  // The box uses changes at once: for the next card, or for the card it knows.
  let first = true
  $effect(() => {
    const b = body().toString()
    if (first) { first = false; return }
    if (!box.state.assign) return
    const timer = setTimeout(() => post('api/assign/update', new URLSearchParams(b)).catch(() => (error = t('assign.failed'))), 200)
    return () => clearTimeout(timer)
  })

  async function confirm() {
    busy = true
    try { await post('api/assign/confirm') } catch { error = t('assign.failed') } finally { busy = false }
  }
  async function close() {
    // The box forgets the assignment, so no card is taken by mistake.
    try { await post('api/assign/cancel') } catch { /* the box ends it after a minute anyway */ }
    onclose()
  }

  const status = $derived(assign?.status ?? (seen ? 'timeout' : 'waiting'))
  const current = $derived(assign?.current)
</script>

<section class="cards assign" aria-label={t('assign.title')}>
  <div class="form">
    <h2 class="cut">{t('assign.heading', { name: title })}</h2>

    {#if status === 'waiting'}
      <p role="status" class="notice">{t('assign.waiting')}</p>
      <progress aria-label={t('assign.waiting')}></progress>
    {:else if status === 'confirm'}
      <div class="sheet" role="alertdialog" aria-label={t('assign.replaceTitle')}>
        <p><strong>{t('assign.replaceQuestion', { id: assign!.card!, name: current?.title ?? '' })}</strong></p>
        {#if current?.music}<p>{t('assign.currentMusic', { name: current.music.type === 'album' ? current.music.album! : current.music.path!.split('/').pop()! })}</p>
        {:else}<p>{t('assign.currentNoMusic')}</p>{/if}
        <div class="actions">
          <button class="btn" onclick={close} disabled={busy}>{t('delete.cancel')}</button>
          <button class="btn danger" onclick={confirm} disabled={busy}>{t('assign.replace')}</button>
        </div>
      </div>
    {:else if status === 'done'}
      <p role="status" class="notice">{t('assign.done', { id: assign!.card! })}</p>
    {:else}
      <p role="status" class="notice">{t('assign.timeout')}</p>
      <button class="btn primary" onclick={begin}>{t('assign.again')}</button>
    {/if}

    <label class="field">{t('cards.name')}
      <input bind:value={name} maxlength={maxName} placeholder={title} />
      <small>{name.length} / {maxName}</small>
    </label>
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

    {#if error}<p role="alert" class="problem">{error}</p>{/if}
    <div class="actions">
      <button class="btn" onclick={close}>{status === 'done' ? t('assign.close') : t('delete.cancel')}</button>
    </div>
  </div>
</section>
