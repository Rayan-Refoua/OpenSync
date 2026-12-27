<script setup>
import { ref, computed } from 'vue'
import { Timer } from 'lucide-vue-next'

// A clock running 40 ppm slow falls 144 ms behind over one hour.
// The horizontal scale is one second across a 600-unit viewport.
const minutes = ref(45)
const corrected = ref(false)
const delay = computed(() => Math.round(minutes.value * 60 * 0.04))
const offset = computed(() => (corrected.value ? 0 : delay.value * 0.6))
const wave = Array.from({ length: 260 }, (_, i) => {
  const x = 3 * i - 120
  const gain =
    Math.exp(-Math.abs(x - 300) / 30) +
    0.36 * Math.exp(-Math.abs(x - 120) / 18) +
    0.18 * Math.exp(-Math.abs(x - 471) / 19)
  const height = 1 + (4 + gain * 43) * (0.35 + Math.abs(Math.cos(i * i * 1.76)) * 0.68)
  return 'M' + x + ' ' + -height + 'v' + 2 * height
}).join('')
</script>
<template>
  <section id="clock-drift" class="wrap drift enter">
    <div>
      <div class="eyebrow"><Timer /> Clock drift</div>
      <h2>In sync at the start.<br />What about the encore?</h2>
      <p>
        Two devices can agree on the first beat and drift apart by the last. Move through this example of a 40
        ppm clock difference. At one hour, the recorder is 144 ms late.
      </p>
      <p>
        OpenSync measures timing at multiple points. Set separate tolerances for early and late audio, then
        export a corrected WAV for eligible recorder tracks.
      </p>
    </div>
    <div class="driftDemo glass">
      <div class="switcher" role="group" aria-label="Illustrative drift correction">
        <button :aria-pressed="!corrected" @click="corrected = false">Original</button>
        <button :aria-pressed="corrected" @click="corrected = true">Corrected</button>
      </div>
      <svg
        viewBox="0 0 600 260"
        role="img"
        aria-label="One second of camera and recorder waveforms, with the recorder peak moving later as time passes"
      >
        <defs>
          <pattern id="timegrid" width="60" height="130" patternUnits="userSpaceOnUse">
            <path d="M0 0v130" stroke="#719ebc" opacity=".38" />
          </pattern>
        </defs>
        <rect width="600" height="260" fill="url(#timegrid)" />
        <path :d="wave" transform="translate(0 75)" stroke="#57cfff" stroke-width="2.3" />
        <path d="M300 4v248" stroke="#93e0ff" stroke-width="2" stroke-dasharray="4 4" />
        <g :style="{ transform: 'translateX(' + offset + 'px)' }">
          <path :d="wave" transform="translate(0 203)" stroke="#b09bff" stroke-width="2.3" />
          <path d="M300 140v112" stroke="#b09bff" stroke-width="2" />
        </g>
        <text x="6" y="23">CAMERA</text>
        <text x="6" y="155">RECORDER</text>
      </svg>
      <label for="elapsed"
        >Elapsed {{ minutes }} min
        <output>{{ corrected || !delay ? 'Aligned' : delay + ' ms late' }}</output></label
      >
      <input
        id="elapsed"
        type="range"
        min="0"
        max="60"
        v-model.number="minutes"
        :aria-valuetext="minutes + ' minutes'"
      />
    </div>
  </section>
</template>
<style scoped>
.drift {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 6%;
  padding-block: 7vw;
  align-items: center;
  border-top: 1px solid var(--line);
}
.drift h2 {
  font-size: clamp(34px, 3.55vw, 54px);
}
.drift p {
  margin-top: 22px;
}
.driftDemo {
  padding: 5%;
  border-radius: 18px;
  background: radial-gradient(ellipse at 30% 0%, #153253, #0b111c);
}
.driftDemo .switcher {
  padding: 0;
}
.driftDemo svg {
  margin: 28px 0;
  width: 100%;
  font:
    500 17px 'IBM Plex Mono',
    monospace;
  fill: #b5c9dd;
  overflow: hidden;
}
.driftDemo g {
  transition: transform 0.23s ease-out;
}
.driftDemo label {
  display: flex;
  justify-content: space-between;
  font: var(--mono);
}
.driftDemo output {
  color: #cdb9ff;
}
.driftDemo input {
  accent-color: #5adbff;
  width: 100%;
  margin-top: 14px;
  cursor: ew-resize;
}
@media (max-width: 760px) {
  .drift {
    display: block;
    padding-block: 60px;
  }
  .driftDemo {
    margin-top: 32px;
  }
}
</style>
