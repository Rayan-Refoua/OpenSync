<script setup>
import { onMounted, onBeforeUnmount, ref } from 'vue'
import { Pause, Play } from 'lucide-vue-next'

const grid = ref(null)
const paused = ref(false)
const mounted = ref(false)
const landmarks = [
  [37, 54],
  [93, 94],
  [142, 34],
  [205, 74],
  [268, 44],
]
const windows = [32, 136, 250]
const nodes = [
  [31, 79],
  [107, 27],
  [140, 116],
  [208, 60],
  [278, 27],
  [269, 113],
]
const links = [
  [0, 1],
  [0, 2],
  [0, 3],
  [1, 2],
  [1, 3],
  [2, 3],
  [3, 4],
  [3, 5],
  [2, 5],
]
const route = [1, 3, 4]

// Both recordings contain the same transients, with different levels and noise.
function waveform(row) {
  return Array.from({ length: 106 }, (_, i) => {
    const x = 2 + i * 3
    const attack = windows.reduce((sum, start) => sum + Math.exp(-Math.abs(x - start - 18) / 9), 0)
    const envelope = 4 + 8 * Math.sin(x * 0.068) ** 2 + 19 * attack
    const height = envelope * (0.53 + 0.46 * Math.abs(Math.sin(i * 12.23 + row)))
    return 'M' + x + ' ' + (row - height) + 'v' + 2 * height
  }).join('')
}

const reference = waveform(40)
const candidate = waveform(104)
let observer
onMounted(() => {
  mounted.value = true
  observer = new IntersectionObserver(
    (entries) => {
      for (const entry of entries) {
        entry.target.classList.toggle('visible', entry.isIntersecting)
      }
    },
    { threshold: 0.12 },
  )
  for (const diagram of grid.value.querySelectorAll('article svg')) observer.observe(diagram)
})
onBeforeUnmount(() => observer?.disconnect())
</script>

