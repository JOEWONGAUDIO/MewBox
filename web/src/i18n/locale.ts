// Keep language preferences local to each browser. Multiple clients can share
// the same NAS and view identical, unmodified data in different languages.
import { computed, ref, readonly, watch } from 'vue'

const names = { 'zh-CN': '简体中文', 'zh-TW': '繁體中文', en: 'English', ja: '日本語', ko: '한국어' } as const
export type Locale = keyof typeof names
export type Language = Locale | 'system'

export function resolveLocale(preferences: readonly string[]): Locale {
  for (const raw of preferences) {
    try {
      const l = new Intl.Locale(raw.replaceAll('_', '-'))
      if (l.language === 'zh') {
        if (l.script === 'Hant') return 'zh-TW'
        if (l.script === 'Hans') return 'zh-CN'
        return ['HK', 'MO', 'TW'].includes(l.region ?? '') ? 'zh-TW' : 'zh-CN'
      }
      if (l.language === 'en' || l.language === 'ja' || l.language === 'ko') return l.language
    } catch {
      // A malformed or unsupported tag must not prevent matching the next one.
    }
  }
  return 'en'
}

function detected() {
  return resolveLocale(navigator.languages?.length ? navigator.languages : [navigator.language])
}
const key = import.meta.env.VITE_TARGET === 'fnos' ? 'mewbox.fnos.language' : 'mewbox.docker.language'
function valid(value: string | null): value is Language {
  return value === 'system' || (value !== null && Object.hasOwn(names, value))
}
function initial(): Language {
  try {
    const saved = localStorage.getItem(key)
    if (valid(saved)) return saved
  } catch {
    // Some private browsing contexts block storage.
  }
  return 'system'
}
const system = ref(detected())
const preference = ref<Language>(initial())
export const language = readonly(preference)
export const locale = computed<Locale>(() =>
  preference.value === 'system' ? system.value : preference.value
)
export const languages = computed(() => {
  const follow = {
    'zh-CN': '跟随系统',
    'zh-TW': '跟隨系統',
    en: 'System default',
    ja: 'システム設定に従う',
    ko: '시스템 설정 사용',
  }
  return [
    { value: 'system' as const, label: follow[locale.value] },
    ...Object.entries(names).map(([value, label]) => ({ value: value as Locale, label })),
  ]
})
export function setLanguage(value: string) {
  if (!valid(value)) return
  if (value === 'system') system.value = detected()
  preference.value = value
  try {
    if (value === 'system') localStorage.removeItem(key)
    else localStorage.setItem(key, value)
  } catch {
    // In-memory selection remains available for this tab.
  }
}
function onSystemChange() {
  system.value = detected()
}
function onStorage(event: StorageEvent) {
  if (event.key === key || event.key === null) preference.value = initial()
}
window.addEventListener('languagechange', onSystemChange)
window.addEventListener('storage', onStorage)
watch(
  locale,
  (value) => {
    document.documentElement.lang = value
  },
  { immediate: true, flush: 'sync' }
)
if (import.meta.hot)
  import.meta.hot.dispose(() => {
    window.removeEventListener('languagechange', onSystemChange)
    window.removeEventListener('storage', onStorage)
  })
