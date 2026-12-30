<script lang="ts">
  // The Wi-Fi the box is connected to, and the networks it knows.
  import { box } from './box.svelte'
  import { t } from './i18n'
  import { pin } from './pin.svelte'

  type Known = { name: string; in_use: boolean }

  const wifi = $derived(box.state.wifi)
  let known = $state<Known[] | null>(null)
  /** A locked browser doesn't ask for the list: the PIN sheet would open on its own. */
  const locked = $derived(pin.status.set && !pin.status.unlocked)
  let failed = $state(false)
  /** The network whose removal waits to be confirmed. */
  let confirming = $state<string | null>(null)

  /** Scrolls to what a button has just opened: it may be below the screen. */
  function reveal(node: HTMLElement) {
    node.scrollIntoView({ block: 'nearest' })
  }

  async function load() {
    try {
      const r = await fetch('api/wifi/known', { cache: 'no-store' })
      failed = !r.ok
      known = r.ok ? await r.json() : null
    } catch {
      failed = true
    }
  }

  // The list is read again whenever the connection changes.
  $effect(() => {
    if (!wifi?.manageable || locked) return
    void [wifi.connection, wifi.network]
    load()
  })

  type Nearby = { name: string; signal: number; security: string; secured: boolean; supported: boolean }

  /** The form to add a network or to replace a known network's password. */
  let adding = $state(false)
  let nearby = $state<Nearby[]>([])
  let name = $state('')
  /** True for a known network whose password is replaced: its name can't change. */
  let replacing = $state(false)
  let password = $state('')
  let visible = $state(false)
  let saving = $state(false)
  let refused = $state<string | null>(null)
  /** The network that was saved without being tried. */
  let saved = $state<string | null>(null)

  const chosen = $derived(nearby.find((n) => n.name === name))
  const needsPassword = $derived(chosen ? chosen.secured : replacing || password !== '')

  function reason(code: string) {
    switch (code) {
      case 'name_required': return t('wifi.refused.name_required')
      case 'name_too_long': return t('wifi.refused.name_too_long')
      case 'password_required': return t('wifi.refused.password_required')
      case 'password_too_short': return t('wifi.refused.password_too_short')
      case 'password_too_long': return t('wifi.refused.password_too_long')
      case 'unsupported_network': return t('wifi.refused.unsupported_network')
      case 'wifi_unmanageable': return t('wifi.refused.wifi_unmanageable')
      case 'not_in_hotspot': return t('wifi.join.notInHotspot')
      case 'busy': return t('wifi.join.busy')
      default: return t('wifi.refused.failed')
    }
  }

  async function openForm(known?: string) {
    adding = true
    replacing = !!known
    name = known ?? ''
    password = ''
    visible = false
    refused = null
    saved = null
    nearby = []
    if (known) return
    try {
      const r = await fetch('api/wifi/nearby', { cache: 'no-store' })
      if (r.ok) nearby = await r.json()
    } catch {
      /* the name can still be typed */
    }
  }

  async function save() {
    saving = true
    refused = null
    try {
      const r = await fetch('api/wifi/save', { method: 'POST', body: new URLSearchParams({ name, password }) })
      if (r.ok) {
        saved = name
        adding = false
        failed = false
        await load()
      } else {
        const body = await r.json().catch(() => ({}))
        refused = body.error ?? 'failed'
      }
    } catch {
      refused = 'failed'
    }
    saving = false
  }

  // Joining a Wi-Fi from the hotspot.
  let joining = $state(false)
  let jNearby = $state<Nearby[]>([])
  let jName = $state('')
  let jPassword = $state('')
  let jVisible = $state(false)
  let jBusy = $state(false)
  let jRefused = $state<string | null>(null)
  /** What the box answered: the network to join and where the box will be. */
  let jInfo = $state<{ network: string; address: string } | null>(null)
  const jChosen = $derived(jNearby.find((n) => n.name === jName))
  const result = $derived(wifi?.join)
  /** The phone has to change to the new network, unless the box came back with an error. */
  const moving = $derived(jInfo && result?.status !== 'failed' ? jInfo : null)

  function joinError(kind: string | undefined, network: string) {
    switch (kind) {
      case 'wrong_password': return t('wifi.join.error.wrong_password', { network })
      case 'not_found': return t('wifi.join.error.not_found', { network })
      case 'no_address': return t('wifi.join.error.no_address', { network })
      default: return t('wifi.join.error.other', { network })
    }
  }

  async function openJoin() {
    joining = true
    jName = ''
    jPassword = ''
    jVisible = false
    jRefused = null
    jNearby = []
    try {
      const r = await fetch('api/wifi/nearby', { cache: 'no-store' })
      if (r.ok) jNearby = await r.json()
    } catch {
      /* the name can still be typed */
    }
  }

  async function join() {
    jBusy = true
    jRefused = null
    try {
      const r = await fetch('api/wifi/join', { method: 'POST', body: new URLSearchParams({ name: jName, password: jPassword }) })
      if (r.ok) {
        jInfo = await r.json()
        joining = false
      } else {
        jRefused = (await r.json().catch(() => ({}))).error ?? 'failed'
      }
    } catch {
      jRefused = 'failed'
    }
    jBusy = false
  }

  async function dismiss() {
    jInfo = null
    await fetch('api/wifi/join/dismiss', { method: 'POST' }).catch(() => {})
  }

  // Once the phone has left the hotspot it can't reach this page any more: try
  // the box's name until it answers, then go there.
  $effect(() => {
    if (!moving) return
    const url = `http://${moving.address}/`
    const timer = setInterval(async () => {
      try {
        await fetch(url, { mode: 'no-cors', cache: 'no-store' })
        location.href = url
      } catch {
        /* not reachable yet */
      }
    }, 3000)
    return () => clearInterval(timer)
  })

  const hotspot = $derived(wifi?.hotspot)
  /** What waits to be confirmed: turning the hotspot off, or a new password while it is open. */
  let hsConfirm = $state<'off' | 'password' | null>(null)
  let hsPassword = $state('')
  let hsVisible = $state(false)
  let hsRefused = $state<string | null>(null)
  let hsDone = $state(false)

  async function hotspotRequest(body: Record<string, string>): Promise<boolean> {
    hsRefused = null
    hsDone = false
    try {
      const r = await fetch('api/wifi/hotspot', { method: 'POST', body: new URLSearchParams(body) })
      if (r.ok) return true
      const e = await r.json().catch(() => ({}))
      hsRefused = e.error ?? 'failed'
    } catch {
      hsRefused = 'failed'
    }
    return false
  }

  async function turn(on: boolean) {
    hsConfirm = null
    await hotspotRequest({ enabled: String(on) })
  }

  function askPassword() {
    hsRefused = null
    if (hsPassword.length < 8) return void (hsRefused = 'password_too_short')
    if (hsPassword.length > 63) return void (hsRefused = 'password_too_long')
    if (wifi?.connection === 'hotspot') hsConfirm = 'password'
    else changePassword()
  }

  async function changePassword() {
    hsConfirm = null
    if (await hotspotRequest({ password: hsPassword })) {
      hsPassword = ''
      hsDone = true
    }
  }

  function hsReason(code: string) {
    return code === 'password_too_short'
      ? t('wifi.refused.password_too_short')
      : code === 'password_too_long'
        ? t('wifi.refused.password_too_long')
        : t('wifi.hotspot.failed')
  }

  async function remove(name: string) {
    confirming = null
    try {
      const r = await fetch('api/wifi/forget', { method: 'POST', body: new URLSearchParams({ name }) })
      failed = !r.ok
    } catch {
      failed = true
    }
    await load()
  }
