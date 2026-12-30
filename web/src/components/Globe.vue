<script setup lang="ts">
declare const __GLOBE__: string[]
const rows = __GLOBE__
let land = ''
rows.forEach((row, i) =>
  [...row].forEach((bit, j) => {
    if (bit === '1') land += 'M' + (32 + 4 * j) + ' ' + (13 + 4 * i) + 'h.01'
  })
)
const points = [
  [62, 151],
  [144, 84],
  [218, 150],
  [300, 92],
  [354, 185],
  [140, 208],
]
</script>
<template>
  <svg class="globe" viewBox="0 0 415 242" fill="none" aria-hidden="true">
    <defs>
      <radialGradient id="ocean" cx=".35" cy=".28" r=".73">
        <stop stop-color="#549eff" stop-opacity=".25" />
        <stop offset=".65" stop-color="#78c4ff" stop-opacity=".32" />
        <stop offset=".93" stop-color="#8dd4ff" stop-opacity=".53" />
        <stop offset="1" stop-color="#daf8ff" stop-opacity=".87" />
      </radialGradient>
      <linearGradient id="ice" x1=".3" y1="0" x2=".7" y2=".95">
        <stop stop-color="#e3faff" stop-opacity=".94" />
        <stop offset="1" stop-color="#c4ecff" stop-opacity=".3" />
      </linearGradient>
      <linearGradient id="sky">
        <stop stop-color="white" stop-opacity="0" />
        <stop offset=".48" stop-color="#defcff" stop-opacity=".9" />
        <stop offset="1" stop-color="#c1fcff" stop-opacity=".2" />
      </linearGradient>
      <radialGradient id="star">
        <stop stop-color="white" />
        <stop offset="1" stop-color="#fff" stop-opacity="0" />
      </radialGradient>
    </defs>
    <g stroke="#e7f7ff" opacity=".18" stroke-width=".8">
      <circle cx="212" cy="193" r="195" />
      <circle cx="212" cy="193" r="218" stroke-dasharray="3 6" />
      <path d="M-56 180Q172 -41 436 108M-52 154Q172 230 480 33" />
    </g>
    <circle cx="212" cy="193" r="181" fill="url(#ocean)" stroke="#daffff" stroke-opacity=".68" />
    <g stroke="#d0f2ff" stroke-opacity=".25" stroke-width=".8" transform="rotate(-12 212 193)">
      <ellipse cx="212" cy="193" rx="83" ry="181" />
      <ellipse cx="212" cy="193" rx="141" ry="181" />
      <path
        d="M33 163Q210 48 391 163M47 116Q202 -2 377 116M77 72Q177 -5 347 72M32 215Q212 125 392 215M212 12V370"
      />
    </g>
    <path :d="land" stroke-width="2.2" stroke="url(#ice)" stroke-linecap="round" />
    <g stroke-width="1.3" stroke="url(#sky)">
      <path d="M-42 194 Q85 16 218 150Q265 77 354 185" />
      <path d="M62 151Q95 60 144 84Q192 97 218 150Q245 20 300 92Q380 120 399 192" />
      <path d="M140 208Q138 148 218 150Q355 45 444 73" />
      <path d="M144 84Q247 -41 354 185M62 151Q67 203 218 150" opacity=".78" />
    </g>
    <g v-for="([x, y], i) in points" :key="i" :transform="'translate(' + x + ' ' + y + ')'">
      <circle :r="i === 2 ? 24 : 15" fill="url(#star)" opacity=".55" />
      <circle
        :r="i === 2 ? 13 : 8"
        stroke="#fff"
        opacity=".73"
        :fill="i === 2 ? '#50f8da' : '#fff'"
        fill-opacity=".24"
      />
      <circle :r="i === 2 ? 5 : 3" fill="#fff" />
    </g>
  </svg>
</template>
