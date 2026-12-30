<script setup lang="ts">
import { computed } from 'vue'
import { ChevronDown, Languages } from 'lucide-vue-next'
import { language, languages, locale, setLanguage, t } from '../i18n'

defineProps<{ compact?: boolean }>()
const current = computed(() => languages.value.find((item) => item.value === locale.value)?.label)
function change(event: Event) {
  setLanguage((event.target as HTMLSelectElement).value)
}
</script>

<template>
  <div class="language" :class="{ compact }">
    <span v-if="!compact" class="label">
      <Languages :size="16" aria-hidden="true" />
      {{ t('界面语言') }}
    </span>
    <div class="picker">
      <Languages v-if="compact" :size="15" aria-hidden="true" />
      <span aria-hidden="true">
        {{ compact ? current : languages.find((item) => item.value === language)?.label }}
      </span>
      <ChevronDown :size="14" aria-hidden="true" />
      <select data-testid="language-select" :aria-label="t('界面语言')" :value="language" @change="change">
        <option
          v-for="item in languages"
          :value="item.value"
          :lang="item.value === 'system' ? locale : item.value"
          :key="item.value"
        >
          {{ item.label }}
        </option>
      </select>
    </div>
  </div>
</template>

<style scoped>
.language,
.label,
.picker {
  display: flex;
  align-items: center;
}
.language {
  flex-wrap: wrap;
  justify-content: space-between;
  gap: 8px;
  min-width: 0;
  font-weight: 550;
}
.label {
  gap: 7px;
}
.label svg {
  color: var(--blue);
}
.picker {
  position: relative;
  gap: 6px;
  padding: 0 11px;
  min-height: 38px;
  justify-content: space-between;
  min-width: 46%;
  max-width: 100%;
  border-radius: 10px;
  border: 1px solid var(--line);
  font-size: 13px;
  color: var(--text);
  background: var(--panel);
}
.picker svg {
  color: var(--muted);
}
.picker:hover,
.picker:focus-within {
  color: var(--blue);
  border-color: var(--blue);
  background: var(--tint);
}
.picker:has(select:focus-visible) {
  outline: 3px solid color-mix(in srgb, var(--blue) 35%, transparent);
  outline-offset: 2px;
}
.compact .picker {
  min-height: 33px;
  color: var(--muted);
  font-size: 12px;
  padding-inline: 8px;
  background: var(--soft);
  border-color: transparent;
}
.compact .picker:hover,
.compact .picker:focus-within {
  background: var(--tint);
  color: var(--blue);
}
select {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
  cursor: pointer;
  opacity: 0;
  color: var(--text);
  background: var(--panel);
  font-size: 16px;
}
</style>
