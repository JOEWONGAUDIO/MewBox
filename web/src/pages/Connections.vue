<script setup lang="ts">
import { t, locale } from '../i18n'
import { computed, ref, watch } from 'vue'
import { ArrowDown, ArrowUp, ArrowUpDown, Cable, ChevronRight, CircleX, Search, X } from 'lucide-vue-next'
import Modal from '../components/Modal.vue'
import { state, action, now, formatBytes as bytes } from '../store'

type SortKey = 'down' | 'up' | 'started'
const query = ref('')
const protocol = ref('all')
const sortBy = ref<SortKey>('started')
const descending = ref(true)
const selected = ref<string[]>([])
const pending = ref<string[]>([])
const detailId = ref<string>()
const active = computed(() => (state.running ? state.connections : []))
const detail = computed(() => active.value.find((c) => c.id === detailId.value))
const filtered = computed(() => {
  const term = query.value.trim().toLowerCase()
  const key = sortBy.value
  return active.value
    .filter(
      (c) =>
        (protocol.value === 'all' || protocol.value === c.network) &&
        (!term || [c.host, c.src, c.rule, c.via].some((v) => v.toLowerCase().includes(term)))
    )
    .sort((a, b) => (a[key] - b[key]) * (descending.value ? -1 : 1))
})
const visibleIds = computed(() => filtered.value.map((c) => c.id))
const allSelected = computed(
  () => selected.value.length > 0 && selected.value.length === filtered.value.length
)
const closing = computed(() => {
  const ids = new Set(pending.value)
  return active.value.filter((c) => ids.has(c.id))
})
const totals = computed(() =>
  filtered.value.reduce((a, c) => ({ up: a.up + c.up, down: a.down + c.down }), { up: 0, down: 0 })
)

watch(visibleIds, (ids) => {
  if (!selected.value.length) return
  const visible = new Set(ids)
  selected.value = selected.value.filter((id) => visible.has(id))
})

// Polling can remove a connection while a dialog is open.
watch(detail, (c) => {
  if (!c) detailId.value = undefined
})
watch(closing, (items) => {
  if (!items.length && pending.value.length) pending.value = []
})

function sort(key: SortKey) {
  descending.value = key === sortBy.value ? !descending.value : true
  sortBy.value = key
}
async function disconnect(ids: string[]) {
  if (!ids.length || state.busy) return
  if (await action('disconnect', { ids })) {
    detailId.value = undefined
    pending.value = []
  }
}
function duration(start: number) {
  if (!start) return '—'
  const elapsed = Math.max(0, Math.floor((now.value - start) / 1000))
  const h = Math.floor(elapsed / 3600)
  const m = Math.floor(elapsed / 60) % 60
  if (h) return t('{hours} 时 {minutes} 分', { hours: h, minutes: m })
  const seconds = elapsed % 60
  return m ? t('{minutes} 分 {seconds} 秒', { minutes: m, seconds }) : t('{seconds} 秒', { seconds })
}
function clearFilters() {
  query.value = ''
  protocol.value = 'all'
}
</script>

