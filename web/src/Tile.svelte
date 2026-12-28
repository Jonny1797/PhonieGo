<script lang="ts">
  import Icon from './Icon.svelte'

  let { file, title, sub, playLabel, onopen, onplay }: {
    file: string; title: string; sub: string; playLabel: string; onopen: () => void; onplay: () => void
  } = $props()
  // A cover that doesn't load (none exists) leaves the placeholder.
  let missing = $state(false)
</script>

<div class="tile">
  <button class="open" onclick={onopen} aria-label={sub ? `${title}, ${sub}` : title}>
    <div class="cover">
      {#if !missing}
        <img loading="lazy" decoding="async" alt="" src={'api/cover?file=' + encodeURIComponent(file)} onerror={() => (missing = true)} />
      {/if}
      {#if missing}<Icon name="music" size={40} />{/if}
    </div>
    <span class="name cut">{title}</span>
    {#if sub}<small class="cut">{sub}</small>{/if}
  </button>
  <button class="tileplay" aria-label={playLabel} onclick={onplay}><Icon name="play" size={20} /></button>
</div>
