import { computed } from 'vue'
import { locale } from './locale'
import common from './common'
import auth from './auth'
import data from './data'
import shell from './shell'
import updates from './updates'
import monitor from './monitor'
import server from './server'
import coreMessages from './service-core'
import dataMessages from './service-data'
export { locale, language, languages, setLanguage, resolveLocale } from './locale'
export type { Locale, Language } from './locale'

// Simplified Chinese is the source key. Template variables are substituted
// once, never interpreted as markup or as translation keys.
type Messages = Record<string, readonly [en: string, traditional: string, ja: string, ko: string]>
const columns = { en: 0, 'zh-TW': 1, ja: 2, ko: 3 } as const
const messages: Messages = {
  ...common,
  ...auth,
  ...shell,
  ...updates,
  ...data,
  ...monitor,
  ...server,
  ...coreMessages,
  ...dataMessages,
}
export function t(source: string, values?: Record<string, unknown>) {
  const lang = locale.value
  const pattern =
    lang === 'zh-CN' || !Object.hasOwn(messages, source) ? source : messages[source][columns[lang]]
  if (!values) return pattern
  return pattern.replace(/\{(\w+)\}/g, (token, key) =>
    Object.hasOwn(values, key) ? String(values[key]) : token
  )
}

export const consentPhrase = computed(() => t('我知道需要自备节点'))

// The API also serves older panels and scripts. Translate its fixed messages
// on display, including historical events when the language changes.
const details: [RegExp, string][] = [
  [/^测速超时已设为 (\d+) 秒$/, '测速超时已设为 {0} 秒'],
  [/^已选择节点 (.+)$/u, '已选择节点 {0}'],
  [/^已选择内核 (.+)$/u, '已选择内核 {0}'],
  [/^订阅 #(\d+) 已载入 (\d+) 个节点，跳过 (\d+) 个$/, '订阅 #{0} 已载入 {1} 个节点，跳过 {2} 个'],
  [
    /^订阅 #(\d+) 自动更新失败，已保留原配置，1 小时后重试$/,
    '订阅 #{0} 自动更新失败，已保留原配置，1 小时后重试',
  ],
  [/^已断开 (\d+) 个连接$/, '已断开 {0} 个连接'],
  [/^第 (\d+) 条规则无效$/, '第 {0} 条规则无效'],
  [/^订阅服务器返回状态码 (\d+)$/, '订阅服务器返回状态码 {0}'],
  [/^更新周期须为 1 至 (\d+) 的整数小时$/, '更新周期须为 1 至 {0} 的整数小时'],
  [/^(\S+) 已启动，载入 (\d+) 个节点$/, '{0} 已启动，载入 {1} 个节点'],
]
const endings = [
  '，已保留原线路',
  '，恢复原线路失败，代理已停止',
  '，恢复失败，代理已停止',
  '，未改用 NAS 直连',
  '，已用完 3 次自动恢复机会。请检查配置后手动启动代理',
]
export function serverText(raw: string): string {
  if (!raw || locale.value === 'zh-CN') return raw
  if (raw.startsWith('内核 · ')) return t('内核 · {text}', { text: serverText(raw.slice(5)) })
  for (const [regex, source] of details) {
    const match = regex.exec(raw)
    if (match) return t(source, { ...match.slice(1) })
  }
  const retry = /^(.+)，(\d+) 秒后进行第 (\d+) 次自动恢复$/.exec(raw)
  if (retry)
    return t('{reason}，{delay} 秒后进行第 {attempt} 次自动恢复', {
      reason: serverText(retry[1]),
      delay: retry[2],
      attempt: retry[3],
    })
  for (const ending of endings) {
    if (raw.endsWith(ending)) return t(raw.slice(0, -ending.length)) + t(ending)
  }
  return t(raw)
}