<template>
  <div ref="grid" class="engineGrid" :class="{ paused, mounted }">
    <article>
      <svg
        viewBox="0 0 320 144"
        class="spec"
        role="img"
        aria-label="A scan across the frequency bands finds peaks and links them into an acoustic fingerprint"
      >
        <defs>
          <linearGradient id="scan">
            <stop stop-color="#4ddcff" stop-opacity="0" />
            <stop offset="1" stop-color="#4ddcff" stop-opacity=".42" />
          </linearGradient>
          <clipPath id="spectrum"><rect x="0" y="6" width="320" height="132" rx="3" /></clipPath>
        </defs>
        <g clip-path="url(#spectrum)">
          <g class="bands">
            <g v-for="i in 8" :key="i" :transform="'translate(' + (i - 1) * 40 + ' 0)'">
              <g v-for="j in 6" :key="j" :transform="'translate(0 ' + (6 + (j - 1) * 22) + ')'">
                <rect width="38" height="20" rx="1" opacity=".12" />
                <rect
                  y="3"
                  height="4"
                  :x="(j * i * 3) % 11"
                  :width="12 + ((j * i * 7) % 16)"
                  :opacity="0.26 + 0.27 * Math.sin(i * j) ** 2"
                />
                <rect x="12" y="12" height="4" :width="7 + ((j * i * 5) % 17)" opacity=".48" />
              </g>
            </g>
          </g>
          <g class="scanner">
            <rect x="-52" y="6" width="52" height="132" fill="url(#scan)" />
            <path d="M0 6V138" stroke="#90edff" stroke-width="1.5" />
          </g>
        </g>
        <path
          v-for="([x, y], i) in landmarks.slice(1)"
          :key="x"
          class="landmarkLink"
          :style="{ '--delay': landmarks[i][0] / 100 + 's' }"
          :d="'M' + landmarks[i].join(' ') + 'L' + x + ' ' + y"
          fill="none"
          stroke="#adfaff"
          stroke-width="1.6"
          pathLength="1"
        />
        <g v-for="([x, y], i) in landmarks" :key="i" :transform="'translate(' + x + ' ' + y + ')'">
          <g class="landmark" :style="{ '--delay': x / 100 + 's' }">
            <circle class="halo" r="13" fill="#42ddff" />
            <circle r="4.3" fill="white" />
          </g>
        </g>
      </svg>
      <h3>Acoustic fingerprints</h3>
      <p>
        Landmarks in the audio point to likely offsets. A second search across frequency bands and time
        windows helps recover short or distant recordings.
      </p>
    </article>
    <article>
      <svg
        viewBox="0 0 320 144"
        class="signals"
        role="img"
        aria-label="The lower waveform slides into alignment. Three reserved windows light up in sequence to compare the same attacks."
      >
        <defs>
          <clipPath id="audioRange"><rect width="320" height="144" /></clipPath>
        </defs>
        <g clip-path="url(#audioRange)">
          <path :d="reference" stroke="currentColor" stroke-width="2" />
          <path class="candidate" :d="candidate" stroke="#8eb8ff" stroke-width="2" opacity=".74" />
          <g v-for="(x, i) in windows" :key="x" :transform="'translate(' + x + ' 0)'">
            <g class="window" :style="{ '--delay': i * 0.86 + 's' }">
              <rect y="6" width="38" height="132" rx="4" fill="#699eff" fill-opacity=".12" stroke="#7ab3ff" />
              <path class="checkLine" d="M18 10V134" stroke="#e1faff" stroke-dasharray="3 3" />
              <circle class="checkLine" cx="18" cy="40" r="3" fill="#e1faff" />
              <circle class="checkLine" cx="18" cy="104" r="3" fill="#e1faff" />
            </g>
          </g>
        </g>
      </svg>
      <h3>Independent checks</h3>
      <p>
        Reserved audio windows test the proposed timing. A competing offset that also fits a repeated chorus
        can stay open for human review.
      </p>
    </article>
    <article>
      <svg
        viewBox="0 0 320 144"
        class="graph"
        role="img"
        aria-label="Camera A connects to camera B through a continuous recorder. A dashed amber edge marks a timing conflict for review."
      >
        <path
          v-for="([a, b], i) in links"
          :key="i"
          class="edge"
          :style="{ '--delay': i * 0.14 + 's' }"
          :d="'M' + nodes[a].join(' ') + 'L' + nodes[b].join(' ')"
          pathLength="1"
          stroke="currentColor"
          stroke-width="1.6"
          fill="none"
        />
        <path
          class="conflict"
          d="M269 113L278 27"
          stroke="#ffbb74"
          stroke-width="1.8"
          stroke-dasharray="4 5"
        />
        <path
          v-for="(n, i) in route.slice(1)"
          :key="n"
          class="bridge"
          :style="{ '--delay': i * 0.78 + 's' }"
          :d="'M' + nodes[route[i]].join(' ') + 'L' + nodes[n].join(' ')"
          pathLength="1"
          stroke="#c8fff7"
          stroke-width="3"
          fill="none"
        />
        <g v-for="([x, y], i) in nodes" :key="i" :transform="'translate(' + x + ' ' + y + ')'">
          <circle r="15" fill="#14273b" stroke="currentColor" />
          <circle
            v-if="route.includes(i)"
            class="nodePulse"
            :style="{ '--delay': route.indexOf(i) * 0.78 + 's' }"
            r="19"
            fill="none"
            stroke="#71fff1"
            stroke-width="2"
          />
          <circle r="5" fill="#e1efff" />
        </g>
        <g class="labels">
          <text x="107" y="7">CAM A</text>
          <text x="208" y="91">REC</text>
          <text x="278" y="7">CAM B</text>
        </g>
      </svg>
      <h3>Timing across tracks</h3>
      <p>
        A continuous recorder can connect cameras that never overlap. The engine checks timing paths for
        conflicts and models how device clocks drift.
      </p>
    </article>
    <button v-if="mounted" class="motionToggle" type="button" @click="paused = !paused">
      <Play v-if="paused" /><Pause v-else />{{ paused ? 'Resume diagrams' : 'Pause diagrams' }}
    </button>
  </div>
</template>

