<script setup lang="ts">
import { t } from '../i18n'
import { computed, onUnmounted, ref, watch } from 'vue'
import { ChevronRight, Copy, Power } from 'lucide-vue-next'
import Flag from './Flag.vue'
import ProxyCat from './ProxyCat.vue'

const props = defineProps<{
  running: boolean
  configured: boolean
  busy: boolean
  uptime: string
  route: string
  country?: string
  address: string
  proxyAuth?: boolean
}>()
defineEmits<{ power: []; nodes: []; copy: [] }>()
const label = computed(() =>
  props.running ? t('停止代理') : props.configured ? t('启动代理') : t('导入订阅')
)

// Don't spend the limited label width on a second copy of the same flag.
const routeLabel = computed(() => {
  if (!props.running || !props.country) return props.route
  // A flag emoji is made of two regional indicators, starting at U+1F1E6 for A.
  const flag = Array.from(props.country, (ch) => String.fromCodePoint(0x1f1e6 + ch.charCodeAt(0) - 65)).join(
    ''
  )
  const name = props.route.trimStart()
  return name.startsWith(flag) ? name.slice(flag.length).trimStart() || props.route : props.route
})

// Keep the pose, lighting and background on one reversible timeline. Opening
// the dashboard shows the existing state, without replaying a power-up.
const reduce = matchMedia('(prefers-reduced-motion: reduce)')
const progress = ref(Number(props.running))
const color = computed(() => {
  const p = progress.value
  return p * p * (3 - 2 * p)
})
let frame = 0
function animate() {
  cancelAnimationFrame(frame)
  const target = Number(props.running)
  const from = progress.value
  if (reduce.matches || from === target) {
    progress.value = target
    return
  }
  const start = performance.now()
  function tick(now: number) {
    const distance = Math.max(0, now - start) / 860
    const done = distance >= Math.abs(target - from)
    progress.value = done ? target : from + Math.sign(target - from) * distance
    if (!done) frame = requestAnimationFrame(tick)
  }
  frame = requestAnimationFrame(tick)
}
watch(() => props.running, animate)
reduce.addEventListener('change', animate)
onUnmounted(() => {
  cancelAnimationFrame(frame)
  reduce.removeEventListener('change', animate)
})
</script>

<template>
  <section class="hero" :class="{ off: !running }" :style="{ filter: 'grayscale(' + (1 - color) + ')' }">
    <div class="orbit" aria-hidden="true"></div>
    <div class="hero-main">
      <ProxyCat :progress="progress" />
      <div class="hero-content">
        <div class="power-line">
          <button class="power" :disabled="busy" :title="label" :aria-label="label" @click="$emit('power')">
            <Power :size="31" :stroke-width="2.25" />
          </button>
          <div>
            <h2 aria-live="polite">
              {{ running ? t('运行中') : configured ? t('已停止') : t('未配置') }}
              <i aria-hidden="true" />
            </h2>
            <div class="clock">
              {{ running ? t('已运行') : configured ? t('点击电源启动代理') : t('添加订阅后即可启动') }}
              <span v-if="running">{{ uptime }}</span>
            </div>
          </div>
        </div>
        <div class="hero-meta">
          <button @click="$emit('nodes')" :aria-label="t('更换当前节点')">
            <small>{{ t('当前节点') }}</small>
            <span class="row">
              <Flag v-if="running && country !== undefined" :country="country" />
              <span class="route node-name" :title="route">{{ routeLabel }}</span>
              <ChevronRight :size="16" />
            </span>
          </button>
          <button
            @click="$emit('copy')"
            :aria-label="proxyAuth ? t('复制代理地址（需认证）') : t('复制代理地址')"
          >
            <small>{{ t('代理地址') }}</small>
            <span v-if="proxyAuth" class="auth-badge">{{ t('需认证') }}</span>
            <span class="row">
              <span class="route" :title="address">{{ address }}</span>
              <Copy :size="15" />
            </span>
          </button>
        </div>
        <slot />
      </div>
    </div>
  </section>
</template>

