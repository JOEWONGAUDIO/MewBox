import { computed, reactive, ref, watch } from 'vue'
import { t, locale, serverText } from './i18n'
import { isFnos, platform } from './platform'

export type Page = 'home' | 'nodes' | 'subs' | 'connections' | 'rules' | 'cores' | 'logs' | 'settings'
export type Engine = 'Mihomo' | 'Concord'
export type Mode = 'rule' | 'global' | 'direct'
export type Connection = {
  id: string
  host: string
  src: string
  network: 'TCP' | 'UDP'
  rule: string
  via: string
  up: number
  down: number
  started: number
}
export type LogEntry = {
  id: number
  level: 'info' | 'warning' | 'error' | 'debug'
  text: string
  time: number
}
export type Rule = { id: number; type: string; value: string; target: string; enabled: boolean }
export type Subscription = {
  id: number
  name: string
  used: number
  total: number
  expire: string
  updated: number
  count: number
  skipped: number
  auto: boolean
  intervalHours: number
  host: string
}
export type RegionNode = { id: number; name: string; country: string; protocol: string; delay: number }
export const versions = { Mihomo: 'v1.19.36', Concord: 'v0.1.1+3' }
export const modes: Record<Mode, string> = {
  get rule() {
    return t('规则')
  },
  get global() {
    return t('全局')
  },
  get direct() {
    return t('直连')
  },
}
export const pages: Record<Page, string> = {
  get home() {
    return t('仪表盘')
  },
  get nodes() {
    return t('代理节点')
  },
  get subs() {
    return t('订阅管理')
  },
  get connections() {
    return t('连接管理')
  },
  get rules() {
    return t('分流规则')
  },
  get cores() {
    return t('内核管理')
  },
  get logs() {
    return t('运行日志')
  },
  get settings() {
    return t('系统设置')
  },
}
function route(): Page {
  const key = location.hash.slice(1)
  return Object.hasOwn(pages, key) ? (key as Page) : 'home'
}
export const page = ref(route())
export function navigate(key: Page) {
  location.hash = key
  page.value = key
}
window.addEventListener('hashchange', () => (page.value = route()))
export const now = ref(Date.now())
const tick = setInterval(() => {
  now.value = Date.now()
}, 1000)
if (import.meta.hot) import.meta.hot.dispose(() => clearInterval(tick))

export const timeText = (ms: number) => new Date(ms).toTimeString().slice(0, 8)
export function formatBytes(bytes: number) {
  const i = Math.min(4, Math.max(0, Math.floor(Math.log(Math.max(1, bytes)) / Math.log(1024))))
  return (bytes / 1024 ** i).toFixed(i ? 1 : 0) + ' ' + ['B', 'KB', 'MB', 'GB', 'TB'][i]
}
export const remaining = (s: Subscription) =>
  Math.max(0, Math.ceil((Date.parse(s.expire + 'T23:59:59') - now.value) / 86400000))

