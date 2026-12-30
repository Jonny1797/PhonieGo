<script lang="ts">
  // PROTOTYPE variant B, "One list": like a phone's own Wi-Fi settings. An either-or display on top, then all networks in one frame.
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
  let doing = $state<'key' | 'bin' | null>(null)
  let saved = $state('')
  let asking = $state<'off' | 'restart' | null>(null)
  let hsForm = $state(false)
  let hsNew = ''
  let retry = $state<string | null>(null)
  let tries = $state(0)

  function edit(n: string | null) { editing = editing === n ? null : n; doing = null; saved = '' }
  async function hsSave(pw: string) {
    if (store.inHotspot) { hsNew = pw; hsForm = false; asking = 'restart'; return }
    const e = await store.hotspotPassword(pw)
    if (!e) hsForm = false
    return e
  }
  async function confirmed() {
    if (asking === 'off') await store.turn(false)
    else await store.hotspotPassword(hsNew)
    asking = null
  }
</script>

<div class="p-either" role="status">
  <div class:on={w.connection === 'connected'}>
    <Signal signal={w.connection === 'connected' ? (store.signal(w.network)?.signal ?? 80) : undefined} />
    <b>{t('wifi.title')}</b>
    <small>{r?.status === 'trying' ? p('trying', r.network) : w.connection === 'connected' ? w.network : p('notConnected')}</small>
  </div>
  <div class:on={store.inHotspot && r?.status !== 'trying'}>
    <Ico name="hotspot" size={28} />
    <b>{t('wifi.hotspot.title')}</b>
    <small>{store.inHotspot && r?.status !== 'trying' ? w.network : !hs.enabled ? p('off') : !hs.password_set ? p('noPw') : p('standby')}</small>
  </div>
</div>

