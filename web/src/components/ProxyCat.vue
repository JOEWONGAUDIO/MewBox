<script setup lang="ts">
import { computed } from 'vue'
import LoginPaws from './LoginPaws.vue'

const props = defineProps<{
  progress: number
  peek?: boolean
  look?: number
  covered?: boolean
}>()

// The login cat leans over the top edge of the form. Move only the face,
// ears and paws so the contact points stay anchored as the cat breathes.
const attentive = computed(() => props.look !== undefined && !props.covered)
const gaze = computed(() => (attentive.value ? (props.look ?? 0) : 0))

// The same drawing plays in both directions. Each joint moves through a
// slightly different part of the timeline, with zero velocity at each end.
function ease(t: number, start: number, end: number) {
  const u = Math.max(0, Math.min(1, (t - start) / (end - start)))
  return u * u * (3 - 2 * u)
}
function pulse(t: number, start: number, peak: number, end: number) {
  return ease(t, start, peak) - ease(t, peak, end)
}
const pose = computed(() => {
  const t = props.progress
  const rise = ease(t, 0.15, 0.74)
  const dip = pulse(t, 0, 0.15, 0.32)
  const hop = pulse(t, 0.31, 0.58, 0.94)
  const happy = ease(t, 0.28, 0.78)
  const worry = 1 - ease(t, 0.12, 0.45)
  const blink = pulse(t, 0.02, 0.2, 0.38)
  const ear = 31 * (1 - ease(t, 0.06, 0.49)) - 7 * pulse(t, 0.29, 0.47, 0.71)
  const lift = 39 * (1 - rise) + 13 * dip - 33 * hop
  const tilt = -3 * (1 - rise) + 3 * hop
  const smile = -20 + 52 * happy
  const mouth = 27 * ease(t, 0.48, 0.8) + 9 * hop
  return {
    head: 'translate(0 ' + lift + ') rotate(' + tilt + ' 500 460)',
    ear,
    happy,
    worry,
    gaze: 4 * (1 - rise) - 8 * hop,
    open: (0.75 + 0.25 * happy) * (1 - 0.96 * blink),
    lip: 'M450 0 Q469 ' + smile + ' 500 ' + (-3 - 15 * worry) + ' Q531 ' + smile + ' 550 0',
    mouth: 'M469 8 Q500 2 531 8 Q500 ' + (10 + 2 * mouth) + ' 469 8',
    paw: [pulse(t, 0.21, 0.46, 0.72) * 21, pulse(t, 0.32, 0.56, 0.84) * 24],
    light: ease(t, 0.45, 0.78),
    shine: ease(t, 0.43, 0.73) + 0.45 * pulse(t, 0.6, 0.76, 0.98),
  }
})
</script>

