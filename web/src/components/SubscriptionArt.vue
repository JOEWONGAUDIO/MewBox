<template>
  <!-- One sheet for the dashboard and subscriptions. The portraits share the MewBox face
       and paw geometry, with heavier details for 36–48 px thumbnails. -->
  <svg width="0" height="0" style="position: absolute" aria-hidden="true" focusable="false">
    <defs>
      <radialGradient id="sub-fur" cx=".42" cy=".2" r=".86">
        <stop stop-color="#fff" />
        <stop offset=".58" stop-color="#fffcfb" />
        <stop offset=".85" stop-color="#eeeefb" />
        <stop offset="1" stop-color="#c6c6e6" />
      </radialGradient>
      <linearGradient id="sub-ear" x2=".55" y2="1">
        <stop stop-color="#ff866e" />
        <stop offset="1" stop-color="#ffccb2" />
      </linearGradient>
      <linearGradient id="sub-body" x2=".22" y2="1">
        <stop stop-color="#b3b4de" />
        <stop offset=".65" stop-color="#fff" />
        <stop offset="1" stop-color="#e7e8fb" />
      </linearGradient>
      <linearGradient id="sub-iris" x2=".3" y2="1">
        <stop stop-color="#070f34" />
        <stop offset=".65" stop-color="#19285f" />
        <stop offset="1" stop-color="#4a5eaa" />
      </linearGradient>
      <radialGradient id="sub-blush">
        <stop stop-color="#ff897c" stop-opacity=".85" />
        <stop offset="1" stop-color="#ffab99" stop-opacity="0" />
      </radialGradient>
      <path id="sub-spark" d="M0-8Q1-1 7 0Q1 1 0 8Q-1 1-7 0Q-1-1 0-8" fill="#fff" />
      <g id="sub-ear-shape">
        <path d="M250 411C222 319 236 201 273 173C305 148 407 214 452 266Q476 313 464 384Z" fill="#fffdfd" />
        <path d="M271 369Q250 257 291 214Q309 202 380 294Z" fill="url(#sub-ear)" />
      </g>
      <g id="sub-head">
        <g transform="scale(.14) translate(-500 -415)">
          <use href="#sub-ear-shape" />
          <use href="#sub-ear-shape" transform="translate(1000) scale(-1 1)" />
          <path
            d="M237 450C239 328 353 230 500 230S761 328 763 450C765 572 648 642 500 642S235 572 237 450Z"
            fill="url(#sub-fur)"
          />
        </g>
        <ellipse cx="-23" cy="9" rx="9" ry="5" fill="url(#sub-blush)" />
        <ellipse cx="23" cy="9" rx="9" ry="5" fill="url(#sub-blush)" />
        <path d="M-3.2 4.1C-3 2.4 3 2.4 3.2 4.1Q3 6 0 7Q-3 6-3.2 4.1" fill="#ff796e" />
      </g>
      <g id="sub-eye">
        <ellipse rx="6.35" ry="8.1" fill="url(#sub-iris)" />
        <circle cx="1.9" cy="-3.6" r="2.1" fill="white" />
        <circle cx="-2" cy="4" r="1.05" fill="#9bcafa" />
      </g>
      <g id="sub-eyes">
        <use href="#sub-eye" x="-15" y="1" />
        <use href="#sub-eye" transform="translate(15 1) scale(-1 1)" />
      </g>
      <path
        id="sub-lid"
        d="M-6 2Q0-6 6 2"
        stroke="#2b2249"
        stroke-width="2.8"
        stroke-linecap="round"
        fill="none"
      />
      <path
        id="sub-smile"
        d="M-7 8Q-4 12 0 7Q4 12 7 8"
        fill="none"
        stroke="#552f42"
        stroke-width="2.2"
        stroke-linecap="round"
        stroke-linejoin="round"
      />
      <g id="sub-laugh">
        <path d="M-5 9Q0 8 5 9Q0 21-5 9" fill="#762f47" />
        <ellipse cy="12.7" rx="2.4" ry="1.7" fill="#ff92a1" />
        <use href="#sub-smile" />
      </g>
      <g id="sub-paw">
        <path
          d="M-11 1C-11-11 8-12 11-1C13 8 5 10 1 9C-4 11-12 8-11 1Z"
          fill="url(#sub-fur)"
          stroke="#555580"
          stroke-opacity=".12"
        />
        <path
          d="M-3 8Q-5 5-3 1M3 8Q5 5 3 1"
          stroke="#c8bfd5"
          stroke-width="1.3"
          stroke-linecap="round"
          fill="none"
        />
      </g>
      <g id="sub-wave">
        <path
          d="M-6 35Q-5 21-12 8C-17-1-11-12-5-11Q0-16 6-11C13-12 17 0 11 11Q10 29 17 41Z"
          fill="url(#sub-fur)"
          stroke="#555580"
          stroke-opacity=".14"
        />
        <g fill="#ff948e">
          <circle cx="-7" cy="-2" r="2.6" />
          <circle cy="-5" r="2.8" />
          <circle cx="7" cy="-2" r="2.6" />
          <path d="M-7 8Q-6 2 0 1Q6 2 7 8Q7 12 0 10Q-7 12-7 8" />
        </g>
      </g>
      <path id="sub-chest" d="M13 108Q19 60 50 60Q81 60 87 108Z" fill="url(#sub-body)" />
      <path
        id="sub-heart"
        d="M0 16C-45-12-12-29 0-14C12-29 45-12 0 16"
        fill="#ff557c"
        stroke="#ffb0c9"
        stroke-width="1.5"
      />

      <g id="sub-hello">
        <use href="#sub-spark" x="13" y="21" />
        <use href="#sub-chest" />
        <g transform="translate(56 48) rotate(10)">
          <use href="#sub-head" />
          <use href="#sub-eyes" />
          <use href="#sub-laugh" />
        </g>
        <use href="#sub-wave" transform="translate(19 70) rotate(-20)" />
      </g>
      <g id="sub-nap">
        <path d="M66 6Q55 24 77 25A13 13 0 1 1 66 6" fill="#fff4b3" />
        <use href="#sub-spark" transform="translate(40 22) scale(.7)" />
        <use href="#sub-spark" transform="translate(87 18) scale(.48)" />
        <use href="#sub-chest" />
        <g transform="translate(49 64) rotate(-9) scale(1.07)">
          <use href="#sub-head" />
          <use href="#sub-lid" transform="translate(-15 2) scale(1 -1)" />
          <use href="#sub-lid" transform="translate(15 2) scale(1 -1)" />
          <use href="#sub-smile" />
        </g>
        <use href="#sub-paw" transform="translate(34 87) rotate(9) scale(1.4)" />
        <use href="#sub-paw" transform="translate(66 87) rotate(-8) scale(1.4)" />
      </g>
      <g id="sub-hug">
        <use href="#sub-chest" />
        <g transform="translate(50 44) rotate(-6) scale(.94)">
          <use href="#sub-head" />
          <use href="#sub-lid" x="-15" />
          <use href="#sub-lid" x="15" />
          <use href="#sub-laugh" />
        </g>
        <use href="#sub-heart" transform="translate(50 82) scale(.96)" />
        <use href="#sub-paw" transform="translate(27 81) rotate(-64)" />
        <use href="#sub-paw" transform="translate(73 81) rotate(64)" />
      </g>
      <g id="sub-peek">
        <use href="#sub-spark" x="14" y="22" />
        <use href="#sub-spark" transform="translate(28 13) scale(.52)" />
        <g transform="translate(61 54) rotate(-44) scale(1.09)">
          <use href="#sub-head" />
          <use href="#sub-eyes" />
          <use href="#sub-smile" />
        </g>
        <path d="M32 102L102 34V102Z" fill="#fff" opacity=".35" />
        <use href="#sub-paw" transform="translate(47 88) rotate(120)" />
        <use href="#sub-paw" transform="translate(88 49) rotate(140)" />
      </g>
      <g id="sub-wink">
        <use href="#sub-chest" />
        <g transform="translate(47 51) rotate(-13) scale(1.07)">
          <use href="#sub-head" />
          <use href="#sub-eye" x="-15" y="1" />
          <use href="#sub-lid" x="15" y="2" />
          <use href="#sub-laugh" />
        </g>
        <path
          d="M63 108Q69 95 62 82C53 70 64 60 74 65C85 64 92 78 86 87L81 106Z"
          fill="url(#sub-fur)"
          stroke="#b0a9cd"
          stroke-opacity=".45"
        />
        <path
          d="M62 69L68 74M72 65L76 70"
          fill="none"
          stroke="#d2c8de"
          stroke-width="2"
          stroke-linecap="round"
        />
        <use href="#sub-heart" transform="translate(88 38) rotate(20) scale(.33)" />
      </g>
      <g id="sub-box">
        <use href="#sub-spark" x="13" y="30" />
        <use href="#sub-spark" transform="translate(89 22) scale(.68)" />
        <path d="M8 58L50 44L92 58L50 78Z" fill="#7ba7e8" />
        <g transform="translate(50 37) scale(.8)">
          <use href="#sub-head" />
          <use href="#sub-eyes" />
          <use href="#sub-laugh" />
        </g>
        <path d="M13 62L50 74V100L13 85Z" fill="url(#sub-fur)" />
        <path d="M50 74L87 62V85L50 100Z" fill="#8bb4ff" />
        <path d="M10 57L50 71L36 81L3 67Z" fill="#f6f8ff" stroke="white" />
        <path d="M90 57L50 71L64 81L97 67Z" fill="#bbd7ff" stroke="#e4edff" />
        <use href="#sub-paw" transform="translate(31 61) scale(.82)" />
        <use href="#sub-paw" transform="translate(69 61) scale(.82)" />
      </g>
      <g id="sub-hang">
        <g transform="translate(50 44) rotate(180) scale(1.08)">
          <use href="#sub-head" />
          <use href="#sub-eyes" />
          <use href="#sub-laugh" />
        </g>
        <use href="#sub-paw" transform="translate(24 9) rotate(7)" />
        <use href="#sub-paw" transform="translate(76 9) rotate(-7)" />
        <use href="#sub-spark" transform="translate(49 84) scale(1.13)" />
        <use href="#sub-spark" transform="translate(64 77) scale(.5)" />
      </g>
      <g id="sub-reach">
        <path
          d="M71 6L76 15L87 17L79 25L81 35L71 30L61 35L63 25L55 17L66 15Z"
          fill="#ffe47a"
          stroke="#fff7b9"
          stroke-width="1.7"
          stroke-linejoin="round"
        />
        <use href="#sub-spark" transform="translate(46 12) scale(.6)" />
        <use href="#sub-chest" />
        <g transform="translate(40 64) rotate(-14) scale(1.01)">
          <use href="#sub-head" />
          <use href="#sub-eyes" x="4" y="-5" />
          <ellipse cx="2" cy="11" rx="3.2" ry="4" fill="#7d3d56" />
        </g>
        <use href="#sub-wave" transform="translate(80 58) rotate(19) scale(1.23)" />
      </g>

      <!-- Forelegs stay connected to the shoulders in the peekaboo pose. -->
      <g id="sub-cover">
        <path
          d="M15 91C7 84 9 68 20 50C26 38 32 32 39 35C50 36 51 48 44 57C35 67 39 83 33 91Q24 100 15 91Z"
          fill="url(#sub-fur)"
          stroke="#afb0ce"
          stroke-opacity=".55"
        />
        <path d="M28 40L33 46M39 36L40 43" stroke="#d9cfdf" stroke-width="2" stroke-linecap="round" />
      </g>
      <g id="sub-shy">
        <use href="#sub-spark" x="91" y="23" />
        <use href="#sub-chest" />
        <g transform="translate(50 47) scale(1.09)">
          <use href="#sub-head" />
          <use href="#sub-laugh" />
        </g>
        <use href="#sub-cover" />
        <use href="#sub-cover" transform="translate(100) scale(-1 1)" />
      </g>

      <g id="sub-music">
        <use href="#sub-chest" x="-4" />
        <g transform="rotate(-11 47 52)">
          <path d="M9 56C3-8 90-9 85 56" fill="none" stroke="#2d2c71" stroke-width="7" />
          <path d="M9 53C7-7 86-5 85 53" fill="none" stroke="#8e93fc" stroke-width="3" />
          <g transform="translate(47 52) scale(.95)">
            <use href="#sub-head" />
            <use href="#sub-lid" transform="translate(-15 0) scale(1 -1)" />
            <use href="#sub-lid" transform="translate(15 0) scale(1 -1)" />
            <ellipse cy="12" rx="3.6" ry="4" fill="#7d3d56" />
          </g>
          <g fill="#5147b1" stroke="#352c79" stroke-width="2.5">
            <rect x="5" y="44" width="15" height="29" rx="7" />
            <rect x="74" y="44" width="15" height="29" rx="7" />
          </g>
          <g fill="#ffe386">
            <rect x="4" y="49" width="7" height="18" rx="3" />
            <rect x="83" y="49" width="7" height="18" rx="3" />
          </g>
          <use href="#sub-paw" transform="translate(18 78) rotate(-132) scale(.96)" />
          <use href="#sub-paw" transform="translate(75 78) rotate(132) scale(.96)" />
        </g>
        <path d="M90 17L90 34C91 42 77 43 78 36Q79 31 86 31V12L97 16L97 21Z" fill="#fff" />
      </g>

      <g id="sub-yarn">
        <path
          d="M62 82C92 91 102 58 83 42"
          fill="none"
          stroke="#fffafa"
          stroke-width="12"
          stroke-linecap="round"
        />
        <use href="#sub-chest" />
        <g transform="translate(39 45) rotate(-17) scale(.91)">
          <use href="#sub-head" />
          <use href="#sub-eyes" x="2" y="2" />
          <use href="#sub-smile" />
        </g>
        <path
          d="M68 88C38 74 44 99 11 91"
          fill="none"
          stroke="#ee4578"
          stroke-width="3"
          stroke-linecap="round"
        />
        <circle cx="71" cy="78" r="21" fill="#f15983" stroke="#ac3960" stroke-width="1" />
        <path
          d="M53 68Q70 70 80 95M59 62Q74 64 85 91M83 63Q74 67 70 69M88 68Q81 71 77 76M52 82Q59 81 66 90M52 76Q64 76 73 96"
          stroke="#ffadbe"
          stroke-width="2.6"
          fill="none"
          stroke-linecap="round"
        />
        <use href="#sub-paw" transform="translate(60 61) rotate(-15) scale(.9)" />
        <use href="#sub-paw" transform="translate(26 83) rotate(12)" />
      </g>

      <g id="sub-read">
        <use href="#sub-chest" />
        <g transform="translate(50 42) rotate(5) scale(.93)">
          <use href="#sub-head" />
          <use href="#sub-eyes" y="4" />
          <use href="#sub-smile" />
        </g>
        <path
          d="M11 59Q30 51 50 65Q70 51 89 59L89 87Q69 81 50 94Q31 81 11 87Z"
          fill="#fff6da"
          stroke="#f2bf87"
          stroke-width="1.3"
        />
        <path d="M7 62Q28 56 50 69Q72 56 93 62L89 94Q70 89 50 100Q30 89 11 94Z" fill="#315bb1" />
        <path d="M50 69Q72 56 93 62L89 94Q70 89 50 100Z" fill="#487ede" />
        <path d="M50 69V100" stroke="#203f88" stroke-width="3" />
        <path d="M60 73L78 68M60 80L73 77" stroke="#ffdf74" stroke-width="3" stroke-linecap="round" />
        <use href="#sub-paw" transform="translate(12 78) rotate(-80) scale(.78)" />
        <use href="#sub-paw" transform="translate(88 78) rotate(80) scale(.78)" />
      </g>

      <g id="sub-fish">
        <use href="#sub-chest" />
        <g transform="translate(48 48) rotate(9)">
          <use href="#sub-head" />
          <use href="#sub-eyes" x="-1" y="1" />
          <use href="#sub-smile" />
          <path
            d="M-12 12Q6 6 21 19L34 11Q32 21 33 30L20 23Q-3 36-24 19Z"
            fill="#ffae43"
            stroke="#e76725"
            stroke-width="1.4"
            stroke-linejoin="round"
          />
          <path d="M-6 12Q1 21-8 28M4 15L1 24M11 18L9 24" fill="none" stroke="#fff5c8" stroke-width="3.8" />
          <circle cx="-14" cy="18" r="2.2" fill="#462c49" />
        </g>
        <use href="#sub-paw" transform="translate(30 84) rotate(-38)" />
        <use href="#sub-paw" transform="translate(71 88) rotate(45)" />
        <use href="#sub-spark" x="12" y="18" />
      </g>

      <g id="sub-chef">
        <use href="#sub-chest" />
        <path d="M26 80L51 86L73 74L63 98L51 90L43 100Z" fill="#f05669" />
        <g transform="translate(48 58) rotate(-8) scale(.96)">
          <use href="#sub-head" />
          <use href="#sub-lid" x="-15" />
          <use href="#sub-lid" x="15" />
          <use href="#sub-laugh" />
        </g>
        <g transform="translate(0 2) rotate(-9 43 21)">
          <path
            d="M22 34L21 24C6 21 10 2 27 8C32-2 50-3 55 8C69 1 81 14 68 25L67 34Z"
            fill="url(#sub-fur)"
            stroke="#dad7ea"
            stroke-width="1.2"
          />
          <path
            d="M21 25H68M34 24L32 16M54 24L56 16"
            fill="none"
            stroke="#d0ccdf"
            stroke-width="2.3"
            stroke-linecap="round"
          />
        </g>
        <g transform="rotate(22 84 61)">
          <path d="M84 58L84 98" stroke="#985336" stroke-width="5.5" stroke-linecap="round" />
          <ellipse cx="84" cy="52" rx="8" ry="12" fill="#df9b56" stroke="#9a5036" stroke-width="1.4" />
          <ellipse cx="84" cy="51" rx="4.5" ry="7.5" fill="#bc7042" />
        </g>
        <use href="#sub-paw" transform="translate(73 83) rotate(50) scale(.92)" />
      </g>

      <g id="sub-sunny">
        <use href="#sub-chest" />
        <path d="M38 81Q16 69 0 75L10 82L3 89Q18 84 38 88Z" fill="#cf344c" />
        <path d="M24 74Q48 80 76 68L67 85Q56 94 43 99L28 86Z" fill="#f14a5d" />
        <g transform="translate(51 46) rotate(-12) scale(1.03)">
          <use href="#sub-head" />
          <use href="#sub-smile" />
          <path
            d="M-33-4Q-31 13-16 12Q-4 12-3-4M3-4Q4 12 16 12Q31 13 33-4"
            stroke="#11193f"
            stroke-width="2"
            fill="url(#sub-iris)"
          />
          <path d="M-35-5H35" stroke="#161938" stroke-width="4" stroke-linecap="round" />
          <path
            d="M-21-1L-27 5M-14-1L-22 7M21-1L13 7"
            stroke="#a4c9ff"
            stroke-width="2.5"
            stroke-linecap="round"
          />
        </g>
        <use href="#sub-spark" transform="translate(78 34) scale(.8)" />
      </g>

      <g id="sub-fly">
        <path d="M3 82Q19 51 53 59L72 78Q52 79 26 105L34 84Q19 87 3 82" fill="#ed3d57" />
        <path
          d="M2 89L23 71M19 99L37 81M5 58L21 44"
          stroke="white"
          stroke-width="3"
          opacity=".75"
          stroke-linecap="round"
        />
        <g transform="rotate(32 52 52)">
          <use href="#sub-chest" transform="translate(15 16) scale(.7)" />
          <path d="M31 67Q51 72 69 66L57 88L44 84Z" fill="#ee4358" />
          <g transform="translate(46 44) scale(.84)">
            <use href="#sub-head" />
            <use href="#sub-eyes" y="-2" />
            <use href="#sub-laugh" />
          </g>
          <path d="M66 75Q73 56 72 26L84 25Q99 62 73 88Z" fill="url(#sub-body)" />
          <use href="#sub-paw" transform="translate(78 25) rotate(169) scale(1.18)" />
          <use href="#sub-paw" transform="translate(34 80) rotate(-15) scale(.9)" />
        </g>
        <use href="#sub-spark" x="16" y="23" />
      </g>
    </defs>
  </svg>
</template>