<style scoped>
.engineGrid {
  position: relative;
  row-gap: 0;
}
.engineGrid .motionToggle {
  position: absolute;
  right: 0;
  bottom: -55px;
  padding: 8px 0 8px 12px;
  display: inline-flex;
  align-items: center;
  gap: 7px;
  color: #b7c8de;
  font-size: 13px;
}
.motionToggle:hover {
  color: white;
}
.engineGrid .motionToggle svg {
  width: 15px;
  height: 15px;
  margin: 0;
}
.labels {
  text-anchor: middle;
  fill: #b9ddd9;
  font:
    500 10px 'IBM Plex Mono',
    monospace;
  letter-spacing: 0.6px;
}
.halo,
.nodePulse,
.bridge,
.checkLine,
.scanner {
  opacity: 0;
}
.window,
.landmark,
.nodePulse {
  transform-box: fill-box;
  transform-origin: center;
}
@media (prefers-reduced-motion: no-preference) {
  .engineGrid.mounted article svg {
    animation: arrive 700ms cubic-bezier(0.15, 0.83, 0.25, 1) both;
  }
  .mounted .bands {
    animation: revealBands 850ms ease-out both;
  }
  .mounted .scanner {
    animation: scan 8s linear infinite;
  }
  .mounted .landmark {
    animation: detect 8s var(--delay) ease-in-out infinite both;
  }
  .mounted .halo {
    animation: flash 8s var(--delay) ease-out infinite;
  }
  .landmarkLink {
    stroke-dasharray: 1;
    animation: trace 8s var(--delay) linear infinite both;
  }
  .mounted .candidate {
    animation: align 8s cubic-bezier(0.4, 0, 0.2, 1) infinite;
  }
  .mounted .window {
    animation: check 8s calc(1.7s + var(--delay)) ease-in-out infinite both;
  }
  .mounted .checkLine {
    animation: inspect 8s calc(1.7s + var(--delay)) ease-in-out infinite;
  }
  .edge {
    stroke-dasharray: 1;
    animation: connect 650ms var(--delay) ease-out both;
  }
  .bridge {
    stroke-dasharray: 1;
    animation: follow 8s calc(1.7s + var(--delay)) ease-in-out infinite;
  }
  .mounted .nodePulse {
    animation: flash 8s calc(1.6s + var(--delay)) ease-out infinite;
  }
  .mounted .conflict {
    animation: flag 8s ease-in-out infinite;
  }
  .engineGrid svg:not(.visible),
  .engineGrid svg:not(.visible) *,
  .engineGrid.paused svg,
  .engineGrid.paused svg * {
    animation-play-state: paused;
  }
}
@keyframes arrive {
  from {
    opacity: 0;
    transform: translateY(14px) scale(0.96);
  }
  to {
    opacity: 1;
    transform: none;
  }
}
@keyframes revealBands {
  from {
    opacity: 0.18;
    transform: translateX(-8px);
  }
  to {
    opacity: 1;
    transform: none;
  }
}
@keyframes scan {
  0% {
    opacity: 0;
    transform: translateX(0);
  }
  2% {
    opacity: 1;
  }
  40% {
    opacity: 1;
    transform: translateX(320px);
  }
  47%,
  100% {
    opacity: 0;
    transform: translateX(380px);
  }
}
@keyframes detect {
  0% {
    opacity: 0.16;
    transform: scale(0.6);
  }
  4% {
    opacity: 1;
    transform: scale(1.4);
  }
  8%,
  84% {
    opacity: 1;
    transform: scale(1);
  }
  98%,
  100% {
    opacity: 0.16;
    transform: scale(0.6);
  }
}
@keyframes flash {
  0% {
    opacity: 0;
    transform: scale(0.6);
  }
  3% {
    opacity: 0.7;
  }
  13%,
  100% {
    opacity: 0;
    transform: scale(1.45);
  }
}
@keyframes trace {
  0% {
    stroke-dashoffset: 1;
    opacity: 0;
  }
  1% {
    opacity: 1;
  }
  8%,
  84% {
    stroke-dashoffset: 0;
    opacity: 1;
  }
  98%,
  100% {
    stroke-dashoffset: 0;
    opacity: 0;
  }
}
@keyframes align {
  0%,
  6%,
  100% {
    transform: translateX(22px);
  }
  20%,
  87% {
    transform: translateX(0);
  }
}
@keyframes check {
  0% {
    opacity: 0.28;
  }
  5%,
  12% {
    opacity: 1;
    transform: scaleX(1.14);
  }
  19%,
  79% {
    opacity: 0.82;
    transform: scaleX(1);
  }
  88%,
  100% {
    opacity: 0.28;
  }
}
@keyframes inspect {
  0%,
  16%,
  100% {
    opacity: 0;
  }
  5%,
  10% {
    opacity: 1;
  }
}
@keyframes connect {
  from {
    stroke-dashoffset: 1;
    opacity: 0;
  }
  to {
    stroke-dashoffset: 0;
    opacity: 0.8;
  }
}
@keyframes follow {
  0% {
    stroke-dashoffset: 1;
    opacity: 0;
  }
  1% {
    opacity: 1;
  }
  10%,
  48% {
    stroke-dashoffset: 0;
    opacity: 1;
  }
  68%,
  100% {
    stroke-dashoffset: 0;
    opacity: 0;
  }
}
@keyframes flag {
  0%,
  48%,
  100% {
    opacity: 0.5;
  }
  59%,
  74% {
    opacity: 1;
    stroke-width: 3px;
  }
  85% {
    opacity: 0.8;
  }
}
@media (prefers-reduced-motion: reduce) {
  .motionToggle {
    display: none !important;
  }
}
</style>
