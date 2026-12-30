<script setup lang="ts">
import { computed, reactive, ref } from 'vue'
import { ArrowDown, ArrowUp, CircleHelp, ListFilter, Pencil, Plus, Search, Trash2, X } from 'lucide-vue-next'
import Modal from '../components/Modal.vue'
import { action, state, toast, modes, type Rule } from '../store'
import { t } from '../i18n'

const examples: Record<string, string> = {
  'DOMAIN-SUFFIX': 'example.com',
  DOMAIN: 'www.example.com',
  'DOMAIN-KEYWORD': 'example',
  'IP-CIDR': '192.168.1.0/24',
  'DST-PORT': '443',
  NETWORK: 'TCP',
  MATCH: '',
}
const types = Object.keys(examples).filter((type) => type !== 'MATCH')
const targets = ['节点选择', 'DIRECT', 'REJECT']
// Keep the server's target value stable when the display language changes.
function targetLabel(value: string) {
  return value === '节点选择' ? t('节点选择') : value
}
const query = ref('')
const target = ref('')
const filterOn = computed(() => !!(target.value || query.value.trim()))
const enabled = computed(() => state.rules.filter((r) => r.enabled).length)
const visible = computed(() => {
  const term = query.value.trim().toLowerCase()
  return state.rules
    .map((r, index) => ({ r, index }))
    .filter(
      ({ r }) =>
        (!target.value || target.value === r.target) &&
        [r.type, r.value, r.target, targetLabel(r.target)].join(' ').toLowerCase().includes(term)
    )
})

const draft = reactive<Rule>({ id: 0, type: 'DOMAIN-SUFFIX', value: '', target: '节点选择', enabled: true })
const editing = ref(false)
const isNew = ref(false)
const deleting = ref<Rule>()
const planned = ref<{ text: () => string; rules: Rule[] }>()
const warning = computed(() =>
  state.running ? t('保存规则将重启内核，现有连接可能中断。') : t('规则将在下次启动内核时生效。')
)
let original = ''

const error = ref('')

