<script lang="ts">
  import { box } from './box.svelte'
  import Icon from './Icon.svelte'

  let { label, size = 96 }: { label: string; size?: number } = $props()
</script>

<div class="cover" role="img" aria-label={label} data-testid="cover">
  {#if box.cover}<img src={box.cover} alt="" />{:else}<Icon name="music" size={size} />{/if}
</div>
