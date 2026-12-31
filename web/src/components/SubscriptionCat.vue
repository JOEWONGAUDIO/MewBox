<script lang="ts">
import { target } from '../target'
import { createCatPalette, catAppearance } from '../subscriptionCats'

// Keep only the two shuffled orders. No subscription data goes into storage.
function loadPalette() {
  const key = 'mewbox.' + target + '.subscriptionCats'
  try {
    const saved = localStorage.getItem(key)
    const colors = createCatPalette(saved)
    const encoded = JSON.stringify(colors)
    if (encoded !== saved) localStorage.setItem(key, encoded)
    return colors
  } catch {
    return createCatPalette()
  }
}
let palette: ReturnType<typeof loadPalette> | undefined
</script>

<script setup lang="ts">
import { computed } from 'vue'
const { id = 0 } = defineProps<{ id?: number }>()
const order = (palette ??= loadPalette())
const avatar = computed(() => catAppearance(id, order))
</script>

<template>
  <svg
    class="mark"
    viewBox="0 0 100 100"
    :data-pose="avatar.pose"
    :data-tone="avatar.tone"
    :style="{ background: avatar.gradient }"
    aria-hidden="true"
    focusable="false"
  >
    <use :href="'#sub-' + avatar.pose" />
  </svg>
</template>

<style scoped>
.mark {
  width: 48px;
  height: 48px;
  flex: none;
  overflow: hidden;
  border-radius: 14px;
  margin-right: 9px;
  box-shadow:
    inset 0 1px 2px #ffffff60,
    0 2px 4px #19254d0c;
}
@container (max-width: 270px) {
  .mark {
    width: 36px;
    height: 36px;
    margin-right: 4px;
    border-radius: 11px;
  }
}
</style>
