<script setup lang="ts">
import icon from '../brand.png'
import { t, locale } from '../i18n'
import LanguageSelect from '../components/LanguageSelect.vue'
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import {
  ArrowUpRight,
  Check,
  Copy,
  Github,
  KeyRound,
  Monitor,
  Moon,
  Network,
  Palette,
  Power,
  RefreshCw,
  ShieldCheck,
  Sun,
} from 'lucide-vue-next'
import Modal from '../components/Modal.vue'
import LogoutButton from '../components/LogoutButton.vue'
import DeviceAccess from '../components/DeviceAccess.vue'
import { isNative, platform } from '../platform'
import {
  action,
  changePassword,
  checking,
  copyProxyAddress,
  lastError,
  proxyAddress,
  state,
  updateAction,
  updateReleases,
  type UpdateFrequency,
} from '../store'

const projectURL = 'https://github.com/JOEWONGAUDIO/MewBox'
const checkingVersion = computed(() => updateAction.value === 'check' || state.updates?.checking)
const updateStatus = computed(() => {
  const info = state.updates
  if (checkingVersion.value) return t('正在检查更新…')
  if (!info?.attemptedAt) return t('仅检查 GitHub 正式版，不会自动安装。')
  if (info.attemptedAt > info.checkedAt) return t('无法连接 GitHub 或读取版本信息，请稍后重试。')
  if (!info.available) return t('已是最新版本')
  return info.latest === info.ignored
    ? t('已忽略 v{version}', { version: info.latest })
    : t('新版本 v{version} 可用', { version: info.latest })
})
const lastChecked = computed(() => {
  const checked = state.updates?.checkedAt
  if (!checked) return ''
  const time = new Date(checked).toLocaleString(locale.value, { dateStyle: 'medium', timeStyle: 'short' })
  return t('上次检查 {time}', { time })
})
async function changeFrequency(event: Event) {
  const select = event.target as HTMLSelectElement
  const frequency = select.value as UpdateFrequency
  await updateReleases({ action: 'frequency', frequency })
  if (state.updates) select.value = state.updates.frequency
}
const themes = [
  { value: 'light', label: '浅色', icon: Sun, tones: ['light'] },
  { value: 'dark', label: '深色', icon: Moon, tones: ['dark'] },
  { value: 'system', label: '跟随系统', icon: Monitor, tones: ['light', 'dark'] },
] as const

const savingTimeout = ref<number>()
async function setDelayTimeout(seconds: number) {
  savingTimeout.value = seconds
  try {
    await action('delay.timeout', { delayTimeout: seconds })
  } finally {
    savingTimeout.value = undefined
  }
}

const host = ref(state.host)
const draftPort = ref(String(state.port))
const port = computed({
  get: () => (isNative ? String(state.port) : draftPort.value),
  set: (value: string) => {
    if (!isNative) draftPort.value = value
  },
})
const hostInput = ref<HTMLInputElement>()
const portInput = ref<HTMLInputElement>()
const submitted = ref(false)
const changed = computed(() => host.value.trim() !== state.host || port.value.trim() !== String(state.port))
const defaultHost = location.hostname

const validHost = computed(() => {
  if (!host.value.trim() || host.value.trim() === defaultHost) return true
  const parts = host.value.trim().split('.')
  if (parts.length !== 4 || !parts.every((s) => /^(0|[1-9]\d{0,2})$/.test(s) && Number(s) <= 255))
    return false
  const [a, b] = parts.map(Number)
  return a === 10 || (a === 172 && b >= 16 && b <= 31) || (a === 192 && b === 168)
})
const validPort = computed(() => /^[1-9]\d{0,4}$/.test(port.value.trim()) && Number(port.value) <= 65535)

function restoreForm() {
  host.value = state.host
  port.value = String(state.port)
  submitted.value = false
}
function editAddress() {
  hostInput.value?.focus()
  hostInput.value?.select()
}

watch(
  () => [state.host, state.port] as const,
  (_, [oldHost, oldPort]) => {
    if (host.value === oldHost && (isNative || port.value === String(oldPort))) restoreForm()
  }
)

async function saveAddress() {
  if (state.busy || !changed.value) return
  submitted.value = true
  if (!validHost.value) return hostInput.value?.focus()
  if (!validPort.value) return portInput.value?.focus()
  const address = host.value.trim()
  if (await action('address', { host: address === defaultHost ? '' : address, port: Number(port.value) }))
    restoreForm()
}

