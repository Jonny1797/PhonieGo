<script lang="ts">
  // PROTOTYPE: name (only if none was picked) and password. The rule about the length only shows up after a wrong entry.
  import { t } from '../i18n'
  import { p } from './texts'
  import { reason, reveal } from './store.svelte'
  import Ico from './Ico.svelte'

  let { network, secured = true, label, note = '', submit, onsubmit, oncancel }: {
    network?: string; secured?: boolean; label?: string; note?: string; submit: string
    onsubmit: (name: string, password: string) => Promise<string | undefined | void>; oncancel?: () => void
  } = $props()
  let name = $state('')
  let password = $state('')
  let visible = $state(false)
  let busy = $state(false)
  let error = $state('')
  const typed = $derived(network === undefined)

  async function go(e: Event) {
    e.preventDefault()
    if (typed && !name) return void (error = 'name_required')
    if (secured && !typed && !password) return void (error = 'password_required')
    if (password && password.length < 8) return void (error = 'password_too_short')
    busy = true
    error = (await onsubmit(network ?? name, password)) || ''
    busy = false
  }
  function start(node: HTMLElement) {
    node.querySelector('input')?.focus({ preventScroll: true })
    reveal(node)
  }
</script>

<form class="p-form" onsubmit={go} {@attach start} novalidate>
  {#if typed}
    <small>{p('otherHint')}</small>
    <label><span>{t('wifi.name')}</span>
      <input type="text" bind:value={name} oninput={() => (error = '')} maxlength="32" autocomplete="off" autocapitalize="off" spellcheck="false" /></label>
  {/if}
  {#if secured || typed}
    <label><span>{label ?? (typed ? p('pwOptional') : t('wifi.password'))}</span>
      <span class="p-pw" class:bad={error}>
        <input type={visible ? 'text' : 'password'} bind:value={password} oninput={() => (error = '')} maxlength="63"
          autocomplete="off" autocapitalize="off" spellcheck="false" aria-invalid={!!error} />
        <button type="button" class="p-icon" aria-label={p(visible ? 'hide' : 'show')} onclick={() => (visible = !visible)}><Ico name={visible ? 'eyeoff' : 'eye'} /></button>
      </span></label>
  {/if}
  {#if error}<p class="p-error" role="alert">{reason(error)}</p>{/if}
  {#if note}<small>{note}</small>{/if}
  <div class="p-actions">
    {#if oncancel}<button type="button" class="btn" onclick={oncancel}>{t('settings.cancel')}</button>{/if}
    <button type="submit" class="btn primary" disabled={busy}>{submit}</button>
  </div>
</form>
