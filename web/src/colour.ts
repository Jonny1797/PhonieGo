// The player's colour: the main colour of the cover, with its lightness
// adjusted until text on it has a contrast of at least 4.5:1.

export interface Accent { accent: string; onAccent: string }
export interface Accents { light: Accent; dark: Accent }

/** Purple, used when there is no cover or no usable colour. */
export const purple: Accents = {
  light: { accent: '#5b3fd0', onAccent: '#ffffff' },
  dark: { accent: '#b7a6ff', onAccent: '#17122e' },
}

const lightText = '#ffffff'
const darkText = '#17122e'
const minContrast = 4.5

function channel(v: number): number {
  const c = v / 255
  return c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4
}

function luminance([r, g, b]: number[]): number {
  return 0.2126 * channel(r) + 0.7152 * channel(g) + 0.0722 * channel(b)
}

function parse(hex: string): number[] {
  return [1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16))
}

/** The WCAG contrast ratio of two #rrggbb colours. */
export function contrast(a: string, b: string): number {
  const [x, y] = [luminance(parse(a)), luminance(parse(b))]
  return (Math.max(x, y) + 0.05) / (Math.min(x, y) + 0.05)
}

function hsl(h: number, s: number, l: number): string {
  const k = (n: number) => (n + h / 30) % 12
  const a = s * Math.min(l, 1 - l)
  const f = (n: number) => l - a * Math.max(-1, Math.min(k(n) - 3, Math.min(9 - k(n), 1)))
  return '#' + [f(0), f(8), f(4)].map((v) => Math.round(v * 255).toString(16).padStart(2, '0')).join('')
}

/** Moves the lightness from `from` towards `to` until the text on it reads well. */
function fit(h: number, s: number, from: number, to: number, text: string): string {
  const step = Math.sign(to - from) * 0.01
  let l = from
  for (;;) {
    const c = hsl(h, s, l)
    if (contrast(c, text) >= minContrast || Math.abs(l - to) < 0.005) return c
    l += step
  }
}

/** The colours for light and dark mode that belong to a hue and a saturation (0 to 1). */
export function accentsFor(hue: number, saturation: number): Accents {
  const s = Math.min(0.85, Math.max(0.4, saturation))
  return {
    light: { accent: fit(hue, s, 0.5, 0.1, lightText), onAccent: lightText },
    dark: { accent: fit(hue, s, 0.7, 0.95, darkText), onAccent: darkText },
  }
}

/**
 * Finds the main colour in RGBA pixels: the hue with the most colourful
 * pixels. Nearly grey, black or white pixels and transparent ones don't count.
 * Returns null if nothing colourful is left.
 */
export function mainColour(rgba: ArrayLike<number>): { hue: number; saturation: number } | null {
  const bins = 24
  const weight = new Array(bins).fill(0)
  const sat = new Array(bins).fill(0)
  let pixels = 0
  for (let i = 0; i + 3 < rgba.length; i += 4) {
    if (rgba[i + 3] < 128) continue
    pixels++
    const [r, g, b] = [rgba[i] / 255, rgba[i + 1] / 255, rgba[i + 2] / 255]
    const max = Math.max(r, g, b), min = Math.min(r, g, b)
    const l = (max + min) / 2, d = max - min
    if (d === 0 || l < 0.1 || l > 0.92) continue
    const s = d / (1 - Math.abs(2 * l - 1))
    if (s < 0.25) continue
    let h = max === r ? ((g - b) / d) % 6 : max === g ? (b - r) / d + 2 : (r - g) / d + 4
    h = (h * 60 + 360) % 360
    const bin = Math.floor(h / (360 / bins)) % bins
    weight[bin] += s
    sat[bin] += s * s
  }
  // Too few colourful pixels: the cover is grey, black or white in effect.
  const total = weight.reduce((a, b) => a + b, 0)
  if (pixels === 0 || total < pixels * 0.05) return null
  // Neighbouring bins count together, so a hue at the edge of a bin isn't split.
  let best = 0, bestW = -1
  for (let i = 0; i < bins; i++) {
    const w = weight[i] + weight[(i + 1) % bins] + weight[(i + bins - 1) % bins]
    if (w > bestW) { best = i; bestW = w }
  }
  const w = weight[best]
  return { hue: (best + 0.5) * (360 / bins), saturation: w > 0 ? sat[best] / w : 0.6 }
}

/** The colours to use for a cover's pixels. */
export function accentsOf(rgba: ArrayLike<number>): Accents {
  const c = mainColour(rgba)
  return c ? accentsFor(c.hue, c.saturation) : purple
}