type Peer = { name: string; protocol: string; delay: number; favorite: boolean; selected: boolean }
type Snapshot = {
  revision: number
  engine: 'mihomo' | 'concord'
  running: boolean
  autoStart: boolean
  proxyAuth: boolean
  hasProxyPassword: boolean
  wanted: boolean
  retryAt: number
  lastCheck: number
  lastProtocol: string
  lastClient: string
  mode: Mode
  since: number
  host: string
  port: number
  nativePort?: number
  nodes: Peer[]
  subs: Subscription[]
  subId: number
  rules: Rule[]
  logs: LogEntry[]
  connections: Connection[]
  memory: number
  count: number
  download: number
  upload: number
  downloadRate: number
  uploadRate: number
  sampledAt: number
  stale: boolean
}
const uiKey = platform.preferences
type Theme = 'dark' | 'light' | 'system'
const prefs = { theme: 'light' as Theme, refresh: 2 }
try {
  const saved = JSON.parse(localStorage.getItem(uiKey) ?? '{}')
  if (['dark', 'light', 'system'].includes(saved.theme)) prefs.theme = saved.theme
  if ([1, 2, 5].includes(saved.refresh)) prefs.refresh = saved.refresh
} catch {
  /* Browser storage is optional. */
}
const empty = () => ({
  revision: 0,
  engine: 'Mihomo' as Engine,
  mode: 'rule' as Mode,
  running: false,
  autoStart: false,
  proxyAuth: false,
  hasProxyPassword: false,
  wanted: false,
  retryAt: 0,
  lastCheck: 0,
  lastProtocol: '',
  lastClient: '',
  since: 0,
  host: location.hostname,
  port: 7890,
  nativePort: 0,
  subs: [] as Subscription[],
  subId: 0,
  selected: 0,
  favorites: [] as number[],
  rules: [] as Rule[],
  connections: [] as Connection[],
  logs: [] as LogEntry[],
  memory: 0,
  count: 0,
  download: 0,
  upload: 0,
  downloadRate: 0,
  uploadRate: 0,
  sampledAt: 0,
  stale: false,
  busy: false,
  enableLog: true,
  online: true,
})
export const state = reactive({ ...empty(), ...prefs })
watch(
  () => [state.theme, state.refresh],
  () => {
    try {
      localStorage.setItem(uiKey, JSON.stringify({ theme: state.theme, refresh: state.refresh }))
    } catch {
      /* unavailable */
    }
  }
)
const systemDark = matchMedia('(prefers-color-scheme: dark)')
const prefersDark = ref(systemDark.matches)
systemDark.addEventListener('change', (e) => (prefersDark.value = e.matches))
export const isDark = computed(
  () => state.theme === 'dark' || (state.theme === 'system' && prefersDark.value)
)
watch(isDark, (d) => (document.documentElement.dataset.theme = d ? 'dark' : 'light'), { immediate: true })

const noSub: Subscription = {
  id: 0,
  get name() {
    return t('添加订阅')
  },
  host: '',
  expire: '',
  used: 0,
  total: 0,
  count: 0,
  auto: false,
  intervalHours: 24,
  updated: 0,
  skipped: 0,
}
export const subscription = computed(() => state.subs.find((s) => s.id === state.subId) ?? noSub)
export const nodes = ref<RegionNode[]>([])
export const selectedNode = computed(
  () => nodes.value[state.selected - 1] ?? { id: 0, country: '', name: t('未选节点'), delay: 0, protocol: '' }
)
export const currentRoute = computed(() =>
  !state.subId ? t('添加订阅') : state.mode === 'direct' ? 'DIRECT' : selectedNode.value.name
)
export const proxyAddress = computed(() => state.host + ':' + state.port)
export const uptime = computed(() => {
  const seconds = state.running ? Math.max(0, Math.floor((now.value - state.since) / 1000)) : 0
  return [Math.floor(seconds / 3600), Math.floor(seconds / 60) % 60, seconds % 60]
    .map((n) => String(n).padStart(2, '0'))
    .join(':')
})
export const checking = ref<number[]>([])
// fnOS and older Docker installations have a password-only administrator.
// Keep the login mode across logout and password changes, never credentials.
export const authMode = ref<'password' | 'setup' | 'account'>(isFnos ? 'password' : 'account')
export const message = ref(''),
  rawError = ref(''),
  lastError = computed(() => serverText(rawError.value)),
  authenticated = ref(false),
  consentRequired = ref(false),
  ready = ref(false),
  unread = ref(false)
watch(locale, () => {
  message.value = ''
})
let toastTimer: number
export function toast(text: string) {
  message.value = text
  clearTimeout(toastTimer)
  toastTimer = window.setTimeout(() => (message.value = ''), 3500)
}
function country(name: string) {
  const locations: Record<string, RegExp> = {
    HK: /香港|🇭🇰|\bHK\b/i,
    JP: /日本|东京|🇯🇵|\bJP\b/i,
    SG: /新加坡|狮城|🇸🇬|\bSG\b/i,
    US: /美国|美國|🇺🇸|\bUS\b/i,
    TW: /台湾|台灣|🇹🇼|\bTW\b/i,
    KR: /韩国|韓國|🇰🇷|\bKR\b/i,
    GB: /英国|英國|🇬🇧|\b(UK|GB)\b/i,
    DE: /德国|德國|🇩🇪|\bDE\b/i,
  }
  return Object.keys(locations).find((k) => locations[k].test(name)) ?? ''
}
let generation = 0,
  latest = 0
