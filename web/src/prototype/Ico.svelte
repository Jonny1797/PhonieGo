<script lang="ts">
  // PROTOTYPE icons, in the style of ../Icon.svelte.
  const paths: Record<string, string> = {
    pen: 'M4 20l1-4.5L16.5 4a2.1 2.1 0 0 1 3 3L8.5 19 4 20zM14.5 6l3.5 3.5',
    bin: 'M4 7h16M9 7V4h6v3M6 7l1 13h10l1-13M10 11v5M14 11v5',
    key: 'M12 15.5a4.5 4.5 0 1 1-9 0 4.5 4.5 0 0 1 9 0zM10.7 12.3L20 3M16 7l3 3M13.5 9.5l2 2',
    plus: 'M12 5v14M5 12h14',
    refresh: 'M20 11a8 8 0 0 0-14.500-3.500L4 9M4 4v5h5M4 13a8 8 0 0 0 14.500 3.500L20 15M20 20v-5h-5',
    x: 'M6 6l12 12M18 6L6 18',
    back: 'M15 5l-7 7 7 7',
    next: 'M9 5l7 7-7 7',
    eye: 'M2 12s3.5-6.5 10-6.5S22 12 22 12s-3.5 6.5-10 6.5S2 12 2 12zM15 12a3 3 0 1 1-6 0 3 3 0 0 1 6 0z',
    eyeoff: 'M2 12s3.5-6.5 10-6.5S22 12 22 12s-3.5 6.5-10 6.5S2 12 2 12zM4 4l16 16',
    hotspot: 'M12 13v7M9.5 20h5M8.5 13.5a5 5 0 0 1 0-6M15.500 13.5a5 5 0 0 0 0-6M5.500 16a9 9 0 0 1 0-11M18.500 16a9 9 0 0 0 0-11M13 10.500a1 1 0 1 1-2 0 1 1 0 0 1 2 0z',
    warn: 'M12 4L2.500 20h19zM12 10v4.500M12 17.300v.1',
    check: 'M5 12.500l5 5L19.500 7',
  }
  let { name, size = 22 }: { name: string; size?: number } = $props()
</script>

<svg width={size} height={size} viewBox="0 0 24 24" aria-hidden="true" style="flex:none;display:block" fill="none"
  stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d={paths[name]} /></svg>
