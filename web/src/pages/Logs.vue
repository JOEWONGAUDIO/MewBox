<script setup lang="ts">
import { t, locale, serverText } from '../i18n'
import { computed, ref } from 'vue'
import { Copy, FileText, Pause, Play, Search, Trash2, X } from 'lucide-vue-next'
import Modal from '../components/Modal.vue'
import { action, state, timeText, toast, type LogEntry } from '../store'

const labels = computed(() => ({
  all: t('全部'),
  info: t('信息'),
  warning: t('警告'),
  error: t('错误'),
  debug: t('调试'),
}))
const level = ref<keyof typeof labels.value>('all')
const query = ref('')
const frozen = ref<LogEntry[] | null>(null)
const confirming = ref(false)
const entries = computed(() => (frozen.value ?? state.logs).map((e) => ({ ...e, text: serverText(e.text) })))
const newEntries = computed(() => {
  if (!frozen.value) return 0
  const ids = new Set(frozen.value.map((e) => e.id))
  return state.logs.filter((e) => !ids.has(e.id)).length
})
const counts = computed(() => {
  const result = { all: entries.value.length, info: 0, warning: 0, error: 0, debug: 0 }
  for (const item of entries.value) result[item.level]++
  return result
})
const visible = computed(() => {
  const term = query.value.trim().toLowerCase()
  return entries.value
    .filter(
      (e) =>
        (level.value === 'all' || e.level === level.value) &&
        (!term ||
          e.text.toLowerCase().includes(term) ||
          labels.value[e.level].toLowerCase().includes(term) ||
          timeText(e.time).includes(term))
    )
    .sort((a, b) => b.time - a.time || b.id - a.id)
})
async function clear() {
  if (state.busy || !(await action('logs.clear'))) return
  if (frozen.value) frozen.value = []
  confirming.value = false
}
async function copy() {
  const count = visible.value.length
  const text = visible.value
    .map((e) => timeText(e.time) + ' [' + labels.value[e.level].toUpperCase() + '] ' + e.text)
    .join('\n')
  try {
    if (!navigator.clipboard?.writeText) throw new Error()
    await navigator.clipboard.writeText(text)
  } catch {
    // Plain HTTP on a LAN may not expose the Clipboard API.
    const box = document.createElement('textarea')
    box.value = text
    box.style.cssText = 'position:fixed;opacity:0;top:0;left:0'
    document.body.appendChild(box)
    try {
      box.select()
      if (!document.execCommand('copy')) throw new Error()
    } catch {
      toast(t('复制失败，请选中日志后手动复制'))
      return
    } finally {
      box.remove()
    }
  }
  toast(count === 1 ? t('已复制 1 条日志') : t('已复制 {count} 条日志', { count }))
}
function clearFilters() {
  query.value = ''
  level.value = 'all'
}
</script>

<template>
  <section class="card logs">
    <div class="tools">
      <div class="search">
        <Search :size="16" />
        <input
          v-model="query"
          class="field"
          :placeholder="t('搜索日志内容或时间')"
          :aria-label="t('搜索日志')"
          @keydown.esc="query = ''"
        />
        <button v-if="query" class="icon-btn" :aria-label="t('清空搜索')" @click="query = ''">
          <X :size="15" />
        </button>
      </div>
      <button
        class="btn"
        :class="{ primary: frozen }"
        @click="frozen = frozen ? null : state.logs.map((e) => ({ ...e }))"
      >
        <component :is="frozen ? Play : Pause" :size="15" />
        {{ frozen ? t('继续更新') : t('暂停更新') }}
      </button>
      <button class="btn" :title="t('复制当前筛选结果')" :disabled="!visible.length" @click="copy">
        <Copy :size="15" />
        {{ t('复制') }}
      </button>
      <button
        class="btn"
        :disabled="state.busy || (!entries.length && !state.logs.length)"
        @click="confirming = true"
      >
        <Trash2 :size="15" />
        {{ t('清空') }}
      </button>
    </div>
    <div class="levels" role="group" :aria-label="t('日志级别')">
      <button v-for="(label, key) in labels" :key="key" :aria-pressed="level === key" @click="level = key">
        {{ label }}
        <span>{{ counts[key] }}</span>
      </button>
    </div>
    <div class="status">
      <i :class="{ paused: frozen || !state.running || !state.enableLog }"></i>
      {{
        frozen
          ? t('已暂停更新')
          : !state.enableLog
            ? t('已关闭日志记录')
            : state.running
              ? t('实时更新')
              : t('代理已停止')
      }}
      <span v-if="newEntries">
        · {{ newEntries === 1 ? t('1 条新日志') : t('{count} 条新日志', { count: newEntries }) }}
      </span>
      <span>{{ t('显示 {count} 条 · 最新在前', { count: visible.length }) }}</span>
    </div>
    <ol v-if="visible.length" :aria-label="t('日志列表')">
      <li v-for="e in visible" :key="e.id">
        <time :datetime="new Date(e.time).toISOString()" :title="new Date(e.time).toLocaleString(locale)">
          {{ timeText(e.time) }}
        </time>
        <span :class="e.level">{{ labels[e.level].toUpperCase() }}</span>
        <code>{{ e.text }}</code>
      </li>
    </ol>
    <div v-else class="empty muted">
      <FileText :size="32" />
      {{ entries.length ? t('没有匹配的日志') : t('暂无日志') }}
      <button v-if="query || level !== 'all'" class="btn" @click="clearFilters">{{ t('清除筛选') }}</button>
    </div>
  </section>
  <Modal v-if="confirming" :title="t('清空日志')" @close="confirming = false">
    {{
      state.logs.length === 1
        ? t('确定清空全部 1 条日志吗？未显示的日志也会删除，清空后无法恢复。')
        : t('确定清空全部 {count} 条日志吗？未显示的日志也会删除，清空后无法恢复。', {
            count: state.logs.length,
          })
    }}
    <template #footer>
      <button class="btn" @click="confirming = false">{{ t('取消') }}</button>
      <button class="btn danger" :disabled="state.busy" @click="clear">{{ t('清空全部日志') }}</button>
    </template>
  </Modal>