<template>
  <section class="card connections">
    <div class="tools">
      <div class="segments" :aria-label="t('网络协议')" role="group">
        <button
          v-for="item in ['all', 'TCP', 'UDP']"
          :key="item"
          :aria-pressed="protocol === item"
          @click="protocol = item"
        >
          {{ item === 'all' ? t('全部') : item }}
          <span v-if="item === 'all'">{{ active.length }}</span>
        </button>
      </div>
      <div class="search">
        <Search :size="16" />
        <input
          v-model="query"
          class="field"
          :placeholder="t('搜索域名、来源、规则或线路')"
          :aria-label="t('搜索连接')"
          @keydown.esc="query = ''"
        />
        <button v-if="query" class="icon-btn" :aria-label="t('清空搜索')" @click="query = ''">
          <X :size="15" />
        </button>
      </div>
      <button
        class="btn close"
        :disabled="state.busy || !filtered.length"
        @click="pending = [...(selected.length ? selected : visibleIds)]"
      >
        <CircleX :size="16" />
        {{
          selected.length
            ? t('关闭所选 ({count})', { count: selected.length })
            : filtered.length === active.length
              ? t('全部关闭')
              : t('关闭筛选结果')
        }}
      </button>
    </div>
    <table :aria-label="t('当前连接')">
      <thead>
        <tr>
          <th class="check">
            <input
              type="checkbox"
              :aria-label="t('选择当前结果')"
              :disabled="!filtered.length"
              :checked="allSelected"
              :indeterminate="!!selected.length && !allSelected"
              @change="selected = allSelected ? [] : [...visibleIds]"
            />
          </th>
          <th>{{ t('目标 / 来源') }}</th>
          <th class="proto">{{ t('协议') }}</th>
          <th class="policy">{{ t('线路 / 命中规则') }}</th>
          <th
            v-for="key in ['down', 'up', 'started'] as const"
            :key="key"
            class="metric"
            :aria-sort="
              sortBy !== key ? 'none' : descending !== (key === 'started') ? 'descending' : 'ascending'
            "
          >
            <button @click="sort(key)">
              {{ { down: t('下载'), up: t('上传'), started: t('时长') }[key] }}
              <component
                :is="sortBy !== key ? ArrowUpDown : descending !== (key === 'started') ? ArrowDown : ArrowUp"
                :size="13"
              />
            </button>
          </th>
          <th class="actions" :aria-label="t('操作')"></th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="c in filtered" :key="c.id" :class="{ checked: selected.includes(c.id) }">
          <td class="check">
            <input
              type="checkbox"
              v-model="selected"
              :value="c.id"
              :aria-label="t('选择 {host}', { host: c.host })"
            />
          </td>
          <td class="host">
            <button :title="c.host" @click="detailId = c.id">
              <b>{{ c.host }}</b>
              <ChevronRight :size="14" />
            </button>
            <small>
              {{ c.src }}
              <span class="mobile-route">· {{ c.via || '—' }}</span>
            </small>
          </td>
          <td class="proto">
            <span :class="{ udp: c.network === 'UDP' }">{{ c.network }}</span>
          </td>
          <td class="policy">
            <b :title="c.via">{{ c.via || '—' }}</b>
            <small :title="c.rule">{{ c.rule || '—' }}</small>
          </td>
          <td class="metric down">
            <ArrowDown :size="12" />
            {{ bytes(c.down) }}
          </td>
          <td class="metric up">
            <ArrowUp :size="12" />
            {{ bytes(c.up) }}
          </td>
          <td class="metric age">{{ duration(c.started) }}</td>
          <td class="actions">
            <button
              class="icon-btn"
              :title="t('关闭连接')"
              :disabled="state.busy"
              :aria-label="t('关闭 {host}', { host: c.host })"
              @click="disconnect([c.id])"
            >
              <X :size="16" />
            </button>
          </td>
        </tr>
      </tbody>
    </table>
    <div v-if="!filtered.length" class="empty muted">
      <Cable :size="32" />
      {{ !state.running ? t('代理已停止') : !active.length ? t('暂无活跃连接') : t('没有匹配的连接') }}
      <button v-if="active.length" class="btn" @click="clearFilters">{{ t('清除筛选') }}</button>
    </div>
    <div v-else class="totals muted">
      <span>
        {{ filtered.length === 1 ? t('共 1 个连接') : t('共 {count} 个连接', { count: filtered.length }) }}
      </span>
      <span>
        <ArrowDown :size="14" />
        {{ bytes(totals.down) }}
      </span>
      <span>
        <ArrowUp :size="14" />
        {{ bytes(totals.up) }}
      </span>
    </div>
  </section>
  <Modal v-if="detail" :title="t('连接详情')" @close="detailId = undefined">
    <dl class="details">
      <dt>{{ t('目标地址') }}</dt>
      <dd>{{ detail.host }}</dd>
      <dt>{{ t('来源地址') }}</dt>
      <dd>{{ detail.src }}</dd>
      <dt>{{ t('网络协议') }}</dt>
      <dd>{{ detail.network }}</dd>
      <dt>{{ t('命中规则') }}</dt>
      <dd>{{ detail.rule || '—' }}</dd>
      <dt>{{ t('代理线路') }}</dt>
      <dd>{{ detail.via || '—' }}</dd>
      <dt>{{ t('下载 / 上传') }}</dt>
      <dd>{{ bytes(detail.down) }} / {{ bytes(detail.up) }}</dd>
      <dt>{{ t('建立时间') }}</dt>
      <dd>{{ detail.started ? new Date(detail.started).toLocaleString(locale) : '—' }}</dd>
      <dt>{{ t('连接时长') }}</dt>
      <dd>{{ duration(detail.started) }}</dd>
    </dl>
    <template #footer>
      <button class="btn" @click="detailId = undefined">{{ t('返回') }}</button>
      <button class="btn danger" :disabled="state.busy" @click="disconnect([detail.id])">
        {{ t('关闭连接') }}
      </button>
    </template>
  </Modal>
  <Modal v-if="closing.length" :title="t('确认关闭连接')" @close="pending = []">
    {{
      closing.length === 1
        ? t('将关闭 1 个连接，正在进行的下载或播放可能中断。应用可能自动重新连接。')
        : t('将关闭 {count} 个连接，正在进行的下载或播放可能中断。应用可能自动重新连接。', {
            count: closing.length,
          })
    }}
    <template #footer>
      <button class="btn" @click="pending = []">{{ t('取消') }}</button>
      <button class="btn danger" :disabled="state.busy" @click="disconnect(closing.map((c) => c.id))">
        {{ closing.length === 1 ? t('关闭 1 个连接') : t('关闭 {count} 个连接', { count: closing.length }) }}
      </button>
    </template>
  </Modal>