function edit(rule?: Rule) {
  original = JSON.stringify(state.rules)
  isNew.value = !rule
  Object.assign(
    draft,
    rule ?? {
      id: Date.now(),
      type: state.rules.some((r) => r.type === 'MATCH') ? 'DOMAIN-SUFFIX' : 'MATCH',
      value: '',
      target: target.value || '节点选择',
      enabled: true,
    }
  )
  if (draft.type === 'MATCH') {
    draft.value = ''
    draft.enabled = true
  }
  error.value = ''
  editing.value = true
}
function validSubnet(value: string) {
  const [ip, prefix, ...rest] = value.split('/')
  return (
    rest.length === 0 &&
    /^(0|[1-9]\d?)$/.test(prefix ?? '') &&
    Number(prefix) <= 32 &&
    ip.split('.').length === 4 &&
    ip.split('.').every((o) => /^(0|[1-9]\d{0,2})$/.test(o) && Number(o) <= 255)
  )
}
function validate() {
  const { type, value } = draft
  if (type !== 'MATCH' && !value) return t('请填写匹配内容')
  if (/[,\s]/.test(value)) return t('匹配内容不能包含空白字符或英文逗号')
  if (
    ['DOMAIN', 'DOMAIN-SUFFIX'].includes(type) &&
    (!/^[\p{L}\p{N}.-]+$/u.test(value) || value.split('.').some((v) => !v || /^-|-$/.test(v)))
  )
    return t('请填写域名，例如 example.com')
  if (type === 'IP-CIDR' && !validSubnet(value))
    return t('请输入有效的地址段，例如 {example}', { example: examples[type] })
  if (type === 'DST-PORT' && (!/^\d+$/.test(value) || +value < 1 || +value > 65535))
    return t('端口范围为 1 到 65535')
  if (type === 'NETWORK' && !['TCP', 'UDP'].includes(value)) return t('网络协议请填写 TCP 或 UDP')
  if (
    state.rules.some(
      (r) =>
        r.id !== draft.id &&
        r.type === type &&
        (type === 'MATCH' || r.value.toLowerCase() === value.toLowerCase())
    )
  )
    return type === 'MATCH' ? t('已有兜底规则，请直接编辑它') : t('已存在相同的匹配条件')
  return ''
}
// Work on copies. A rejected config must leave the last server snapshot intact.
async function apply(rules: Rule[]) {
  if (state.busy) return false
  if (original !== JSON.stringify(state.rules)) {
    error.value = t('规则已在其他位置更新，请关闭弹窗后重试。')
    return false
  }
  const fallback = rules.at(-1)
  if (fallback?.type !== 'MATCH' || !fallback.enabled || rules.slice(0, -1).some((r) => r.type === 'MATCH')) {
    error.value = t('请保留一条启用的 MATCH 兜底规则并将它放在最后。')
    return false
  }
  error.value = ''
  const ok = await action('rules', { rules })
  if (!ok) error.value = t('规则未保存，请检查配置后重试。')
  return ok
}
async function save() {
  draft.value = draft.type === 'MATCH' ? '' : draft.value.trim()
  if (draft.type.startsWith('DOMAIN')) draft.value = draft.value.toLowerCase()
  if (draft.type === 'NETWORK') draft.value = draft.value.toUpperCase()
  error.value = validate()
  if (error.value) return
  const rules = [...state.rules]
  const pos = rules.findIndex((r) => r.id === draft.id)
  if (isNew.value) {
    if (draft.type === 'MATCH') rules.push({ ...draft })
    else rules.unshift({ ...draft })
  } else if (pos >= 0) rules[pos] = { ...draft }
  if (await apply(rules)) {
    query.value = target.value = ''
    editing.value = false
  }
}
function confirmDelete(rule: Rule) {
  if (rule.type === 'MATCH' || state.busy) return
  original = JSON.stringify(state.rules)
  error.value = ''
  deleting.value = rule
}
async function remove() {
  if (!deleting.value || deleting.value.type === 'MATCH') return
  if (await apply(state.rules.filter((r) => r.id !== deleting.value?.id))) deleting.value = undefined
}
function movable(index: number, step: number) {
  const next = state.rules[index + step]
  return (
    !state.busy && !filterOn.value && state.rules[index]?.type !== 'MATCH' && !!next && next.type !== 'MATCH'
  )
}
async function propose(text: () => string, rules: Rule[]) {
  original = JSON.stringify(state.rules)
  error.value = ''
  if (state.running) planned.value = { text, rules }
  else if (!(await apply(rules)) && error.value) toast(error.value)
}
async function confirmPlan() {
  if (planned.value && (await apply(planned.value.rules))) planned.value = undefined
}
function move(index: number, step: number) {
  if (!movable(index, step)) return
  const rules = [...state.rules]
  const [rule] = rules.splice(index, 1)
  rules.splice(index + step, 0, rule)
  propose(
    () => t('将「{value}」调整到第 {position} 位。', { value: rule.value, position: index + step + 1 }),
    rules
  )
}
function toggle(r: Rule) {
  if (r.type === 'MATCH' || state.busy) return
  const rules = state.rules.map((rule) => (rule.id === r.id ? { ...rule, enabled: !rule.enabled } : rule))
  propose(
    () =>
      r.enabled
        ? t('停用规则「{value}」。', { value: r.value })
        : t('启用规则「{value}」。', { value: r.value }),
    rules
  )
}
</script>

