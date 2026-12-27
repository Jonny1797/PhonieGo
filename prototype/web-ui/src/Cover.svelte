<script lang="ts">
  import type { CoverArt } from './library'
  // Generated covers instead of copyrighted ones. No art = the state "no cover".
  let { art, class: cls = '' }: { art: CoverArt | null; class?: string } = $props()
  const [a, b, c] = $derived(art?.c ?? ['', '', ''])
  const m = $derived(art?.motif)
</script>

<svg viewBox="0 0 100 100" class={cls} preserveAspectRatio="xMidYMid slice" aria-hidden="true">
  {#if !art}
    <rect width="100" height="100" fill="light-dark(#d9dae0, #34353d)" />
    <g fill="light-dark(#9a9ca8, #6d6f7c)"><circle cx="39" cy="66" r="9" /><circle cx="65" cy="60" r="9" /><path d="M44 66V34l30-7v33h-4V37l-22 5v24z" /></g>
  {:else}
    <rect width="100" height="100" fill={a} />
    {#if m === 'moon'}
      <circle cx="58" cy="36" r="21" fill={b} /><circle cx="67" cy="30" r="18" fill={a} />
      <path d="M0 74q12-7 25 0t25 0 25 0 25 0v26H0z" fill={c} /><path d="M26 66h44l-9 15H36z" fill={b} />
      <g fill={b}><circle cx="18" cy="22" r="1.6" /><circle cx="28" cy="42" r="1.2" /><circle cx="84" cy="52" r="1.6" /><circle cx="86" cy="14" r="1.3" /></g>
    {:else if m === 'boat'}
      <circle cx="78" cy="24" r="10" fill={c} /><path d="M48 14v48H20z" fill={b} /><path d="M53 24v38h24z" fill={b} opacity=".75" />
      <path d="M14 66h72L74 84H28z" fill={c} /><path d="M0 82q12-6 25 0t25 0 25 0 25 0v18H0z" fill={b} opacity=".9" />
    {:else if m === 'whale'}
      <path d="M10 62c0-24 22-34 42-30 18 4 22 18 34 14l4-12 6 10-4 14c-4 18-22 26-44 26S10 80 10 62z" fill={b} />
      <path d="M12 68c18 8 46 10 70 0-8 12-20 16-34 16S16 80 12 68z" fill={c} /><circle cx="28" cy="54" r="3" fill={a} />
      <path d="M36 28c0-8-8-8-10-14M36 28c0-8 8-8 10-14" stroke={b} stroke-width="3" fill="none" stroke-linecap="round" />
    {:else if m === 'mountain'}
      <circle cx="72" cy="26" r="11" fill={c} /><path d="M-6 100 34 28l40 72z" fill={b} /><path d="M34 28 22 50l8-3 5 6 6-6 6 4z" fill={c} /><path d="M44 100l26-42 40 42z" fill={c} opacity=".75" />
    {:else if m === 'fox'}
      <path d="M18 20l20 14h24l20-14-2 34-30 34-30-34z" fill={b} /><path d="M20 54l22 6 8 28zM80 54l-22 6-8 28z" fill={c} />
      <circle cx="37" cy="52" r="3.4" fill={a} /><circle cx="63" cy="52" r="3.4" fill={a} /><circle cx="50" cy="82" r="5" fill={a} />
    {:else if m === 'owl'}
      <path d="M22 18l16 10h24l16-10v44a28 28 0 0 1-56 0z" fill={b} /><circle cx="37" cy="46" r="13" fill={c} /><circle cx="63" cy="46" r="13" fill={c} />
      <circle cx="37" cy="46" r="5" fill={a} /><circle cx="63" cy="46" r="5" fill={a} /><path d="M45 56h10l-5 10z" fill={a} /><path d="M0 90h100v10H0z" fill={c} />
    {:else if m === 'rocket'}
      <circle cx="16" cy="84" r="30" fill={c} /><g transform="rotate(32 56 44)"><path d="M56 8c14 12 16 32 12 50H44c-4-18-2-38 12-50z" fill={b} /><path d="M44 46 32 64l13-3zM68 46l12 18-13-3z" fill={c} /><circle cx="56" cy="34" r="6" fill={a} /><path d="M49 61h14l-7 20z" fill={c} /></g>
      <g fill={b}><circle cx="16" cy="20" r="1.6" /><circle cx="30" cy="34" r="1.2" /><circle cx="86" cy="80" r="1.8" /></g>
    {:else if m === 'lighthouse'}
      <path d="M50 26 0 8v32zM50 26l50-18v32z" fill={b} opacity=".45" /><path d="M42 34h16l6 52H36z" fill={b} /><path d="M40 50h20l1.500 12h-23zM37.500 74h25l1.500 12H36z" fill={c} />
      <path d="M43 20h14v14H43z" fill={c} /><path d="M40 20l10-9 10 9z" fill={b} /><path d="M0 84q12-5 25 0t25 0 25 0 25 0v16H0z" fill={c} />
    {:else if m === 'dragon'}
      <path d="M20 86c-6-34 10-58 38-58 16 0 26 10 26 20s-10 14-22 14c-8 0-8 8-4 24z" fill={b} /><path d="M30 34l2-16 9 11 6-14 7 13 10-10v14z" fill={c} />
      <circle cx="60" cy="42" r="3.600" fill={a} /><circle cx="78" cy="46" r="1.800" fill={a} /><path d="M80 62c10 2 10 10 18 12-10 6-22 0-18-12z" fill="#ff7a3d" /><path d="M0 86h100v14H0z" fill={c} />
    {:else if m === 'drum'}
      <path d="M20 44v30c0 8 14 14 30 14s30-6 30-14V44z" fill={c} /><ellipse cx="50" cy="44" rx="30" ry="12" fill={b} />
      <path d="M20 50l15 34 15-28 15 28 15-34" stroke={b} stroke-width="2.500" fill="none" /><path d="M46 42 22 12M56 42l26-28" stroke={b} stroke-width="4" stroke-linecap="round" /><circle cx="22" cy="12" r="5" fill={c} /><circle cx="82" cy="14" r="5" fill={c} />
    {:else if m === 'train'}
      <circle cx="24" cy="20" r="7" fill={b} opacity=".6" /><circle cx="40" cy="14" r="5" fill={b} opacity=".6" /><path d="M14 30h12v18h28V28h32v44H14z" fill={b} /><path d="M61 35h18v15H61z" fill={a} /><path d="M10 68h80v7H10z" fill={c} />
      <g fill={c}><circle cx="26" cy="79" r="9" /><circle cx="49" cy="79" r="9" /><circle cx="75" cy="79" r="9" /></g><path d="M0 88h100v3H0z" fill={b} />
    {:else if m === 'tree'}
      <path d="M46 58h8v32h-8z" fill={c} /><circle cx="50" cy="38" r="24" fill={b} /><circle cx="32" cy="50" r="15" fill={b} /><circle cx="68" cy="50" r="15" fill={b} /><path d="M0 88h100v12H0z" fill={c} />
      <path d="M12 14l-4 12M30 6l-4 12M80 8l-4 12M92 28l-4 12" stroke={b} stroke-width="2" stroke-linecap="round" />
    {:else if m === 'snail'}
      <path d="M12 80c0-8 8-10 16-10h40c6 0 8-6 8-16l-4-14 7 10 6-11-1 17c0 16-6 24-18 24z" fill={b} /><circle cx="42" cy="50" r="24" fill={c} />
      <path d="M42 50c0-6 9-4 8 3-1 9-17 8-17-3 0-15 25-15 25 2" stroke={b} stroke-width="4" fill="none" stroke-linecap="round" /><path d="M0 80h100v3H0z" fill={b} />
    {:else}
      <path d="M50 12l11 25 27 3-20 18 6 27-24-14-24 14 6-27L12 40l27-3z" fill={b} /><circle cx="42" cy="48" r="3" fill={a} /><circle cx="58" cy="48" r="3" fill={a} /><path d="M42 57q8 8 16 0" stroke={a} stroke-width="3" fill="none" stroke-linecap="round" />
      <circle cx="16" cy="18" r="4" fill={c} /><circle cx="86" cy="84" r="5" fill={c} /><circle cx="84" cy="16" r="2.500" fill={c} />
    {/if}
  {/if}
</svg>

<style>svg { display: block; width: 100%; height: 100%; }</style>
