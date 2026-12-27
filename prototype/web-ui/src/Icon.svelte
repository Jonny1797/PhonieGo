<script lang="ts" module>
  const line: Record<string, string> = {
    search: 'M11 4a7 7 0 1 0 0 14 7 7 0 0 0 0-14zM20 20l-4-4',
    back: 'M15 5l-7 7 7 7', right: 'M9 5l7 7-7 7', down: 'M5 9l7 7 7-7', up: 'M5 15l7-7 7 7',
    x: 'M6 6l12 12M18 6L6 18', check: 'M5 12.500l4.500 4.500L19 7.500', more: 'M5 12h.01M12 12h.01M19 12h.01',
    menu: 'M4 7h16M4 12h16M4 17h16', list: 'M4 6h10M4 12h10M4 18h7M18 5v10',
    folder: 'M3 7a2 2 0 0 1 2-2h4l2 2.500h8a2 2 0 0 1 2 2V17a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z',
    card: 'M5 4h14a2 2 0 0 1 2 2v12a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2zM8 15a4.500 4.500 0 0 1 0-6M11 13.500a2.500 2.500 0 0 1 0-3',
    music: 'M9 18V6l11-2v12M9 18a3 3 0 1 1-6 0 3 3 0 0 1 6 0zM20 16a3 3 0 1 1-6 0 3 3 0 0 1 6 0z',
    player: 'M12 3a9 9 0 1 0 0 18 9 9 0 0 0 0-18zM10 8.500v7l5.500-3.500z',
    gear: 'M4 7h9M17 7h3M4 17h3M11 17h9M15 5v4M9 15v4',
    shuffle: 'M3 7h3c5 0 7 10 12 10h3M3 17h3c1.800 0 3.200-1.300 4.500-3M13.500 9.500C14.800 8 16.200 7 18 7h3M18.500 4.500L21 7l-2.500 2.500M18.500 14.500L21 17l-2.500 2.500',
    vol: 'M4 9.500v5h3.500L12 18.500v-13L7.500 9.500zM15.500 9a4.200 4.200 0 0 1 0 6M18 6.500a8 8 0 0 1 0 11',
    volLow: 'M4 9.500v5h3.500L12 18.500v-13L7.500 9.500z', upload: 'M12 16V4M7 9l5-5 5 5M4 16v4h16v-4',
  }
  const fill: Record<string, string> = {
    play: 'M7 4.500v15a1 1 0 0 0 1.500.85l12-7.500a1 1 0 0 0 0-1.700l-12-7.500A1 1 0 0 0 7 4.500z',
    pause: 'M6 4h4.500v16H6zM13.500 4H18v16h-4.500z', next: 'M5 5v14l10-7zM16 5h3v14h-3z', prev: 'M19 5v14L9 12zM5 5h3v14H5z',
  }
</script>

<script lang="ts">
  let { name, size = 24 }: { name: string; size?: number } = $props()
</script>

<svg width={size} height={size} viewBox="0 0 24 24" aria-hidden="true" style="flex:none;display:block"
  fill={fill[name] ? 'currentColor' : 'none'} stroke={fill[name] ? 'none' : 'currentColor'}
  stroke-width={name === 'more' ? 3.5 : 2} stroke-linecap="round" stroke-linejoin="round"><path d={fill[name] ?? line[name]} /></svg>