<template>
  <section class="card rules">
    <div class="tools">
      <div class="search">
        <Search :size="16" />
        <input
          v-model="query"
          class="field"
          :placeholder="t('搜索规则类型、内容或策略')"
          :aria-label="t('搜索规则')"
          @keydown.esc="query = ''"
        />
        <button v-if="query" class="icon-btn" :aria-label="t('清空搜索')" @click="query = ''">
          <X :size="15" />
        </button>
      </div>
      <select v-model="target" class="field" :aria-label="t('筛选策略')">
        <option value="">{{ t('全部策略') }}</option>
        <option v-for="item in targets" :key="item" :value="item">{{ targetLabel(item) }}</option>
      </select>
      <button class="btn primary" :disabled="state.busy" @click="edit()">
        <Plus :size="17" />
        {{ t('添加规则') }}
      </button>
    </div>
    <p class="hint">
      <CircleHelp :size="15" />
      <span>
        {{
          state.mode !== 'rule'
            ? t('当前为{mode}模式，切换至规则模式后生效。', { mode: modes[state.mode] })
            : filterOn
              ? t('清除筛选后可调整规则顺序。')
              : t('新连接按顺序匹配，命中第一条启用的规则后停止。')
        }}
        {{ warning }}
      </span>
    </p>
    <div class="rule head">
      <span>{{ t('顺序') }}</span>
      <span>{{ t('规则类型') }}</span>
      <span>{{ t('匹配内容') }}</span>
      <span>{{ t('策略') }}</span>
      <span>{{ t('启用') }}</span>
      <span>{{ t('操作') }}</span>
    </div>
    <div v-for="{ r, index } in visible" :key="r.id" class="rule" :class="{ inactive: !r.enabled }">
      <div class="order">
        <span>{{ String(index + 1).padStart(2, '0') }}</span>
        <div v-if="r.type !== 'MATCH'">
          <button
            :title="t('上移')"
            :aria-label="t('上移第 {index} 条规则', { index: index + 1 })"
            :disabled="!movable(index, -1)"
            @click="move(index, -1)"
          >
            <ArrowUp :size="13" />
          </button>
          <button
            :title="t('下移')"
            :aria-label="t('下移第 {index} 条规则', { index: index + 1 })"
            :disabled="!movable(index, 1)"
            @click="move(index, 1)"
          >
            <ArrowDown :size="13" />
          </button>
        </div>
      </div>
      <code>{{ r.type }}</code>
      <b class="value" :title="r.value">{{ r.type === 'MATCH' ? t('其他所有请求') : r.value }}</b>
      <span class="target" :class="{ direct: r.target === 'DIRECT', reject: r.target === 'REJECT' }">
        {{ targetLabel(r.target) }}
      </span>
      <button
        role="switch"
        class="toggle"
        :aria-label="t('启用规则 {value}', { value: r.value || r.type })"
        :aria-checked="r.enabled"
        :disabled="state.busy || r.type === 'MATCH'"
        :title="r.type === 'MATCH' ? t('兜底规则必须启用') : undefined"
        @click="toggle(r)"
      ></button>
      <div class="actions">
        <button
          class="icon-btn"
          :title="t('编辑规则')"
          :disabled="state.busy"
          :aria-label="t('编辑规则 {value}', { value: r.value || r.type })"
          @click="edit(r)"
        >
          <Pencil :size="15" />
        </button>
        <button
          class="icon-btn"
          :title="r.type === 'MATCH' ? t('兜底规则不能删除') : t('删除规则')"
          :disabled="state.busy || r.type === 'MATCH'"
          :aria-label="t('删除规则 {value}', { value: r.value || r.type })"
          @click="confirmDelete(r)"
        >
          <Trash2 :size="15" />
        </button>
      </div>
    </div>
    <div v-if="!visible.length" class="empty muted">
      <ListFilter :size="30" />
      {{ state.rules.length ? t('没有匹配的规则') : t('暂无规则') }}
      <button v-if="filterOn" class="btn" @click="query = target = ''">{{ t('清除筛选') }}</button>
    </div>
    <div class="summary muted">
      {{ t('共 {count} 条规则 · 已启用 {enabled} 条', { count: state.rules.length, enabled }) }}
      <span v-if="filterOn">{{ t('· 匹配 {count} 条', { count: visible.length }) }}</span>
    </div>
  </section>
  <Modal v-if="editing" :title="isNew ? t('添加规则') : t('编辑规则')" @close="editing = false">
    <form id="rule-editor" class="editor" @submit.prevent="save" @input="error = ''">
      <label>
        {{ t('规则类型') }}
        <input v-if="draft.type === 'MATCH'" value="MATCH" class="field" readonly />
        <select v-else v-model="draft.type" class="field" @change="draft.value = ''">
          <option v-for="type in types" :key="type">{{ type }}</option>
        </select>
      </label>
      <label v-if="draft.type !== 'MATCH'">
        {{ t('匹配内容') }}
        <input
          class="field"
          v-model="draft.value"
          :placeholder="examples[draft.type] || t('填写匹配内容')"
          maxlength="255"
          spellcheck="false"
        />
      </label>
      <label>
        {{ t('策略') }}
        <select v-model="draft.target" class="field">
          <option v-for="item in targets" :key="item" :value="item">{{ targetLabel(item) }}</option>
        </select>
      </label>
      <label v-if="draft.type !== 'MATCH'" class="enable">
        <input type="checkbox" v-model="draft.enabled" />
        {{ t('启用此规则') }}
      </label>
      <small>{{ warning }}</small>
      <small v-if="error" role="alert">{{ error }}</small>
      <small v-else-if="draft.type === 'MATCH'">{{ t('兜底规则排在最后，匹配其余请求。') }}</small>
      <small v-else-if="isNew">{{ t('新规则将排在首位，可在列表中调整顺序。') }}</small>
    </form>
    <template #footer>
      <button class="btn" @click="editing = false">{{ t('取消') }}</button>
      <button class="btn primary" form="rule-editor" type="submit" :disabled="state.busy">
        {{ t('保存规则') }}
      </button>
    </template>
  </Modal>
  <Modal v-if="deleting" :title="t('删除规则')" @close="deleting = undefined">
    <div class="confirm">
      {{ t('确定删除 {type} {value} 这条规则吗？', { type: deleting.type, value: deleting.value }) }}
      {{ warning }}
      <p v-if="error" role="alert">{{ error }}</p>
    </div>
    <template #footer>
      <button class="btn" @click="deleting = undefined">{{ t('取消') }}</button>
      <button class="btn danger" :disabled="state.busy" @click="remove">{{ t('删除规则') }}</button>
    </template>
  </Modal>
  <Modal v-if="planned" :title="t('确认修改规则')" @close="planned = undefined">
    <div class="confirm">{{ planned.text() }} {{ warning }}</div>
    <p v-if="error" role="alert">{{ error }}</p>
    <template #footer>
      <button class="btn" @click="planned = undefined">{{ t('取消') }}</button>
      <button class="btn primary" :disabled="state.busy" @click="confirmPlan">{{ t('保存规则') }}</button>
    </template>
  </Modal>
