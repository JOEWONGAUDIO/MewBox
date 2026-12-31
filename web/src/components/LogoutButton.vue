<script setup lang="ts">
import { ref } from 'vue'
import { LogOut } from 'lucide-vue-next'
import { t } from '../i18n'
import { appName } from '../platform'
import { logout, state } from '../store'
import Modal from './Modal.vue'

defineProps<{ compact?: boolean }>()
const confirming = ref(false)
const pending = ref(false)

async function signOut() {
  if (pending.value) return
  pending.value = true
  try {
    await logout()
  } finally {
    confirming.value = false
    pending.value = false
  }
}
</script>

<template>
  <button
    class="btn logout"
    :class="{ compact }"
    aria-haspopup="dialog"
    :disabled="state.busy || pending"
    @click="confirming = true"
  >
    <LogOut :size="15" aria-hidden="true" />
    {{ t('退出登录') }}
  </button>
  <Modal v-if="confirming" :title="t('确认退出登录？')" @close="confirming = false">
    <p>{{ t('退出后需要重新登录才能管理 {app}。代理服务不受影响。', { app: appName }) }}</p>
    <template #footer>
      <button class="btn" :disabled="pending" @click="confirming = false">{{ t('取消') }}</button>
      <button class="btn logout confirm" :disabled="pending || state.busy" @click="signOut">
        {{ pending ? t('正在退出…') : t('退出登录') }}
      </button>
    </template>
  </Modal>
</template>

<style scoped>
.logout {
  color: color-mix(in srgb, var(--red) 84%, var(--text));
  font-weight: 600;
}
.logout.compact {
  height: 34px;
  padding: 0 12px;
  gap: 6px;
  border-radius: 24px;
}
.logout.confirm,
.logout:hover:not(:disabled) {
  background: color-mix(in srgb, var(--red) 8%, var(--panel));
  border-color: color-mix(in srgb, var(--red) 28%, var(--panel));
}
.logout.confirm:hover:not(:disabled) {
  background: color-mix(in srgb, var(--red) 15%, var(--panel));
}
@media (max-width: 720px) {
  .logout.compact {
    font-size: 12px;
    padding-inline: 9px;
    margin-right: 4px;
  }
  .compact svg {
    display: none;
  }
}
@media (max-width: 378px) {
  .logout.compact {
    margin-right: 0;
    padding-inline: 6px;
  }
}
</style>