const editing = ref(false)
const newPassword = ref('')
const repeatPassword = ref('')
const error = ref('')
const saving = ref(false)

function clearEditor() {
  editing.value = false
  newPassword.value = repeatPassword.value = error.value = ''
}
async function updatePassword() {
  if (state.busy || saving.value) return
  error.value = ''
  const password = newPassword.value
  const bytes = new TextEncoder().encode(password).length
  if (password.trim() !== password) error.value = t('密码首尾不能有空白字符。')
  else if (bytes < 12 || bytes > 128) error.value = t('密码长度应为 12 至 128 字节。')
  else if (password !== repeatPassword.value) error.value = t('两次输入的密码不一致。')
  if (error.value) return
  saving.value = true
  try {
    if (await changePassword(password)) clearEditor()
    else error.value = lastError.value || t('修改密码失败，请重试。')
  } finally {
    saving.value = false
  }
}

type AuthMode = 'enable' | 'disable' | 'change'
const authMode = ref<AuthMode>()
const authTitle = computed(() => {
  if (authMode.value === 'change') return t('修改代理密码')
  if (authMode.value === 'disable') return t('关闭代理认证')
  return t('开启代理认证')
})
const authRevision = ref(0)
const canReuse = computed(() => authMode.value === 'enable' && state.hasProxyPassword)
const useNew = ref(false)
const proxyPassword = ref('')
const proxyRepeat = ref('')
const proxyError = ref('')
const authStale = computed(() => authRevision.value !== state.revision && !saving.value)

function resetProxyInputs() {
  proxyPassword.value = proxyRepeat.value = proxyError.value = ''
}
function openAuth(mode: AuthMode) {
  resetProxyInputs()
  authRevision.value = state.revision
  authMode.value = mode
  useNew.value = mode !== 'disable' && !canReuse.value
}
function closeAuth() {
  authMode.value = undefined
  resetProxyInputs()
}
async function saveAuth() {
  if (!authMode.value || state.busy || saving.value || authStale.value || !state.online) return
  const settings: { enabled: boolean; password?: string } = { enabled: authMode.value !== 'disable' }
  if (useNew.value) {
    const password = proxyPassword.value
    const bytes = new TextEncoder().encode(password).length
    if (
      bytes < 8 ||
      bytes > 128 ||
      /^\p{White_Space}|\p{White_Space}$|[\p{Cc}\u2028\u2029]/u.test(password)
    ) {
      proxyError.value = t('代理密码须为 8 至 128 字节，首尾不能有空格，不能包含换行或控制字符')
      return
    }
    if (password !== proxyRepeat.value) {
      proxyError.value = t('两次输入的密码不一致。')
      return
    }
    settings.password = password
  }
  saving.value = true
  try {
    if (await action('proxy.auth', settings)) closeAuth()
    else proxyError.value = lastError.value || t('请求失败')
  } finally {
    saving.value = false
  }
}
onBeforeUnmount(() => {
  clearEditor()
  closeAuth()
})
</script>

