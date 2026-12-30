<script lang="ts">
  // PROTOTYPE variant A, "Cards": one bordered card per topic, and everything unfolds where it was tapped.
  import { t } from '../i18n'
  import { pin } from '../pin.svelte'
  import { p } from './texts'
  import { store, joinError, reveal } from './store.svelte'
  import Signal from './Signal.svelte'
  import Ico from './Ico.svelte'
  import PwForm from './PwForm.svelte'
  import Picker from './Picker.svelte'

  const w = $derived(store.wifi!)
  const hs = $derived(w.hotspot)
  const r = $derived(store.result)
  let editing = $state<string | null>(null)
  let doing = $state<'key' | 'bin' | 'go' | 'retry' | null>(null)
  let adding = $state(false)
  let first = $state<string | null>(null)
  let saved = $state('')
  let asking = $state(false)
  let hsForm = $state(false)
  let hsNew = $state<string | null>(null)

  function edit(n: string | null) { editing = n; doing = null; saved = '' }
  function tap(n: string) {
    const open = editing === n && doing === 'go'
    adding = false
    edit(open ? null : n)
    if (!open) doing = 'go'
  }
  /** After a failure: a known network opens in its row, any other in the list of those nearby. */
  function again(n: string, error?: string) {
    store.dismiss()
    if (store.known.some((k) => k.name === n)) { edit(n); doing = error === 'wrong_password' ? 'retry' : 'go' }
    else { first = n; adding = true }
  }
  const goNote = $derived(store.inHotspot ? t('wifi.join.explain') : w.connection === 'connected' ? p('connectNote') : p('connectNoteNone'))
  async function hsSave(_: string, pw: string) {
    if (store.inHotspot && hsNew === null) return void (hsNew = pw)
    const e = await store.hotspotPassword(pw)
    if (!e) hsForm = false
    return e
  }
</script>

