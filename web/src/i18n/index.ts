import en from './en.json'
import de from './de.json'
import { lang } from './lang.svelte'

type Key = keyof typeof en
const texts: Record<string, Record<string, string>> = { en, de }

export { useLanguage } from './lang.svelte'

export function t(key: Key, params: Record<string, string | number> = {}): string {
  let s = texts[lang.value][key] ?? en[key]
  for (const [k, v] of Object.entries(params)) s = s.replace(`{${k}}`, String(v))
  return s
}
