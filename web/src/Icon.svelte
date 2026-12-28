<script lang="ts">
  const paths: Record<string, string> = {
    play: 'M7 4.5v15a1 1 0 0 0 1.5.85l12-7.5a1 1 0 0 0 0-1.7l-12-7.5A1 1 0 0 0 7 4.5z',
    pause: 'M6 4h4.5v16H6zM13.5 4H18v16h-4.5z',
    next: 'M5 5v14l10-7zM16 5h3v14h-3z',
    prev: 'M19 5v14L9 12zM5 5h3v14H5z',
    music: 'M9 18V6l11-2v12M9 18a3 3 0 1 1-6 0 3 3 0 0 1 6 0zM20 16a3 3 0 1 1-6 0 3 3 0 0 1 6 0z',
    vol: 'M4 9.5v5h3.5L12 18.5v-13L7.5 9.5zM15.5 9a4.2 4.2 0 0 1 0 6M18 6.5a8 8 0 0 1 0 11',
    list: 'M4 6h10M4 12h10M4 18h7M18 5v10',
    back: 'M15 5l-7 7 7 7',
    x: 'M6 6l12 12M18 6L6 18',
  }
  const filled = ['play', 'pause', 'next', 'prev']
  let { name, size = 24 }: { name: string; size?: number } = $props()
</script>

<svg width={size} height={size} viewBox="0 0 24 24" aria-hidden="true" style="flex:none;display:block"
  fill={filled.includes(name) ? 'currentColor' : 'none'} stroke={filled.includes(name) ? 'none' : 'currentColor'}
  stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d={paths[name]} /></svg>
