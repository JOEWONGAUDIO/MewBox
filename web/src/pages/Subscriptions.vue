<script setup lang="ts">
import { computed, reactive, ref } from 'vue'
import { t, locale } from '../i18n'
import {
  ArrowRight,
  CalendarDays,
  Check,
  Cloud,
  Compass,
  FileUp,
  Network,
  Orbit,
  Pencil,
  Plus,
  RefreshCw,
  Search,
  ShieldAlert,
  Trash2,
  Waves,
  X,
} from 'lucide-vue-next'
import Modal from '../components/Modal.vue'
import {
  state,
  action as send,
  toast,
  lastError,
  navigate,
  now,
  remaining,
  formatBytes,
  type Subscription,
} from '../store'

const icons = [Cloud, Orbit, Waves, Compass]
const query = ref('')
const visible = computed(() => {
  const key = query.value.trim().toLowerCase()
  return state.subs.filter((s) => s.name.toLowerCase().includes(key) || s.host.toLowerCase().includes(key))
})
const updating = ref<number>()
const batch = ref(false)
const locked = computed(() => state.busy || updating.value !== undefined)
const remote = computed(() => state.subs.filter((s) => !!s.host))
const firstId = ref<number>()
const maxSize = 2 * 1024 * 1024
const extensions = ['.yaml', '.yml', '.json', '.txt', '.b64', '.base64', '.uri', '.list', '.conf']

function age(updated: number) {
  if (!updated) return t('暂无更新时间')
  const minutes = Math.floor((now.value - updated) / 60000)
  if (minutes < 1) return t('刚刚更新')
  if (minutes < 60) return t('{count} 分钟前更新', { count: minutes })
  if (minutes < 1440) return t('{count} 小时前更新', { count: Math.floor(minutes / 60) })
  const days = Math.floor(minutes / 1440)
  return days === 1 ? t('1 天前更新') : t('{count} 天前更新', { count: days })
}
function expiry(s: Subscription) {
  // Parse as a local calendar date to avoid shifting it across time zones.
  const date = new Date(s.expire + 'T00:00:00').toLocaleDateString(locale.value)
  return remaining(s) ? t('{date} 到期', { date }) : t('{date} 已到期', { date })
}
function percent(s: Subscription) {
  return s.total > 0 ? Math.min(100, Math.max(0, Math.round((100 * s.used) / s.total))) : 0
}

async function refresh(item?: Subscription) {
  if (locked.value) return
  const queue = item ? [item] : [...remote.value]
  let updated = 0
  batch.value = !item
  try {
    for (const sub of queue) {
      if (!state.subs.some((s) => s.id === sub.id && s.host)) continue
      updating.value = sub.id
      if (await send('sub.update', { id: sub.id })) updated++
    }
    if (queue.length > 1)
      toast(t('已更新 {count} 份订阅，{failed} 份未更新', { count: updated, failed: queue.length - updated }))
  } finally {
    updating.value = undefined
    batch.value = false
  }
}

type Source = 'keep' | 'url' | 'yaml' | 'links'
const editor = ref(false)
const draft = reactive({
  id: 0,
  name: '',
  url: '',
  yaml: '',
  auto: true,
  intervalHours: 24,
  skipCertVerify: false,
})
const confirmSkip = ref(false)
const source = ref<Source>('url')
const manual = computed(() => source.value === 'yaml' || source.value === 'links')
const current = computed(() => state.subs.find((s) => s.id === draft.id))
const canAuto = computed(() => source.value === 'url' || (source.value === 'keep' && !!current.value?.host))
const error = ref('')
const picker = ref<HTMLInputElement>()
const reading = ref(false)
let fileVersion = 0
let original: Subscription | undefined

