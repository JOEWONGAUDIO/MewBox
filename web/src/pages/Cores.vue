<script setup lang="ts">
import { t } from '../i18n'
import { ref } from 'vue'
import { Box, Check, ChevronRight, Cpu, RotateCw, ScrollText, Server, ShieldCheck } from 'lucide-vue-next'
import { state, versions, navigate, uptime, currentRoute, action, type Engine } from '../store'
import { platform } from '../platform'
import Modal from '../components/Modal.vue'
const target = ref<Engine>(),
  confirming = ref(false)
const engines: Engine[] = ['Mihomo', 'Concord']
async function apply() {
  const next = target.value
  if (!next) return
  target.value = undefined
  if (next === state.engine) await action('restart')
  else await action('engine', { engine: next.toLowerCase() })
}
</script>
<template>
  <div class="stack">
    <section class="card overview">
      <div class="row">
        <div class="iconbox"><Cpu :size="24" /></div>
        <div>
          <h2 class="card-title">
            {{ state.engine }}
            <span class="pill">{{ state.running ? t('运行中') : t('已停止') }}</span>
          </h2>
          <div class="muted">
            {{ state.running ? t('已运行 {uptime}', { uptime }) : t('等待启动') }} · {{ currentRoute }}
          </div>
        </div>
      </div>
      <div class="row">
        <button class="btn" @click="navigate('logs')">
          <ScrollText :size="16" />
          {{ t('运行日志') }}
        </button>
        <button class="btn" :disabled="!state.running" @click="target = state.engine">
          <RotateCw :size="16" />
          {{ t('重启内核') }}
        </button>
      </div>
    </section>
    <div class="cards">
      <section class="card engine" v-for="e in engines" :key="e" :class="{ selected: state.engine === e }">
        <div class="title row">
          <span class="iconbox"><component :is="e === 'Mihomo' ? Box : Cpu" :size="25" /></span>
          <h2>{{ e }}</h2>
          <span class="muted">{{ versions[e] }}</span>
        </div>
        <p>
          {{
            e === 'Mihomo'
              ? t('适合常见的 Clash 节点。使用这里设置的分流规则和所选线路。')
              : t('使用相同的订阅和分流规则。部分协议选项与 Mihomo 存在差异。')
          }}
        </p>
        <div class="split">
          <span class="meta">{{ e === 'Mihomo' ? 'Go' : 'Rust' }} · {{ t('内置版本') }}</span>
          <button
            class="btn"
            :class="{ primary: e !== state.engine }"
            :disabled="e === state.engine"
            @click="target = e"
          >
            <Check v-if="e === state.engine" :size="16" />
            {{ e === state.engine ? t('当前内核') : t('切换至 {engine}', { engine: e }) }}
          </button>
        </div>
      </section>
    </div>
    <section class="card notes">
      <h2 class="card-title">{{ t('切换说明') }}</h2>
      <div class="row">
        <Server :size="20" />
        <p>{{ t('切换后保留代理地址和所选节点。真实切换会中断正在使用的连接。') }}</p>
      </div>
      <div class="row">
        <ShieldCheck :size="20" />
        <p>{{ t('运行时先检查配置，启动新内核失败时会尝试恢复原内核。请在切换后确认线路可用。') }}</p>
      </div>
      <button class="link-btn" @click="confirming = true">
        {{ t('查看版本信息') }}
        <ChevronRight :size="15" />
      </button>
    </section>
  </div>
  <Modal
    v-if="target"
    :title="
      target === state.engine
        ? t('重启 {engine}？', { engine: target })
        : t('切换至 {engine}？', { engine: target })
    "
    @close="target = undefined"
  >
    <p>
      {{ t('将保留当前的节点选择和订阅配置。') }}
      {{
        state.running
          ? state.connections.length === 1
            ? t('当前 1 个连接将中断。')
            : t('当前 {count} 个连接将中断。', { count: state.connections.length })
          : t('下次启动时生效。')
      }}
    </p>
    <template #footer>
      <button @click="target = undefined" class="btn">{{ t('取消') }}</button>
      <button class="btn primary" @click="apply">
        {{ target === state.engine ? t('确认重启') : t('确认切换') }}
      </button>
    </template>
  </Modal>
  <Modal v-if="confirming" :title="t('内核版本')" @close="confirming = false">
    <p v-for="e in engines" :key="e" class="split">
      <b>{{ e }}</b>
      {{ versions[e] }}
    </p>
    <p class="muted" style="margin-top: 14px">{{ platform.cores }}</p>
  </Modal>
</template>
<style scoped>
.overview,
.engine,
.notes {
  padding: var(--pad);
}
.overview {
  display: flex;
  flex-wrap: wrap;
  justify-content: space-between;
  align-items: center;
  gap: 16px;
}
.overview > .row {
  min-width: 0;
  max-width: 100%;
}
.overview > .row:last-child {
  flex-wrap: wrap;
}
.overview .iconbox {
  width: 48px;
  height: 48px;
  margin-right: 5px;
}
.overview .muted {
  overflow-wrap: anywhere;
  font-size: 13px;
  margin-top: 4px;
}
.pill {
  margin-left: 5px;
  vertical-align: 2px;
}
.cards {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: var(--gap);
}
.engine {
  display: flex;
  flex-direction: column;
  gap: 22px;
}
.title {
  flex-wrap: wrap;
}
.title h2 {
  font-weight: 650;
  font-size: 20px;
}
.title .muted {
  font-size: 13px;
}
.engine + .engine .iconbox {
  background: color-mix(in srgb, #9563e7 11%, transparent);
  color: #9768e0;
}
.engine p,
.notes p,
.meta {
  color: var(--muted);
  line-height: 1.8;
}
.selected {
  border-color: var(--blue);
  box-shadow: inset 0 0 0 1px var(--blue);
}
.engine .split {
  border-top: 1px solid var(--line);
  padding-top: 18px;
  margin-top: auto;
  flex-wrap: wrap;
}
.meta {
  font-size: 13px;
}
.engine .btn:disabled {
  color: var(--blue);
  background: var(--tint);
  border-color: transparent;
  opacity: 1;
}
.notes .row {
  margin-top: 16px;
  gap: 12px;
}
.notes svg {
  color: var(--blue);
}
.link-btn {
  margin-top: 20px;
  color: var(--blue);
}
@media (max-width: 720px) {
  .cards {
    grid-template-columns: 1fr;
  }
  .overview > .row:last-child {
    width: 100%;
  }
  .btn {
    flex: 1;
  }
  .engine {
    gap: 15px;
  }
}
</style>