</template>

<style scoped>
.logs {
  overflow: hidden;
  font-size: 13px;
  container-type: inline-size;
  font-variant-numeric: tabular-nums;
}
.tools,
.levels,
.levels button,
.status {
  display: flex;
  align-items: center;
}
.tools {
  gap: 9px;
  padding: 20px 20px 16px;
  flex-wrap: wrap;
}
.tools .btn:last-child:hover:enabled {
  color: var(--red);
}
.search {
  position: relative;
  margin-right: auto;
  flex: 1;
  max-width: 380px;
  min-width: 0;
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
.levels {
  padding: 0 20px;
  gap: 25px;
  overflow-x: auto;
  scrollbar-width: thin;
}
.levels button {
  flex: none;
  gap: 6px;
  padding: 5px 0 12px;
  background: none;
  border: 0;
  color: var(--muted);
  font-weight: 550;
  border-bottom: 2px solid transparent;
  cursor: pointer;
  font-size: 13px;
}
.levels span {
  font-size: 11px;
  font-variant-numeric: tabular-nums;
  min-width: 18px;
  padding: 2px 5px;
  border-radius: 6px;
  background: var(--soft);
}
.levels button:hover,
.levels [aria-pressed='true'] {
  color: var(--blue);
}
.levels [aria-pressed='true'] {
  border-color: var(--blue);
}
.levels [aria-pressed='true'] span {
  background: var(--tint);
}
.status {
  padding: 12px 22px;
  gap: 5px;
  background: var(--soft);
  font-size: 12px;
  color: var(--muted);
  flex-wrap: wrap;
}
.status i {
  display: block;
  width: 7px;
  height: 7px;
  border-radius: 50%;
  background: var(--green);
  margin-right: 4px;
}
.status .paused {
  background: var(--muted);
}
.status span:last-child {
  margin-left: auto;
}
ol {
  list-style: none;
  margin: 0;
  padding: 0;
}
li {
  padding: 14px 22px;
  display: grid;
  align-items: baseline;
  grid-template-columns: 70px 72px minmax(0, 1fr);
  gap: 12px;
  font:
    13px/1.65 ui-monospace,
    'SFMono-Regular',
    Consolas,
    monospace;
}
li + li {
  border-top: 1px solid var(--line);
}
li:hover {
  background: var(--soft);
}
time {
  color: var(--muted);
}
code {
  font: inherit;
  overflow-wrap: anywhere;
  white-space: pre-wrap;
}
li span {
  justify-self: start;
  padding: 2px 7px;
  font-size: 11px;
  font-weight: 650;
  color: var(--muted);
  background: var(--soft);
  border-radius: 5px;
}
.info {
  color: var(--blue);
  background: var(--tint);
}
.warning {
  color: color-mix(in srgb, #c17b0a 74%, var(--text));
  background: #ffb22420;
}
.error {
  color: var(--red);
  background: color-mix(in srgb, var(--red) 10%, transparent);
}
.empty {
  padding: 80px 0;
  display: grid;
  justify-items: center;
  gap: 12px;
}
@container (max-width:720px) {
  .tools {
    padding: 14px;
    gap: 8px;
  }
  .search {
    flex: 1 1 100%;
    max-width: none;
  }
  .tools .btn {
    flex: 1;
    padding-inline: 6px;
    white-space: nowrap;
    font-size: 12px;
  }
  .levels {
    gap: 16px;
    padding: 0 15px;
  }
  .levels button {
    gap: 4px;
    font-size: 12px;
  }
  .status {
    padding: 11px 15px;
  }
  li {
    padding: 12px 15px;
    font-size: 12px;
    grid-template-columns: auto 1fr;
    gap: 6px 10px;
  }
  code {
    grid-column: 1/-1;
  }
}
</style>