</script>

<section class="field wifi" aria-labelledby="wifi-title">
  <span id="wifi-title">{t('wifi.title')}</span>
  {#if !wifi?.manageable}
    <small>{t('wifi.unmanageable')}</small>
  {:else}
    <p role="status">{wifi.connection === 'connected'
        ? t('wifi.connected', { network: wifi.network })
        : wifi.connection === 'hotspot'
          ? t('wifi.hotspot', { network: wifi.network })
          : t('wifi.none')}</p>
    {#if locked}
      <small>{t('wifi.locked')}</small>
      <button type="button" class="btn" onclick={() => pin.ask()}>{t('wifi.unlock')}</button>
    {:else if known}
      <small>{t('wifi.known')}</small>
      {#if known.length === 0}
        <small>{t('wifi.noneKnown')}</small>
      {:else}
        <ul class="known">
          {#each known as n (n.name)}
            <li>
              <span class="name">{n.name}{#if n.in_use}{' '}<em>({t('wifi.inUse')})</em>{/if}</span>
              <button type="button" class="btn" aria-label={t('wifi.change', { network: n.name })}
                onclick={() => openForm(n.name)}>{t('wifi.changeButton')}</button>
              <button type="button" class="btn" aria-label={t('wifi.remove', { network: n.name })}
                onclick={() => (n.in_use ? (confirming = n.name) : remove(n.name))}>{t('wifi.removeConfirm')}</button>
            </li>
          {/each}
        </ul>
      {/if}
      {#if !adding}
        <button type="button" class="btn" onclick={() => openForm()}>{t('wifi.add')}</button>
      {/if}
    {/if}
    {#if result}
      <div class="join" role="group" aria-label={t('wifi.join.title')}>
        {#if result.status === 'trying'}
          <p role="status">{t('wifi.join.trying', { network: result.network })}</p>
        {:else if result.status === 'joined'}
          <p role="status">{t('wifi.join.joined', { network: result.network })}</p>
        {:else}
          <p class="problem" role="alert">{joinError(result.error, result.network)} {t('wifi.join.again')}</p>
        {/if}
        {#if moving}
          <p role="status">{t('wifi.join.next', { network: moving.network, address: moving.address })}</p>
        {/if}
        {#if result.status !== 'trying'}
          <button type="button" class="btn" onclick={dismiss}>{t('wifi.join.dismiss')}</button>
        {/if}
      </div>
    {/if}
    {#if !locked && wifi.connection === 'hotspot' && !joining && result?.status !== 'trying'}
      <button type="button" class="btn" onclick={openJoin}>{t('wifi.join.button')}</button>
    {/if}
    {#if joining && !locked}
      <form class="add" {@attach reveal} onsubmit={(e) => { e.preventDefault(); join() }}>
        <strong>{t('wifi.join.title')}</strong>
        <small>{t('wifi.join.explain')}</small>
        {#if jNearby.length > 0}
          <fieldset>
            <legend>{t('wifi.nearby')}</legend>
            <small>{t('wifi.join.outdated')}</small>
            {#each jNearby as n (n.name)}
              <label class="choice">
                <input type="radio" name="join-network" value={n.name} disabled={!n.supported} bind:group={jName} />
                <span class="name">{n.name}</span>
                <small>{t('wifi.signal', { percent: String(n.signal) })}, {n.secured ? t('wifi.secured') : t('wifi.open')}</small>
                {#if !n.supported}<small>{t('wifi.unsupported')}</small>{/if}
              </label>
            {/each}
          </fieldset>
        {:else}
          <small>{t('wifi.join.outdated')}</small>
        {/if}
        <label class="field">
          <span>{t('wifi.name')}</span>
          <input type="text" bind:value={jName} maxlength="32" autocomplete="off" autocapitalize="off" spellcheck="false" />
          <small>{t('wifi.nameHint')}</small>
        </label>
        <label class="field">
          <span>{t('wifi.password')}</span>
          <input type={jVisible ? 'text' : 'password'} bind:value={jPassword} maxlength="63" autocomplete="off" autocapitalize="off" spellcheck="false" />
          <small>{jChosen ? (jChosen.secured ? t('wifi.passwordHint') : t('wifi.passwordOpen')) : t('wifi.passwordHint')}</small>
        </label>
        <label class="check"><input type="checkbox" bind:checked={jVisible} /> {t('wifi.show')}</label>
        {#if jRefused}<p class="problem" role="alert">{reason(jRefused)}</p>{/if}
        <div class="actions">
          <button type="button" class="btn" onclick={() => (joining = false)}>{t('settings.cancel')}</button>
          <button type="submit" class="btn primary" disabled={jBusy || jName === ''}>{t('wifi.join.go')}</button>
        </div>
      </form>
    {/if}
    {#if !locked && hotspot?.available}
      <div class="hotspot" role="group" aria-label={t('wifi.hotspot.title')}>
        <strong>{t('wifi.hotspot.title')}</strong>
        <p role="status">{hotspot.enabled ? t('wifi.hotspot.on') : t('wifi.hotspot.off')}</p>
        {#if !hotspot.password_set}
          <p class="problem" role="alert">{t('wifi.hotspot.noPassword')}</p>
        {/if}
        <button type="button" class="btn"
          onclick={() => (hotspot.enabled ? (hsConfirm = 'off') : turn(true))}>{hotspot.enabled ? t('wifi.hotspot.turnOff') : t('wifi.hotspot.turnOn')}</button>
        <form class="add" onsubmit={(e) => { e.preventDefault(); askPassword() }}>
          <label class="field">
            <span>{hotspot.password_set ? t('wifi.hotspot.newPassword') : t('wifi.hotspot.password')}</span>
            <input type={hsVisible ? 'text' : 'password'} bind:value={hsPassword} maxlength="63" autocomplete="off" autocapitalize="off" spellcheck="false" />
            <small>{t('wifi.passwordHint')}</small>
          </label>
          <label class="check"><input type="checkbox" bind:checked={hsVisible} /> {t('wifi.show')}</label>
          {#if wifi?.connection === 'hotspot'}<small>{t('wifi.hotspot.restartNote')}</small>{/if}
          {#if hsRefused}<p class="problem" role="alert">{hsReason(hsRefused)}</p>{/if}
          {#if hsDone}<p role="status">{t('wifi.hotspot.passwordSaved')}</p>{/if}
          <button type="submit" class="btn primary" disabled={hsPassword === ''}>{t('wifi.hotspot.savePassword')}</button>
        </form>
        <small>{t('wifi.hotspot.mobileData')}</small>
      </div>
    {/if}
    {#if hsConfirm}
      <div class="sheet" {@attach reveal} role="alertdialog" aria-label={hsConfirm === 'off' ? t('wifi.hotspot.offQuestion') : t('wifi.hotspot.restartQuestion')}>
        <p><strong>{hsConfirm === 'off' ? t('wifi.hotspot.offQuestion') : t('wifi.hotspot.restartQuestion')}</strong></p>
        <p>{hsConfirm === 'off' ? t('wifi.hotspot.offWarning') : t('wifi.hotspot.restartWarning')}</p>
        <div class="actions">
          <button type="button" class="btn" onclick={() => (hsConfirm = null)}>{t('settings.cancel')}</button>
          <button type="button" class="btn danger" onclick={() => (hsConfirm === 'off' ? turn(false) : changePassword())}>{hsConfirm === 'off' ? t('wifi.hotspot.turnOff') : t('wifi.hotspot.savePassword')}</button>
        </div>
      </div>
    {/if}
    {#if saved}<p {@attach reveal} role="status">{t('wifi.saved', { network: saved })}</p>{/if}
    {#if adding}
      <form class="add" {@attach reveal} onsubmit={(e) => { e.preventDefault(); save() }}>
        <strong>{replacing ? t('wifi.change', { network: name }) : t('wifi.add')}</strong>
        {#if !replacing}
          {#if nearby.length > 0}
            <fieldset>
              <legend>{t('wifi.nearby')}</legend>
              {#each nearby as n (n.name)}
                <label class="choice">
                  <input type="radio" name="network" value={n.name} disabled={!n.supported} bind:group={name} />
                  <span class="name">{n.name}</span>
                  <small>{t('wifi.signal', { percent: String(n.signal) })}, {n.secured ? t('wifi.secured') : t('wifi.open')}</small>
                  {#if !n.supported}<small>{t('wifi.unsupported')}</small>{/if}
                </label>
              {/each}
            </fieldset>
          {/if}
          <label class="field">
            <span>{t('wifi.name')}</span>
            <input type="text" bind:value={name} maxlength="32" autocomplete="off" autocapitalize="off" spellcheck="false" />
            <small>{t('wifi.nameHint')}</small>
          </label>
        {/if}
        <label class="field">
          <span>{t('wifi.password')}</span>
          <input type={visible ? 'text' : 'password'} bind:value={password} maxlength="63" autocomplete="off" autocapitalize="off" spellcheck="false" />
          <small>{needsPassword ? t('wifi.passwordHint') : t('wifi.passwordOpen')}</small>
        </label>
        <label class="check"><input type="checkbox" bind:checked={visible} /> {t('wifi.show')}</label>
        {#if refused}<p class="problem" role="alert">{reason(refused)}</p>{/if}
        <small>{t('wifi.notTried')}</small>
        <div class="actions">
          <button type="button" class="btn" onclick={() => (adding = false)}>{t('settings.cancel')}</button>
          <button type="submit" class="btn primary" disabled={saving || name === ''}>{t('wifi.save')}</button>
        </div>
      </form>
    {/if}
    {#if confirming}
      <div class="sheet" {@attach reveal} role="alertdialog" aria-label={t('wifi.removeQuestion', { network: confirming })}>
        <p><strong>{t('wifi.removeQuestion', { network: confirming })}</strong></p>
        <p>{t('wifi.removeInUse')}</p>
        <div class="actions">
          <button type="button" class="btn" onclick={() => (confirming = null)}>{t('settings.cancel')}</button>
          <button type="button" class="btn danger" onclick={() => remove(confirming!)}>{t('wifi.removeConfirm')}</button>
        </div>
      </div>
    {/if}
    {#if failed}<p class="problem" role="alert">{t('wifi.failed')}</p>{/if}
  {/if}
</section>