function signedOut() {
  generation++
  authenticated.value = false
  consentRequired.value = false
  Object.assign(state, empty())
  checking.value = []
  nodes.value = []
  message.value = ''
  latest = 0
}
class PanelError extends Error {
  constructor(
    message: string,
    readonly status?: number
  ) {
    super(message)
  }
}
async function request<T>(path: string, body?: object, signal?: AbortSignal): Promise<T> {
  const epoch = generation
  const res = await fetch('/api/' + path, {
    method: body ? 'POST' : 'GET',
    cache: 'no-store',
    credentials: 'same-origin',
    signal: signal ?? AbortSignal.timeout(body ? 105000 : 35000),
    headers: { 'X-MewBox': 'panel', 'Content-Type': 'application/json' },
    body: body ? JSON.stringify(body) : undefined,
  })
  if (epoch !== generation) throw new PanelError('会话已变更')
  if (res.status === 401 && path !== 'login' && path !== 'setup') {
    signedOut()
    rawError.value = '登录已过期，请重新登录'
  }
  const data = await res.json()
  if (epoch !== generation) throw new PanelError('会话已变更')
  if (!res.ok) throw new PanelError(data.error || '请求失败', res.status)
  return data
}
function explain(e: unknown) {
  return e instanceof PanelError ? e.message : '未能连接管理服务，请检查 NAS 和网络'
}
function sync(data: Snapshot) {
  if (data.revision < state.revision) return
  const { nodes: peers, engine, host, nativePort = 0, ...next } = data
  if (data.logs[0] && data.logs[0].id > latest && data.logs[0].level !== 'info') unread.value = true
  latest = data.logs[0]?.id || 0
  Object.assign(state, next, {
    online: true,
    host: host || location.hostname,
    nativePort,
    port: nativePort || next.port,
    engine: engine === 'concord' ? 'Concord' : 'Mihomo',
    selected: peers.findIndex((n) => n.selected) + 1,
    favorites: peers.flatMap((n, i) => (n.favorite ? [i + 1] : [])),
  })
  nodes.value = peers.map((n, i) => ({
    id: i + 1,
    name: n.name,
    country: country(n.name),
    protocol: n.protocol.toUpperCase(),
    delay: n.delay,
  }))
  authenticated.value = true
  consentRequired.value = false
}

