<script setup lang="ts">
import { t } from '../i18n'
import { computed, ref, shallowRef, watch } from 'vue'
import { ArrowDown, ArrowUp, ChevronDown } from 'lucide-vue-next'
import { state, now, timeText } from '../store'

type Sample = { time: number; rates: [number, number]; interval: number }
const samples = shallowRef<Sample[]>([])
const range = ref(60)
const visible = ref([true, true])
const hover = ref(0)
const received = ref(0)
const labels = computed(() => [t('下载速率'), t('上传速率')])
const units = ['B/s', 'KB/s', 'MB/s', 'GB/s', 'TB/s']

// Only a successful poll supplies a sample. Do not backfill the chart when
// the panel opens, the range changes, or a browser tab resumes.
watch(
  () => [state.running, state.sampledAt] as const,
  ([running, time]) => {
    if (!running || !time) {
      samples.value = []
      hover.value = 0
      return
    }
    const rates: Sample['rates'] = [state.downloadRate, state.uploadRate]
    if (!rates.every((rate) => Number.isFinite(rate) && rate >= 0)) return
    const previous = samples.value.at(-1)
    if (previous?.time === time) return
    const interval = Math.max(1, state.refresh) * 1000
    const retained =
      previous && time > previous.time ? samples.value.filter((sample) => time - sample.time <= 900_000) : []
    samples.value = [...retained, { time, rates, interval }]
    received.value = Date.now()
  },
  { immediate: true }
)

const latest = computed(() => samples.value.at(-1))
const stale = computed(
  () => !!latest.value && now.value - received.value > Math.max(5000, latest.value.interval * 2.5)
)
const end = computed(() =>
  latest.value ? latest.value.time + (stale.value ? now.value - received.value : 0) : now.value
)
const start = computed(() => end.value - range.value * 1000)
const windowed = computed(() => samples.value.filter((s) => s.time >= start.value))
const current = computed(() => (latest.value && !stale.value ? latest.value.rates.map(speed) : null))

function speed(rate: number) {
  const unit = Math.min(units.length - 1, Math.floor(Math.log(Math.max(1, rate)) / Math.log(1024)))
  return { value: (rate / 1024 ** unit).toFixed(unit ? 2 : 0), unit: units[unit] }
}
const scale = computed(() => {
  let peak = 0
  for (const s of windowed.value) {
    for (const i of [0, 1]) if (visible.value[i]) peak = Math.max(peak, s.rates[i])
  }
  const unit = Math.min(units.length - 1, Math.floor(Math.log(Math.max(1, peak)) / Math.log(1024)))
  const raw = Math.max(peak / 4, 1) / 1024 ** unit
  const power = 10 ** Math.floor(Math.log10(raw))
  const step = ([1, 2, 5, 10].find((n) => n * power >= raw) ?? 10) * power
  return { top: step * 4 * 1024 ** unit, tick: step, unit: units[unit] }
})

