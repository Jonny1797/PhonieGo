<script lang="ts">
  // PROTOTYPE bar, not part of the design: variant, state of the simulated box, language, light/dark.
  import { box } from '../box.svelte'
  import { lang } from '../i18n/lang.svelte'
  import { view } from './view.svelte'
  import { store, presets, type Preset } from './store.svelte'

  let { variants, current, change }: { variants: Record<string, string>; current: string; change: (v: string) => void } = $props()
  let busy = $state(false)
  function step(d: number) {
    const k = Object.keys(variants).sort()
    change(k[(k.indexOf(current) + d + k.length) % k.length])
  }
  async function set(e: Event & { currentTarget: HTMLSelectElement }) {
    view.preset = e.currentTarget.value
    busy = true
    try { await store.preset(view.preset as Preset) } finally { busy = false }
  }
  function key(e: KeyboardEvent) {
    if ((e.target as HTMLElement).closest?.('input, textarea, select, [contenteditable]')) return
    if (e.key === 'ArrowLeft') step(-1)
    if (e.key === 'ArrowRight') step(1)
  }
  $effect(() => { document.documentElement.style.colorScheme = view.dark ? 'dark' : 'light' })
</script>

<svelte:window onkeydown={key} />
<div class="p-switcher">
  <button type="button" aria-label="Vorige Variante" onclick={() => step(-1)}>‹</button>
  <b>{current} {variants[current]}</b>
  <button type="button" aria-label="Nächste Variante" onclick={() => step(1)}>›</button>
  <select aria-label="Zustand" value={view.preset} onchange={set} disabled={busy}>
    <option value="" disabled>Zustand …</option>
    {#each Object.entries(presets) as [k, v]}<option value={k}>{v}</option>{/each}
  </select>
  <button type="button" onclick={() => box.saveSettings({ language: lang.value === 'de' ? 'en' : 'de' })}>{lang.value === 'de' ? 'EN' : 'DE'}</button>
  <button type="button" aria-label="Hell/Dunkel" onclick={() => (view.dark = !view.dark)}>{view.dark ? '☀' : '☾'}</button>
</div>