<template>
  <div class="settings">
    <div class="layout">
      <section class="card panel startup">
        <div class="split">
          <h2 class="card-title" id="startup-title">
            <Power :size="19" />
            {{ t('开机后自动开启代理') }}
          </h2>
          <button
            type="button"
            class="toggle"
            role="switch"
            aria-labelledby="startup-title"
            aria-describedby="startup-help"
            :aria-checked="state.autoStart"
            :disabled="state.busy || !state.online"
            @click="action('autostart', { enabled: !state.autoStart })"
          >
            <span>{{ state.autoStart ? t('已开启') : t('已关闭') }}</span>
            <i aria-hidden="true"></i>
          </button>
        </div>
        <div id="startup-help">
          <p>{{ t('开启后，MewBox 每次启动都会自动开启代理。关闭此选项不会停止正在运行的代理。') }}</p>
          <p>
            {{ platform.autoStart }}
            <span v-if="!state.subId">{{ t('可提前设置，启动时若无订阅则跳过。') }}</span>
          </p>
        </div>
      </section>

      <section class="card panel">
        <h2 class="card-title">
          <Palette :size="19" />
          {{ t('外观与刷新') }}
        </h2>
        <div class="themes" role="radiogroup" :aria-label="t('主题')">
          <label v-for="theme in themes" :key="theme.value">
            <input v-model="state.theme" type="radio" name="theme" :value="theme.value" />
            <span class="option">
              <span class="thumb" aria-hidden="true">
                <svg
                  v-for="tone in theme.tones"
                  :key="tone"
                  :class="tone"
                  viewBox="0 0 120 64"
                  preserveAspectRatio="none"
                >
                  <rect width="120" height="64" fill="var(--surface)" />
                  <rect width="23" height="64" fill="var(--tile)" />
                  <rect x="5" y="8" width="9" height="5" rx="2" fill="var(--blue)" />
                  <path
                    d="M6 22H17 M6 29H15 M6 36H17 M6 43H13"
                    stroke="var(--tick)"
                    stroke-width="2.6"
                    stroke-linecap="round"
                  />
                  <rect x="30" y="7" width="39" height="15" rx="3" fill="var(--blue)" />
                  <rect x="74" y="7" width="39" height="15" rx="3" fill="var(--tile)" />
                  <rect x="30" y="27" width="83" height="30" rx="3" fill="var(--tile)" />
                  <path
                    d="M35 48L46 43L55 46L66 35L78 44L89 39L96 41L108 34"
                    stroke="var(--blue)"
                    stroke-width="2"
                    stroke-linejoin="round"
                    stroke-linecap="round"
                    fill="none"
                  />
                </svg>
                <i v-if="state.theme === theme.value"><Check :size="12" :stroke-width="3" /></i>
              </span>
              <span class="caption">
                <component :is="theme.icon" :size="15" />
                {{ t(theme.label) }}
              </span>
            </span>
          </label>
        </div>
        <LanguageSelect class="language-row" />
        <div class="foot">
          <b>{{ t('流量刷新间隔') }}</b>
          <div class="interval" role="radiogroup" :aria-label="t('流量刷新间隔')">
            <label v-for="seconds in [1, 2, 5]" :key="seconds">
              <input type="radio" v-model="state.refresh" name="refresh" :value="seconds" />
              <span>{{ t('{seconds} 秒', { seconds }) }}</span>
            </label>
          </div>
        </div>
        <div class="foot">
          <b>{{ t('测速超时') }}</b>
          <div class="interval" role="radiogroup" :aria-label="t('测速超时')">
            <label v-for="seconds in [5, 10, 15]" :key="seconds">
              <input
                type="radio"
                name="delayTimeout"
                :value="seconds"
                :checked="(savingTimeout ?? state.delayTimeout) === seconds"
                :disabled="state.busy || !state.online || !!checking.length"
                @change="setDelayTimeout(seconds)"
              />
              <span>{{ t('{seconds} 秒', { seconds }) }}</span>
            </label>
          </div>
        </div>
      </section>

      <form class="card panel" @submit.prevent="saveAddress" @keydown.esc="restoreForm" novalidate>
        <h2 class="card-title">
          <Network :size="19" />
          {{ t('局域网代理') }}
        </h2>
        <p>{{ t('HTTP 和 SOCKS5 共用此端口。请仅向可信的局域网设备开放。') }}</p>
        <div class="address">
          <label>
            {{ t('NAS 地址') }}
            <input
              ref="hostInput"
              v-model="host"
              class="field"
              :disabled="state.busy"
              :placeholder="defaultHost"
              inputmode="decimal"
              autocomplete="off"
              spellcheck="false"
              :aria-invalid="submitted && !validHost"
              aria-describedby="address-info"
            />
          </label>
          <label>
            {{ t('混合端口') }}
            <input
              ref="portInput"
              v-model="port"
              class="field"
              :readonly="isNative"
              :disabled="state.busy"
              inputmode="numeric"
              autocomplete="off"
              :aria-invalid="submitted && !validPort"
              aria-describedby="address-info"
            />
          </label>
        </div>
        <p id="address-info" aria-live="polite">
          <span v-if="submitted && !validHost" class="error">
            {{ t('请输入私有 IPv4 地址，范围为 10.x.x.x、172.16.x.x 至 172.31.x.x 或 192.168.x.x。') }}
          </span>
          <span v-else-if="submitted && !validPort" class="error">
            {{ t('端口必须是 1 到 65535 之间的整数。') }}
          </span>
          <span v-else>{{ platform.address }}</span>
        </p>
        <div class="foot">
          <div class="endpoint">
            <code>{{ proxyAddress }}</code>
            <button
              type="button"
              class="icon-btn"
              :title="t('复制已保存的代理地址')"
              :aria-label="t('复制已保存的代理地址')"
              @click="copyProxyAddress"
            >
              <Copy :size="15" />
            </button>
          </div>
          <button class="btn primary" type="submit" :disabled="state.busy || !changed">
            {{ t('保存地址') }}
          </button>
        </div>
      </form>

      <section class="card panel proxy-auth" aria-labelledby="proxy-auth-title">
        <div class="split">
          <h2 class="card-title" id="proxy-auth-title">
            <KeyRound :size="19" />
            {{ t('代理认证') }}
          </h2>
          <button
            type="button"
            class="toggle"
            id="proxy-auth-toggle"
            role="switch"
            aria-haspopup="dialog"
            aria-labelledby="proxy-auth-title"
            aria-describedby="proxy-auth-help"
            :aria-checked="state.proxyAuth"
            :disabled="state.busy || !state.online"
            @click="openAuth(state.proxyAuth ? 'disable' : 'enable')"
          >
            <span>{{ state.proxyAuth ? t('已开启') : t('已关闭') }}</span>
            <i aria-hidden="true"></i>
          </button>
        </div>
        <p id="proxy-auth-help">
          {{
            state.proxyAuth
              ? t('HTTP 和 SOCKS5 均需使用下方用户名和你设置的代理密码。')
              : t('当前只需地址和端口即可接入。开启后，设备还需提供用户名和密码。')
          }}
        </p>
        <div class="auth-details" v-if="state.proxyAuth">
          <div class="row">
            {{ t('代理用户名') }}
            <code class="pill">nas</code>
          </div>
          <button
            id="proxy-auth-change"
            class="btn"
            :disabled="state.busy || !state.online"
            @click="openAuth('change')"
          >
            {{ t('修改代理密码') }}
          </button>
        </div>
      </section>

      <section class="card panel account">
        <div>
          <h2 class="card-title">
            <ShieldCheck :size="19" />
            {{ t('管理账户') }}
          </h2>
          <p>{{ t('管理密码仅用于登录此面板。修改后，所有设备都需要重新登录。') }}</p>
        </div>
        <div class="actions">
          <button class="btn" :disabled="state.busy" @click="editing = true">{{ t('修改管理密码') }}</button>
          <LogoutButton />
        </div>
      </section>
      <DeviceAccess @edit-address="editAddress" />
      <section class="card panel about" aria-labelledby="about-title">
        <div class="split about-header">
          <div class="row about-brand">
            <img :src="icon" width="48" height="48" alt="" />
            <div>
              <div class="row about-heading">
                <h2 id="about-title" class="card-title">{{ t('关于 MewBox') }}</h2>
                <span class="pill">v{{ state.appVersion }}</span>
              </div>
              <p>
                {{ t('开发者') }}
                <strong>JoeWongAudio</strong>
              </p>
            </div>
          </div>
          <div class="actions">
            <a class="btn" :href="projectURL" target="_blank" rel="noopener noreferrer">
              <Github :size="16" aria-hidden="true" />
              {{ t('GitHub 项目') }}
            </a>
            <a class="btn" :href="projectURL + '/releases'" target="_blank" rel="noopener noreferrer">
              {{ t('查看更新') }}
              <ArrowUpRight :size="16" aria-hidden="true" />
            </a>
          </div>
        </div>
        <div class="foot update-row" v-if="state.updates">
          <div class="update-info">
            <label for="update-frequency">{{ t('自动检查更新') }}</label>
            <p aria-live="polite">
              <span
                :class="{
                  available:
                    state.updates.available &&
                    state.updates.ignored !== state.updates.latest &&
                    state.updates.checkedAt === state.updates.attemptedAt,
                }"
              >
                {{ updateStatus }}
              </span>
              <span v-if="lastChecked && !checkingVersion">· {{ lastChecked }}</span>
            </p>
          </div>
          <div class="actions">
            <select
              id="update-frequency"
              name="update-frequency"
              class="field"
              :value="state.updates.frequency"
              :disabled="!!updateAction || !state.online"
              @change="changeFrequency"
            >
              <option value="daily">{{ t('每天') }}</option>
              <option value="weekly">{{ t('每周') }}</option>
              <option value="monthly">{{ t('每月') }}</option>
              <option value="never">{{ t('永不检查') }}</option>
            </select>
            <button
              class="btn primary"
              :disabled="!!updateAction || checkingVersion || !state.online"
              @click="updateReleases({ action: 'check' })"
            >
              <RefreshCw :size="15" :class="{ rotating: checkingVersion }" aria-hidden="true" />
              {{ t('立即检查') }}
            </button>
          </div>
        </div>
      </section>
    </div>
    <Modal v-if="authMode" :title="authTitle" @close="!saving && closeAuth()">
      <form id="proxy-auth-form" class="password-form" @submit.prevent="saveAuth" @input="proxyError = ''">
        <p v-if="authStale" class="error" role="alert">
          {{ t('配置已在另一处更新，请检查后重试') }}
        </p>
        <p v-else-if="authMode === 'disable'">
          {{ t('关闭后，能访问此端口的设备均可使用代理。密码会保留，重新开启时可以继续使用。') }}
        </p>
        <template v-else>
          <div class="row auth-user">
            {{ t('代理用户名') }}
            <code class="pill">nas</code>
          </div>
          <label v-if="canReuse" class="choose-password">
            <input
              id="proxy-auth-use-new"
              type="checkbox"
              v-model="useNew"
              :disabled="saving"
              @change="resetProxyInputs"
            />
            {{ t('替换已保存的密码') }}
          </label>
          <template v-if="useNew">
            <label for="proxy-password">
              {{ t('新代理密码') }}
              <input
                id="proxy-password"
                class="field"
                type="password"
                autocomplete="new-password"
                v-model="proxyPassword"
                :autofocus="!canReuse"
                :disabled="saving"
                aria-describedby="proxy-password-help"
              />
            </label>
            <p id="proxy-password-help">{{ t('请输入 8 至 128 字节，不能与管理密码相同。') }}</p>
            <label for="proxy-password-repeat">
              {{ t('确认代理密码') }}
              <input
                id="proxy-password-repeat"
                class="field"
                type="password"
                autocomplete="new-password"
                v-model="proxyRepeat"
                :disabled="saving"
              />
            </label>
          </template>
          <p v-else>{{ t('将继续使用上次设置的代理密码。') }}</p>
          <p v-if="authMode === 'change'">{{ t('保存后，请在所有接入设备上更新代理密码。') }}</p>
        </template>
        <p class="auth-restart" v-if="!authStale && state.running">
          {{ t('保存将重启代理，当前连接会中断。') }}
        </p>
        <p v-if="proxyError && !authStale" class="error" role="alert">{{ proxyError }}</p>
      </form>
      <template #footer>
        <button class="btn" :disabled="saving" @click="closeAuth">{{ t('取消') }}</button>
        <button
          class="btn primary"
          type="submit"
          form="proxy-auth-form"
          :disabled="saving || state.busy || authStale || !state.online"
        >
          {{
            saving
              ? t('正在保存…')
              : authMode === 'disable'
                ? t('确认关闭')
                : authMode === 'change'
                  ? t('保存修改')
                  : t('确认开启')
          }}
        </button>
      </template>
    </Modal>
    <Modal v-if="editing" :title="t('修改管理密码')" @close="!saving && clearEditor()">
      <form id="change-password" class="password-form" @submit.prevent="updatePassword" @input="error = ''">
        <label>
          {{ t('新密码') }}
          <input
            autofocus
            v-model="newPassword"
            class="field"
            type="password"
            autocomplete="new-password"
            :disabled="saving"
            aria-describedby="password-help"
          />
        </label>
        <p id="password-help">
          {{ t('请输入 12 至 128 字节，首尾不能有空白字符。一个汉字通常占 3 字节。') }}
        </p>
        <label>
          {{ t('确认新密码') }}
          <input
            v-model="repeatPassword"
            class="field"
            type="password"
            autocomplete="new-password"
            :disabled="saving"
          />
        </label>
        <p v-if="error" class="error" role="alert">{{ t(error) }}</p>
        <p v-else>{{ t('修改后会自动退出，请使用新密码重新登录。') }}</p>
      </form>
      <template #footer>
        <button class="btn" :disabled="saving" @click="clearEditor">{{ t('取消') }}</button>
        <button class="btn primary" type="submit" form="change-password" :disabled="saving || state.busy">
          {{ saving ? t('正在保存…') : t('确认修改') }}
        </button>
      </template>
    </Modal>
  </div>
