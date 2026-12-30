<script setup lang="ts">
import { t, serverText } from '../i18n'
import { computed, ref, watch } from 'vue'
import { Copy, LoaderCircle } from 'lucide-vue-next'
import { state, queryEgress, copyText, timeText, type EgressInfo } from '../store'
import Flag from './Flag.vue'

const info = ref<EgressInfo>()
const error = ref('')
// A stopped core means NAS direct access only when explicitly stopped.
// Never look up a direct address while a wanted core is recovering.
const path = computed(() => {
  if (!state.online || !state.revision || state.running !== state.wanted) return ''
  if (!state.running) return 'direct'
  return [state.engine, state.since, state.mode, state.subId, state.selected].join(':')
})
const route = computed(() => {
  if (!state.online || !state.revision) return t('等待连接管理服务')
  if (state.running !== state.wanted) return t('内核未就绪，已暂停查询')
  if (!state.running) return t('NAS 直连')
  if (state.mode === 'rule') return t('按规则分流，可能直连')
  return state.mode === 'global' ? t('经内核 · 全局代理') : t('经内核 · 直连模式')
})
const organization = computed(() => info.value?.organization || t('组织未知'))
const source = computed(() => {
  const checked = info.value ? ' · ' + timeText(info.value.checkedAt) : ''
  return route.value + ' · ' + t('ipnet.coffee 推断') + checked
})

// Traffic samples, favorites, language and other display changes do not
// change the path. Each actual change owns a new request and retry timer.
watch(
  path,
  (key, _, cleanup) => {
    info.value = undefined
    error.value = ''
    if (!key) return
    const controller = new AbortController()
    let retry = 5000
    let timer = window.setTimeout(check, 250)
    cleanup(() => {
      clearTimeout(timer)
      document.removeEventListener('visibilitychange', check)
      controller.abort()
    })
    async function check() {
      if (document.hidden) {
        document.addEventListener('visibilitychange', check, { once: true })
        return
      }
      if (state.busy) {
        timer = window.setTimeout(check, 500)
        return
      }
      try {
        const result = await queryEgress(controller.signal)
        if (controller.signal.aborted || key !== path.value) return
        if (result.via !== (state.running ? 'proxy' : 'direct')) throw Error(t('出口已变化，请重新查询'))
        info.value = result
        error.value = ''
        retry = 5000
        timer = window.setTimeout(check, 10 * 60_000)
      } catch (e) {
        if (controller.signal.aborted || key !== path.value) return
        info.value = undefined
        error.value = e instanceof Error ? e.message : t('出口查询失败，请稍后重试')
        timer = window.setTimeout(check, retry)
        retry = Math.min(retry * 3, 5 * 60_000)
      }
    }
  },
  { immediate: true }
)
</script>

<template>
  <section class="egress" :aria-label="t('出口 IP')" :title="source">
    <div class="headline">
      <span>{{ t('出口 IP') }}</span>
      <span class="via">{{ route }}</span>
    </div>
    <div class="result" role="status">
      <template v-if="info">
        <div class="address">
          <button
            class="copy"
            :title="t('复制出口 IP')"
            :aria-label="t('复制出口 IP')"
            @click="copyText(info.ip, t('出口 IP'))"
          >
            <Flag v-if="info.country" :country="info.country" />
            <b class="egress-ip" :class="{ ipv6: info.ip.includes(':') }">{{ info.ip }}</b>
            <Copy :size="14" />
          </button>
          <span v-for="label in info.types" :key="label" class="kind">{{ serverText(label) }}</span>
        </div>
        <span class="org" :title="organization + ' ' + info.asn">{{ organization }} {{ info.asn }}</span>
      </template>
      <span v-else-if="error" role="alert" :title="error">{{ t('暂不可用，稍后自动重试') }}</span>
      <span v-else-if="path" class="loading">
        <LoaderCircle class="spin" :size="14" />
        {{ t('查询中…') }}
      </span>
      <span v-else>—</span>
    </div>
  </section>
</template>

<style scoped>
.egress {
  width: 100%;
  font-size: 12px;
  line-height: 1.45;
}
.headline,
.result,
.address,
.copy,
.loading {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
}
.headline {
  color: #e2efff;
}
.via {
  opacity: 0.88;
  font-size: 11px;
}
.via::before {
  content: '·';
  margin-right: 7px;
}
.result {
  margin-top: 5px;
  min-height: 23px;
  gap: 10px;
}
.address {
  flex: none;
  max-width: 100%;
}
.copy {
  text-align: left;
  color: inherit;
}
.copy:hover {
  color: #d6fcff;
}
.copy:focus-visible {
  outline: 2px solid white;
  outline-offset: 2px;
}
.copy svg {
  flex: none;
  opacity: 0.88;
}
.copy .flag {
  width: 22px;
  height: 16px;
}
.egress-ip {
  font-size: 15px;
  font-weight: 600;
  overflow-wrap: anywhere;
  font-variant-numeric: tabular-nums;
}
.kind {
  font-size: 11px;
  padding: 1px 7px;
  border-radius: 12px;
  background: #fff;
  color: #1455bc;
  font-weight: 600;
  white-space: nowrap;
}
.org {
  color: #eff6ff;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.result:has(.egress-ip.ipv6) {
  flex-wrap: wrap;
}
@container (max-width: 675px) {
  .egress-ip {
    font-size: 14px;
  }
  .address,
  .copy {
    gap: 5px;
  }
}
@container (max-width: 445px) {
  .egress {
    font-size: 11px;
  }
  .result {
    flex-wrap: wrap;
    min-height: 39px;
    align-content: flex-start;
    row-gap: 3px;
  }
  .org {
    flex-basis: 100%;
  }
  .egress-ip {
    font-size: 13px;
  }
  .copy .flag {
    width: 17px;
    height: 13px;
  }
}
@media (prefers-reduced-motion: no-preference) {
  .spin {
    animation: spin 1s linear infinite;
  }
}
@keyframes spin {
  to {
    transform: rotate(360deg);
  }
}
</style>
