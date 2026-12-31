<script lang="ts">
  // The Wi-Fi section of Settings: the connection, the known networks, the networks nearby and the hotspot.
  // Whatever a button opens unfolds directly below its row.
  import { box } from './box.svelte'
  import { t } from './i18n'
  import { pin } from './pin.svelte'
  import Icon from './Icon.svelte'
  import Signal from './Signal.svelte'

  type Known = { name: string; in_use: boolean }
  type Nearby = { name: string; signal: number; security: string; secured: boolean; supported: boolean }

  const wifi = $derived(box.state.wifi)
  const inHotspot = $derived(wifi?.connection === 'hotspot')
  /** A locked browser doesn't ask for the list: the PIN sheet would open on its own. */
  const locked = $derived(pin.status.set && !pin.status.unlocked)
  let known = $state<Known[] | null>(null)
  let nearby = $state<Nearby[]>([])
  let searching = $state(false)
  let failed = $state(false)

  /** Scrolls to what a button has just opened: it may be below the screen or under the player bar. */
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

  async function search() {
    searching = true
    try {
      const r = await fetch('api/wifi/nearby', { cache: 'no-store' })
      if (r.ok) nearby = await r.json()
    } catch {
      /* the name can still be typed */
    }
    searching = false
  }

  // The lists are read again whenever the connection changes.
  $effect(() => {
    if (!wifi?.manageable || locked) return
    void [wifi.connection, wifi.network]
    load()
    search()
  })

  const nearbyOf = (name: string) => nearby.find((n) => n.name === name)
  const isKnown = (name: string) => !!known?.some((k) => k.name === name)
  /** Known networks are in their own list, except in the hotspot: there, picking one joins it. */
  const unknownNearby = $derived(nearby.filter((n) => inHotspot || !isKnown(n.name)))

  function reason(code: string) {
    switch (code) {
      case 'name_required': return t('wifi.refused.name_required')
      case 'name_too_long': return t('wifi.refused.name_too_long')
      case 'password_required': return t('wifi.refused.password_required')
      case 'password_too_short': return t('wifi.refused.password_too_short')
      case 'password_too_long': return t('wifi.refused.password_too_long')
      case 'unsupported_network': return t('wifi.refused.unsupported_network')
      case 'wifi_unmanageable': return t('wifi.refused.wifi_unmanageable')
      case 'busy': return t('wifi.join.busy')
      default: return t('wifi.refused.failed')
    }
  }

  /** What tapping a network connects to says: the page may lose the connection. */
  const connectNote = $derived(
    inHotspot ? t('wifi.join.explain') : wifi?.connection === 'connected' ? t('wifi.connectNote') : t('wifi.connectNoteNone'),
  )

  // What is open, and where. Only one thing is open at a time.
  type Open =
    | { kind: 'edit'; name: string; doing: 'menu' | 'key' | 'bin' }
    | { kind: 'connect'; name: string; newPassword?: boolean }
    | { kind: 'nearby'; name: string }
    | { kind: 'other' }
    | { kind: 'hotspot'; doing: 'off' | 'password' | 'restart' }
  let open = $state<Open | null>(null)
  /** The network that was saved without being tried. */
  let saved = $state<string | null>(null)
  const close = () => (open = null)

  // The form that asks for a password, and for a name if the network is not in the list.
  let formName = $state('')
  let formPassword = $state('')
  let formVisible = $state(false)
  let formError = $state<string | null>(null)
  let formBusy = $state(false)

  function openForm(next: Open, name = '') {
    saved = null
    open = next
    formName = name
    formPassword = ''
    formVisible = false
    formError = null
  }

  /** What the box answered to a join from the hotspot: where it will be, so the page can follow it. */
  let moving = $state<{ network: string; address: string } | null>(null)
  const result = $derived(wifi?.join)
  const stillMoving = $derived(moving && result?.status !== 'failed' ? moving : null)

  function joinError(kind: string | undefined, network: string) {
    switch (kind) {
      case 'wrong_password': return t('wifi.join.error.wrong_password', { network })
      case 'not_found': return t('wifi.join.error.not_found', { network })
      case 'no_address': return t('wifi.join.error.no_address', { network })
      default: return t('wifi.join.error.other', { network })
    }
  }

  async function post(path: string, body: Record<string, string>): Promise<{ error?: string; answer?: any }> {
    try {
      const r = await fetch(path, { method: 'POST', body: new URLSearchParams(body) })
      const answer = await r.json().catch(() => ({}))
      return r.ok ? { answer } : { error: answer.error ?? 'failed' }
    } catch {
      return { error: 'failed' }
    }
  }

  /** Connects to a network now. Without a password, a known network uses its stored one. */
  async function connect(name: string, password = '') {
    formBusy = true
    formError = null
    const { error, answer } = await post('api/wifi/join', { name, password })
    formBusy = false
    if (error) return void (formError = error)
    moving = inHotspot ? answer : null
    close()
  }

  async function save(name: string, password: string) {
    formBusy = true
    formError = null
    const { error } = await post('api/wifi/save', { name, password })
    formBusy = false
    if (error) return void (formError = error)
    saved = name
    close()
    await load()
  }

  /** Submits the form of a network: it connects, except under "Other network …" outside the hotspot, which only saves. */
  function submit(e: Event, name: string, saveOnly: boolean) {
    e.preventDefault()
    formError = null
    if (name.trim() === '') return void (formError = 'name_required')
    if (formPassword !== '' && formPassword.length < 8) return void (formError = 'password_too_short')
    if (saveOnly) save(name, formPassword)
    else connect(name, formPassword)
  }

  async function dismiss() {
    moving = null
    await fetch('api/wifi/join/dismiss', { method: 'POST' }).catch(() => {})
  }

  /** After a failed attempt: opens the password field of the network, or asks again if the stored password wasn't the problem. */
  function again(name: string, error?: string) {
    dismiss()
    if (isKnown(name)) openForm({ kind: 'connect', name, newPassword: error === 'wrong_password' }, name)
    else if (nearbyOf(name)) openForm({ kind: 'nearby', name }, name)
    else openForm({ kind: 'other' }, name) // typed, so it has no row of its own
  }

  // Once the phone has left the hotspot it can't reach this page any more: try
  // the box's name until it answers, then go there.
  $effect(() => {
    if (!stillMoving || location.host === stillMoving.address) return
    const url = `http://${stillMoving.address}/`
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

  async function remove(name: string) {
    close()
    const { error } = await post('api/wifi/forget', { name })
    failed = !!error
    await load()
  }

  const hotspot = $derived(wifi?.hotspot)
  let hsPassword = $state('')
  let hsVisible = $state(false)
  let hsRefused = $state<string | null>(null)
  let hsDone = $state(false)

  const hotspotDoing = $derived(open?.kind === 'hotspot' ? open.doing : null)

  /** Opens a part of the hotspot card, or closes it if it is open. */
  function toggleHotspot(doing: 'off' | 'password') {
    hsPassword = ''
    hsVisible = false
    hsRefused = null
    hsDone = false
    open = hotspotDoing === doing ? null : { kind: 'hotspot', doing }
  }

  async function hotspotRequest(body: Record<string, string>): Promise<boolean> {
    hsRefused = null
    hsDone = false
    const { error } = await post('api/wifi/hotspot', body)
    if (error) hsRefused = error
    return !error
  }

  async function turn(on: boolean) {
    close()
    await hotspotRequest({ enabled: String(on) })
  }

  function askPassword(e: Event) {
    e.preventDefault()
    hsRefused = null
    if (hsPassword.length < 8) return void (hsRefused = 'password_too_short')
    if (hsPassword.length > 63) return void (hsRefused = 'password_too_long')
    if (inHotspot) open = { kind: 'hotspot', doing: 'restart' }
    else changePassword()
  }

  async function changePassword() {
    if (await hotspotRequest({ password: hsPassword })) {
      hsPassword = ''
      hsDone = true
      close()
    } else {
      open = { kind: 'hotspot', doing: 'password' } // shows why
    }
  }

  function hsReason(code: string) {
    return code === 'password_too_short'
      ? t('wifi.refused.password_too_short')
      : code === 'password_too_long'
        ? t('wifi.refused.password_too_long')
        : t('wifi.hotspot.failed')
  }

  const hotspotState = $derived(
    !hotspot?.enabled
      ? t('wifi.hotspot.stateOff')
      : !hotspot.password_set
        ? t('wifi.hotspot.stateNoPassword')
        : inHotspot
          ? t('wifi.hotspot.stateOpen', { network: wifi?.network ?? '' })
          : wifi?.connection === 'connected'
            ? t('wifi.hotspot.stateClosedConnected', { network: wifi.network })
            : t('wifi.hotspot.stateClosed'),
  )

  const isOpen = (kind: Open['kind'], name?: string) => open?.kind === kind && (name === undefined || (open as { name?: string }).name === name)
</script>

{#snippet passwordForm(name: string | null, secured: boolean, label: string, submitText: string, note: string, saveOnly: boolean)}
  <form class="ask" {@attach reveal} onsubmit={(e) => submit(e, name ?? formName, saveOnly)} novalidate>
    {#if name === null}
      <small>{t('wifi.otherHint')}</small>
      <label class="field">
        <span>{t('wifi.name')}</span>
        <input type="text" bind:value={formName} maxlength="32" autocomplete="off" autocapitalize="off" spellcheck="false" />
      </label>
    {/if}
    {#if secured || name === null}
      <label class="field">
        <span>{label}</span>
        <span class="pw">
          <input type={formVisible ? 'text' : 'password'} bind:value={formPassword} maxlength="63" autocomplete="off" autocapitalize="off" spellcheck="false" aria-invalid={!!formError} />
          <button type="button" class="icon" aria-label={formVisible ? t('wifi.hide') : t('wifi.show')} onclick={() => (formVisible = !formVisible)}>
            <Icon name={formVisible ? 'eyeoff' : 'eye'} size={20} />
          </button>
        </span>
      </label>
    {/if}
    {#if formError}<p class="problem" role="alert">{reason(formError)}</p>{/if}
    <small>{note}</small>
    <div class="actions">
      <button type="button" class="btn" onclick={close}>{t('settings.cancel')}</button>
      <button type="submit" class="btn primary" disabled={formBusy}>{submitText}</button>
    </div>
  </form>
{/snippet}

<section class="section wifi" aria-labelledby="wifi-title">
  <h2 id="wifi-title">{t('wifi.title')}</h2>
  {#if !wifi?.manageable}
    <small>{t('wifi.unmanageable')}</small>
  {:else}
    <div class="card">
      <div class="line">
        <span class={wifi.connection === 'connected' || inHotspot ? 'accent' : ''}>
          {#if inHotspot}<Icon name="hotspot" size={28} />{:else}<Signal signal={nearbyOf(wifi.network)?.signal ?? (wifi.connection === 'connected' ? 80 : undefined)} />{/if}
        </span>
        <b role="status">{result?.status === 'trying'
            ? t('wifi.notConnected')
            : wifi.connection === 'connected'
              ? t('wifi.connectedTo', { network: wifi.network })
              : inHotspot
                ? t('wifi.inHotspot')
                : t('wifi.notConnected')}</b>
      </div>
      {#if locked}
        <small>{t('wifi.locked')}</small>
        <button type="button" class="btn" onclick={() => pin.ask()}>{t('wifi.unlock')}</button>
      {/if}
    </div>

    {#if result}
      <div class={['card notice', result.status === 'failed' && 'bad']} role="group" aria-label={t('wifi.join.title')} {@attach reveal}>
        <div class="line top">
          <span class="tone"><Icon name={result.status === 'failed' ? 'warn' : result.status === 'trying' ? 'hotspot' : 'check'} /></span>
          <div class="message">
            {#if result.status === 'trying'}
              <p role="status">{t('wifi.join.trying', { network: result.network })}</p>
            {:else if result.status === 'joined'}
              <p role="status">{t('wifi.join.joined', { network: result.network })}</p>
            {:else}
              <p class="problem" role="alert">{joinError(result.error, result.network)}
                {#if wifi.connection === 'connected' && wifi.network !== result.network}{t('wifi.backTo', { network: wifi.network })}
                {:else if inHotspot}{t('wifi.join.again')}{/if}</p>
            {/if}
            {#if stillMoving}
              <p role="status">{t('wifi.join.next', { network: stillMoving.network, address: stillMoving.address })}</p>
            {/if}
          </div>
          {#if result.status !== 'trying'}
            <button type="button" class="icon" aria-label={t('wifi.join.dismiss')} onclick={dismiss}><Icon name="x" /></button>
          {/if}
        </div>
        {#if result.status === 'failed' && !locked}
          <button type="button" class="btn again" onclick={() => again(result.network, result.error)}>{t('wifi.again')}</button>
        {/if}
      </div>
    {/if}

    {#if !locked && known && result?.status !== 'trying'}
      <div class="card" role="group" aria-label={t('wifi.known')}>
        <h3>{t('wifi.known')}</h3>
        <ul class="rows">
          {#each known as n (n.name)}
            <li class={(open?.kind === 'connect' || open?.kind === 'edit') && open.name === n.name ? 'opened' : ''}>
              <div class="row">
                <button type="button" class="tap" disabled={n.in_use} aria-expanded={n.in_use ? undefined : isOpen('connect', n.name)}
                  onclick={() => (isOpen('connect', n.name) ? close() : openForm({ kind: 'connect', name: n.name }))}>
                  <Signal signal={nearbyOf(n.name)?.signal} secured={nearbyOf(n.name)?.secured} />
                  <span class="name">{n.name}{#if n.in_use}<small>{t('wifi.inUse')}</small>{:else if !nearbyOf(n.name) && !inHotspot}<small>{t('wifi.notNearby')}</small>{/if}</span>
                </button>
                {#if isOpen('edit', n.name)}
                  <button type="button" class="icon" aria-label={t('wifi.change', { network: n.name })} onclick={() => openForm({ kind: 'edit', name: n.name, doing: 'key' })}><Icon name="key" /></button>
                  <button type="button" class="icon danger" aria-label={t('wifi.remove', { network: n.name })} onclick={() => (open = { kind: 'edit', name: n.name, doing: 'bin' })}><Icon name="bin" /></button>
                  <button type="button" class="icon" aria-label={t('wifi.done')} onclick={close}><Icon name="x" /></button>
                {:else}
                  <button type="button" class="icon" aria-label={t('wifi.edit', { network: n.name })} onclick={() => (open = { kind: 'edit', name: n.name, doing: 'menu' })}><Icon name="pen" /></button>
                {/if}
              </div>
              {#if open?.kind === 'connect' && open.name === n.name && open.newPassword}
                {@render passwordForm(n.name, true, t('wifi.password'), t('wifi.connect'), connectNote, false)}
              {:else if open?.kind === 'connect' && open.name === n.name}
                <div class="ask" {@attach reveal} role="group" aria-label={t('wifi.connectQuestion', { network: n.name })}>
                  <b>{t('wifi.connectQuestion', { network: n.name })}</b>
                  <p>{connectNote}</p>
                  {#if formError}<p class="problem" role="alert">{reason(formError)}</p>{/if}
                  <div class="actions">
                    <button type="button" class="btn" onclick={close}>{t('settings.cancel')}</button>
                    <button type="button" class="btn primary" disabled={formBusy} onclick={() => connect(n.name)}>{t('wifi.connect')}</button>
                  </div>
                </div>
              {:else if open?.kind === 'edit' && open.name === n.name && open.doing === 'key'}
                {@render passwordForm(n.name, true, t('wifi.password'), t('wifi.save'), t('wifi.notTried'), true)}
              {:else if open?.kind === 'edit' && open.name === n.name && open.doing === 'bin'}
                <div class="ask" {@attach reveal} role="alertdialog" aria-label={t('wifi.removeQuestion', { network: n.name })}>
                  <b>{t('wifi.removeQuestion', { network: n.name })}</b>
                  <p>{t('wifi.removeKnown')}{#if n.in_use}{' '}{t('wifi.removeInUse')}{/if}</p>
                  <div class="actions">
                    <button type="button" class="btn" onclick={close}>{t('settings.cancel')}</button>
                    <button type="button" class="btn danger" onclick={() => remove(n.name)}>{t('wifi.removeConfirm')}</button>
                  </div>
                </div>
              {/if}
            </li>
          {:else}
            <li class="pad"><small>{t('wifi.noneKnown')}</small></li>
          {/each}
          {#if saved}<li class="pad" {@attach reveal} role="status">{t('wifi.saved', { network: saved })}</li>{/if}
        </ul>
      </div>

      <div class="card" role="group" aria-label={t('wifi.nearby')}>
        <div class="line between">
          <h3>{t('wifi.nearby')}</h3>
          {#if !inHotspot}
            <button type="button" class="btn rescan" disabled={searching} onclick={() => { close(); search() }}>
              <Icon name="refresh" size={18} />{searching ? t('wifi.searching') : t('wifi.rescan')}
            </button>
          {/if}
        </div>
        {#if inHotspot}<small>{t('wifi.join.outdated')}</small>{/if}
        <ul class="rows scroll">
          {#each unknownNearby as n (n.name)}
            <li class={isOpen('nearby', n.name) ? 'opened' : ''}>
              <button type="button" class="row tap" disabled={!n.supported} aria-expanded={isOpen('nearby', n.name)}
                onclick={() => (isOpen('nearby', n.name) ? close() : openForm({ kind: 'nearby', name: n.name }, n.name))}>
                <Signal signal={n.signal} secured={n.secured} />
                <span class="name">{n.name}{#if !n.supported}<small>{t('wifi.unsupported')}</small>{:else if isKnown(n.name)}<small>{t('wifi.known.tag')}</small>{/if}</span>
              </button>
              {#if open?.kind === 'nearby' && open.name === n.name}
                {@render passwordForm(n.name, n.secured, t('wifi.password'), t('wifi.connect'), connectNote, false)}
              {/if}
            </li>
          {/each}
        </ul>
        <div class={isOpen('other') ? 'opened' : ''}>
          <button type="button" class="row tap" aria-expanded={isOpen('other')} onclick={() => (isOpen('other') ? close() : openForm({ kind: 'other' }))}>
            <Icon name="plus" /><span class="name">{t('wifi.other')}</span>
          </button>
          {#if open?.kind === 'other'}
            {@render passwordForm(null, true, t('wifi.passwordOptional'), inHotspot ? t('wifi.join.go') : t('wifi.save'), inHotspot ? connectNote : t('wifi.saveOnly'), !inHotspot)}
          {/if}
        </div>
      </div>
    {/if}

    {#if !locked && hotspot?.available}
      <div class="card" role="group" aria-label={t('wifi.hotspot.title')}>
        <h3>{t('wifi.hotspot.title')}</h3>
        <ul class="rows">
          <li class={hotspotDoing === 'off' ? 'opened' : ''}>
            <button type="button" class="row tap" role="switch" aria-checked={hotspot.enabled}
              onclick={() => (hotspot.enabled ? toggleHotspot('off') : turn(true))}>
              <span class="name">{t('wifi.hotspot.allow')}<small>{hotspotState}</small></span>
              <i class={['switch', hotspot.enabled && 'on']}></i>
            </button>
            {#if hotspotDoing === 'off'}
              <div class="ask" {@attach reveal} role="alertdialog" aria-label={t('wifi.hotspot.offQuestion')}>
                <b>{t('wifi.hotspot.offQuestion')}</b>
                <p>{t('wifi.hotspot.offWarning')}</p>
                <div class="actions">
                  <button type="button" class="btn" onclick={close}>{t('settings.cancel')}</button>
                  <button type="button" class="btn danger" onclick={() => turn(false)}>{t('wifi.hotspot.turnOff')}</button>
                </div>
              </div>
            {/if}
          </li>
          <li class={hotspotDoing === 'password' || hotspotDoing === 'restart' ? 'opened' : ''}>
            <button type="button" class="row tap" aria-expanded={hotspotDoing === 'password'} onclick={() => toggleHotspot('password')}>
              <Icon name="key" /><span class="name">{hotspot.password_set ? t('wifi.hotspot.changePassword') : t('wifi.hotspot.setPassword')}</span>
            </button>
            {#if hotspotDoing === 'password'}
              <form class="ask" {@attach reveal} onsubmit={askPassword} novalidate>
                <label class="field">
                  <span>{hotspot.password_set ? t('wifi.hotspot.newPassword') : t('wifi.hotspot.password')}</span>
                  <span class="pw">
                    <input type={hsVisible ? 'text' : 'password'} bind:value={hsPassword} maxlength="63" autocomplete="off" autocapitalize="off" spellcheck="false" aria-invalid={!!hsRefused} />
                    <button type="button" class="icon" aria-label={hsVisible ? t('wifi.hide') : t('wifi.show')} onclick={() => (hsVisible = !hsVisible)}>
                      <Icon name={hsVisible ? 'eyeoff' : 'eye'} size={20} />
                    </button>
                  </span>
                </label>
                {#if hsRefused}<p class="problem" role="alert">{hsReason(hsRefused)}</p>{/if}
                {#if inHotspot}<small>{t('wifi.hotspot.restartNote')}</small>{/if}
                <div class="actions">
                  <button type="button" class="btn" onclick={() => toggleHotspot('password')}>{t('settings.cancel')}</button>
                  <button type="submit" class="btn primary">{t('wifi.save')}</button>
                </div>
              </form>
            {:else if hotspotDoing === 'restart'}
              <div class="ask" {@attach reveal} role="alertdialog" aria-label={t('wifi.hotspot.restartQuestion')}>
                <b>{t('wifi.hotspot.restartQuestion')}</b>
                <p>{t('wifi.hotspot.restartWarning')}</p>
                <div class="actions">
                  <button type="button" class="btn" onclick={close}>{t('settings.cancel')}</button>
                  <button type="button" class="btn danger" onclick={changePassword}>{t('wifi.hotspot.savePassword')}</button>
                </div>
              </div>
            {/if}
          </li>
          {#if hsRefused && hotspotDoing !== 'password'}<li class="pad" {@attach reveal}><p class="problem" role="alert">{hsReason(hsRefused)}</p></li>{/if}
          {#if hsDone}<li class="pad" {@attach reveal} role="status">{t('wifi.hotspot.passwordSaved')}</li>{/if}
          <li class="pad"><small>{t('wifi.hotspot.mobileData')}</small></li>
        </ul>
      </div>
    {/if}
    {#if failed}<p class="problem" role="alert">{t('wifi.failed')}</p>{/if}
  {/if}
</section>