</template>

<style scoped>
.settings {
  container-type: inline-size;
}
.layout {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: var(--gap);
}
.panel {
  padding: var(--pad);
  min-width: 0;
  display: flex;
  flex-direction: column;
}
h2,
.foot,
.interval,
.endpoint,
.caption,
.actions {
  display: flex;
  align-items: center;
}
h2 {
  margin: 0;
  gap: 9px;
}
h2 svg {
  color: var(--blue);
}
.startup,
.proxy-auth,
.account,
.about {
  grid-column: 1 / -1;
}
.about {
  gap: 16px;
}
.about-header {
  flex-wrap: wrap;
}
.about-brand {
  gap: 13px;
}
.about-heading {
  flex-wrap: wrap;
  row-gap: 4px;
}
.about-brand p {
  margin-top: 3px;
}
.about-brand strong {
  color: var(--text);
  font-weight: 550;
}
.about .foot p {
  margin: 0;
}
.about .actions {
  gap: 8px;
}
.about-header .btn:first-child {
  color: var(--text);
}
.update-row label {
  font-weight: 550;
}
.update-info {
  flex: 1 1 265px;
}
.about .update-info p {
  margin-top: 3px;
}
.update-row .available {
  color: var(--blue);
  font-weight: 550;
}
.update-row select {
  min-width: 116px;
}
@media (prefers-reduced-motion: no-preference) {
  .rotating {
    animation: rotate-check 1.2s linear infinite;
  }
}
@keyframes rotate-check {
  to {
    transform: rotate(360deg);
  }
}
.startup p + p {
  margin-top: 2px;
}
.toggle {
  display: flex;
  align-items: center;
  gap: 10px;
  flex-shrink: 0;
  height: 44px;
  margin-block: -9px;
  color: var(--muted);
  font-size: 13px;
}
.toggle i {
  width: 44px;
  height: 25px;
  padding: 3px;
  background: var(--weak);
  border-radius: 20px;
}
.toggle i::after {
  content: '';
  display: block;
  width: 19px;
  height: 19px;
  border-radius: 50%;
  background: white;
  box-shadow: 0 1px 3px #10224d33;
  transition: transform 0.18s;
}
.toggle[aria-checked='true'] {
  color: var(--blue);
}
.toggle[aria-checked='true'] i {
  background: #3069ee;
}
.toggle[aria-checked='true'] i::after {
  transform: translateX(19px);
}
.themes,
.address {
  display: grid;
  gap: 12px;
  margin-top: 21px;
}
.themes {
  grid-template-columns: repeat(3, minmax(0, 1fr));
  margin-bottom: 21px;
}
.themes label,
.interval label {
  position: relative;
  cursor: pointer;
}
input[type='radio'] {
  position: absolute;
  opacity: 0;
  width: 1px;
  height: 1px;
}
input[type='radio']:focus-visible + span {
  outline: 3px solid var(--blue);
  outline-offset: 3px;
}
.option {
  display: block;
  padding: 4px;
  border: 1px solid var(--line);
  border-radius: 12px;
  transition: border-color 0.15s;
}
.option:hover {
  border-color: var(--blue);
}
:checked + .option {
  background: var(--tint);
  border-color: var(--blue);
  color: var(--blue);
  box-shadow: inset 0 0 0 1px var(--blue);
}
.thumb {
  position: relative;
  display: block;
  height: clamp(62px, 8cqi, 94px);
  border-radius: 8px;
  overflow: hidden;
}
.thumb > svg {
  width: 100%;
  height: 100%;
  position: absolute;
  inset: 0;
}
.thumb .light {
  --surface: #edf1fa;
  --tile: #fff;
  --tick: #d9e1ef;
}
.thumb .dark {
  --surface: #171e2f;
  --tile: #2b354c;
  --tick: #65728c;
}
.thumb svg + svg {
  clip-path: inset(0 0 0 50%);
}
.thumb i {
  position: absolute;
  top: 5px;
  right: 5px;
  width: 18px;
  height: 18px;
  display: grid;
  place-items: center;
  border-radius: 50%;
  color: #fff;
  background: #3069ee;
  box-shadow: 0 0 0 1.5px var(--panel);
}
.caption {
  text-align: center;
  justify-content: center;
  gap: 6px;
  font-size: 13px;
  font-weight: 550;
  padding: 9px 0 5px;
}
.language-row {
  margin-top: auto;
  margin-bottom: 17px;
  padding-top: 17px;
  border-top: 1px solid var(--line);
}
.language-row + .foot {
  margin-top: 0;
}
.foot + .foot {
  margin-top: 12px;
  padding-top: 0;
  border: 0;
}
.foot {
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
  margin-top: auto;
  padding-top: 17px;
  border-top: 1px solid var(--line);
  font-size: 14px;
}
.foot b {
  font-weight: 550;
}
.interval {
  gap: 3px;
  padding: 4px;
  border-radius: 10px;
  background: var(--soft);
}
.interval span {
  display: block;
  color: var(--muted);
  text-align: center;
  padding: 7px 13px;
  font-weight: 550;
  font-size: 13px;
  border-radius: 7px;
}
.interval label:hover span {
  color: var(--blue);
}
.interval :checked + span {
  color: var(--blue);
  background: var(--panel);
  box-shadow: 0 1px 4px #17244418;
}
.interval :disabled + span {
  cursor: not-allowed;
  opacity: 0.6;
}
.address {
  grid-template-columns: minmax(0, 2fr) minmax(83px, 1fr);
}
.address label,
.password-form label {
  display: grid;
  gap: 8px;
  font-weight: 550;
  font-size: 13px;
  min-width: 0;
}
.address .field,
.password-form .field {
  width: 100%;
  min-width: 0;
  font-weight: 400;
  font-variant-numeric: tabular-nums;
}
.address [aria-invalid='true'] {
  border-color: var(--red);
}
.address [readonly] {
  background: var(--soft);
  color: var(--muted);
}
p {
  font-size: 13px;
  color: var(--muted);
  line-height: 1.7;
  margin: 6px 0 0;
}
#address-info {
  margin: 13px 0 20px;
}
.account {
  flex-direction: row;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 14px;
}
.actions {
  flex-wrap: wrap;
  gap: 10px;
}
.endpoint {
  gap: 4px;
  min-width: 0;
}
code {
  font:
    13px ui-monospace,
    monospace;
  overflow-wrap: anywhere;
  user-select: all;
}
.password-form label + p {
  margin-top: 8px;
}
.password-form p + label {
  margin-top: 16px;
}
.auth-details,
.auth-user,
.password-form .choose-password {
  font-size: 13px;
}
.auth-details {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
  padding-top: 16px;
  margin-top: 16px;
  border-top: 1px solid var(--line);
}
.auth-user {
  margin-bottom: 16px;
}
.password-form .choose-password {
  display: flex;
  align-items: center;
  margin-bottom: 12px;
  cursor: pointer;
}
.choose-password input {
  accent-color: var(--blue);
  margin: 0;
}
.auth-restart {
  margin-top: 14px;
  color: color-mix(in srgb, #ce7906 78%, var(--text));
}
.error {
  color: var(--red);
}
@container (max-width:815px) {
  .layout {
    grid-template-columns: minmax(0, 1fr);
  }
  .thumb {
    height: clamp(65px, 15cqi, 100px);
  }
}
@container (max-width:400px) {
  .toggle span {
    display: none;
  }
  .about .actions {
    width: 100%;
  }
  .about .actions select {
    min-width: 0;
    flex: 1 1 90px;
  }
  .about .actions .btn {
    flex-grow: 1;
  }
  .account .actions .btn,
  .about .actions .btn {
    padding-inline: 9px;
    flex-shrink: 1;
    white-space: normal;
    height: auto;
    min-height: 38px;
  }
  .panel {
    padding: 16px;
  }
  .themes,
  .address {
    gap: 8px;
    margin-top: 16px;
  }
  .thumb {
    height: 54px;
  }
  .caption {
    font-size: 12px;
    gap: 4px;
  }
  .caption svg {
    display: none;
  }
  .foot {
    gap: 8px;
    font-size: 13px;
  }
  .interval span {
    padding: 7px 9px;
  }
  code {
    font-size: 12px;
  }
  .foot .btn {
    font-size: 13px;
    padding-inline: 10px;
  }
}
</style>
