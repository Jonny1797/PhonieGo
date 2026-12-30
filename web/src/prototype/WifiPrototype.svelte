<script lang="ts">
  // PROTOTYPE host: picks the variant from ?variant=. Without it, the current section is shown.
  import './prototype.css'
  import Wifi from '../Wifi.svelte'
  import { t } from '../i18n'
  import { store } from './store.svelte'
  import { view } from './view.svelte'
  import VariantA from './VariantA.svelte'
  import VariantB from './VariantB.svelte'
  import VariantC from './VariantC.svelte'
  import Switcher from './Switcher.svelte'

  const variants = { '0': 'Bisher', A: 'Karten', B: 'Eine Liste', C: 'Kurz + Blatt' }
  const current = $derived(view.variant)
  const View = $derived({ A: VariantA, B: VariantB, C: VariantC }[current])

  $effect(() => {
    if (!store.manageable || store.locked) return
    void [store.wifi?.connection, store.wifi?.network]
    store.load()
    store.scan()
  })
  function change(v: string) {
    view.variant = v
    const url = new URL(location.href)
    url.searchParams.set('variant', v)
    history.replaceState(null, '', url)
  }
  const top = (node: HTMLElement) => { setTimeout(() => node.scrollIntoView({ block: 'start' }), 300) }
</script>

<div class="p-top-anchor" {@attach top}>
  {#if !View}
    {#key store.epoch}<Wifi />{/key}
  {:else}
    <section class="proto" aria-labelledby="wifi-title">
      <h2 id="wifi-title">{t('wifi.title')}</h2>
      {#if !store.manageable}<div class="p-card"><small class="p-pad">{t('wifi.unmanageable')}</small></div>
      {:else}{#key store.epoch}<View />{/key}{/if}
    </section>
  {/if}
</div>
{#if import.meta.env.DEV}<Switcher {variants} {current} {change} />{/if}
