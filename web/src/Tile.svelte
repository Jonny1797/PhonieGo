<script lang="ts">
  import Icon from './Icon.svelte'
  import { t } from './i18n'

  let { file, title, sub, playLabel, onopen, onplay, choose = false }: {
    file: string; title: string; sub: string; playLabel: string; onopen: () => void; onplay: () => void; choose?: boolean
  } = $props()
  // A cover that doesn't load (none exists) leaves the placeholder.
  let missing = $state(false)
</script>

<div class="tile">
  <button type="button" class="open" onclick={onopen} aria-label={sub ? `${title}, ${sub}` : title}>
    <div class="cover">
      {#if !missing}
        <img loading="lazy" decoding="async" alt="" src={'api/cover?file=' + encodeURIComponent(file)} onerror={() => (missing = true)} />
      {/if}
      {#if missing}<Icon name="music" size={40} />{/if}
    </div>
    <span class="name cut">{title}</span>
    {#if sub}<small class="cut">{sub}</small>{/if}
  </button>
  {#if choose}
    <button type="button" class="tilechoose" aria-label={playLabel} onclick={onplay}>{t('music.choose')}</button>
  {:else}
    <button class="tileplay" aria-label={playLabel} onclick={onplay}><Icon name="play" size={20} /></button>
  {/if}
</div>
