<script lang="ts">
  const paths: Record<string, string> = {
    play: 'M7 4.5v15a1 1 0 0 0 1.5.85l12-7.5a1 1 0 0 0 0-1.7l-12-7.5A1 1 0 0 0 7 4.5z',
    pause: 'M6 4h4.5v16H6zM13.5 4H18v16h-4.5z',
    next: 'M5 5v14l10-7zM16 5h3v14h-3z',
    prev: 'M19 5v14L9 12zM5 5h3v14H5z',
    music: 'M9 18V6l11-2v12M9 18a3 3 0 1 1-6 0 3 3 0 0 1 6 0zM20 16a3 3 0 1 1-6 0 3 3 0 0 1 6 0z',
    vol: 'M4 9.5v5h3.5L12 18.5v-13L7.5 9.5zM15.5 9a4.2 4.2 0 0 1 0 6M18 6.5a8 8 0 0 1 0 11',
    mute: 'M4 9.5v5h3.5L12 18.5v-13L7.5 9.5zM16 9.500l5 5M21 9.500l-5 5',
    repeat: 'M17 2l4 4-4 4M3 11V9a3 3 0 0 1 3-3h15M7 22l-4-4 4-4M21 13v2a3 3 0 0 1-3 3H3',
    repeatOne: 'M17 2l4 4-4 4M3 11V9a3 3 0 0 1 3-3h15M7 22l-4-4 4-4M21 13v2a3 3 0 0 1-3 3H3M11 10l1.500-1v7',
    shuffle: 'M3 7h3.500c5 0 6 10 11 10H21M3 17h3.500c1.800 0 3-1.200 4-2.800M13.500 9.800C14.500 8.200 15.700 7 17.500 7H21M18.500 4l2.500 3-2.500 3M18.500 14l2.500 3-2.500 3',
    list: 'M4 6h10M4 12h10M4 18h7M18 5v10',
    back: 'M15 5l-7 7 7 7',
    x: 'M6 6l12 12M18 6L6 18',
    pen: 'M4 20l1-4.5L16.5 4a2.1 2.1 0 0 1 3 3L8.5 19 4 20zM14.5 6l3.5 3.5',
    bin: 'M4 7h16M9 7V4h6v3M6 7l1 13h10l1-13M10 11v5M14 11v5',
    key: 'M12 15.5a4.5 4.5 0 1 1-9 0 4.5 4.5 0 0 1 9 0zM10.7 12.3L20 3M16 7l3 3M13.5 9.5l2 2',
    plus: 'M12 5v14M5 12h14',
    refresh: 'M20 11a8 8 0 0 0-14.500-3.500L4 9M4 4v5h5M4 13a8 8 0 0 0 14.500 3.500L20 15M20 20v-5h-5',
    eye: 'M2 12s3.5-6.5 10-6.5S22 12 22 12s-3.5 6.5-10 6.5S2 12 2 12zM15 12a3 3 0 1 1-6 0 3 3 0 0 1 6 0z',
    eyeoff: 'M2 12s3.5-6.5 10-6.5S22 12 22 12s-3.5 6.5-10 6.5S2 12 2 12zM4 4l16 16',
    hotspot: 'M12 13v7M9.5 20h5M8.5 13.5a5 5 0 0 1 0-6M15.500 13.5a5 5 0 0 0 0-6M5.500 16a9 9 0 0 1 0-11M18.500 16a9 9 0 0 0 0-11M13 10.500a1 1 0 1 1-2 0 1 1 0 0 1 2 0z',
    warn: 'M12 4L2.500 20h19zM12 10v4.500M12 17.300v.1',
    check: 'M5 12.500l5 5L19.500 7',
  }
  const filled = ['play', 'pause', 'next', 'prev']
  let { name, size = 24 }: { name: string; size?: number } = $props()
</script>

<svg width={size} height={size} viewBox="0 0 24 24" aria-hidden="true" style="flex:none;display:block"
  fill={filled.includes(name) ? 'currentColor' : 'none'} stroke={filled.includes(name) ? 'none' : 'currentColor'}
  stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d={paths[name]} /></svg>
