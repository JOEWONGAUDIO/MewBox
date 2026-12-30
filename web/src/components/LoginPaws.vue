<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'

const props = defineProps<{ covered: boolean }>()
const reduced = matchMedia('(prefers-reduced-motion: reduce)')
const lift = ref(Number(props.covered))
let frame = 0

// Both forelegs follow the same reversible movement. Keep the current position
// when the user taps the reveal button again partway through the gesture.
function move() {
  cancelAnimationFrame(frame)
  const target = Number(props.covered)
  if (reduced.matches || target === lift.value) {
    lift.value = target
    return
  }
  const start = performance.now()
  const from = lift.value
  function tick(time: number) {
    const distance = Math.max(0, (time - start) / 450)
    lift.value = distance >= Math.abs(target - from) ? target : from + Math.sign(target - from) * distance
    if (lift.value !== target) frame = requestAnimationFrame(tick)
  }
  frame = requestAnimationFrame(tick)
}
watch(() => props.covered, move)
reduced.addEventListener('change', move)
onBeforeUnmount(() => {
  cancelAnimationFrame(frame)
  reduced.removeEventListener('change', move)
})

// A single closed contour runs from the elbow along the forearm, around
// three toes and back to the elbow. Corresponding points stay attached
// throughout the turn from folded-over toes to upturned paws.
const resting = [
  [216, 589],
  [216, 566, 228, 548, 245, 538],
  [257, 530, 267, 527, 277, 526],
  [288, 524, 299, 524, 309, 526],
  [322, 528, 336, 532, 346, 540],
  [359, 548, 369, 561, 372, 575],
  [378, 594, 374, 612, 363, 626],
  [354, 637, 337, 644, 319, 643],
  [304, 650, 279, 649, 266, 643],
  [249, 645, 235, 639, 226, 628],
  [219, 619, 215, 606, 216, 589],
]
const raised = [
  [200, 568],
  [200, 514, 251, 481, 293, 449],
  [309, 437, 311, 412, 325, 391],
  [334, 376, 346, 368, 360, 368],
  [373, 346, 397, 338, 416, 351],
  [441, 343, 465, 359, 464, 384],
  [482, 399, 479, 422, 465, 443],
  [452, 463, 432, 480, 411, 488],
  [386, 503, 370, 554, 345, 597],
  [323, 635, 282, 647, 242, 631],
  [214, 619, 199, 597, 200, 568],
]
function arm(offset: number) {
  const u = Math.min(1, Math.max(0, (lift.value - offset) / 0.93))
  const t = u * u * (3 - 2 * u)
  const arc = 4 * t * (1 - t)
  // Fade the sideways sweep through the wrist. Matching adjacent Bézier
  // handles keep the foreleg smooth even halfway through a quick reversal.
  const contour = resting.map((segment, i) =>
    segment
      .map((value, j) => {
        const point = i - 1 + (Math.floor(j / 2) + 1) / 3
        const swing = arc * Math.max(0, Math.min(1, point / 2, (9 - point) / 2))
        return value + (raised[i][j] - value) * t - (j % 2 ? 10 : 32) * swing
      })
      .join(' ')
  )
  return {
    shape: 'M' + contour[0] + 'C' + contour.slice(1).join(' ') + 'Z',
    curl: Math.max(0, 1 - t * 3),
    toes: Math.max(0, (t - 0.55) / 0.45),
    tips: 'translate(' + (-(1 - t) * 91 - 32 * arc) + ' ' + ((1 - t) * 177 - 10 * arc) + ')',
    shadow: 296 - 30 * t,
  }
}
const arms = computed(() => [arm(0), arm(0.07)])
</script>

<template>
  <g class="login-paws">
    <defs>
      <radialGradient id="arm-fur" cx=".52" cy=".12" r=".92">
        <stop stop-color="#fff" />
        <stop offset=".55" stop-color="#fffaf9" />
        <stop offset=".79" stop-color="#f3f0f8" />
        <stop offset=".96" stop-color="#d5d4e7" />
        <stop offset="1" stop-color="#c3c3da" />
      </radialGradient>
      <linearGradient id="arm-edge" x1="0" y1="0" x2=".88" y2=".58">
        <stop offset=".20" stop-color="#fff" stop-opacity=".8" />
        <stop offset=".76" stop-color="#fff" stop-opacity="0" />
        <stop offset="1" stop-color="#a6a8c9" stop-opacity=".38" />
      </linearGradient>
      <filter id="arm-shadow" x="-30%" y="-25%" width="160%" height="160%">
        <feGaussianBlur stdDeviation="10" />
      </filter>
    </defs>
    <g v-for="(arm, i) in arms" :key="i" :transform="i ? 'translate(1000 0) scale(-1 1)' : undefined">
      <ellipse :cx="arm.shadow" cy="619" rx="104" ry="53" fill="url(#mew-shade)" opacity=".36" />
      <path :d="arm.shape" transform="translate(7 6)" fill="#51416e" opacity=".2" filter="url(#arm-shadow)" />
      <g :class="['paw', i ? 'right' : 'left']">
        <path class="foreleg" :d="arm.shape" fill="url(#arm-fur)" />
        <path :d="arm.shape" fill="url(#arm-edge)" />
        <g fill="none" stroke-linecap="round">
          <path
            :opacity="arm.curl"
            d="M266 640Q257 619 268 593M319 640Q329 615 320 593"
            stroke="url(#mew-toe)"
            stroke-width="7"
          />
          <path
            :opacity="arm.toes"
            :transform="arm.tips"
            d="M360 369Q351 382 350 399M416 352Q401 361 394 380"
            stroke="#c7bfd3"
            stroke-width="6"
          />
        </g>
      </g>
    </g>
  </g>
</template>