<template>
  <svg
    class="proxy-cat"
    :class="{ peeking: peek, attentive, covered }"
    :viewBox="peek ? '65 94 870 602' : '0 0 1000 1000'"
    aria-hidden="true"
    focusable="false"
    :data-progress="progress"
  >
    <defs>
      <radialGradient id="mew-fur" cx=".40" cy=".18" r=".84">
        <stop stop-color="#fff" />
        <stop offset=".52" stop-color="#fffaf9" />
        <stop offset=".78" stop-color="#f2eff7" />
        <stop offset=".94" stop-color="#d1cfdf" />
        <stop offset="1" stop-color="#adafc6" />
      </radialGradient>
      <linearGradient id="mew-ear" x1=".35" x2=".7" y2=".95">
        <stop stop-color="#fff" />
        <stop offset=".56" stop-color="#fff8f5" />
        <stop offset="1" stop-color="#dadbed" />
      </linearGradient>
      <radialGradient id="mew-pink" cx=".75" cy=".78" r=".85">
        <stop stop-color="#ff9175" />
        <stop offset=".7" stop-color="#ffb294" />
        <stop offset="1" stop-color="#ef9179" />
      </radialGradient>
      <radialGradient id="mew-eye" cx=".52" cy=".42" r=".61">
        <stop stop-color="#071039" />
        <stop offset=".74" stop-color="#121e54" />
        <stop offset="1" stop-color="#364d9e" />
      </radialGradient>
      <radialGradient id="mew-rose">
        <stop stop-color="#ff988f" stop-opacity=".66" />
        <stop offset="1" stop-color="#ffb398" stop-opacity="0" />
      </radialGradient>
      <linearGradient id="mew-nose" x2=".23" y2="1">
        <stop stop-color="#ffb59f" />
        <stop offset=".5" stop-color="#ff8067" />
        <stop offset="1" stop-color="#eb544a" />
      </linearGradient>
      <linearGradient id="mew-inside" x2=".08" y2="1">
        <stop stop-color="#e0efff" />
        <stop offset=".47" stop-color="#89aef4" />
        <stop offset="1" stop-color="#354a9c" />
      </linearGradient>
      <linearGradient id="mew-left" x1=".78" x2=".42" y2="1">
        <stop stop-color="#b9bddc" />
        <stop offset=".56" stop-color="#f2f2ff" />
        <stop offset=".94" stop-color="#dbdff7" />
        <stop offset="1" stop-color="#b6c1e5" />
      </linearGradient>
      <linearGradient id="mew-right" x1=".2" x2=".75" y2="1">
        <stop stop-color="#527de4" />
        <stop offset=".6" stop-color="#9ac1ff" />
        <stop offset="1" stop-color="#719bf9" />
      </linearGradient>
      <linearGradient id="mew-lid" x1=".23" x2=".65" y2=".97">
        <stop stop-color="#fff" />
        <stop offset=".82" stop-color="#edeeff" />
        <stop offset="1" stop-color="#d3d9ef" />
      </linearGradient>
      <linearGradient id="mew-lid-blue" x1=".48" x2=".73" y2="1">
        <stop stop-color="#d1e5ff" />
        <stop offset=".63" stop-color="#b2ceff" />
        <stop offset="1" stop-color="#7eafff" />
      </linearGradient>
      <radialGradient id="mew-paw" cx=".4" cy=".26" r=".76">
        <stop stop-color="white" />
        <stop offset=".64" stop-color="#faf4f5" />
        <stop offset="1" stop-color="#c9c9de" />
      </radialGradient>
      <radialGradient id="mew-shade">
        <stop stop-color="#080b50" stop-opacity=".52" />
        <stop offset="1" stop-color="#0c105b" stop-opacity="0" />
      </radialGradient>
      <linearGradient id="mew-toe" x2="0" y2="1">
        <stop stop-color="#cfbdc3" stop-opacity="0" />
        <stop offset="1" stop-color="#b5adc6" />
      </linearGradient>
      <g id="mew-ear-shape">
        <path
          d="M250 411C222 319 236 201 273 173C305 148 407 214 452 266Q476 313 464 384Z"
          fill="url(#mew-ear)"
        />
        <path d="M271 369Q250 257 291 214Q309 202 380 294Z" fill="url(#mew-pink)" />
      </g>
      <g id="mew-foot">
        <path d="M-73 1C-71 -72 53 -84 72 -8C86 51 31 62 6 56C-28 65 -79 48 -73 1Z" fill="url(#mew-paw)" />
        <path
          d="M-22 53Q-31 29 -21 1M20 55Q32 33 23 0"
          fill="none"
          stroke="url(#mew-toe)"
          stroke-width="7"
          stroke-linecap="round"
        />
      </g>
      <path id="mew-spark" d="M0 -45 Q5 -6 38 0 Q5 6 0 45 Q-5 6 -38 0 Q-5 -6 0 -45" fill="white" />
    </defs>

    <template v-if="!peek">
      <ellipse cx="505" cy="872" rx="362" ry="102" fill="url(#mew-shade)" />
      <g :opacity="pose.light">
        <use href="#mew-spark" :transform="'translate(130 330) scale(' + pose.shine + ')'" />
        <use href="#mew-spark" :transform="'translate(824 223) scale(' + pose.shine * 0.8 + ')'" />
        <use href="#mew-spark" :transform="'translate(910 317) scale(' + pose.shine * 0.48 + ')'" />
      </g>
      <!-- Tuck the rear rim under both flaps before it reaches the side walls. -->
      <path
        d="M130 485Q134 472 159 461L476 337Q500 328 524 337L841 461Q866 472 870 485L760 677H240Z"
        fill="url(#mew-inside)"
        stroke="#e7f3ff"
        stroke-width="9"
      />
      <ellipse cx="500" cy="544" rx="346" ry="122" fill="url(#mew-shade)" />
    </template>
    <g v-else>
      <ellipse cx="500" cy="601" rx="289" ry="69" fill="url(#mew-shade)" opacity=".30" />
      <use class="gleam left" href="#mew-spark" transform="translate(153 357) scale(.72)" />
      <use class="gleam" href="#mew-spark" transform="translate(811 247) scale(.54)" />
      <use class="gleam" href="#mew-spark" transform="translate(860 344) scale(.34)" opacity=".85" />
    </g>
    <g :class="{ breath: peek }">
      <g
        :class="{ lean: peek }"
        :style="
          peek
            ? {
                transform:
                  'translate(' +
                  gaze * 10 +
                  'px, ' +
                  (attentive ? 12 : 0) +
                  'px) rotate(' +
                  gaze * 4 +
                  'deg)',
              }
            : undefined
        "
      >
        <g :transform="pose.head">
          <g
            v-for="side in [1, -1]"
            :key="side"
            :transform="side === 1 ? undefined : 'translate(1000) scale(-1 1)'"
          >
            <use
              href="#mew-ear-shape"
              :class="{ twitch: peek && side === -1 }"
              :transform="'rotate(' + -pose.ear + ' 346 356)'"
            />
          </g>
          <path
            d="M237 450C239 328 353 230 500 230S761 328 763 450C765 572 648 642 500 642S235 572 237 450Z"
            fill="url(#mew-fur)"
          />
          <g :transform="'translate(0 ' + pose.gaze + ')'" :class="{ face: peek }">
            <g
              v-for="side in [1, -1]"
              :key="side"
              :transform="side === 1 ? undefined : 'translate(1000) scale(-1 1)'"
            >
              <ellipse cx="335" cy="467" rx="59" ry="31" fill="url(#mew-rose)" :opacity="pose.happy" />
              <path
                d="M335 362Q374 367 406 329"
                stroke="#74697c"
                stroke-width="12"
                stroke-linecap="round"
                fill="none"
                :opacity="pose.worry"
              />
              <g
                :transform="'translate(389 420) rotate(' + -14 * pose.worry + ') scale(1 ' + pose.open + ')'"
              >
                <g
                  :class="{ glance: peek }"
                  :style="
                    peek
                      ? {
                          transform:
                            'translate(' + (6 + side * gaze * 17) + 'px, ' + (attentive ? 16 : 8) + 'px)',
                        }
                      : undefined
                  "
                >
                  <path
                    v-if="peek"
                    class="closed-lid"
                    d="M-36 9 Q0 -22 36 9"
                    fill="none"
                    stroke="#432f4a"
                    stroke-width="10"
                    stroke-linecap="round"
                  />
                  <g class="blink">
                    <ellipse rx="41" ry="53" cy="2" fill="url(#mew-eye)" />
                    <ellipse cx="12" cy="-25" rx="12.5" ry="13" fill="#fff" />
                    <circle cx="-15" cy="24" r="5" fill="#accaff" :opacity="0.5 + 0.42 * pose.happy" />
                  </g>
                </g>
              </g>
            </g>
            <g :transform="'translate(500 ' + (470 + 23 * pose.worry) + ')'">
              <path :d="pose.mouth" transform="translate(-500)" :opacity="pose.happy" fill="#803f49" />
              <ellipse cy="26" rx="13" :ry="8 * pose.happy" fill="#ff96a4" :opacity="pose.happy" />
              <path
                :d="pose.lip"
                transform="translate(-500)"
                fill="none"
                stroke="#542f38"
                stroke-width="11"
                stroke-linecap="round"
                stroke-linejoin="round"
              />
              <path
                d="M-20 -31C-18 -42 18 -42 20 -31C23 -23 7 -9 0 -9S-23 -23 -20 -31Z"
                :transform="'translate(0 ' + -23 * pose.worry + ')'"
                fill="url(#mew-nose)"
              />
            </g>
          </g>
        </g>
      </g>
    </g>
    <template v-if="!peek">
      <!-- Front faces occlude the body. The paws stay above the flaps. -->
      <path d="M187 553L500 610V908Q481 907 461 898L222 791Q187 777 187 742Z" fill="url(#mew-left)" />
      <path d="M499 610L813 553V742Q813 777 778 791L539 898Q519 907 499 908Z" fill="url(#mew-right)" />
      <path
        d="M187 587L500 611L813 587V634L657 711Q645 717 630 709L500 636L370 709Q355 717 343 711L187 634Z"
        fill="#233587"
        opacity=".13"
      />
      <path
        d="M132 479L501 613L384 685Q369 699 349 690L95 573Q67 561 86 538Z"
        fill="url(#mew-lid)"
        stroke="#fafaff"
        stroke-width="5"
        stroke-linejoin="round"
      />
      <path
        d="M868 479L499 613L616 685Q631 699 651 690L905 573Q933 561 914 538Z"
        fill="url(#mew-lid-blue)"
        stroke="#b4d7ff"
        stroke-width="5"
        stroke-linejoin="round"
      />
      <path d="M133 479L500 613L867 479" stroke="#fff" stroke-opacity=".77" stroke-width="6" fill="none" />
      <g v-for="(x, i) in [349, 651]" :key="x">
        <ellipse
          :cx="x"
          cy="588"
          rx="102"
          ry="57"
          fill="url(#mew-shade)"
          :opacity="0.73 - pose.paw[i] / 65"
        />
        <use
          href="#mew-foot"
          :transform="'translate(' + x + ' ' + (552 - pose.paw[i]) + ') rotate(' + (i ? -6 : 6) + ')'"
        />
      </g>
    </template>
    <LoginPaws v-else :covered="!!covered" />
  </svg>