<div class="p-card">
  <div class="p-line">
    {#if store.inHotspot && r?.status !== 'trying'}<span class="p-accent"><Ico name="hotspot" size={28} /></span>
    {:else}<span class:p-accent={w.connection === 'connected'}><Signal signal={store.signal(w.network)?.signal ?? (w.connection === 'connected' ? 80 : undefined)} /></span>{/if}
    <b role="status">{r?.status === 'trying' ? p('notConnected') : w.connection === 'connected' ? p('connectedTo', w.network) : store.inHotspot ? p('inHotspot') : p('notConnected')}</b>
  </div>
  {#if store.locked}
    <div class="p-foot"><small>{t('wifi.locked')}</small><button type="button" class="btn" onclick={() => pin.ask()}>{t('wifi.unlock')}</button></div>
  {/if}
</div>

{#if r}
  <div class="p-card p-notice" {@attach reveal} class:p-bad={r.status === 'failed'} role="group" aria-label={t('wifi.join.title')}>
    <div class="p-line top">
      <span class="p-tone"><Ico name={r.status === 'failed' ? 'warn' : r.status === 'trying' ? 'hotspot' : 'check'} /></span>
      <div class="p-name" role={r.status === 'failed' ? 'alert' : 'status'}>
        <b>{r.status === 'failed' ? joinError(r.error, r.network) : t(r.status === 'trying' ? 'wifi.join.trying' : 'wifi.join.joined', { network: r.network })}</b>
        <p>{r.status === 'failed' ? (store.wentBack ? p('backTo', store.wentBack) : store.inHotspot ? t('wifi.join.again') : '') : store.moving ? t('wifi.join.next', { ...store.moving }) : ''}</p>
      </div>
      {#if r.status !== 'trying'}<button type="button" class="p-icon" aria-label={p('dismiss')} onclick={() => store.dismiss()}><Ico name="x" /></button>{/if}
    </div>
    {#if r.status === 'failed' && !store.locked}
      <button type="button" class="btn p-indent" onclick={() => again(r.network, r.error)}>{p('again')}</button>
    {/if}
  </div>
{/if}

{#if !store.locked && r?.status !== 'trying'}
  <div class="p-card">
    <h3>{t('wifi.known')}</h3>
    <ul class="p-rows">
      {#each store.known as n (n.name)}
        <li class:p-open={editing === n.name && doing}>
          <div class="p-row">
            <button type="button" class="p-tap" disabled={n.in_use} aria-expanded={n.in_use ? undefined : editing === n.name && doing === 'go'} onclick={() => tap(n.name)}>
              <Signal signal={store.signal(n.name)?.signal} secured={store.signal(n.name)?.secured} />
              <span class="p-name">{n.name}{#if n.in_use}<small>{p('inUse')}</small>{:else if !store.signal(n.name)}<small>{p('notNearby')}</small>{/if}</span>
            </button>
            {#if editing === n.name && doing !== 'go'}
              <button type="button" class="p-icon" class:on={doing === 'key'} aria-label={t('wifi.change', { network: n.name })} onclick={() => (doing = 'key')}><Ico name="key" /></button>
              <button type="button" class="p-icon danger" class:on={doing === 'bin'} aria-label={t('wifi.remove', { network: n.name })} onclick={() => (doing = 'bin')}><Ico name="bin" /></button>
              <button type="button" class="p-icon" aria-label={p('done')} onclick={() => edit(null)}><Ico name="x" /></button>
            {:else}
              <button type="button" class="p-icon" aria-label={p('edit', n.name)} onclick={() => edit(n.name)}><Ico name="pen" /></button>
            {/if}
          </div>
          {#if editing === n.name && doing === 'key'}
            <PwForm network={n.name} label={p('changePw')} submit={t('wifi.save')} note={t('wifi.notTried')} oncancel={() => edit(null)}
              onsubmit={async (name, pw) => { const e = await store.save(name, pw); if (!e) { edit(null); saved = name } return e }} />
          {:else if editing === n.name && doing === 'retry'}
            <PwForm network={n.name} submit={p('connect')} note={goNote} oncancel={() => edit(null)}
              onsubmit={async (name, pw) => { edit(null); store.connect(name, pw) }} />
          {:else if editing === n.name && doing === 'go'}
            <div class="p-ask" {@attach reveal} role="group" aria-label={p('connectTo', n.name)}>
              <b>{p('connectTo', n.name)}</b><p>{goNote}</p>
              <div class="p-actions"><button type="button" class="btn" onclick={() => edit(null)}>{t('settings.cancel')}</button>
                <button type="button" class="btn primary" onclick={() => { edit(null); store.connect(n.name) }}>{p('connect')}</button></div>
            </div>
          {:else if editing === n.name && doing === 'bin'}
            <div class="p-ask" {@attach reveal} role="alertdialog" aria-label={t('wifi.removeQuestion', { network: n.name })}>
              <b>{t('wifi.removeQuestion', { network: n.name })}</b><p>{p('removeKnown')}{#if n.in_use}{' '}{t('wifi.removeInUse')}{/if}</p>
              <div class="p-actions"><button type="button" class="btn" onclick={() => edit(null)}>{t('settings.cancel')}</button>
                <button type="button" class="btn danger" onclick={() => { store.forget(n.name); edit(null) }}>{p('remove')}</button></div>
            </div>
          {/if}
        </li>
      {:else}<li class="p-pad"><small>{t('wifi.noneKnown')}</small></li>{/each}
      {#if saved}<li class="p-pad" {@attach reveal} role="status">{t('wifi.saved', { network: saved })}</li>{/if}
      <li>
        <button type="button" class="p-row p-accent" aria-expanded={adding} onclick={() => { adding = !adding; first = null; edit(null) }}>
          <span class="p-lead"><Ico name={adding ? 'x' : 'plus'} /></span><b class="p-name">{store.inHotspot ? p('join') : p('add')}</b>
        </button>
        {#if adding}<Picker connect hideKnown={!store.inHotspot} {first} ondone={(n) => { adding = false; if (!store.moving) saved = n }} />{/if}
      </li>
    </ul>
  </div>

  {#if hs.available}
    <div class="p-card" role="group" aria-label={t('wifi.hotspot.title')}>
      <h3>{t('wifi.hotspot.title')}</h3>
      <ul class="p-rows">
        <li class:p-open={asking}>
          <button type="button" class="p-row" role="switch" aria-checked={hs.enabled} onclick={() => { adding = false; hsForm = false; if (hs.enabled) asking = !asking; else store.turn(true) }}>
            <span class="p-name">{p('allow')}
              <small>{!hs.enabled ? p('hsOff') : !hs.password_set ? p('hsNoPassword') : store.inHotspot ? p('hsOpen', w.network) : w.connection === 'connected' ? p('hsClosedConnected', w.network) : p('hsClosed')}</small></span>
            <i class="p-switch"></i>
          </button>
          {#if asking}
            <div class="p-ask" {@attach reveal} role="alertdialog" aria-label={t('wifi.hotspot.offQuestion')}>
              <b>{t('wifi.hotspot.offQuestion')}</b><p>{t('wifi.hotspot.offWarning')}</p>
              <div class="p-actions"><button type="button" class="btn" onclick={() => (asking = false)}>{t('settings.cancel')}</button>
                <button type="button" class="btn danger" onclick={() => { asking = false; store.turn(false) }}>{t('wifi.hotspot.turnOff')}</button></div>
            </div>
          {/if}
        </li>
        <li class:p-open={hsForm}>
          <button type="button" class="p-row" aria-expanded={hsForm} onclick={() => { hsForm = !hsForm; hsNew = null; asking = false; adding = false }}>
            <span class="p-name" class:p-danger={!hs.password_set}>{hs.password_set ? p('changePw') : p('setPw')}</span><Ico name="key" />
          </button>
          {#if hsForm && hsNew === null}
            <PwForm network="" label={t('wifi.hotspot.newPassword')} submit={t('wifi.save')} note={store.inHotspot ? t('wifi.hotspot.restartNote') : ''} onsubmit={hsSave} oncancel={() => (hsForm = false)} />
          {:else if hsForm}
            <div class="p-ask" {@attach reveal} role="alertdialog" aria-label={t('wifi.hotspot.restartQuestion')}>
              <b>{t('wifi.hotspot.restartQuestion')}</b><p>{t('wifi.hotspot.restartWarning')}</p>
              <div class="p-actions"><button type="button" class="btn" onclick={() => (hsForm = false)}>{t('settings.cancel')}</button>
                <button type="button" class="btn danger" onclick={() => hsSave('', hsNew!)}>{t('wifi.hotspot.savePassword')}</button></div>
            </div>
          {/if}
        </li>
        <li class="p-pad"><small>{t('wifi.hotspot.mobileData')}</small></li>
      </ul>
    </div>
  {/if}
{/if}
