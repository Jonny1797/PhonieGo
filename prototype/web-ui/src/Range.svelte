<script lang="ts">
  // Style with --track, --fill, --h (track height) and --thumb (size) from the variant.
  let { value, max, label, text, oninput }: { value: number; max: number; label: string; text?: string; oninput: (v: number) => void } = $props()
</script>

<input type="range" min="0" {max} {value} aria-label={label} aria-valuetext={text} style="--p:{(value / max) * 100}%"
  oninput={(e) => oninput(+e.currentTarget.value)} />

<style>
  input { -webkit-appearance: none; appearance: none; width: 100%; height: 44px; margin: 0; background: none; cursor: pointer; display: block; touch-action: pan-y; }
  input::-webkit-slider-runnable-track { height: var(--h, 6px); border-radius: 99px; background: linear-gradient(to right, var(--fill) var(--p), var(--track) var(--p)); }
  input::-moz-range-track { height: var(--h, 6px); border-radius: 99px; background: linear-gradient(to right, var(--fill) var(--p), var(--track) var(--p)); }
  input::-webkit-slider-thumb { -webkit-appearance: none; width: var(--thumb, 18px); height: var(--thumb, 18px); margin-top: calc((var(--h, 6px) - var(--thumb, 18px)) / 2); border-radius: 50%; background: var(--fill); }
  input::-moz-range-thumb { width: var(--thumb, 18px); height: var(--thumb, 18px); border: 0; border-radius: 50%; background: var(--fill); }
</style>