</template>

<style scoped>
.rules {
  overflow: hidden;
  font-size: 13px;
  container-type: inline-size;
}
.tools,
.order,
.actions,
.hint,
.enable {
  display: flex;
  align-items: center;
  gap: 10px;
}
.tools {
  padding: 20px 20px 14px;
  flex-wrap: wrap;
}
.search {
  position: relative;
  flex: 1;
  max-width: 360px;
}
.search .field {
  width: 100%;
  padding-inline: 35px 32px;
}
.search > svg,
.search button {
  position: absolute;
  top: 50%;
  transform: translateY(-50%);
  color: var(--muted);
}
.search > svg {
  left: 12px;
  pointer-events: none;
}
.search button {
  right: 4px;
}
.tools select {
  width: auto;
  max-width: 175px;
}
.tools .btn {
  margin-left: auto;
}
.hint {
  padding: 0 21px 16px;
  font-size: 12px;
  gap: 7px;
  color: var(--muted);
  margin: 0;
}
.hint svg {
  flex: none;
}
.rule {
  display: grid;
  align-items: center;
  grid-template-columns: 62px 17% minmax(0, 1fr) 16% 48px 68px;
  gap: 14px;
  padding: 12px 22px;
  border-bottom: 1px solid var(--line);
}
.head {
  font-size: 12px;
  color: var(--muted);
  background: var(--soft);
  border: 0;
}
.head span:last-child {
  text-align: center;
}
.rule:not(.head):hover {
  background: var(--soft);
}
.order {
  gap: 8px;
  color: var(--muted);
  font-size: 12px;
  font-variant-numeric: tabular-nums;
}
.order div {
  display: grid;
}
.order button {
  display: grid;
  place-items: center;
  width: 25px;
  height: 17px;
  padding: 0;
  background: none;
  border: 0;
  border-radius: 5px;
  color: inherit;
  cursor: pointer;
}
.order button:hover:enabled,
.actions button:hover {
  background: var(--tint);
  color: var(--blue);
}
.order button:disabled {
  opacity: 0.25;
  cursor: default;
}
code {
  font:
    500 12px/1.5 ui-monospace,
    monospace;
  color: var(--muted);
  overflow-wrap: anywhere;
}
.value,
.target {
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
  font-weight: 550;
}
.inactive :is(.value, .target, code) {
  color: var(--muted);
  opacity: 0.65;
}
.target {
  display: block;
  justify-self: start;
  max-width: 100%;
  border-radius: 6px;
  padding: 4px 8px;
  font-size: 12px;
  color: var(--blue);
  background: var(--tint);
}
.direct {
  color: var(--green);
  background: color-mix(in srgb, var(--green) 10%, transparent);
}
.reject,
.actions button:last-child:hover {
  color: var(--red);
  background: color-mix(in srgb, var(--red) 10%, transparent);
}
.toggle {
  width: 35px;
  height: 20px;
  padding: 3px;
  border-radius: 16px;
  background: color-mix(in srgb, var(--muted) 42%, transparent);
  cursor: pointer;
  border: 0;
}
.toggle::after {
  content: '';
  display: block;
  width: 14px;
  height: 14px;
  border-radius: 50%;
  background: white;
  transition: transform 0.16s;
}
.toggle[aria-checked='true'] {
  background: var(--blue);
}
.toggle[aria-checked='true']::after {
  transform: translateX(15px);
}
.actions {
  gap: 3px;
  justify-content: center;
}
.empty {
  padding: 64px 0;
  display: grid;
  justify-items: center;
  gap: 14px;
}
.summary {
  padding: 15px 22px;
  font-size: 12px;
}
.editor {
  display: grid;
  gap: 16px;
  font-size: 14px;
}
.editor label:not(.enable) {
  display: grid;
  min-width: 0;
  gap: 8px;
  font-weight: 500;
}
.editor .field {
  min-width: 0;
  font-weight: 400;
  width: 100%;
}
.enable input {
  accent-color: var(--blue);
  width: 16px;
  height: 16px;
  margin: 0;
}
.editor small {
  color: var(--muted);
  font-size: 13px;
}
[role='alert'] {
  color: var(--red);
}
.confirm {
  overflow-wrap: anywhere;
}
@container (max-width:720px) {
  .tools {
    padding: 14px;
  }
  .tools select {
    min-width: 0;
    flex: 1;
  }
  .search {
    min-width: 0;
    flex-basis: 100%;
    max-width: none;
  }
  .hint {
    padding: 0 15px 14px;
  }
  .rule {
    padding: 14px;
    grid-template-columns: 32px minmax(0, 1fr) auto auto;
    gap: 7px 10px;
  }
  .head {
    display: none;
  }
  .order {
    grid-row: 1/3;
    flex-direction: column;
    gap: 4px;
  }
  .order button {
    height: 23px;
  }
  code {
    font-size: 11px;
  }
  .value {
    grid-row: 2;
    grid-column: 2/4;
    white-space: normal;
    overflow-wrap: anywhere;
  }
  .target {
    grid-row: 1;
    grid-column: 3;
    max-width: 90px;
  }
  .toggle {
    grid-column: 4;
    justify-self: end;
  }
  .actions {
    grid-column: 4;
    grid-row: 2;
    justify-self: end;
  }
}
</style>
