<script lang="ts">
  // PROTOTYPE variant C, "Summary and sheets": two rows in Settings. Everything else happens in a sheet, one step at a time.
  import { t } from '../i18n'
  import { pin } from '../pin.svelte'
  import { p } from './texts'
  import { store, joinError, type Nearby } from './store.svelte'
  import Signal from './Signal.svelte'
  import Ico from './Ico.svelte'
  import PwForm from './PwForm.svelte'
  import Scroll from './Scroll.svelte'

  type Step = 'wifi' | 'pick' | 'login' | 'other' | 'key' | 'bin' | 'hotspot' | 'hsoff' | 'hspw' | 'hsrestart'
  const w = $derived(store.wifi!)
  const hs = $derived(w.hotspot)
  const r = $derived(store.result)
  let step = $state<Step | null>(null)
  let editing = $state<string | null>(null)
  let target = $state('')
  let picked = $state<Nearby | undefined>()
  let saved = $state('')
  let hsNew = $state('')

  const parent: Record<Step, Step | null> = { wifi: null, pick: 'wifi', login: 'pick', other: 'pick', key: 'wifi', bin: 'wifi', hotspot: null, hsoff: 'hotspot', hspw: 'hotspot', hsrestart: 'hspw' }
  const title = $derived.by(() => {
    switch (step) {
      case 'wifi': return t('wifi.title')
      case 'pick': return store.inHotspot ? p('join') : p('add')
      case 'login': return target
      case 'other': return p('other').replace(' …', '')
      case 'key': return target
      case 'bin': return t('wifi.removeQuestion', { network: target })
      case 'hotspot': return t('wifi.hotspot.title')
      case 'hsoff': return t('wifi.hotspot.offQuestion')
      case 'hspw': return hs.password_set ? t('wifi.hotspot.newPassword') : t('wifi.hotspot.password')
      case 'hsrestart': return t('wifi.hotspot.restartQuestion')
      default: return ''
    }
  })
  function open(s: Step) { step = s; editing = null; saved = '' }
  async function use(name: string, pw: string) {
    const e = await store.use(name, pw)
    if (!e) { if (store.moving) step = null; else { step = 'wifi'; saved = name } }
    return e
  }
  function again(network: string) {
    picked = store.signal(network)
    target = network
    step = picked ? 'login' : 'other'
    store.dismiss()
  }
  async function hsSave(_: string, pw: string) {
    if (store.inHotspot && step === 'hspw') { hsNew = pw; step = 'hsrestart'; return }
    const e = await store.hotspotPassword(pw)
    if (!e) step = 'hotspot'
    return e
  }
</script>

<svelte:window onkeydown={(e) => { if (e.key === 'Escape') step = null }} />

