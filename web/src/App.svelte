<script lang="ts">
  import { box } from './box.svelte'
  import { t } from './i18n'
  import Player from './Player.svelte'
  import Music from './Music.svelte'
  import Cards from './Cards.svelte'
  import Bar from './Bar.svelte'

  const screens = ['player', 'music', 'cards', 'settings'] as const
  let screen = $state<(typeof screens)[number]>(current())

  function current() {
    const h = location.hash.replace('#/', '')
    return (screens as readonly string[]).includes(h) ? (h as (typeof screens)[number]) : 'player'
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
  {#if !box.connected}<div class="offline" role="status">{t('offline')}</div>{/if}
  <main>
    {#if screen === 'player'}
      <Player />
    {:else if screen === 'music'}
      <Music />
    {:else if screen === 'cards'}
      <Cards />
    {:else}
      <p class="placeholder">{t('placeholder')}</p>
    {/if}
  </main>
  {#if screen !== 'player'}<Bar />{/if}
</div>