function x(time: number) {
  return ((time - start.value) / (range.value * 1000)) * 600
}
function y(rate: number) {
  return 160 * (1 - rate / scale.value.top)
}
const segments = computed(() => {
  const groups: Sample[][] = []
  for (const sample of windowed.value) {
    const group = groups.at(-1)
    const prev = group?.at(-1)
    if (!group || !prev || sample.time - prev.time > 1.75 * Math.max(prev.interval, sample.interval))
      groups.push([sample])
    else group.push(sample)
  }
  return groups.map((group) => {
    const first = x(group[0].time)
    const last = group[group.length - 1]
    const right = x(last.time)
    return [0, 1].map((i) => {
      const line = group.map((p, j) => (j ? 'L' : 'M') + x(p.time) + ' ' + y(p.rates[i])).join(' ')
      return { line, fill: line + ' L' + right + ' 160 H' + first + ' Z', right, top: y(last.rates[i]) }
    })
  })
})
const marker = computed(() => windowed.value.find((s) => s.time === hover.value))
function point(e: PointerEvent) {
  const rect = (e.currentTarget as HTMLElement).getBoundingClientRect()
  const target = start.value + ((e.clientX - rect.left) / rect.width) * range.value * 1000
  let best = Infinity
  let closest = 0
  for (const sample of windowed.value) {
    const delta = Math.abs(sample.time - target)
    if (delta < best && delta < Math.max(sample.interval, (12 * range.value * 1000) / rect.width)) {
      best = delta
      closest = sample.time
    }
  }
  hover.value = closest
}
function toggle(i: number) {
  if (!visible.value[1 - i]) visible.value[1 - i] = true
  visible.value[i] = !visible.value[i]
}
</script>
<template>
  <section class="traffic card">
    <div class="section-head">
      <h2 class="card-title">{{ t('实时流量') }}</h2>
      <label class="range">
        <select v-model.number="range" :aria-label="t('流量时间范围')">
          <option :value="60">{{ t('近 1 分钟') }}</option>
          <option :value="300">{{ t('近 5 分钟') }}</option>
          <option :value="900">{{ t('近 15 分钟') }}</option>
        </select>
        <ChevronDown :size="15" />
      </label>
    </div>
    <div class="speeds">
      <button
        v-for="(label, i) in labels"
        :key="i"
        class="rate"
        :class="{ dim: !visible[i] }"
        :aria-pressed="visible[i]"
        @click="toggle(i)"
      >
        <div>
          <span><component :is="i ? ArrowUp : ArrowDown" :size="13" :stroke-width="2.4" /></span>
          {{ label }}
        </div>
        <b>{{ current?.[i].value ?? '—' }}</b>
        <small>{{ current?.[i].unit ?? 'B/s' }}</small>
      </button>
    </div>
    <div class="plot" @pointermove="point" @pointerdown="point" @pointerleave="hover = 0">
      <div class="hline" v-for="i in 5" :key="i" :style="{ top: (i - 1) * 25 + '%' }">
        <span>{{ +((5 - i) * scale.tick).toFixed(2) }}</span>
      </div>
      <small class="unit">{{ scale.unit }}</small>
      <svg
        viewBox="0 0 600 160"
        preserveAspectRatio="none"
        width="100%"
        height="100%"
        :aria-label="t('最近的代理流量采样')"
        role="img"
      >
        <defs>
          <linearGradient v-for="i in [0, 1]" :id="'fill' + i" :key="i" x1="0" y1="0" x2="0" y2="1">
            <stop :stop-color="i ? 'var(--teal)' : 'var(--blue)'" stop-opacity=".22" />
            <stop offset="1" :stop-color="i ? 'var(--teal)' : 'var(--blue)'" stop-opacity=".015" />
          </linearGradient>
        </defs>
        <g v-for="(group, j) in segments" :key="j">
          <g v-for="(d, i) in group" v-show="visible[i]" :key="i" :color="i ? 'var(--teal)' : 'var(--blue)'">
            <path :d="d.fill" :fill="'url(#fill' + i + ')'" />
            <path
              vector-effect="non-scaling-stroke"
              :d="d.line"
              stroke="currentColor"
              stroke-width="2.4"
              stroke-linejoin="round"
              stroke-linecap="round"
              fill="none"
            />
            <circle :cx="d.right" :cy="d.top" r="3" fill="currentColor" />
          </g>
        </g>
      </svg>
      <div v-if="!state.running || !latest || stale" class="notice">
        {{ !state.running ? t('代理已停止') : stale ? t('等待新的流量数据') : t('等待首次采样') }}
      </div>
      <div class="times">
        <span v-for="i in 6" :key="i">{{ timeText(start + ((i - 1) * range * 1000) / 5) }}</span>
      </div>
      <div v-if="marker" class="marker" :style="{ left: x(marker.time) / 6 + '%' }">
        <i
          v-for="(rate, i) in marker.rates"
          v-show="visible[i]"
          :key="i"
          :style="{ top: y(rate) / 1.6 + '%', background: i ? 'var(--teal)' : 'var(--blue)' }"
        />
        <div class="tooltip" :class="{ left: x(marker.time) > 300 }">
          <div>{{ timeText(marker.time) }}</div>
          <div v-for="(rate, i) in marker.rates" v-show="visible[i]" :key="i">
            {{ i ? t('上传') : t('下载') }} {{ speed(rate).value }} {{ speed(rate).unit }}
          </div>
        </div>
      </div>
    </div>
  </section>
