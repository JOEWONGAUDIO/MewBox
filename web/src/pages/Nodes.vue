<script setup lang="ts">
import { computed, ref } from 'vue'
import { t, locale } from '../i18n'
import {
  Check,
  CheckCircle2,
  ChevronRight,
  Gauge,
  Globe2,
  ListFilter,
  LoaderCircle,
  Search,
  Star,
  Wifi,
  X,
  Zap,
} from 'lucide-vue-next'
import {
  state,
  selectedNode,
  nodes,
  chooseNode,
  chooseFastest,
  action,
  measure,
  delayFailure,
  checking,
  navigate,
  subscription,
  modes,
} from '../store'
import Flag from '../components/Flag.vue'

const query = ref(''),
  fav = ref(false),
  sort = ref('default')
const shown = computed(() => {
  const q = query.value.toLowerCase().trim()
  const list = nodes.value.filter(
    (n) =>
      (!fav.value || starred(n.id)) &&
      [n.country, n.name, n.protocol].some((s) => s.toLowerCase().includes(q))
  )
  if (sort.value === 'speed')
    list.sort((a, b) => (a.delay > 0 ? a.delay : Infinity) - (b.delay > 0 ? b.delay : Infinity))
  if (sort.value === 'name') list.sort((a, b) => a.name.localeCompare(b.name, locale.value))
  return list
})
const starred = (i: number) => state.favorites.includes(i)
const failures = computed(() => {
  const groups = new Map<string, { label: string; detail: string; count: number }>()
  let total = 0
  for (const node of shown.value) {
    if (node.delay >= 0) continue
    const reason = delayFailure(node.delayReason)
    const group = groups.get(reason.label)
    if (group) group.count++
    else groups.set(reason.label, { ...reason, count: 1 })
    total++
  }
  return { total, groups: [...groups.values()] }
})
function star(i: number) {
  return action('favorite', { name: nodes.value[i - 1].name })
}
function clearFilters() {
  query.value = ''
  fav.value = false
}
</script>
<template>
  <div v-if="!state.subId" class="card empty">
    <Globe2 :size="30" />
    <b>{{ t('先添加一份订阅') }}</b>
    <button class="btn primary" @click="navigate('subs')">{{ t('前往订阅管理') }}</button>
  </div>
  <div v-else class="stack">
    <section class="card hero">
      <div class="row">
        <span class="iconbox"><Globe2 :size="23" /></span>
        <div class="summary">
          <div class="row">
            <b>{{ state.mode === 'direct' ? t('当前直连') : selectedNode.name }}</b>
            <span class="pill">
              {{ t('{mode}模式', { mode: modes[state.mode] }) }}
            </span>
          </div>
          <button class="link-btn" @click="navigate('subs')">
            {{ subscription.name }} ·
            {{ nodes.length === 1 ? t('1 个节点') : t('{count} 个节点', { count: nodes.length }) }}
            <ChevronRight :size="14" />
          </button>
        </div>
      </div>
      <div class="actions row">
        <button
          class="btn"
          :disabled="!state.running || !!checking.length"
          @click="chooseFastest"
          :title="t('测速并选择最快的节点')"
        >
          <Zap :size="16" />
          {{ t('自动选择') }}
        </button>
        <button class="btn primary" :disabled="!state.running || !!checking.length" @click="measure()">
          <Gauge :size="17" />
          {{ checking.length > 1 ? t('测速中…') : t('全部测速') }}
        </button>
      </div>
    </section>
    <div class="filters">
      <div class="tabs">
        <button :aria-pressed="!fav" @click="fav = false">
          {{ t('全部节点') }}
          <span>{{ nodes.length }}</span>
        </button>
        <button :aria-pressed="fav" @click="fav = true">
          {{ t('我的收藏') }}
          <span>{{ state.favorites.length }}</span>
        </button>
      </div>
      <div class="tools">
        <label class="search">
          <Search :size="16" />
          <input
            class="field"
            v-model="query"
            type="text"
            :aria-label="t('搜索节点')"
            :placeholder="t('搜索地区或协议')"
            @keydown.esc="query = ''"
          />
          <button v-if="query" :aria-label="t('清空')" @click.prevent="query = ''"><X :size="15" /></button>
        </label>
        <label class="order">
          <ListFilter :size="15" />
          <select v-model="sort" :aria-label="t('节点排序')" class="field">
            <option value="default">{{ t('默认排序') }}</option>
            <option value="speed">{{ t('延迟优先') }}</option>
            <option value="name">{{ t('地区排序') }}</option>
          </select>
        </label>
      </div>
    </div>
    <div v-if="state.mode === 'direct' || !state.running" class="note">
      {{ !state.running ? t('代理已停止，线路将在启动后生效。') : '' }}
      {{ state.mode === 'direct' ? t('选择节点会自动切回规则模式。') : '' }}
    </div>
    <details v-if="failures.total && !checking.length" class="failure-summary">
      <summary>{{ t('测速失败（{count}）· 查看原因', { count: failures.total }) }}</summary>
      <p v-for="group in failures.groups" :key="group.label">
        <strong>{{ group.label }} × {{ group.count }}</strong>
        {{ group.detail }}
      </p>
    </details>
    <div class="node-list">
      <article
        v-for="n in shown"
        :key="n.id"
        class="card node"
        :class="{ selected: n.id === state.selected && state.mode !== 'direct' }"
      >
        <button
          class="select-node"
          :aria-pressed="n.id === state.selected && state.mode !== 'direct'"
          :aria-label="t('选择 {name}', { name: n.name })"
          @click="chooseNode(n.id)"
        >
          <div class="row">
            <Flag :country="n.country" />
            <b :title="n.name">{{ n.name }}</b>
            <CheckCircle2 v-if="n.id === state.selected && state.mode !== 'direct'" class="tick" :size="18" />
          </div>
          <small>{{ n.protocol }}</small>
        </button>
        <button
          class="icon-btn star"
          :class="{ starred: starred(n.id) }"
          @click="star(n.id)"
          :aria-pressed="starred(n.id)"
          :aria-label="t('收藏 {name}', { name: n.name })"
        >
          <Star :size="17" :fill="starred(n.id) ? 'currentColor' : 'none'" />
        </button>
        <button
          class="delay"
          @click="measure(n.id)"
          :aria-label="t('测速 {name}', { name: n.name })"
          :class="{ slow: n.delay > 100, failed: n.delay < 0, pending: n.delay === 0 }"
          :disabled="!state.running || !!checking.length"
          :title="n.delay < 0 ? delayFailure(n.delayReason).detail : t('测量延迟')"
        >
          <LoaderCircle v-if="checking.includes(n.id)" :size="15" class="spin" />
          <template v-else>
            <Wifi :size="14" />
            {{ n.delay > 0 ? n.delay + ' ms' : n.delay < 0 ? delayFailure(n.delayReason).label : t('未测') }}
          </template>
        </button>
      </article>
    </div>
    <div v-if="!shown.length" class="card empty">
      <Search :size="28" />
      <b>{{ fav && !query ? t('还没有收藏节点') : t('未找到匹配的节点') }}</b>
      <button class="btn" @click="clearFilters">
        <Check :size="15" />
        {{ t('查看全部节点') }}
      </button>
    </div>
  </div>