<div class="p-card">
  {#if r}
    <div class="p-inlay" class:p-bad={r.status === 'failed'} role="group" aria-label={t('wifi.join.title')}>
      <div role={r.status === 'failed' ? 'alert' : 'status'}>
        <b>{r.status === 'failed' ? joinError(r.error, r.network) : t(r.status === 'trying' ? 'wifi.join.trying' : 'wifi.join.joined', { network: r.network })}</b>
        <p>{r.status === 'failed' ? t('wifi.join.again') : store.moving ? t('wifi.join.next', { ...store.moving }) : ''}</p>
      </div>
      <div class="p-actions">
        {#if r.status !== 'trying'}<button type="button" class="btn" onclick={() => store.dismiss()}>{p('dismiss')}</button>{/if}
        {#if r.status === 'failed' && !store.locked}<button type="button" class="btn primary" onclick={() => { retry = r.network; tries++; store.dismiss() }}>{p('again')}</button>{/if}
      </div>
    </div>
  {/if}
  {#if store.locked}
    <div class="p-foot"><small>{t('wifi.locked')}</small><button type="button" class="btn" onclick={() => pin.ask()}>{t('wifi.unlock')}</button></div>
  {:else if r?.status !== 'trying'}
    {#if store.known.length}
      <h4>{p('knownGroup')}</h4>
      <ul class="p-rows">
        {#each store.known as n (n.name)}
          <li class:p-open={editing === n.name}>
            <div class="p-row">
              <Signal signal={store.signal(n.name)?.signal} secured={store.signal(n.name)?.secured} />
              <span class="p-name" class:p-strong={n.in_use}>{n.name}{#if n.in_use}<small>{p('inUse')}</small>{/if}</span>
              <button type="button" class="p-icon" class:on={editing === n.name} aria-expanded={editing === n.name} aria-label={p('edit', n.name)} onclick={() => edit(n.name)}><Ico name="pen" /></button>
            </div>
            {#if editing === n.name && !doing}
              <div class="p-tools">
                <button type="button" onclick={() => (doing = 'key')}><Ico name="key" />{p('changePw')}</button>
                <button type="button" class="p-danger" onclick={() => (doing = 'bin')}><Ico name="bin" />{p('remove')}</button>
              </div>
            {:else if editing === n.name && doing === 'key'}
              <PwForm network={n.name} label={p('changePw')} submit={t('wifi.save')} note={t('wifi.notTried')} oncancel={() => (doing = null)}
                onsubmit={async (name, pw) => { const e = await store.save(name, pw); if (!e) { edit(null); saved = name } return e }} />
            {:else if editing === n.name}
              <div class="p-ask" {@attach reveal} role="alertdialog" aria-label={t('wifi.removeQuestion', { network: n.name })}>
                <b>{t('wifi.removeQuestion', { network: n.name })}</b><p>{p('removeKnown')}{#if n.in_use}{' '}{t('wifi.removeInUse')}{/if}</p>
                <div class="p-actions"><button type="button" class="btn" onclick={() => (doing = null)}>{t('settings.cancel')}</button>
                  <button type="button" class="btn danger" onclick={() => { store.forget(n.name); edit(null) }}>{p('remove')}</button></div>
              </div>
            {/if}
          </li>
        {/each}
      </ul>
    {/if}
    {#if saved}<p class="p-pad" role="status">{t('wifi.saved', { network: saved })}</p>{/if}
    <h4>{p('nearbyGroup')}</h4>
    {#key tries}<Picker hideKnown={!store.inHotspot} first={retry} ondone={(n) => { if (!store.moving) saved = n }} />{/key}
  {/if}
</div>

{#if !store.locked && hs.available && r?.status !== 'trying'}
  <div class="p-card" role="group" aria-label={t('wifi.hotspot.title')}>
    {#if asking}
      <!-- The question takes the place of the switch. -->
      <div class="p-ask solo" {@attach reveal} role="alertdialog" aria-label={asking === 'off' ? t('wifi.hotspot.offQuestion') : t('wifi.hotspot.restartQuestion')}>
        <b>{asking === 'off' ? t('wifi.hotspot.offQuestion') : t('wifi.hotspot.restartQuestion')}</b>
        <p>{asking === 'off' ? t('wifi.hotspot.offWarning') : t('wifi.hotspot.restartWarning')}</p>
        <div class="p-actions"><button type="button" class="btn" onclick={() => (asking = null)}>{t('settings.cancel')}</button>
          <button type="button" class="btn danger" onclick={confirmed}>{asking === 'off' ? t('wifi.hotspot.turnOff') : t('wifi.hotspot.savePassword')}</button></div>
      </div>
    {:else}
      <div class="p-row">
        <Ico name="hotspot" size={28} />
        <span class="p-name"><b>{t('wifi.hotspot.title')}</b><small>{hs.enabled ? p('allow') : p('hsOff')}</small></span>
        <button type="button" class="p-icon" class:on={hsForm} aria-label={hs.password_set ? p('changePw') : p('setPw')} onclick={() => (hsForm = !hsForm)}><Ico name="key" /></button>
        <button type="button" role="switch" aria-checked={hs.enabled} aria-label={t('wifi.hotspot.title')} onclick={() => (hs.enabled ? ((asking = 'off'), (hsForm = false)) : store.turn(true))}><i class="p-switch"></i></button>
      </div>
      {#if !hs.password_set && !hsForm}
        <div class="p-inlay p-bad"><p>{p('hsNoPassword')}</p><div class="p-actions"><button type="button" class="btn primary" onclick={() => (hsForm = true)}>{p('setPw')}</button></div></div>
      {/if}
      {#if hsForm}
        <div class="p-open"><PwForm network="" label={t('wifi.hotspot.newPassword')} submit={t('wifi.save')} note={store.inHotspot ? t('wifi.hotspot.restartNote') : ''} onsubmit={(_, pw) => hsSave(pw)} oncancel={() => (hsForm = false)} /></div>
      {/if}
      {#if store.inHotspot}<small class="p-pad">{t('wifi.hotspot.mobileData')}</small>{/if}
    {/if}
  </div>
{/if}
