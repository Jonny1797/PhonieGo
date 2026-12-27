<script lang="ts">
  // Not part of the designs: switches variants, jumps to states, stands in for the card reader.
  import { box, runScene, scenes, variants, type Variant } from './box.svelte'
  let open = $state(false)
  const keys = Object.keys(variants) as Variant[]
  const groups = [...new Set(scenes.map((s) => s.group))]

  function param(k: string, v: string) {
    const u = new URL(location.href)
    u.searchParams.set(k, v)
    history.replaceState(null, '', u)
  }
  function go(d: number) {
    const v = keys[(keys.indexOf(box.variant) + d + keys.length) % keys.length]
    box.setVariant(v)
    param('variant', v)
  }
  function scene(id: string) { runScene(id); param('scene', id); open = false }
  function theme(t: typeof box.theme) { box.theme = t; param('theme', t) }
  function key(e: KeyboardEvent) {
    if ((e.target as HTMLElement).closest('input, textarea, [contenteditable]')) return
    if (e.key === 'ArrowLeft') go(-1)
    if (e.key === 'ArrowRight') go(1)
  }
  const waiting = $derived(box.assign?.step === 'waiting')
  const summary = $derived(
    [
      `Quelle: ${box.source ?? 'keine'}`, `spielt: ${box.playing ? 'ja' : 'nein'}`, `Karte liegt auf: ${box.cardOn ? 'ja' : 'nein'}`,
      `Titel: ${box.song ? `${box.idx + 1}/${box.list.length}` : 'keiner'}`, `Lautstärke: ${box.volume}`,
      `Zuweisen: ${box.assign ? `${box.assign.step}, ${JSON.stringify(box.assign.opts)}` : 'nein'}`,
    ].join(' · '),
  )
</script>

<svelte:window onkeydown={key} />

<div class="proto">
  <div class="row">
    <button onclick={() => go(-1)} aria-label="Vorige Variante">←</button>
    <b>{box.variant} ({variants[box.variant]})</b>
    <button onclick={() => go(1)} aria-label="Nächste Variante">→</button>
    <button class="wide" aria-expanded={open} onclick={() => (open = !open)}>{open ? 'Schließen' : 'Zustände'}</button>
  </div>
  {#if waiting && !open}
    <div class="row reader">
      <button onclick={() => box.placeCard('new')}>Neue Karte auflegen</button>
      <button onclick={() => box.placeCard('known')}>Registrierte</button>
      <button onclick={() => (box.assign!.left = 1)}>Zeit um</button>
    </div>
  {/if}
  {#if open}
    <div class="panel">
      <h3>Kartenleser</h3>
      <div class="chips">
        <button onclick={() => { box.placeCard('known'); open = false }}>Registrierte Karte auflegen</button>
        <button onclick={() => { box.placeCard('new'); open = false }}>Neue Karte auflegen</button>
        <button onclick={() => { box.removeCard(); open = false }}>Karte wegnehmen</button>
      </div>
      {#each groups as g}
        <h3>{g}</h3>
        <div class="chips">{#each scenes.filter((s) => s.group === g) as s}<button onclick={() => scene(s.id)}>{s.name}</button>{/each}</div>
      {/each}
      <h3>Darstellung</h3>
      <div class="chips">
        {#each [['auto', 'Wie Gerät'], ['light', 'Hell'], ['dark', 'Dunkel']] as const as [t, n]}
          <button class:on={box.theme === t} onclick={() => theme(t)}>{n}</button>
        {/each}
      </div>
      <p>{summary}</p>
    </div>
  {/if}
</div>

<style>
  .proto { position: relative; z-index: 100; flex: none; background: #000; color: #fff; font: 14px/1.3 system-ui, sans-serif; padding-top: env(safe-area-inset-top, 0); }
  .row { display: flex; align-items: center; max-width: 430px; margin: 0 auto; padding: 2px 6px; gap: 4px; }
  .row button { min-width: 44px; height: 40px; text-align: center; border-radius: 8px; }
  .row b { min-width: 84px; text-align: center; }
  .row .wide { margin-left: auto; padding: 0 12px; background: #333; height: 34px; }
  .reader { padding-bottom: 6px; }
  .reader button { flex: 1 1 auto; padding: 0 8px; background: #ffe14d; color: #000; font-weight: 600; font-size: 13px; }
  .panel { position: absolute; left: 0; right: 0; margin: 0 auto; max-width: 430px; max-height: calc(100dvh - 48px); overflow: auto; background: #111; padding: 4px 14px 16px; }
  h3 { font-size: 13px; color: #aaa; margin: 14px 0 6px; font-weight: 500; }
  .chips { display: flex; flex-wrap: wrap; gap: 6px; }
  .chips button { min-height: 40px; padding: 0 12px; background: #2c2c2c; border-radius: 8px; }
  .chips .on { background: #fff; color: #000; }
  p { margin-top: 16px; font-size: 13px; color: #aaa; overflow-wrap: anywhere; }
</style>