</template>

<style scoped>
.blink {
  transform-box: fill-box;
  transform-origin: center;
  animation: blink 7s ease-in-out infinite;
}
@keyframes blink {
  0%,
  74%,
  77%,
  100% {
    transform: scaleY(1);
  }
  75.5% {
    transform: scaleY(0.055);
  }
}

.peeking {
  overflow: visible;
}
.breath {
  transform-origin: 500px 580px;
  animation: breathe 4.6s ease-in-out infinite;
}
@keyframes breathe {
  0%,
  100% {
    transform: translateY(0) rotate(-1deg);
  }
  50% {
    transform: translateY(-10px) rotate(1.2deg);
  }
}
.lean {
  transform-origin: 500px 550px;
  transition: transform 0.42s cubic-bezier(0.2, 0.75, 0.32, 1);
}
.twitch {
  transform-origin: 343px 357px;
  animation: twitch 8.5s ease-in-out infinite;
}
@keyframes twitch {
  0%,
  25%,
  33%,
  100% {
    transform: rotate(0);
  }
  27%,
  31% {
    transform: rotate(7deg);
  }
  29% {
    transform: rotate(-3deg);
  }
}
.gleam {
  animation: shimmer 3.1s ease-in-out infinite alternate;
}
.gleam.left {
  animation-delay: -2s;
}
@keyframes shimmer {
  from {
    opacity: 0.45;
  }
  to {
    opacity: 1;
  }
}
.face {
  transition: transform 0.35s ease;
  transform: translateY(10px);
}
.attentive .face {
  transform: translateY(18px);
}
.glance {
  transition: transform 0.26s ease-out;
}
.peeking .blink {
  animation-duration: 4.7s;
  animation-delay: -1.3s;
}
.glance .blink,
.closed-lid {
  transition: opacity 0.11s ease 0.12s;
}
.closed-lid,
.covered .glance .blink {
  opacity: 0;
}
.covered .closed-lid {
  opacity: 1;
}
.covered .glance .blink,
.covered .closed-lid {
  transition-delay: 0.035s;
}
</style>