</template>

<style scoped>
.connections {
  overflow: hidden;
  font-size: 13px;
  font-variant-numeric: tabular-nums;
  container-type: inline-size;
}
.tools,
.segments,
.segments button,
.metric button,
.host button,
.totals,
.totals span {
  display: flex;
  align-items: center;
}
.tools {
  padding: 20px;
  gap: 12px;
  flex-wrap: wrap;
}
.segments {
  padding: 4px;
  border-radius: 11px;
  background: var(--soft);
  margin-right: auto;
}
.segments button,
.host button,
.metric button {
  background: none;
  color: inherit;
  border: 0;
  font: inherit;
  gap: 5px;
  cursor: pointer;
}
.segments button {
  padding: 6px 13px;
  color: var(--muted);
  border-radius: 8px;
  font-weight: 550;
}
.segments [aria-pressed='true'] {
  background: var(--panel);
  color: var(--blue);
  box-shadow: 0 1px 4px #0f2b5114;
}
.segments span {
  font-size: 11px;
  font-variant-numeric: tabular-nums;
}
.search {
  position: relative;
  width: clamp(260px, 32%, 340px);
}
.search .field {
  width: 100%;
  padding-inline: 35px 30px;
  font-size: 13px;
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
.close,
.actions .icon-btn:hover {
  color: var(--red);
}
table {
  width: 100%;
  table-layout: fixed;
  border-collapse: collapse;
  text-align: left;
}
th {
  background: var(--soft);
  color: var(--muted);
  font-size: 12px;
  font-weight: 500;
  padding: 11px 6px;
  text-align: left;
}
td {
  padding: 14px 6px;
  border-bottom: 1px solid var(--line);
  overflow: hidden;
}
tr:hover td {
  background: var(--soft);
}
.checked td {
  background: var(--tint);
}
.check,
.actions {
  text-align: center;
  width: 50px;
}
.check input {
  margin: 0;
  cursor: pointer;
  accent-color: var(--blue);
  width: 15px;
  height: 15px;
  vertical-align: middle;
}
.proto {
  width: 9%;
}
.proto span {
  display: inline-block;
  background: var(--tint);
  color: var(--blue);
  font-size: 11px;
  font-weight: 650;
  padding: 3px 7px;
  border-radius: 6px;
}
.proto .udp {
  background: color-mix(in srgb, var(--green) 10%, transparent);
  color: var(--green);
}
.policy {
  width: 20%;
}
b,
small {
  display: block;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
b {
  font-weight: 550;
}
small {
  margin-top: 5px;
  font-size: 12px;
  color: var(--muted);
}
.metric {
  width: 12%;
  text-align: right;
  white-space: nowrap;
  font-size: 12px;
}
.metric button,
.host button {
  padding: 0;
  max-width: 100%;
}
.metric button {
  margin-left: auto;
}
.host button svg {
  flex: none;
  color: var(--muted);
}
.host button:hover,
.metric button:hover,
.totals span:nth-child(2) svg {
  color: var(--blue);
}
.metric > svg,
.mobile-route {
  display: none;
}
.totals {
  gap: 16px;
  padding: 15px 20px;
  font-size: 12px;
}
.totals span {
  gap: 4px;
}
.totals span:first-child {
  margin-right: auto;
}
.totals span:last-child svg {
  color: var(--green);
}
.empty {
  padding: 72px 0;
  display: grid;
  justify-items: center;
  gap: 12px;
}
.details {
  display: grid;
  grid-template-columns: auto minmax(0, 1fr);
  gap: 16px;
  font-size: 14px;
  margin: 0;
}
.details dt {
  color: var(--muted);
}
.details dd {
  margin: 0;
  overflow-wrap: anywhere;
  text-align: right;
}
@container (max-width:780px) {
  .tools {
    padding: 14px;
    gap: 12px 4px;
  }
  .segments button {
    padding: 6px 9px;
  }
  .close {
    padding-inline: 8px;
    font-size: 12px;
  }
  .search {
    order: 1;
    width: 100%;
  }
  table,
  thead,
  tbody {
    display: block;
  }
  tr {
    display: grid;
    grid-template-columns: 23px repeat(2, minmax(0, 1fr)) 42px 30px;
    align-items: center;
    gap: 8px 5px;
    padding: 12px;
  }
  thead tr {
    background: var(--soft);
  }
  tbody tr {
    border-bottom: 1px solid var(--line);
  }
  th,
  td,
  .check,
  .actions,
  .metric,
  .proto,
  .policy {
    width: auto;
    padding: 0;
    border: none;
  }
  td {
    font-size: 13px;
  }
  th:nth-child(2),
  .host {
    grid-row: 1;
    grid-column: 2/4;
  }
  .check {
    grid-area: 1/1;
    justify-self: start;
    text-align: left;
  }
  .policy,
  th.proto,
  th.actions {
    display: none;
  }
  .proto {
    grid-row: 1;
    grid-column: 4;
  }
  .actions {
    grid-row: 1;
    grid-column: 5;
  }
  .metric {
    font-size: 11px;
    text-align: left;
    justify-self: start;
  }
  .mobile-route {
    display: inline;
  }
  .metric > svg {
    display: inline;
    margin-right: 3px;
    vertical-align: middle;
  }
  .down,
  th:nth-child(5) {
    grid-area: 2/2;
  }
  .up,
  th:nth-child(6) {
    grid-area: 2/3;
  }
  .down svg {
    color: var(--blue);
  }
  .up svg {
    color: var(--green);
  }
  .age,
  th:nth-child(7) {
    grid-area: 2/4/3/6;
    justify-self: end;
  }
  .metric button {
    margin: 0;
  }
  td.metric {
    grid-row: 2;
  }
  tr:hover td,
  tr.checked td {
    background: none;
  }
  tr.checked {
    background: var(--tint);
  }
  .totals {
    padding: 14px;
    gap: 8px;
    flex-wrap: wrap;
  }
}
@container (max-width:340px) {
  .metric {
    font-size: 10px;
  }
  .metric button {
    gap: 2px;
  }
}
</style>
