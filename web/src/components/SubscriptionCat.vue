<script setup lang="ts">
import { computed } from 'vue'
import { catAppearance, type CatAvatar } from '../subscriptionCats'

const props = defineProps<{ id?: number; avatar?: CatAvatar | null }>()
const cat = computed(() => catAppearance(props.id ?? 0, props.avatar))
</script>

<template>
  <svg
    class="mark"
    viewBox="0 0 100 100"
    :data-pose="cat.pose"
    :data-tone="cat.tone"
    :style="{ background: cat.gradient }"
    aria-hidden="true"
    focusable="false"
  >
    <use :href="'#sub-' + cat.pose" />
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
