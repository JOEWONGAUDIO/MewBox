<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { ArrowUpRight } from 'lucide-vue-next'
import { t } from '../i18n'
import { platform } from '../platform'
import { state, manualRelease, updateAction, updateReleases } from '../store'
import Modal from './Modal.vue'

const key = platform.preferences + '.releaseReminder'
const visible = ref('')
const error = ref(false)
let dismissed = ''
function remindLater() {
  const info = state.updates
  if (info && info.latest === visible.value) {
    dismissed = info.latest + '/' + info.checkedAt
    try {
      localStorage.setItem(key, dismissed)
    } catch {
      // Keep the dismissal for this tab when storage is disabled.
    }
  }
  manualRelease.value = ''
  visible.value = ''
}
function showIfReady() {
  const info = state.updates
  const manual = !!info && manualRelease.value === info.latest
  if (!info?.available || (!manual && (info.frequency === 'never' || info.ignored === info.latest))) {
    visible.value = ''
    return
  }
  if (visible.value === info.latest) return
  visible.value = ''
  if (
    !state.online ||
    state.busy ||
    updateAction.value ||
    info.checking ||
    document.hidden ||
    document.querySelector('dialog[open]')
  )
    return
  if (!manual) {
    if (info.attemptedAt > info.checkedAt) return
    const stamp = info.latest + '/' + info.checkedAt
    if (dismissed === stamp) return
    try {
      if (localStorage.getItem(key) === stamp) return
    } catch {
      // Storage is optional.
    }
  }
  error.value = false
  visible.value = info.latest
}
async function ignore() {
  const ok = await updateReleases({ action: 'ignore', version: visible.value })
  if (ok) remindLater()
  else error.value = true
}
// Defer automatic reminders until the current edit or confirmation is finished.
watch([() => state.updates, () => state.busy, () => state.online, manualRelease, updateAction], showIfReady, {
  flush: 'post',
})
onMounted(() => {
  document.addEventListener('visibilitychange', showIfReady)
  document.addEventListener('close', showIfReady, true)
  showIfReady()
})
onBeforeUnmount(() => {
  document.removeEventListener('visibilitychange', showIfReady)
  document.removeEventListener('close', showIfReady, true)
})
</script>

<template>
  <Modal v-if="visible" :title="t('发现新版本')" @close="remindLater">
    <p>
      {{
        t('MewBox v{version} 已发布，你当前使用的是 v{current}。', {
          version: visible,
          current: state.appVersion,
        })
      }}
    </p>
    <p class="muted">{{ t('前往 GitHub Releases 查看更新说明并下载最新版本。') }}</p>
    <p v-if="error" role="alert">{{ t('未能忽略此版本，请重试。') }}</p>
    <template #footer>
      <div class="notice-actions">
        <button class="link-btn" :disabled="!!updateAction" @click="ignore">{{ t('忽略此版本') }}</button>
        <button class="btn" @click="remindLater">{{ t('稍后提醒') }}</button>
        <a
          class="btn primary"
          href="https://github.com/JOEWONGAUDIO/MewBox/releases/latest"
          target="_blank"
          rel="noopener noreferrer"
          @click="remindLater"
        >
          {{ t('前往下载') }}
          <ArrowUpRight :size="15" aria-hidden="true" />
        </a>
      </div>
    </template>
  </Modal>
</template>

<style scoped>
.muted {
  margin-top: 6px;
  font-size: 13px;
}
[role='alert'] {
  color: var(--red);
  margin-top: 8px;
}
.notice-actions {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  width: 100%;
  gap: 10px;
  justify-content: flex-end;
}
.link-btn {
  color: var(--muted);
  margin-right: auto;
  font-size: 13px;
  min-height: 34px;
}
.btn {
  white-space: normal;
  min-height: 38px;
  height: auto;
  padding: 8px 12px;
  text-align: center;
}
@media (max-width: 480px) {
  .notice-actions {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 6px 10px;
  }
  .link-btn {
    grid-row: 2;
    grid-column: span 2;
    margin: 0;
  }
  .btn {
    height: 100%;
    padding: 7px 5px;
  }
}
</style>
