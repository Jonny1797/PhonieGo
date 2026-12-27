<script lang="ts">
  import { box, runScene, variants, type Variant } from './box.svelte'
  import Proto from './Proto.svelte'
  import VariantA from './VariantA.svelte'
  import VariantB from './VariantB.svelte'
  import VariantC from './VariantC.svelte'

  const p = new URLSearchParams(location.search)
  const v = (p.get('variant') ?? 'D').toUpperCase()
  if (v in variants) box.variant = v as Variant
  const t = p.get('theme')
  if (t === 'light' || t === 'dark') box.theme = t
  runScene(p.get('scene') ?? 'card')

  $effect(() => {
    const timer = setInterval(() => box.tick(), 1000)
    return () => clearInterval(timer)
  })
  $effect(() => {
    if (box.theme === 'auto') delete document.documentElement.dataset.theme
    else document.documentElement.dataset.theme = box.theme
  })
</script>

{#if import.meta.env.DEV}<Proto />{/if}
<main>
  {#if box.variant === 'A'}<VariantA />{:else if box.variant === 'B'}<VariantB />{:else}<VariantC grid={box.variant === 'D'} />{/if}
</main>

<style>
  :global(#app) { display: flex; flex-direction: column; height: 100dvh; }
  main { flex: 1; min-height: 0; width: 100%; max-width: 430px; margin: 0 auto; position: relative; overflow: hidden; }
</style>
