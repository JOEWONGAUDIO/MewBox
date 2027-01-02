<script setup lang="ts">
import { t, locale } from '../i18n'
import { ref, computed, watch } from 'vue'
import {
  ChevronRight,
  Cpu,
  FolderClosed,
  GitFork,
  Globe2,
  CornerUpRight,
  Layers,
  Cable,
  ArrowDownUp,
  MemoryStick,
  Github,
  Youtube,
  Apple,
  Bot,
  Globe,
} from 'lucide-vue-next'
import {
  state,
  now,
  selectedNode,
  currentRoute,
  modes,
  uptime,
  subscription,
  versions,
  setMode,
  toggleRunning,
  proxyAddress,
  copyProxyAddress,
  navigate,
  remaining,
  formatBytes,
} from '../store'
import Traffic from '../components/Traffic.vue'
import Egress from '../components/Egress.vue'
import ProxyBanner from '../components/ProxyBanner.vue'
import SubscriptionCat from '../components/SubscriptionCat.vue'
import Modal from '../components/Modal.vue'
const confirmStop = ref(false)
const modeIcons = { rule: GitFork, global: Globe2, direct: CornerUpRight }
const trend = ref<number[][]>([[], [], []])
const memory = computed(() => {
  if (!state.running) return 0
  if (!state.online || state.stale || !state.sampledAt) return null
  return Number.isFinite(state.memory) && state.memory > 0 ? state.memory : null
})
watch(
  () => [state.since, state.sampledAt],
  (_, old) => {
    if (!old || old[0] !== state.since) trend.value = [[], [], []]
    if (!state.sampledAt) return
    const values = [state.count, memory.value, state.download + state.upload]
    trend.value = values.map((value, i) => (value === null ? [] : [...trend.value[i].slice(-23), value]))
  },
  { immediate: true }
)
const stats = computed(() => {
  const bytes = (value: number | null) => {
    if (value === null) return { value: '—', unit: '' }
    const [n, u] = formatBytes(value).split(' ')
    return { value: n, unit: u }
  }
  return [
    {
      title: t('活跃连接'),
      value: state.count,
      unit: locale.value === 'en' ? '' : t('个'),
      icon: Cable,
      color: 'var(--blue)',
    },
    { title: t('内存占用'), ...bytes(memory.value), icon: MemoryStick, color: '#9068e9' },
    {
      title: t('本次流量'),
      ...bytes(state.download + state.upload),
      icon: ArrowDownUp,
      color: 'var(--teal)',
    },
  ].map((item, i) => {
    const samples = trend.value[i],
      peak = Math.max(1, ...samples)
    const path =
      samples.length < 2
        ? ''
        : samples
            .map((v, j) => (j ? 'L' : 'M') + (j * 92) / (samples.length - 1) + ' ' + (32 - (v * 27) / peak))
            .join(' ')
    return { ...item, path }
  })
})
function icon(host: string) {
  return host.includes('github')
    ? Github
    : host.includes('youtube')
      ? Youtube
      : host.includes('apple')
        ? Apple
        : host.includes('openai')
          ? Bot
          : Globe
}
const days = computed(() => remaining(subscription.value))
const endDate = computed(() => {
  const raw = subscription.value.expire
  if (!raw || locale.value === 'zh-CN') return raw
  const date = new Date(raw + 'T00:00:00')
  return Number.isNaN(date.valueOf()) ? raw : date.toLocaleDateString(locale.value)
})
const pct = computed(() =>
  subscription.value.total ? Math.min(100, (subscription.value.used / subscription.value.total) * 100) : 0
)
function stopProxy() {
  toggleRunning()
  confirmStop.value = false
}
</script>