<div class="p-card">
  <ul class="p-rows">
    <li>
      <button type="button" class="p-row tall" disabled={r?.status === 'trying'} onclick={() => (store.locked ? pin.ask() : open('wifi'))}>
        <span class:p-accent={w.connection === 'connected'}><Signal signal={w.connection === 'connected' ? (store.signal(w.network)?.signal ?? 80) : undefined} /></span>
        <span class="p-name"><b>{t('wifi.title')}</b><small>{w.connection === 'connected' ? p('connectedTo', w.network) : p('notConnected')}</small></span>
        <Ico name="next" />
      </button>
      {#if r}
        <div class="p-bubble" class:p-bad={r.status === 'failed'} role="group" aria-label={t('wifi.join.title')}>
          <div role={r.status === 'failed' ? 'alert' : 'status'}><b>{r.status === 'failed' ? joinError(r.error, r.network) : t(r.status === 'trying' ? 'wifi.join.trying' : 'wifi.join.joined', { network: r.network })}</b>
            <p>{r.status === 'failed' ? t('wifi.join.again') : store.moving ? t('wifi.join.next', { ...store.moving }) : ''}</p></div>
          {#if r.status !== 'trying'}<div class="p-split">
            <button type="button" onclick={() => store.dismiss()}>{r.status === 'failed' ? p('dismiss') : p('ok')}</button>
            {#if r.status === 'failed' && !store.locked}<button type="button" class="p-accent" onclick={() => again(r.network)}>{p('again')}</button>{/if}
          </div>{/if}
        </div>
      {/if}
    </li>
    {#if hs.available}
      <li>
        <button type="button" class="p-row tall" onclick={() => (store.locked ? pin.ask() : open('hotspot'))}>
          <span class:p-accent={store.inHotspot}><Ico name="hotspot" size={28} /></span>
          <span class="p-name"><b>{t('wifi.hotspot.title')}</b><small class:p-danger={hs.enabled && !hs.password_set}>{!hs.enabled ? p('hsOff') : !hs.password_set ? p('hsNoPassword') : store.inHotspot ? p('hsOpen', w.network) : w.connection === 'connected' ? p('hsClosedConnected', w.network) : p('hsClosed')}</small></span>
          <Ico name="next" />
        </button>
      </li>
    {/if}
  </ul>
  {#if store.locked}<div class="p-foot"><small>{t('wifi.locked')}</small><button type="button" class="btn" onclick={() => pin.ask()}>{t('wifi.unlock')}</button></div>{/if}
</div>

{#if step}
  <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
  <div class="sheet-backdrop p-backdrop" onclick={(e) => { if (e.target === e.currentTarget) step = null }}>
    <div class="sheet p-sheet" role="dialog" aria-modal="true" aria-label={title}>
      <header>
        {#if parent[step]}<button type="button" class="p-icon" aria-label={p('back')} onclick={() => (step = parent[step!])}><Ico name="back" /></button>{/if}
        <h2 class="p-name">{title}</h2>
        <button type="button" class="p-icon" aria-label={p('close')} onclick={() => (step = null)}><Ico name="x" /></button>
      </header>
      <Scroll cls="p-body">
        {#if step === 'wifi'}
          {#if saved}<p class="p-pad" role="status">{t('wifi.saved', { network: saved })}</p>{/if}
          <h4>{t('wifi.known')}</h4>
          <ul class="p-rows">
            {#each store.known as n (n.name)}
              <li><div class="p-row">
                <Signal signal={store.signal(n.name)?.signal} secured={store.signal(n.name)?.secured} />
                <span class="p-name">{n.name}{#if n.in_use}<small>{p('inUse')}</small>{/if}</span>
                {#if editing === n.name}
                  <button type="button" class="p-icon" aria-label={t('wifi.change', { network: n.name })} onclick={() => { target = n.name; step = 'key' }}><Ico name="key" /></button>
                  <button type="button" class="p-icon danger" aria-label={t('wifi.remove', { network: n.name })} onclick={() => { target = n.name; step = 'bin' }}><Ico name="bin" /></button>
                {/if}
                <button type="button" class="p-icon" class:on={editing === n.name} aria-label={p('edit', n.name)} onclick={() => (editing = editing === n.name ? null : n.name)}><Ico name="pen" /></button>
              </div></li>
            {:else}<li class="p-pad"><small>{t('wifi.noneKnown')}</small></li>{/each}
          </ul>
          <button type="button" class="btn primary p-wide" onclick={() => (step = 'pick')}>{store.inHotspot ? p('join') : p('add')}</button>
        {:else if step === 'pick'}
          {#if store.inHotspot}<small class="p-pad">{p('outdated')}</small>{/if}
          <ul class="p-rows">
            {#each store.nearby.filter((n) => store.inHotspot || !store.known.some((k) => k.name === n.name)) as n (n.name)}
              <li><button type="button" class="p-row" disabled={!n.supported} onclick={() => { picked = n; target = n.name; step = 'login' }}>
                <Signal signal={n.signal} secured={n.secured} /><span class="p-name">{n.name}</span>
                {#if !n.supported}<small>{p('unsupported')}</small>{:else}<Ico name="next" size={18} />{/if}
              </button></li>
            {/each}
          </ul>
        {:else if step === 'login' || step === 'other'}
          {#key step}<PwForm network={step === 'login' ? target : undefined} secured={picked?.secured ?? true} submit={store.inHotspot ? t('wifi.join.go') : t('wifi.save')}
            note={store.inHotspot ? t('wifi.join.explain') : t('wifi.notTried')} onsubmit={use} />{/key}
        {:else if step === 'key'}
          <PwForm network={target} label={p('changePw')} submit={t('wifi.save')} note={t('wifi.notTried')}
            onsubmit={async (n, pw) => { const e = await store.save(n, pw); if (!e) { open('wifi'); saved = n } return e }} />
        {:else if step === 'hotspot'}
          <button type="button" class="p-row" role="switch" aria-checked={hs.enabled} onclick={() => (hs.enabled ? (step = 'hsoff') : store.turn(true))}>
            <span class="p-name">{p('allow')}<small>{!hs.enabled ? p('hsOff') : store.inHotspot ? p('hsOpen', w.network) : w.connection === 'connected' ? p('hsClosedConnected', w.network) : p('hsClosed')}</small></span><i class="p-switch"></i>
          </button>
          <button type="button" class="p-row p-top" onclick={() => (step = 'hspw')}><span class="p-name">{hs.password_set ? p('changePw') : p('setPw')}{#if !hs.password_set}<small class="p-danger">{p('hsNoPassword')}</small>{/if}</span><Ico name="next" size={18} /></button>
          <small class="p-pad p-top">{t('wifi.hotspot.mobileData')}</small>
        {:else if step === 'hspw'}
          <PwForm network="" submit={t('wifi.save')} note={store.inHotspot ? t('wifi.hotspot.restartNote') : ''} onsubmit={hsSave} />
        {:else}
          <div class="p-ask solo">
            <p>{step === 'bin' ? p('removeKnown') + (store.known.some((k) => k.name === target && k.in_use) ? ' ' + t('wifi.removeInUse') : '') : step === 'hsoff' ? t('wifi.hotspot.offWarning') : t('wifi.hotspot.restartWarning')}</p>
            <div class="p-actions"><button type="button" class="btn" onclick={() => (step = parent[step!])}>{t('settings.cancel')}</button>
              {#if step === 'bin'}<button type="button" class="btn danger" onclick={() => { store.forget(target); open('wifi') }}>{p('remove')}</button>
              {:else if step === 'hsoff'}<button type="button" class="btn danger" onclick={() => { store.turn(false); step = 'hotspot' }}>{t('wifi.hotspot.turnOff')}</button>
              {:else}<button type="button" class="btn danger" onclick={() => hsSave('', hsNew)}>{t('wifi.hotspot.savePassword')}</button>{/if}</div>
          </div>
        {/if}
      </Scroll>
      {#if step === 'pick'}<button type="button" class="p-row p-top" onclick={() => (step = 'other')}><span class="p-lead"><Ico name="plus" /></span><span class="p-name">{p('other')}</span></button>{/if}
    </div>
  </div>
{/if}