<style scoped>
.hero {
  container-type: inline-size;
  position: relative;
  display: flex;
  flex-direction: column;
  min-width: 0;
  min-height: 218px;
  color: #fff;
  border-radius: var(--radius);
  overflow: hidden;
  background:
    radial-gradient(ellipse 49% 126% at 79% -15%, #44eeff 0%, #0cbaff 31%, transparent 77%),
    radial-gradient(ellipse 70% 154% at 106% 119%, #4012ed, #1b35f2 50%, transparent 89%),
    linear-gradient(116deg, #1051e9 0%, #006af5 63%, #0065fa);
  box-shadow:
    inset 0 1px 2px #d6fcff4d,
    0 6px 18px #184ab51c;
}
.hero-main {
  position: relative;
  display: flex;
  flex: 1;
}
.orbit,
.orbit::after {
  position: absolute;
  pointer-events: none;
  border: 1px solid #dff8ff2b;
  border-radius: 50%;
}
.orbit {
  width: 78%;
  height: 134%;
  right: -14%;
  top: -14%;
  transform: rotate(-21deg);
  mask-image: linear-gradient(90deg, transparent, #000 35%);
}
.orbit::after {
  content: '';
  inset: 12% -9%;
  transform: rotate(12deg);
}
.proxy-cat {
  position: absolute;
  pointer-events: none;
  right: 2%;
  width: 31%;
  height: 96%;
  top: 2%;
}
.hero-content {
  --hero-gap: clamp(12px, 2.5cqi, 22px);
  position: relative;
  display: flex;
  min-width: 0;
  width: 67%;
  flex-direction: column;
  align-items: flex-start;
  justify-content: space-between;
  gap: 18px;
  padding: 26px 0 23px clamp(24px, 4.6cqi, 40px);
}
.power-line {
  display: flex;
  align-items: center;
  gap: 20px;
  white-space: nowrap;
}
.power {
  width: 60px;
  height: 60px;
  border-radius: 50%;
  background: #fff;
  display: grid;
  place-items: center;
  color: #175bf0;
  box-shadow:
    0 0 0 6px #ffffff27,
    0 6px 20px #1035a539;
}
.power:disabled {
  opacity: 0.84;
}
.power:hover:not(:disabled) {
  box-shadow:
    0 0 0 9px #ffffff34,
    0 6px 24px #11399440;
  color: #124bcd;
}
.hero button:focus-visible {
  outline-color: #fff;
  outline-offset: 5px;
}
.power-line h2 {
  display: flex;
  align-items: center;
  gap: 11px;
  font-size: 26px;
  letter-spacing: 0.2px;
  font-weight: 620;
  line-height: 1.4;
}
.power-line i {
  width: 8px;
  height: 8px;
  border-radius: 50%;
  background: #64f3c4;
  box-shadow: 0 0 0 4px #6bffcf27;
}
.off .power-line i {
  background: #ddd;
  box-shadow: none;
}
.power-line > div {
  min-width: 0;
}
.clock {
  margin-top: 4px;
  font-size: 13px;
  color: #ecf6ff;
}
.clock span {
  white-space: nowrap;
  display: inline-block;
  margin-left: 4px;
  letter-spacing: 0.9px;
}
.hero-meta {
  width: 100%;
  display: flex;
  align-items: flex-start;
  gap: var(--hero-gap);
}
.hero-meta button {
  min-width: 0;
  text-align: left;
  border-radius: 0;
}
.hero-meta button:first-child {
  flex: 1;
}
.hero-meta button + button {
  padding-left: var(--hero-gap);
  max-width: 61%;
  flex-shrink: 0;
}
.hero-meta small {
  color: #e2efff;
  font-size: 12px;
}
.auth-badge {
  display: inline-block;
  margin-inline-start: 5px;
  background: #ffffff26;
  border: 1px solid #ffffff47;
  border-radius: 6px;
  padding: 0 5px;
  font-size: 10px;
  line-height: 15px;
  vertical-align: 1px;
  white-space: nowrap;
}
.hero-meta .row {
  margin-top: 5px;
  gap: 7px;
  font-weight: 550;
  font-size: 15px;
}
.hero-meta button:hover:not(:disabled) {
  color: #d6fcff;
}
.hero-meta .flag {
  width: 22px;
  height: 16px;
}
.hero-meta svg {
  opacity: 0.88;
}
.route {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: normal;
  overflow-wrap: anywhere;
}
.node-name {
  display: -webkit-box;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 2;
  line-height: 1.35;
}
.hero-meta .row svg {
  flex: none;
}
@container (min-width: 850px) {
  .hero-content {
    max-width: 600px;
  }
  .proxy-cat {
    right: 4%;
    width: 29%;
  }
}
@container (max-width: 675px) {
  .hero-content {
    width: 69%;
    --hero-gap: 12px;
  }
  .proxy-cat {
    width: 30%;
    right: 1%;
  }
  .hero-meta .row {
    gap: 5px;
    font-size: 14px;
  }
  .power-line {
    gap: 16px;
  }
  .power-line h2 {
    font-size: 23px;
  }
}
@container (max-width: 570px) {
  .hero-content {
    width: 100%;
    padding: 0 21px 19px;
    gap: 15px;
  }
  .power-line {
    min-height: clamp(92px, 24cqi, 122px);
    max-width: 62%;
    padding-top: 12px;
  }
  .power {
    flex: none;
    width: 47px;
    height: 47px;
  }
  .power svg {
    width: 26px;
  }
  .power-line h2 {
    font-size: 21px;
  }
  .clock {
    white-space: normal;
    line-height: 1.4;
    margin-top: 1px;
    font-size: 12px;
  }
  .proxy-cat {
    width: 37%;
    height: clamp(104px, 26cqi, 134px);
    top: 1px;
    right: 2%;
  }
  .hero-meta .row {
    font-size: 13px;
    gap: 4px;
  }
  .hero-meta small {
    font-size: 11px;
  }
}
@container (max-width: 389px) {
  .hero-content {
    padding-inline: 16px;
    --hero-gap: 10px;
  }
  .power-line {
    gap: 12px;
  }
  .power-line h2 {
    font-size: 18px;
    gap: 7px;
  }
  .power {
    width: 42px;
    height: 42px;
  }
  .proxy-cat {
    right: 1%;
  }
  .hero-meta .row {
    font-size: 12px;
  }
  .hero-meta .flag {
    width: 17px;
    height: 13px;
  }
}
@container (max-width: 324px) {
  .proxy-cat {
    width: 34%;
  }
  .power-line h2 {
    font-size: 16px;
    gap: 5px;
    letter-spacing: 0;
  }
  .power-line {
    gap: 10px;
  }
  .power {
    width: 40px;
    height: 40px;
  }
  .hero-meta .flag,
  .hero-meta .row svg {
    display: none;
  }
  .hero-meta .row {
    font-size: 11.5px;
  }
}
</style>