<template>
  <div class="dashboard">
    <ProxyBanner
      :running="state.running"
      :configured="!!state.subId"
      :busy="state.busy"
      :uptime="uptime"
      :route="currentRoute"
      :country="state.mode === 'direct' ? undefined : selectedNode.country"
      :address="proxyAddress"
      :proxy-auth="state.proxyAuth"
      @power="state.running ? (confirmStop = true) : toggleRunning()"
      @nodes="navigate(state.subId ? 'nodes' : 'subs')"
      @copy="copyProxyAddress"
    >
      <Egress />
    </ProxyBanner>

    <section class="card control">
      <div class="section-head">
        <h2 class="card-title">{{ t('代理模式') }}</h2>
        <span class="muted">
          {{
            state.mode === 'rule'
              ? t('按规则分流')
              : state.mode === 'global'
                ? t('全部通过代理')
                : t('全部直连')
          }}
        </span>
      </div>
      <div class="mode">
        <button v-for="(label, id) in modes" :key="id" :aria-pressed="state.mode === id" @click="setMode(id)">
          <component :is="modeIcons[id]" :size="16" />
          {{ label }}
        </button>
      </div>
      <button class="choice" @click="navigate('cores')">
        <Cpu />
        {{ state.running ? t('运行内核') : t('所选内核') }}
        <strong>{{ state.engine }}</strong>
        <small>{{ versions[state.engine] }}</small>
        <ChevronRight />
      </button>
      <button class="choice" @click="navigate('subs')">
        <FolderClosed />
        {{ t('订阅配置') }}
        <strong>{{ subscription.name }}</strong>
        <ChevronRight />
      </button>
    </section>
    <Traffic />
    <section class="card stats">
      <div class="section-head">
        <h2 class="card-title">{{ t('运行概览') }}</h2>
        <Layers :size="18" class="muted" />
      </div>
      <div class="stats-body">
        <div v-for="(item, i) in stats" :key="i" class="stat" :style="{ '--color': item.color }">
          <span class="iconbox"><component :is="item.icon" :size="21" /></span>
          <div>
            <span class="muted">{{ item.title }}</span>
            <div class="val">
              {{ item.value }}
              <small>{{ item.unit }}</small>
            </div>
          </div>
          <svg v-if="item.path" viewBox="0 0 92 36" preserveAspectRatio="none" aria-hidden="true">
            <defs>
              <linearGradient :id="'spark' + i" x1="0" y1="0" x2="0" y2="1">
                <stop :stop-color="item.color" stop-opacity=".19" />
                <stop offset="1" :stop-color="item.color" stop-opacity="0" />
              </linearGradient>
            </defs>
            <path :d="item.path + 'V36H0Z'" :fill="'url(#spark' + i + ')'" />
            <path
              :d="item.path"
              stroke-width="1.75"
              vector-effect="non-scaling-stroke"
              stroke-linejoin="round"
              stroke-linecap="round"
              :stroke="item.color"
              fill="none"
            />
          </svg>
        </div>
      </div>
    </section>
    <section class="card active">
      <div class="section-head">
        <h2 class="card-title">{{ t('最近连接') }}</h2>
        <button class="link-btn" @click="navigate('connections')">
          {{ t('查看全部') }}
          <ChevronRight :size="15" />
        </button>
      </div>
      <div class="line labels">
        <span>{{ t('目标地址') }}</span>
        <span>{{ t('来源设备') }}</span>
        <span>{{ t('代理链路') }}</span>
        <span>{{ t('下载量') }}</span>
      </div>
      <div v-for="c in state.connections.slice(0, 4)" :key="c.id" class="line">
        <span class="row">
          <component
            :is="icon(c.host)"
            :size="17"
            :style="{
              color: c.host.includes('youtube')
                ? '#f34352'
                : c.host.includes('openai')
                  ? 'var(--green)'
                  : 'inherit',
            }"
          />
          {{ c.host }}
        </span>
        <span>{{ c.src }}</span>
        <span>{{ c.via }}</span>
        <span>{{ formatBytes(c.down) }}</span>
      </div>
      <div v-if="!state.connections.length" class="muted none">{{ t('暂无活跃连接') }}</div>
    </section>
    <section class="card usage">
      <div class="section-head">
        <h2 class="card-title">{{ t('订阅用量') }}</h2>
        <button class="link-btn" @click="navigate('subs')">
          {{ t('管理') }}
          <ChevronRight :size="15" />
        </button>
      </div>
      <div class="intro" v-if="!state.subId">
        <SubscriptionCat />
        <p>{{ t('添加 HTTPS 订阅，或导入 Clash YAML、节点链接和 Base64 列表后，即可选择线路。') }}</p>
        <button class="btn primary" @click="navigate('subs')">{{ t('添加订阅') }}</button>
      </div>
      <template v-else>
        <div class="plan">
          <SubscriptionCat :id="subscription.id" :avatar="subscription.avatar" />
          <div>
            <strong :title="subscription.name">{{ subscription.name }}</strong>
            <div class="muted">
              {{
                subscription.count === 1 ? t('1 个节点') : t('{count} 个节点', { count: subscription.count })
              }}
            </div>
          </div>
          <span v-if="subscription.expire" class="pill">
            {{ days ? (days === 1 ? t('剩余 1 天') : t('剩余 {days} 天', { days })) : t('已到期') }}
          </span>
        </div>
        <template v-if="subscription.total">
          <div class="split">
            <span>
              <b>{{ formatBytes(subscription.used) }}</b>
              / {{ formatBytes(subscription.total) }}
            </span>
            <span>{{ pct.toFixed(1) }}%</span>
          </div>
          <div class="bar"><i :style="{ width: pct + '%' }" /></div>
          <div class="split muted">
            <small>
              {{
                t('剩余 {bytes}', { bytes: formatBytes(Math.max(0, subscription.total - subscription.used)) })
              }}
            </small>
            <small v-if="subscription.expire">{{ t('{date} 到期', { date: endDate }) }}</small>
          </div>
        </template>
        <p v-else class="muted">
          {{ subscription.host ? t('订阅未提供流量额度') : t('本地导入的配置没有流量信息') }}
        </p>
      </template>
    </section>
  </div>
  <Modal v-if="confirmStop" :title="t('停止代理？')" @close="confirmStop = false">
    <p>
      {{
        state.count === 1
          ? t('当前 1 个活跃连接会断开。再次启动时会沿用当前配置。')
          : t('当前 {count} 个活跃连接会断开。再次启动时会沿用当前配置。', { count: state.count })
      }}
    </p>
    <template #footer>
      <button class="btn" @click="confirmStop = false">{{ t('取消') }}</button>
      <button class="btn danger" @click="stopProxy">{{ t('停止代理') }}</button>
    </template>
  </Modal>
