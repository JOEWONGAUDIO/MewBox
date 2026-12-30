<script setup lang="ts">
import { t } from '../i18n'
import { onMounted, onBeforeUnmount, ref } from 'vue'
import { X } from 'lucide-vue-next'
defineProps<{ title: string; wide?: boolean }>()
const emit = defineEmits<{ close: [] }>()
const dialog = ref<HTMLDialogElement>()
onMounted(() => dialog.value?.showModal())
onBeforeUnmount(() => dialog.value?.close())
</script>
<template>
  <Teleport to="body">
    <dialog
      ref="dialog"
      :aria-label="title"
      :class="{ wide }"
      @cancel.prevent="emit('close')"
      @click.self="emit('close')"
    >
      <div class="inside">
        <header>
          <h2>{{ title }}</h2>
          <button @click="emit('close')" :aria-label="t('关闭弹窗')" class="icon-btn">
            <X :size="19" />
          </button>
        </header>
        <div class="body"><slot /></div>
        <footer v-if="$slots.footer"><slot name="footer" /></footer>
      </div>
    </dialog>
  </Teleport>
</template>
<style scoped>
dialog {
  border: 1px solid var(--line);
  border-radius: 20px;
  width: min(456px, 94vw);
  max-width: none;
  max-height: 88dvh;
  padding: 0;
  background: var(--panel);
  color: var(--text);
  box-shadow: 0 20px 90px #0f224632;
  overscroll-behavior: contain;
}
dialog.wide {
  width: min(610px, 94vw);
}
dialog::backdrop {
  background: #0a163b50;
  backdrop-filter: blur(4px);
}
.inside {
  padding: 22px 24px 24px;
  overflow-wrap: anywhere;
}
header,
footer {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
}
header {
  margin-bottom: 18px;
}
h2 {
  font-size: 19px;
  font-weight: 650;
}
footer {
  justify-content: flex-end;
  margin-top: 24px;
}
footer:deep(.btn) {
  min-width: 80px;
}
.body {
  line-height: 1.7;
}
@media (max-width: 520px) {
  .inside {
    padding: 18px;
  }
  footer {
    flex-wrap: wrap;
  }
}
</style>
