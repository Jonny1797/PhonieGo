<script lang="ts">
  import { box } from './box.svelte'
  import { t } from './i18n'
  import Player from './Player.svelte'
  import Music from './Music.svelte'
  import Cards from './Cards.svelte'
  import Settings from './Settings.svelte'
  import Bar from './Bar.svelte'
  import PinSheet from './PinSheet.svelte'
  import { pin } from './pin.svelte'

  const screens = ['player', 'music', 'cards', 'settings'] as const
  let screen = $state<(typeof screens)[number]>(current())

  function current() {
    const h = location.hash.replace('#/', '')
    return (screens as readonly string[]).includes(h) ? (h as (typeof screens)[number]) : 'player'
  }

  // Another browser may have set, changed or removed the PIN.
  $effect(() => { box.state.pin_set; pin.refresh() })

  function accept() {
    box.registering = box.state.unknown_card
    location.hash = '#/cards'
  }
</script>

<svelte:window onhashchange={() => (screen = current())} />

<div class="shell"
  style:--accent-l={box.accents.light.accent} style:--accent-d={box.accents.dark.accent}
  style:--on-l={box.accents.light.onAccent} style:--on-d={box.accents.dark.onAccent}>
  <nav class="tabs">
    {#each screens as name}
      <a href={`#/${name}`} aria-current={screen === name ? 'page' : undefined}>{t(`tab.${name}`)}</a>
    {/each}
  </nav>
  {#if box.state.unknown_card}
    <div class="offer" role="region" aria-label={t('offer.title')}>
      <span>{t('offer.text', { id: box.state.unknown_card })}</span>
      <button class="btn primary" onclick={accept}>{t('offer.register')}</button>
      <button class="btn" onclick={box.dismissUnknown}>{t('offer.dismiss')}</button>
    </div>
  {/if}
  {#if !box.connected}<div class="offline" role="status">{t('offline')}</div>{/if}
  <main>
    {#if screen === 'player'}
      <Player />
    {:else if screen === 'music'}
      <Music />
    {:else if screen === 'cards'}
      <Cards />
    {:else}
      <Settings />
    {/if}
  </main>
  {#if screen !== 'player'}<Bar />{/if}
  <PinSheet />
</div>
