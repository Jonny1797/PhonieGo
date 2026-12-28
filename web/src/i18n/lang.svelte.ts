// The language in use. The browser's language decides until the box says
// otherwise (the setting "language"); everything but German is English.
const browser = (navigator.language || 'en').toLowerCase().startsWith('de') ? 'de' : 'en'

export const lang = $state({ value: browser })

/** Sets the language from the box's setting; empty means the browser's. */
export function useLanguage(setting: string) {
  lang.value = setting === 'de' || setting === 'en' ? setting : browser
  document.documentElement.lang = lang.value
}
