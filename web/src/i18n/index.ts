import en from './en.json'
import de from './de.json'

type Key = keyof typeof en
const texts: Record<string, Record<string, string>> = { en, de }

// The browser's language decides; everything but German is English.
export const locale = (navigator.language || 'en').toLowerCase().startsWith('de') ? 'de' : 'en'

export function t(key: Key, params: Record<string, string | number> = {}): string {
  let s = texts[locale][key] ?? en[key]
  for (const [k, v] of Object.entries(params)) s = s.replace(`{${k}}`, String(v))
  return s
}
