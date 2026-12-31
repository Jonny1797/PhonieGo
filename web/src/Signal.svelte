<script lang="ts">
  // Signal strength as arcs, with a lock when a password is needed. No signal: not nearby.
  import { t } from './i18n'
  let { signal, secured = false, size = 28 }: { signal?: number; secured?: boolean; size?: number } = $props()
  const level = $derived(signal === undefined ? 0 : signal >= 70 ? 4 : signal >= 45 ? 3 : signal >= 20 ? 2 : 1)
  const on = (n: number) => (level >= n ? 1 : 0.22)
</script>

<svg width={size} height={size} viewBox="0 0 28 28" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round"
  style="flex:none;display:block" role={level ? 'img' : undefined} aria-hidden={level ? undefined : 'true'}
  aria-label={level ? t(secured ? 'wifi.signalSecured' : 'wifi.signalOpen', { level: String(level) }) : undefined}>
  <path d="M3 10.500a16 16 0 0 1 22 0" opacity={on(4)} />
  <path d="M6.700 14.500a10.600 10.600 0 0 1 14.600 0" opacity={on(3)} />
  <path d="M10.300 18.400a5.300 5.300 0 0 1 7.400 0" opacity={on(2)} />
  <circle cx="14" cy="22" r="1.900" fill="currentColor" stroke="none" opacity={on(1)} />
  {#if secured}
    <rect x="15.500" y="14" width="12.500" height="14" rx="3" fill="var(--surface)" stroke="none" />
    <rect x="17.500" y="19.500" width="9" height="7" rx="1.600" fill="currentColor" stroke="none" />
    <path d="M19.500 19.500v-1.700a2.500 2.500 0 0 1 5 0v1.700" stroke-width="1.700" />
  {/if}
</svg>
