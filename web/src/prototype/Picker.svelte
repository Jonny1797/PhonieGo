<script lang="ts">
  // PROTOTYPE: the networks nearby in a box that scrolls. The password opens below the one that was picked. Used by A and B.
  import { t } from '../i18n'
  import { p } from './texts'
  import { store } from './store.svelte'
  import Signal from './Signal.svelte'
  import Ico from './Ico.svelte'
  import PwForm from './PwForm.svelte'
  import Scroll from './Scroll.svelte'

  let { connect = false, hideKnown = false, first = null, ondone }: { /** Variant A: connect at once, and offer to search again. */ connect?: boolean; hideKnown?: boolean; first?: string | null; ondone: (name: string) => void } = $props()
  // svelte-ignore state_referenced_locally
  let open = $state<string | null>(first && store.signal(first) ? first : null)
  // svelte-ignore state_referenced_locally
  let other = $state(!!first && !store.signal(first))
  const isKnown = (n: string) => store.known.some((k) => k.name === n)
  const list = $derived(store.nearby.filter((n) => !hideKnown || !isKnown(n.name)))
  const now = $derived(connect || store.inHotspot)
  const submit = $derived(now ? t('wifi.join.go') : t('wifi.save'))
  const note = $derived(store.inHotspot ? t('wifi.join.explain') : !connect ? t('wifi.notTried') : store.wifi?.connection === 'connected' ? p('connectNote') : p('connectNoteNone'))

  async function use(name: string, password: string) {
    // A change takes a while: the notice above shows it, and this list closes.
    if (connect && !store.inHotspot && !other) { ondone(name); store.connect(name, password); return }
    const error = await store.use(name, password)
    if (!error) { open = null; other = false; ondone(name) }
    return error
  }
</script>

{#if store.inHotspot}<small class="p-pad">{p('outdated')}</small>
{:else if connect}
  <div class="p-row p-near"><b class="p-name">{t('wifi.nearby')}</b>
    <button type="button" class="btn p-rescan" class:busy={store.loading} disabled={store.loading} onclick={() => { open = null; store.rescan() }}><Ico name="refresh" size={18} />{p(store.loading ? 'searching' : 'rescan')}</button></div>
{/if}
<Scroll cls="p-scroll"><ul>
  {#each list as n (n.name)}
    <li class:p-open={open === n.name}>
      <button type="button" class="p-row" disabled={!n.supported} aria-expanded={open === n.name}
        onclick={() => { open = open === n.name ? null : n.name; other = false }}>
        <Signal signal={n.signal} secured={n.secured} />
        <span class="p-name">{n.name}</span>
        {#if !n.supported}<small>{p('unsupported')}</small>{:else if isKnown(n.name)}<small>{p('known')}</small>{/if}
      </button>
      {#if open === n.name}
        <PwForm network={n.name} secured={n.secured} {submit} {note} onsubmit={use} oncancel={() => (open = null)} />
      {/if}
    </li>
  {/each}
</ul></Scroll>
<div class="p-after" class:p-open={other}>
  <button type="button" class="p-row" aria-expanded={other} onclick={() => { other = !other; open = null }}>
    <span class="p-lead"><Ico name="plus" /></span><span class="p-name">{p('other')}</span>
  </button>
  {#if other}<PwForm submit={store.inHotspot ? submit : t('wifi.save')} note={store.inHotspot ? note : p('saveOnly')} onsubmit={use} oncancel={() => (other = false)} />{/if}
</div>
