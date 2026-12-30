<script lang="ts">
  // PROTOTYPE: a scroll area whose bar is always visible. Phones hide their own until you scroll.
  import type { Snippet } from 'svelte'
  let { children, cls }: { children: Snippet; cls: string } = $props()
  let bar = $state({ top: 0, height: 0 })
  function track(node: HTMLElement) {
    const update = () => {
      const { scrollTop, scrollHeight, clientHeight } = node
      bar = scrollHeight > clientHeight + 1 ? { top: (scrollTop / scrollHeight) * clientHeight, height: (clientHeight / scrollHeight) * clientHeight } : { top: 0, height: 0 }
    }
    const seen = new ResizeObserver(update)
    seen.observe(node)
    seen.observe(node.firstElementChild!)
    node.addEventListener('scroll', update)
    return () => { seen.disconnect(); node.removeEventListener('scroll', update) }
  }
</script>

<div class="p-scrollbox">
  <div class={cls} {@attach track}><div>{@render children()}</div></div>
  {#if bar.height}<i class="p-thumb" style:top="{bar.top}px" style:height="{bar.height}px"></i>{/if}
</div>