</template>
<style scoped>
.traffic {
  display: flex;
  flex-direction: column;
  padding: var(--pad);
  min-height: 334px;
}
.section-head {
  flex-wrap: wrap;
}
.range {
  position: relative;
  color: var(--muted);
}
.range select {
  font-size: 12px;
  appearance: none;
  color: inherit;
  padding: 6px 28px 6px 12px;
  border: 1px solid var(--line);
  border-radius: 9px;
  cursor: pointer;
  background-color: var(--panel);
}
.range svg {
  position: absolute;
  right: 8px;
  top: 50%;
  transform: translateY(-50%);
  pointer-events: none;
}
.speeds {
  display: flex;
  gap: clamp(36px, 5vw, 90px);
  margin: 12px 0 22px;
}
.rate {
  text-align: left;
  line-height: 1.2;
}
.rate div {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 13px;
  color: var(--muted);
  margin-bottom: 7px;
}
.rate span {
  display: grid;
  place-items: center;
  width: 17px;
  height: 17px;
  border-radius: 50%;
  background: var(--tint);
  color: var(--blue);
}
.rate + .rate span {
  background: color-mix(in srgb, var(--teal) 14%, transparent);
  color: var(--teal);
}
.rate small {
  margin-left: 6px;
  color: var(--muted);
  font-size: 13px;
}
.rate b {
  font-size: 26px;
  letter-spacing: -0.7px;
  font-weight: 640;
}
.dim {
  opacity: 0.45;
}
.plot {
  position: relative;
  margin: 6px 7px 26px 45px;
  flex: 1;
  cursor: crosshair;
  min-height: 128px;
}
.unit {
  color: var(--weak);
  position: absolute;
  bottom: calc(100% + 12px);
  right: calc(100% + 10px);
  font-size: 10px;
}
.notice {
  position: absolute;
  inset: 0;
  display: grid;
  place-items: center;
  color: var(--muted);
  font-size: 12px;
}
.hline {
  position: absolute;
  width: 100%;
  border-top: 1px dashed var(--line);
  z-index: 0;
}
.hline span {
  position: absolute;
  right: calc(100% + 11px);
  transform: translateY(-50%);
  font-size: 11px;
  color: var(--weak);
  line-height: 1;
}
.hline:nth-child(5) {
  border-top-style: solid;
}
.plot > svg {
  position: absolute;
  inset: 0;
  overflow: visible;
}
.times {
  display: flex;
  justify-content: space-between;
  position: absolute;
  top: calc(100% + 11px);
  left: -12px;
  right: -6px;
  font-size: 11px;
  color: var(--weak);
}
.marker {
  height: 100%;
  border-left: 1px dashed var(--blue);
  position: absolute;
  top: 0;
  pointer-events: none;
}
.marker i {
  position: absolute;
  left: -0.5px;
  transform: translate(-50%, -50%);
  width: 10px;
  height: 10px;
  border: 2px solid var(--panel);
  border-radius: 50%;
}
.tooltip {
  background: #16243ced;
  line-height: 1.85;
  color: white;
  font-size: 12px;
  padding: 10px 14px;
  position: absolute;
  top: 2px;
  left: 10px;
  border-radius: 10px;
  width: max-content;
}
.tooltip.left {
  right: 10px;
  left: auto;
}
@media (max-width: 720px) {
  .traffic {
    min-height: 291px;
  }
  .times span:nth-child(2),
  .times span:nth-child(4),
  .times span:nth-child(5) {
    display: none;
  }
  .speeds {
    gap: 18px;
    margin: 12px 0 18px;
  }
  .rate b {
    font-size: clamp(17px, 5.4vw, 22px);
  }
  .rate small {
    font-size: 11px;
  }
  .plot {
    min-height: 114px;
  }
}
</style>