</template>
<style scoped>
.dashboard {
  display: grid;
  grid-template-columns: minmax(0, 1.87fr) minmax(325px, 1fr);
  gap: var(--gap);
}
.control,
.stats,
.active,
.usage {
  padding: var(--pad);
  display: flex;
  flex-direction: column;
}
.control {
  padding-bottom: calc(var(--pad) - 11px);
}
.control .section-head {
  flex-wrap: wrap;
}
.control .muted {
  font-size: 12px;
}
.mode {
  display: flex;
  padding: 4px;
  background: var(--soft);
  border-radius: 11px;
  gap: 3px;
  margin: 15px 0 10px;
}
.mode button {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 6px;
  font-size: 13.5px;
  font-weight: 520;
  flex: 1;
  height: 34px;
  color: var(--muted);
  border-radius: 8px;
}
.mode button[aria-pressed='true'] {
  color: var(--blue);
  background: var(--panel);
  box-shadow: 0 1px 5px #0c2b6518;
  font-weight: 650;
}
.choice {
  display: flex;
  align-items: center;
  font-size: 13.5px;
  gap: 9px;
  color: var(--muted);
  flex: 1;
  min-height: 43px;
  white-space: nowrap;
}
.choice strong {
  margin-left: auto;
  color: var(--text);
  font-weight: 550;
  overflow: hidden;
  text-overflow: ellipsis;
}
.choice small {
  font-size: 11.5px;
}
.choice + .choice {
  border-top: 1px solid var(--line);
  border-radius: 0;
}
.choice svg {
  width: 18px;
}
.choice svg:last-child {
  width: 15px;
  color: var(--weak);
}
.choice:hover strong,
.choice:hover svg {
  color: var(--blue);
}
.stats {
  padding-bottom: 7px;
}
.stats-body {
  display: grid;
  grid-template-rows: repeat(3, 1fr);
  flex: 1;
  margin-top: 6px;
}
.stat {
  display: flex;
  align-items: center;
  gap: 14px;
}
.stat + .stat {
  border-top: 1px solid var(--line);
}
.stat .iconbox {
  width: 43px;
  height: 43px;
  color: var(--color);
  background: color-mix(in srgb, var(--color) 10%, transparent);
}
.stat > svg {
  width: 32%;
  margin-left: auto;
  height: 40px;
  overflow: visible;
}
.stat .muted {
  overflow-wrap: anywhere;
  font-size: 12px;
}
.val {
  font-size: 23px;
  font-weight: 640;
  line-height: 1.3;
  letter-spacing: -0.5px;
}
.val small {
  font-size: 13px;
  font-weight: 400;
  color: var(--muted);
}
.line {
  display: grid;
  grid-template-columns: 1.55fr 1.15fr 0.8fr 0.75fr;
  align-items: center;
  gap: 10px;
  font-size: 13px;
  color: var(--muted);
  min-height: 43px;
}
.line + .line {
  border-top: 1px solid var(--line);
}
.line span {
  min-width: 0;
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
}
.line span:first-child {
  color: var(--text);
}
.line span:last-child {
  text-align: right;
}
.line.labels {
  margin-top: 7px;
  min-height: 40px;
  font-size: 12px;
}
.line.labels span {
  white-space: normal;
  overflow-wrap: anywhere;
}
.labels span:first-child {
  color: inherit;
}
.active {
  padding-bottom: 10px;
}
.none {
  margin: auto;
}
.usage {
  container-type: inline-size;
}
.usage .mark {
  margin: 0;
}
.plan {
  display: flex;
  align-items: center;
  gap: 10px;
  margin: 28px 0;
}
.plan strong {
  display: block;
  max-width: 10em;
  overflow-wrap: anywhere;
  font-size: 16px;
  font-weight: 600;
}
.plan .muted {
  font-size: 12px;
  margin-top: 2px;
}
.plan .pill {
  color: var(--green);
  background: color-mix(in srgb, var(--green) 9%, transparent);
  margin-left: auto;
}
.split {
  flex-wrap: wrap;
  color: var(--muted);
  font-size: 13px;
}
.split b {
  font-size: 19px;
  color: var(--text);
}
.bar {
  height: 8px;
  margin: 10px 0 14px;
  background: var(--soft);
  border-radius: 8px;
  overflow: hidden;
}
.bar i {
  display: block;
  height: 100%;
  background: var(--blue);
  border-radius: inherit;
}
@media (max-width: 1250px) {
  .dashboard {
    grid-template-columns: minmax(0, 1.8fr) minmax(312px, 1fr);
  }
}
@media (max-width: 1100px) {
  .line {
    grid-template-columns: 1.6fr 1fr 0.8fr;
  }
  .line span:nth-child(2) {
    display: none;
  }
}
@media (max-width: 825px) {
  .dashboard {
    grid-template-columns: minmax(0, 1fr);
  }
  .stats-body {
    display: flex;
    gap: 12px;
    margin: 20px 0 12px;
    justify-content: space-around;
  }
  .stat + .stat {
    border: 0;
  }
  .stat > svg,
  .stats .section-head svg {
    display: none;
  }
  .stat {
    gap: 9px;
  }
  .stats .section-head {
    display: none;
  }
  .stats {
    padding-block: 0 8px;
  }
  .active {
    grid-row: 7;
  }
  .plan {
    margin: 19px 0;
  }
  .control {
    padding-bottom: 7px;
  }
  .mode {
    margin: 11px 0 5px;
  }
  .choice {
    min-height: 42px;
  }
  .none {
    padding-block: 20px;
  }
}
@media (max-width: 560px) {
  .stat .iconbox {
    display: none;
  }
  .val {
    font-size: 20px;
  }
  .line {
    font-size: 12px;
  }
  .line .row {
    gap: 5px;
  }
  .line svg {
    display: none;
  }
  .split {
    gap: 5px;
  }
  .active {
    padding-inline: 14px;
  }
}
@media (max-width: 365px) {
  .mode button {
    font-size: 12px;
    gap: 4px;
  }
  .choice {
    gap: 5px;
    font-size: 12px;
  }
  .val {
    font-size: 17px;
  }
  .val small {
    font-size: 11px;
  }
  .stat .muted {
    font-size: 11px;
  }
  .stats-body {
    gap: 7px;
  }
}
.intro {
  display: grid;
  justify-items: center;
  gap: 15px;
  font-size: 13px;
  color: var(--muted);
  padding: 24px 0 10px;
  text-align: center;
}
.plan > div {
  min-width: 0;
}
.plan strong {
  display: block;
  text-overflow: ellipsis;
  white-space: nowrap;
  overflow: hidden;
}
</style>