</template>
<style scoped>
.hero,
.filters,
.tools,
.tabs,
.delay {
  display: flex;
  align-items: center;
  gap: 10px;
}
.hero,
.filters {
  justify-content: space-between;
  flex-wrap: wrap;
}
.hero {
  padding: 21px var(--pad);
  gap: 18px;
}
.hero > .row {
  gap: 14px;
}
.iconbox {
  width: 47px;
  height: 47px;
  border-radius: 14px;
}
.hero b {
  font-size: 18px;
}
.summary .link-btn {
  margin-top: 3px;
  text-align: left;
  overflow-wrap: anywhere;
}
.tabs {
  gap: 16px;
  flex-wrap: wrap;
}
.tabs button {
  color: var(--muted);
  font-weight: 530;
  height: 34px;
  font-size: 14px;
}
.tabs button[aria-pressed='true'] {
  color: var(--blue);
  font-weight: 620;
}
.tabs span {
  padding: 2px 6px;
  background: var(--panel);
  border-radius: 6px;
  font-size: 12px;
  margin-left: 3px;
}
.search,
.order {
  position: relative;
}
.tools svg {
  position: absolute;
  left: 12px;
  top: 11px;
  color: var(--muted);
  pointer-events: none;
}
.field {
  padding-left: 35px;
}
.search input {
  width: 215px;
  padding-right: 32px;
}
.search button {
  position: absolute;
  right: 0;
  top: 0;
  width: 38px;
  height: 38px;
}
.node-list {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(218px, 1fr));
  gap: 14px;
}
.node {
  position: relative;
  border-radius: 15px;
  transition:
    box-shadow 0.2s,
    border-color 0.2s;
}
.node:hover {
  border-color: color-mix(in srgb, var(--blue) 50%, var(--panel));
  box-shadow: 0 5px 18px #183e7c0a;
}
.node.selected {
  border-color: var(--blue);
  box-shadow: inset 0 0 0 0.6px var(--blue);
  background: color-mix(in srgb, var(--panel) 48%, var(--tint));
}
.select-node {
  width: 100%;
  height: 100%;
  text-align: left;
  padding: 19px 18px;
  display: grid;
  grid-template-rows: 1fr auto;
  gap: 22px;
}
.select-node b {
  font-size: 15px;
  font-weight: 620;
  min-width: 0;
  line-height: 1.4;
  max-height: 2.8em;
  white-space: normal;
  overflow-wrap: anywhere;
  overflow: hidden;
  display: -webkit-box;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 2;
}
.flag {
  width: 28px;
  height: 20px;
}
.tick {
  color: var(--blue);
}
.select-node small {
  color: var(--muted);
}
.star,
.delay {
  position: absolute;
}
.star {
  top: 10px;
  right: 9px;
  color: var(--weak);
}
.star.starred {
  color: #efa62a;
}
.delay {
  right: 12px;
  bottom: 13px;
  font-size: 12px;
  gap: 5px;
  color: var(--green);
  font-weight: 550;
  padding: 6px;
}
.delay.slow {
  color: #d18b24;
}
.delay.pending {
  color: var(--muted);
}
.delay.failed,
.failure-summary summary {
  color: var(--red);
}
.failure-summary {
  padding: 11px 16px;
  border-radius: 12px;
  font-size: 13px;
  background: color-mix(in srgb, var(--red) 6%, var(--panel));
}
.failure-summary summary {
  cursor: pointer;
  font-weight: 600;
}
.failure-summary p {
  margin-top: 8px;
  line-height: 1.6;
}
.failure-summary strong {
  margin-right: 6px;
  font-weight: 600;
}
.delay:hover,
.star:hover {
  background: var(--soft);
}
.note {
  color: var(--muted);
}
.spin {
  animation: spin 1s linear infinite;
}
@keyframes spin {
  to {
    transform: rotate(1turn);
  }
}
.empty {
  display: grid;
  justify-items: center;
  color: var(--muted);
  padding: 70px 10px;
  gap: 15px;
}
@media (max-width: 720px) {
  .hero {
    padding: 17px;
  }
  .actions,
  .tools {
    width: 100%;
  }
  .actions {
    flex-wrap: wrap;
  }
  .actions button {
    flex: 1;
    padding-inline: 8px;
  }
  .search {
    min-width: 0;
    flex: 1;
  }
  .search input {
    width: 100%;
  }
  .node-list {
    grid-template-columns: 1fr 1fr;
    gap: 10px;
  }
  .select-node {
    padding: 15px 12px 40px;
    gap: 6px;
  }
  .select-node .row {
    gap: 6px;
  }
  .select-node b {
    font-size: 14px;
  }
  .flag {
    width: 22px;
    height: 16px;
  }
  .delay {
    right: auto;
    left: 6px;
    bottom: 5px;
  }
  .star {
    top: 7px;
    right: 2px;
  }
  .tick {
    width: 15px;
  }
  .summary .row {
    flex-wrap: wrap;
  }
}
@media (max-width: 410px) {
  .tick {
    position: absolute;
    right: 12px;
    bottom: 12px;
  }
}
@media (max-width: 380px) {
  .select-node {
    padding-inline: 9px;
  }
  .select-node .row {
    gap: 4px;
  }
  .select-node b {
    font-size: 13px;
  }
  .flag {
    width: 19px;
    height: 14px;
  }
}
.select-node {
  min-width: 0;
  grid-template-columns: minmax(0, 1fr);
  padding-right: 46px;
}
.summary b {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  min-width: 0;
}
.hero > .row,
.summary {
  min-width: 0;
  max-width: 100%;
}
.node {
  min-width: 0;
}
@media (max-width: 720px) {
  .select-node {
    padding-right: 36px;
  }
  .node-list {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}
</style>
