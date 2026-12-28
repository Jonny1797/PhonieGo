import { test, expect } from '@playwright/test'
import { accentsOf, accentsFor, contrast, purple } from '../src/colour'

// Pixels of one colour, as a canvas gives them.
function solid(r: number, g: number, b: number, n = 100): number[] {
  return Array.from({ length: n }, () => [r, g, b, 255]).flat()
}

// Contrast values worked out by hand from the WCAG formula.
test('contrast is 21 for black on white and 1 for the same colour', () => {
  expect(contrast('#000000', '#ffffff')).toBeCloseTo(21, 5)
  expect(contrast('#777777', '#777777')).toBeCloseTo(1, 5)
})

const covers: Record<string, number[]> = {
  'very light': solid(255, 250, 200),
  'very dark': solid(10, 0, 30),
  'pure yellow': solid(255, 255, 0),
  'pure cyan': solid(0, 255, 255),
  'pure red': solid(255, 0, 0),
  'pure blue': solid(0, 0, 255),
  'pale pink': solid(255, 200, 220),
  'mixed': [...solid(255, 255, 255, 60), ...solid(200, 30, 30, 40)],
}

for (const [name, px] of Object.entries(covers)) {
  test(`text reads well on ${name} covers in light and dark mode`, () => {
    const a = accentsOf(px)
    expect(contrast(a.light.accent, a.light.onAccent)).toBeGreaterThanOrEqual(4.5)
    expect(contrast(a.dark.accent, a.dark.onAccent)).toBeGreaterThanOrEqual(4.5)
  })
}

test('every hue reaches the contrast', () => {
  for (let h = 0; h < 360; h += 5) for (const s of [0, 0.5, 1]) {
    const a = accentsFor(h, s)
    expect(contrast(a.light.accent, a.light.onAccent)).toBeGreaterThanOrEqual(4.5)
    expect(contrast(a.dark.accent, a.dark.onAccent)).toBeGreaterThanOrEqual(4.5)
  }
})

test('the colour follows the cover', () => {
  const red = accentsOf(solid(220, 30, 30)).light.accent
  const green = accentsOf(solid(30, 180, 60)).light.accent
  const r = parseInt(red.slice(1, 3), 16), g = parseInt(red.slice(3, 5), 16)
  expect(r).toBeGreaterThan(g * 2)
  expect(red).not.toBe(green)
  expect(parseInt(green.slice(3, 5), 16)).toBeGreaterThan(parseInt(green.slice(1, 3), 16))
})

test('purple is used for covers without a usable colour', () => {
  expect(accentsOf([])).toEqual(purple)
  expect(accentsOf(solid(128, 128, 128))).toEqual(purple)
  expect(accentsOf(solid(255, 255, 255))).toEqual(purple)
  expect(accentsOf(solid(0, 0, 0))).toEqual(purple)
  expect(accentsOf(solid(255, 0, 0).map((v, i) => (i % 4 === 3 ? 0 : v)))).toEqual(purple)
})
