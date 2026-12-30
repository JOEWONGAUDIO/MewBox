<script setup lang="ts">
import { Globe2 } from 'lucide-vue-next'
import HK from 'flag-icons/flags/4x3/hk.svg'
import CN from 'flag-icons/flags/4x3/cn.svg'
import JP from 'flag-icons/flags/4x3/jp.svg'
import SG from 'flag-icons/flags/4x3/sg.svg'
import US from 'flag-icons/flags/4x3/us.svg'
import TW from 'flag-icons/flags/4x3/tw.svg'
import KR from 'flag-icons/flags/4x3/kr.svg'
import GB from 'flag-icons/flags/4x3/gb.svg'
import DE from 'flag-icons/flags/4x3/de.svg'
defineProps<{ country: string }>()
const icons: Record<string, string> = { CN, HK, JP, SG, US, TW, KR, GB, DE }
</script>
<template>
  <Globe2 v-if="!icons[country]" :size="19" />
  <img v-else :src="icons[country]" alt="" class="flag" />
</template>
<style scoped>
.flag {
  display: block;
  object-fit: cover;
  width: 24px;
  height: 17px;
  border-radius: 4px;
  box-shadow: 0 0 0 1px #0a225617;
  flex-shrink: 0;
}
</style>