let pollTimer: number
type Access = { consentRequired: boolean }
type Session = Access & { authenticated: boolean; setupRequired: boolean; usernameRequired: boolean }
async function readSession() {
  const session = await request<Session>('session')
  if (!isFnos)
    authMode.value = session.setupRequired ? 'setup' : session.usernameRequired ? 'account' : 'password'
  state.online = true
  return session
}
async function enterPanel(access: Access) {
  if (access.consentRequired) consentRequired.value = true
  else await refresh()
}
async function refresh() {
  const epoch = generation
  const data = await request<Snapshot>('state')
  if (epoch === generation) sync(data)
}
async function poll() {
  const epoch = generation
  try {
    if (!ready.value || (!state.online && !authenticated.value && !consentRequired.value)) {
      const session = await readSession()
      rawError.value = ''
      if (session.authenticated) await enterPanel(session)
    } else if (authenticated.value && !state.busy) await refresh()
  } catch {
    if (epoch === generation) {
      state.online = false
      if (!ready.value) rawError.value = '未能连接管理服务，请检查 NAS 和网络'
    }
  } finally {
    ready.value = true
    pollTimer = window.setTimeout(poll, state.refresh * 1000)
  }
}
if (location.protocol === 'file:') {
  ready.value = true
  watch(
    locale,
    () => {
      rawError.value = platform.openPanel
    },
    { immediate: true }
  )
} else void poll()
if (import.meta.hot) import.meta.hot.dispose(() => clearTimeout(pollTimer))
export async function login(password: string, username: string) {
  rawError.value = ''
  const setup = authMode.value === 'setup'
  const fields = authMode.value === 'password' ? { password } : { username, password }
  try {
    const access = await request<Access>(setup ? 'setup' : 'login', fields)
    if (setup) authMode.value = 'account'
    await enterPanel(access)
    return true
  } catch (e) {
    // Someone may have finished setup in another browser while the form was open.
    if (e instanceof PanelError && e.status === 409 && !isFnos) {
      try {
        await readSession()
      } catch {
        state.online = false
      }
    }
    rawError.value = explain(e)
    return false
  }
}
export async function acceptConsent(phrase: string) {
  rawError.value = ''
  try {
    await request('consent', { phrase })
    await refresh()
  } catch (e) {
    rawError.value = explain(e)
  }
}
export async function logout() {
  try {
    await request('logout', {})
    signedOut()
    rawError.value = ''
  } catch (e) {
    if (consentRequired.value) rawError.value = explain(e)
    else toast(serverText(explain(e)))
  }
}
export async function changePassword(password: string) {
  rawError.value = ''
  try {
    await request('password', { password })
    signedOut()
    rawError.value = '管理密码已更新，请重新登录'
    return true
  } catch (e) {
    rawError.value = explain(e)
    return false
  }
}
export type EgressInfo = {
  ip: string
  country?: string
  organization: string
  asn: string
  types: string[]
  via: 'proxy' | 'direct'
  checkedAt: number
}
export async function queryEgress(signal: AbortSignal) {
  try {
    const { revision, running, since } = state
    const timeout = AbortSignal.timeout(15000)
    return await request<EgressInfo>(
      'egress',
      { revision, running, since },
      AbortSignal.any?.([signal, timeout]) ?? signal
    )
  } catch (e) {
    throw Error(serverText(explain(e)))
  }
}
export async function action(name: string, args: object = {}) {
  if (state.busy || !authenticated.value) return false
  state.busy = true
  rawError.value = ''
  try {
    const data = await request<Snapshot>('action', { action: name, revision: state.revision, ...args })
    sync(data)
    toast(name === 'logs.clear' ? t('已清空日志') : serverText(data.logs[0]?.text ?? '操作成功'))
    return true
  } catch (e) {
    rawError.value = explain(e)
    toast(lastError.value)
    if (authenticated.value)
      try {
        await refresh()
      } catch {
        state.online = false
      }
    return false
  } finally {
    state.busy = false
  }
}
export function toggleRunning() {
  if (!state.subId) {
    navigate('subs')
    return
  }
  return action(state.running ? 'stop' : 'start')
}
export function setMode(mode: Mode) {
  if (state.mode !== mode) return action('mode', { mode })
}
export function chooseNode(id: number) {
  const n = nodes.value[id - 1]
  if (n) return action('select', { name: n.name })
}
export async function measure(id?: number, auto = false) {
  if (checking.value.length || !state.running) return
  const revision = state.revision
  const pending = nodes.value.filter((n) => !id || n.id === id)
  checking.value = pending.map((n) => n.id)
  const results: { name: string; ms: number }[] = []
  async function worker() {
    while (pending.length && state.revision === revision && authenticated.value) {
      const node = pending.shift()!
      const { delay } = await request<{ delay: number }>('delay', { name: node.name, revision })
      if (state.revision !== revision) return
      if (delay > 0) results.push({ name: node.name, ms: delay })
      const item = nodes.value[node.id - 1]
      if (item) item.delay = delay
      checking.value = checking.value.filter((i) => i !== node.id)
    }
  }
  try {
    const tasks = await Promise.allSettled(Array.from({ length: Math.min(4, pending.length) }, worker))
    if (state.revision !== revision || tasks.some((t) => t.status === 'rejected')) {
      toast(t('测速已中止，请检查节点列表或网络'))
      return
    }
    if (!results.length) {
      toast(t('测速失败，请检查线路或测速站点可达性'))
      return
    }
    if (auto) await action('select', { name: results.sort((a, b) => a.ms - b.ms)[0].name })
    else toast(id ? t('测速完成') : t('测速完成，{count} 个节点可用', { count: results.length }))
  } finally {
    checking.value = []
  }
}
export function chooseFastest() {
  return measure(undefined, true)
}
export function copyProxyAddress() {
  return copyText(proxyAddress.value, state.proxyAuth ? t('代理地址（需认证）') : t('代理地址'))
}
export async function copyText(value: string, label = t('地址')) {
  try {
    await navigator.clipboard.writeText(value)
  } catch {
    const input = document.createElement('textarea')
    input.value = value
    input.style.cssText = 'position:fixed;opacity:0;top:0'
    ;(document.querySelector('dialog[open]') || document.body).appendChild(input)
    try {
      input.select()
      if (!document.execCommand('copy')) throw Error()
    } catch {
      toast(t('复制失败，请手动复制'))
      return
    } finally {
      input.remove()
    }
  }
  toast(t('已复制{label}', { label }))
}