function edit(sub?: Subscription, mode?: Source) {
  original = sub
  draft.id = sub?.id ?? 0
  draft.name = sub?.name ?? ''
  draft.auto = sub?.auto ?? true
  draft.intervalHours = sub?.intervalHours ?? 24
  draft.url = draft.yaml = ''
  chooseSource(mode ?? (sub ? 'keep' : 'url'))
  editor.value = true
}
function chooseSource(kind: Source) {
  fileVersion++
  reading.value = false
  source.value = kind
  // Replacing a subscription never carries forward its certificate exception.
  draft.skipCertVerify = kind === 'keep' && !!current.value?.skipCertVerify
  confirmSkip.value = false
  error.value = ''
}
function toggleVerification() {
  if (draft.skipCertVerify) draft.skipCertVerify = false
  else confirmSkip.value = true
}
function acceptRisk() {
  draft.skipCertVerify = true
  confirmSkip.value = false
}
function closeEditor() {
  editor.value = false
  original = undefined
  chooseSource('url')
  draft.name = draft.url = draft.yaml = ''
}
async function loadFile(event: Event) {
  const input = event.target as HTMLInputElement
  const file = input.files?.[0]
  if (!file) return
  input.value = ''
  const version = ++fileVersion
  draft.yaml = ''
  error.value = ''
  if (!extensions.some((ext) => file.name.toLowerCase().endsWith(ext))) {
    error.value = t('请使用 YAML、JSON 或纯文本订阅文件。')
    return
  }
  if (file.size > maxSize) {
    error.value = t('文件大小不能超过 2 MiB')
    return
  }
  reading.value = true
  try {
    const text = await file.text()
    if (version !== fileVersion) return
    draft.yaml = text
    if (!text.trim()) error.value = t('文件为空，请重新选择')
  } catch {
    if (version === fileVersion) error.value = t('读取文件失败，请重试或直接粘贴订阅内容。')
  } finally {
    if (version === fileVersion) reading.value = false
  }
}
function validURL(value: string) {
  if (!/^https:\/\//i.test(value) || /[\s#\\]/.test(value)) return false
  try {
    const u = new URL(value)
    return !!u.hostname && !u.username && !u.password
  } catch {
    return false
  }
}
async function save() {
  if (locked.value || reading.value || confirmSkip.value) return
  const { id, intervalHours, skipCertVerify } = draft
  const auto = canAuto.value && draft.auto
  const name = draft.name.trim()
  const url = source.value === 'url' ? draft.url.trim() : ''
  const yaml = manual.value ? draft.yaml : ''
  error.value = ''
  if (!name || [...name].length > 24 || /[:/\\?=&\p{Cc}]/u.test(name)) {
    error.value = t('请填写 1 至 24 字的订阅名称，勿输入链接或密钥。')
  } else if (state.subs.some((s) => s.id !== id && s.name.toLowerCase() === name.toLowerCase())) {
    error.value = t('已存在同名订阅，请换一个名称。')
  } else if (source.value === 'url' && !validURL(url)) {
    error.value = t('请填写有效的 HTTPS 订阅地址。')
  } else if (manual.value && !yaml.trim()) {
    error.value = t('请粘贴订阅内容或选择文件。')
  } else if (new Blob([yaml]).size > maxSize) {
    error.value = t('订阅内容不能超过 2 MiB。')
  } else if (id && !current.value) {
    error.value = t('订阅已被删除，请关闭窗口后重试。')
  } else if (
    source.value === 'keep' &&
    skipCertVerify &&
    (original?.updated !== current.value?.updated ||
      original?.skipCertVerify !== current.value?.skipCertVerify)
  ) {
    // Polls advance the global revision while this editor remains open. Do not
    // re-enable an exception for a source another client changed or secured.
    error.value = t('配置已在另一处更新，请检查后重试')
  } else if (auto && (!Number.isInteger(intervalHours) || intervalHours < 1 || intervalHours > 168)) {
    error.value = t('更新周期须为 1 至 168 的整数小时。')
  }
  if (error.value) return
  const first = !state.subs.length
  if (
    !(await send('sub.save', {
      id,
      name,
      url,
      yaml,
      auto,
      intervalHours: auto ? intervalHours : undefined,
      skipCertVerify,
    }))
  ) {
    error.value = lastError.value || t('保存订阅失败，请检查订阅内容。')
    return
  }
  if (first) firstId.value = state.subId
  query.value = ''
  closeEditor()
}

const action = ref<'activate' | 'delete'>()
const selectedId = ref<number>()
const selected = computed(() => state.subs.find((s) => s.id === selectedId.value))
const replacement = computed(() => state.subs.find((s) => s.id !== selectedId.value))
function confirmAction(sub: Subscription, kind: 'activate' | 'delete') {
  selectedId.value = sub.id
  error.value = ''
  action.value = kind
}
async function applyAction() {
  const sub = selected.value
  if (!sub || !action.value || locked.value) return
  error.value = ''
  if (!(await send(action.value === 'activate' ? 'sub.use' : 'sub.delete', { id: sub.id }))) {
    error.value = lastError.value || t('订阅操作失败，请重试。')
    return
  }
  action.value = undefined
  query.value = ''
}
</script>

<template>
  <section class="subscriptions stack">
    <div v-if="state.subs.length" class="tools">
      <div class="search">
        <Search :size="17" />
        <input
          v-model="query"
          class="field"
          type="text"
          :aria-label="t('搜索订阅')"
          :placeholder="t('搜索订阅名称或域名')"
          autocomplete="off"
          @keydown.esc="query = ''"
        />
        <button v-if="query" class="icon-btn" :aria-label="t('清空搜索')" @click="query = ''">
          <X :size="16" />
        </button>
      </div>
      <button
        class="btn"
        :disabled="locked || !remote.length"
        :title="t('更新所有 HTTPS 订阅')"
        @click="refresh()"
      >
        <RefreshCw :size="16" :class="{ spin: batch }" />
        {{ t('全部更新') }}
      </button>
      <button class="btn primary" :disabled="locked" @click="edit()">
        <Plus :size="18" />
        {{ t('添加订阅') }}
      </button>
    </div>
    <aside class="guide" v-if="firstId && firstId === state.subId && !state.running">
      <span>{{ t('首份订阅已选中。前往仪表盘启动代理，即可使用当前线路。') }}</span>
      <button class="btn" @click="navigate('home')">
        {{ t('前往仪表盘') }}
        <ArrowRight :size="15" />
      </button>
    </aside>
    <div v-if="visible.length" class="cards">
      <article
        v-for="s in visible"
        :key="s.id"
        class="card sub"
        :class="{ active: state.subId === s.id }"
        :aria-label="s.name"
      >
        <div class="identity">
          <span class="mark" :class="'tone-' + (s.id % icons.length)">
            <component :is="icons[s.id % icons.length]" :size="24" :stroke-width="1.8" />
          </span>
          <div class="titles">
            <div class="name">
              <strong class="card-title" :title="s.name">{{ s.name }}</strong>
              <span v-if="state.subId === s.id" class="in-use">
                <Check :size="13" :stroke-width="2.6" />
                {{ state.running ? t('使用中') : t('已选中') }}
              </span>
            </div>
            <div class="domain" :title="s.host || t('手动导入')">{{ s.host || t('手动导入') }}</div>
          </div>
          <button
            class="icon-btn"
            :aria-label="t('编辑订阅 {name}', { name: s.name })"
            :title="t('编辑订阅')"
            :disabled="locked"
            @click="edit(s)"
          >
            <Pencil :size="16" />
          </button>
          <button
            class="icon-btn remove"
            :aria-label="t('删除订阅 {name}', { name: s.name })"
            :title="t('删除订阅')"
            :disabled="locked"
            @click="confirmAction(s, 'delete')"
          >
            <Trash2 :size="16" />
          </button>
        </div>

        <div v-if="s.total > 0" class="usage" :class="{ low: percent(s) >= 90 }">
          <div class="quota">
            <span>
              {{ t('已用') }}
              <b>{{ formatBytes(s.used) }}</b>
              / {{ formatBytes(s.total) }}
            </span>
            <strong>{{ percent(s) }}%</strong>
          </div>
          <div class="track" role="progressbar" :aria-valuenow="percent(s)" :aria-label="t('已用流量占比')">
            <div :style="{ width: percent(s) + '%' }"></div>
          </div>
        </div>
        <div v-else class="usage unknown">
          <span v-if="s.used > 0">{{ t('已用') }} {{ formatBytes(s.used) }} ·</span>
          {{ t('流量额度未提供') }}
        </div>
        <div class="facts">
          <span>
            <Network :size="15" />
            {{ s.count === 1 ? t('1 个节点') : t('{count} 个节点', { count: s.count }) }}
          </span>
          <span v-if="s.expire" :class="{ expired: !remaining(s) }">
            <CalendarDays :size="15" />
            {{ expiry(s) }}
          </span>
          <span v-else>
            <CalendarDays :size="15" />
            {{ t('到期时间未提供') }}
          </span>
          <span v-if="s.skipped" class="skipped">
            {{ s.skipped === 1 ? t('已跳过 1 个节点') : t('已跳过 {count} 个节点', { count: s.skipped }) }}
          </span>
          <span v-if="s.notices" class="notice-count">
            {{
              s.notices === 1
                ? t('已过滤 1 条服务商提示')
                : t('已过滤 {count} 条服务商提示', { count: s.notices })
            }}
          </span>
          <span v-if="s.skipCertVerify" class="cert-risk">
            <ShieldAlert :size="15" />
            {{ t('已跳过节点证书验证') }}
          </span>
        </div>
        <div class="controls">
          <div class="update-time" :title="s.updated ? new Date(s.updated).toLocaleString(locale) : ''">
            {{ age(s.updated) }}
            <small>
              {{
                !s.host
                  ? t('本地导入')
                  : s.auto
                    ? t('每 {hours} 小时自动更新', { hours: s.intervalHours })
                    : t('手动更新')
              }}
            </small>
          </div>
          <button v-if="s.host" class="btn" :disabled="locked" @click="refresh(s)">
            <RefreshCw :size="15" :class="{ spin: updating === s.id }" />
            {{ updating === s.id ? t('更新中') : t('更新') }}
          </button>
          <button v-else class="btn" :disabled="locked" @click="edit(s, 'yaml')">
            <FileUp :size="15" />
            {{ t('重新导入') }}
          </button>
          <button
            v-if="state.subId !== s.id"
            class="btn choose"
            :disabled="locked"
            @click="confirmAction(s, 'activate')"
          >
            {{ t('使用') }}
          </button>
        </div>
      </article>
    </div>
    <div v-else-if="!state.subs.length" class="card no-results">
      <span class="mark"><Cloud :size="25" /></span>
      <strong class="card-title">{{ t('添加第一份订阅') }}</strong>
      <p>{{ t('使用 HTTPS 订阅地址，或导入 Clash YAML、Base64 和节点 URI 列表。') }}</p>
      <button class="btn primary" :disabled="locked" @click="edit()">
        <Plus :size="17" />
        {{ t('添加订阅') }}
      </button>
    </div>
    <div v-else class="card no-results">
      <Search :size="28" />
      {{ t('没有匹配的订阅') }}
      <button class="btn" @click="query = ''">{{ t('清空搜索') }}</button>
    </div>
  </section>

  <Modal v-if="editor" :title="draft.id ? t('编辑订阅') : t('添加订阅')" @close="!locked && closeEditor()">
    <form id="subscription-form" class="editor" autocomplete="off" @submit.prevent="save" @input="error = ''">
      <label>
        {{ t('订阅名称') }}
        <input
          v-model="draft.name"
          :disabled="locked"
          type="text"
          class="field"
          :placeholder="t('例如 家庭线路')"
          maxlength="24"
          required
        />
      </label>
      <div class="source" role="group" :aria-label="t('订阅来源')">
        <button
          v-if="draft.id"
          type="button"
          :disabled="locked"
          :aria-pressed="source === 'keep'"
          @click="chooseSource('keep')"
        >
          {{ t('保留来源') }}
        </button>
        <button
          type="button"
          :disabled="locked"
          :aria-pressed="source === 'url'"
          @click="chooseSource('url')"
        >
          {{ t('HTTPS 订阅') }}
        </button>
        <button
          type="button"
          :disabled="locked"
          :aria-pressed="source === 'yaml'"
          @click="chooseSource('yaml')"
        >
          Clash YAML
        </button>
        <button
          type="button"
          :disabled="locked"
          :aria-pressed="source === 'links'"
          @click="chooseSource('links')"
        >
          Base64 / URI
        </button>
      </div>
      <div v-if="source === 'keep'" class="help">
        {{
          t('当前来源为 {source}。只修改订阅设置，原有节点保持不变。', {
            source: current?.host || t('手动导入'),
          })
        }}
      </div>
      <label v-else-if="source === 'url'">
        {{ t('HTTPS 订阅地址') }}
        <input
          v-model="draft.url"
          :disabled="locked"
          type="text"
          class="field address"
          inputmode="url"
          spellcheck="false"
          autocapitalize="off"
          autocomplete="off"
          aria-describedby="url-note"
          maxlength="8192"
          placeholder="https://"
          required
        />
        <span id="url-note" class="help">
          {{ t('由 NAS 下载订阅，仅导入配置中的节点。保存后只显示域名。') }}
        </span>
      </label>
      <div v-else class="yaml">
        <div class="split">
          <label for="paste-profile">{{ source === 'links' ? t('Base64 或节点 URI') : 'Clash YAML' }}</label>
          <input type="file" hidden ref="picker" :accept="extensions.join(',')" @change="loadFile" />
          <button type="button" class="btn" :disabled="reading || locked" @click="picker?.click()">
            <FileUp :size="15" />
            {{ reading ? t('读取中') : t('选择文件') }}
          </button>
        </div>
        <textarea
          v-model="draft.yaml"
          id="paste-profile"
          class="field"
          rows="6"
          spellcheck="false"
          autocomplete="off"
          autocorrect="off"
          autocapitalize="off"
          :disabled="reading || locked"
          aria-describedby="profile-note"
          :placeholder="
            source === 'links'
              ? t('粘贴完整的 Base64 订阅，或每行一个节点 URI')
              : t('粘贴包含 proxies 节点列表的 YAML 配置')
          "
          required
        ></textarea>
        <small class="help" id="profile-note">
          <template v-if="source === 'links'">{{ t('请使用节点分享链接或其 Base64 编码。') }}</template>
          <template v-else>{{ t('只导入 proxies 列表中的节点。') }}</template>
          {{ t('最多 2 MiB，导入后需手动更新。内容可能包含密钥，请勿分享。') }}
        </small>
      </div>
      <div class="schedule" v-if="canAuto">
        <label class="auto">
          <input v-model="draft.auto" :disabled="locked" type="checkbox" />
          {{ t('自动更新') }}
        </label>
        <template v-if="draft.auto">
          <label class="interval">
            {{ t('每') }}
            <input
              v-model.number="draft.intervalHours"
              class="field"
              type="number"
              inputmode="numeric"
              min="1"
              max="168"
              step="1"
              required
              :disabled="locked"
              :aria-label="t('更新周期（小时）')"
              aria-describedby="interval-note"
            />
            {{ t('小时') }}
          </label>
          <small id="interval-note" class="help">
            {{ t('从上次成功更新起算，可设为 1 至 168 个整小时。') }}
          </small>
        </template>
      </div>
      <div class="verification">
        <label class="auto" :class="{ 'cert-risk': draft.skipCertVerify }">
          <input
            id="skip-cert-verify"
            type="checkbox"
            :checked="draft.skipCertVerify || confirmSkip"
            :disabled="locked || reading"
            aria-describedby="cert-note"
            aria-haspopup="dialog"
            @change="toggleVerification"
          />
          {{ t('跳过节点证书验证') }}
        </label>
        <small id="cert-note" class="help">
          {{ t('仅用于此订阅的兼容节点。开启后可能遭遇冒充或拦截，建议保持关闭。') }}
        </small>
      </div>
      <div v-if="error" role="alert" class="error">{{ error }}</div>
      <div v-else-if="!state.subs.length" class="preview">
        {{ t('首份订阅将自动选中，启动代理后生效。') }}
      </div>
      <div
        v-else-if="
          draft.id === state.subId && state.running && draft.skipCertVerify !== current?.skipCertVerify
        "
        class="preview"
      >
        {{ t('保存将重启代理，当前连接会中断。') }}
      </div>
      <div v-else-if="draft.id === state.subId && source !== 'keep' && state.running" class="preview">
        {{ t('替换当前订阅的节点可能重启代理，现有连接可能中断。') }}
      </div>
    </form>
    <template #footer>
      <button class="btn" :disabled="locked" @click="closeEditor">{{ t('取消') }}</button>
      <button type="submit" form="subscription-form" class="btn primary" :disabled="reading || locked">
        {{ state.busy ? t('保存中…') : draft.id ? t('保存修改') : t('添加订阅') }}
      </button>
    </template>
  </Modal>

  <Modal v-if="confirmSkip" :title="t('跳过节点证书验证？')" @close="confirmSkip = false">
    <div class="question">
      <p class="cert-risk">{{ t('跳过验证后，攻击者可能冒充节点并截获代理凭据或流量。') }}</p>
      <p>
        {{ t('仅在信任服务商且确有需要时开启。此设置在订阅更新后仍然生效，下载订阅时仍会验证 HTTPS 证书。') }}
      </p>
    </div>
    <template #footer>
      <button id="cancel-skip-cert" class="btn" autofocus @click="confirmSkip = false">
        {{ t('取消') }}
      </button>
      <button id="confirm-skip-cert" class="btn danger" @click="acceptRisk">{{ t('确认跳过') }}</button>
    </template>
  </Modal>

  <Modal
    v-if="action && selected"
    :title="action === 'activate' ? t('切换订阅') : t('删除订阅')"
    @close="action = undefined"
  >
    <div class="question">
      <template v-if="action === 'activate'">
        {{
          selected.count === 1
            ? t('确定使用「{name}」的 1 个节点吗？', { name: selected.name })
            : t('确定使用「{name}」的 {count} 个节点吗？', { name: selected.name, count: selected.count })
        }}
        <template v-if="state.running">{{ t('当前代理将重启，所有接入设备都将切换线路。') }}</template>
        <template v-else>{{ t('下次启动代理时将使用这份订阅。') }}</template>
      </template>
      <template v-else>
        {{ t('确定删除「{name}」？', { name: selected.name }) }}
        <template v-if="state.subId === selected.id">
          <template v-if="replacement">
            {{ t('删除后将自动选择「{name}」。', { name: replacement.name }) }}
            <span v-if="state.running">{{ t('代理将重启，现有连接可能中断。') }}</span>
          </template>
          <template v-else>{{ t('这是最后一份订阅。删除后代理将停止。') }}</template>
        </template>
        {{ t('此操作无法撤销。') }}
      </template>
      <p v-if="error" role="alert" class="error">{{ error }}</p>
    </div>
    <template #footer>
      <button class="btn" @click="action = undefined">{{ t('取消') }}</button>
      <button
        class="btn"
        :class="action === 'activate' ? 'primary' : 'danger'"
        :disabled="locked"
        @click="applyAction"
      >
        {{ action === 'activate' ? t('确认切换') : t('确认删除') }}
      </button>
    </template>
  </Modal>
</template>

<style scoped>
.subscriptions {
  container-type: inline-size;
  font-variant-numeric: tabular-nums;
}
.tools,
.identity,
.name,
.in-use,
.mark,
.quota,
.facts,
.facts span,
.controls {
  display: flex;
  align-items: center;
}
.tools {
  gap: 12px;
  flex-wrap: wrap;
}
.search {
  position: relative;
  margin-right: auto;
  width: clamp(255px, 36%, 350px);
}
.search .field {
  width: 100%;
  background: var(--panel);
  padding-inline: 39px 34px;
}
.search > svg,
.search button {
  position: absolute;
  top: 50%;
  transform: translateY(-50%);
  color: var(--muted);
}
.search > svg {
  left: 13px;
  pointer-events: none;
}
.search button {
  right: 4px;
}
.cards {
  display: grid;
  gap: var(--gap);
  grid-template-columns: repeat(3, minmax(0, 1fr));
}
.sub {
  display: flex;
  flex-direction: column;
  padding: var(--pad);
  min-width: 0;
  container-type: inline-size;
}
.sub.active {
  border-color: color-mix(in srgb, var(--blue) 52%, var(--line));
  box-shadow: 0 3px 16px #3169ed0a;
}
.identity {
  gap: 3px;
}
.mark {
  flex: none;
  justify-content: center;
  width: 44px;
  height: 44px;
  border-radius: 14px;
  margin-right: 9px;
  color: var(--blue);
  background: var(--tint);
}
.tone-2 {
  color: var(--green);
  background: color-mix(in srgb, currentColor 11%, transparent);
}
.tone-3 {
  color: #9874ec;
  background: color-mix(in srgb, currentColor 12%, transparent);
}
.tone-0 {
  color: #da8b31;
  background: color-mix(in srgb, currentColor 12%, transparent);
}
.titles {
  flex: 1;
  min-width: 0;
}
.name {
  gap: 8px;
}
.name strong,
.domain {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.in-use {
  flex: none;
  gap: 3px;
  border-radius: 6px;
  padding: 3px 6px;
  color: var(--blue);
  background: var(--tint);
  font-size: 11px;
  font-weight: 600;
}
.domain {
  margin-top: 4px;
  color: var(--muted);
  font-size: 12px;
}
.identity .icon-btn {
  color: var(--muted);
  flex: none;
}
.identity .icon-btn:hover {
  color: var(--blue);
}
.identity .remove:hover {
  color: var(--red);
}
.usage {
  margin-top: 25px;
  --fill: var(--blue);
}
.usage.low {
  --fill: var(--red);
}
.quota,
.facts {
  justify-content: space-between;
  color: var(--muted);
  font-size: 13px;
  gap: 10px;
}
.quota b {
  color: var(--text);
  font-size: 18px;
  font-weight: 650;
  margin-inline: 3px;
}
.quota strong {
  color: var(--fill);
  font-weight: 650;
  font-size: 14px;
}
.track {
  margin-top: 10px;
  height: 7px;
  border-radius: 9px;
  background: var(--soft);
  overflow: hidden;
}
.track div {
  height: 100%;
  border-radius: inherit;
  background: var(--fill);
}
.facts {
  margin: 15px 0 19px;
  flex-wrap: wrap;
  font-size: 12px;
}
.facts span {
  gap: 6px;
  white-space: nowrap;
}
.facts .expired,
.cert-risk,
.error {
  color: var(--red);
}
.facts .cert-risk,
.facts .notice-count {
  white-space: normal;
}
.verification {
  border-top: 1px solid var(--line);
  padding-top: 14px;
}
.verification .help,
.question p + p {
  margin-top: 6px;
}
.controls {
  margin-top: auto;
  flex-wrap: wrap;
  gap: 8px;
  border-top: 1px solid var(--line);
  padding-top: 16px;
}
.update-time {
  margin-right: auto;
  font-size: 12px;
  line-height: 1.55;
  color: var(--text);
}
.update-time small {
  display: block;
  font-size: 12px;
  color: var(--muted);
}
.controls .btn {
  min-height: 34px;
  font-size: 13px;
  padding: 7px 12px;
}
.controls .choose {
  color: var(--blue);
  border-color: transparent;
  background: var(--tint);
  min-width: 64px;
}
.controls .choose:hover {
  background: var(--blue);
  color: var(--panel);
}
.guide {
  display: flex;
  align-items: center;
  gap: 12px;
  justify-content: space-between;
  padding: 14px 18px;
  border-radius: 14px;
  color: var(--blue);
  background: var(--tint);
  font-size: 13px;
  flex-wrap: wrap;
}
.guide button {
  color: var(--blue);
}
.unknown {
  color: var(--muted);
  background: var(--soft);
  border-radius: 9px;
  padding: 12px;
  font-size: 13px;
}
.facts .skipped {
  color: color-mix(in srgb, #c17b0a 75%, var(--text));
}
.source {
  display: flex;
  gap: 4px;
  background: var(--soft);
  padding: 4px;
  border-radius: 11px;
}
.source button {
  flex: 1;
  min-width: 0;
  padding: 7px 2px;
  font-size: 13px;
  color: var(--muted);
  overflow-wrap: anywhere;
}
@media (max-width: 420px) {
  .source {
    display: grid;
    grid-template-columns: repeat(3, minmax(0, 1fr));
  }
  .source:has(button:nth-child(4)) {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
  .source button {
    font-size: 12px;
  }
}
.source button[aria-pressed='true'] {
  color: var(--blue);
  background: var(--panel);
  box-shadow: 0 1px 4px #0f2b5114;
  font-weight: 600;
}
.yaml {
  display: grid;
  gap: 9px;
  min-width: 0;
}
.yaml .split {
  flex-wrap: wrap;
}
.yaml .btn {
  height: 32px;
  padding: 0 10px;
}
.yaml textarea.field {
  height: 133px;
  resize: vertical;
  padding: 10px 12px;
  font:
    12px/1.55 ui-monospace,
    monospace;
  overflow-wrap: anywhere;
}
.no-results strong {
  color: var(--text);
}
.no-results .mark {
  margin: 0;
}
.no-results {
  text-align: center;
  padding: 52px 16px;
  display: grid;
  justify-items: center;
  gap: 16px;
  color: var(--muted);
}
.editor,
.editor label {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 8px;
}
.editor {
  gap: 18px;
  font-size: 14px;
  color: var(--text);
}
.editor label {
  min-width: 0;
  font-weight: 550;
}
.editor .field {
  min-width: 0;
  width: 100%;
  font-weight: 400;
}
.editor .address {
  font-size: 14px;
}
.schedule,
.editor label.auto,
.editor label.interval {
  display: flex;
  align-items: center;
}
.schedule {
  flex-wrap: wrap;
  justify-content: space-between;
  gap: 8px;
}
.schedule .help {
  width: 100%;
}
.editor label.auto {
  cursor: pointer;
  gap: 10px;
}
.editor .interval .field {
  width: 76px;
  height: 34px;
  padding-inline: 10px;
}
.auto input {
  margin: 0;
  width: 16px;
  height: 16px;
  accent-color: var(--blue);
}
.help,
.error,
.preview {
  display: block;
  line-height: 1.6;
  font-weight: 400;
  font-size: 13px;
  overflow-wrap: anywhere;
}
.help {
  color: var(--muted);
}
.preview {
  padding: 12px 14px;
  background: var(--tint);
  border-radius: 10px;
  color: var(--blue);
}
.question {
  line-height: 1.8;
  overflow-wrap: anywhere;
}
.spin {
  animation: rotate 0.85s linear infinite;
}
@keyframes rotate {
  to {
    transform: rotate(360deg);
  }
}
@media (prefers-reduced-motion: reduce) {
  .spin {
    animation: none;
  }
}
@container (max-width:999px) {
  .cards {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}
@container (max-width:669px) {
  .cards {
    grid-template-columns: minmax(0, 1fr);
  }
}
@container (max-width:555px) {
  .search {
    min-width: 0;
    width: 100%;
  }
  .tools .btn {
    padding-inline: 9px;
    flex: 1;
  }
  .tools {
    gap: 10px;
  }
  .cards {
    gap: 14px;
  }
  .sub {
    padding: 18px;
  }
}
@container (max-width:270px) {
  .mark {
    width: 36px;
    height: 36px;
    margin-right: 4px;
    border-radius: 11px;
  }
  .name {
    gap: 4px;
  }
  .name strong {
    font-size: 15px;
  }
  .controls .btn {
    min-width: 0;
    padding-inline: 9px;
  }
  .identity .icon-btn {
    width: 28px;
  }
}
</style>
