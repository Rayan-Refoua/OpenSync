<script setup>
import { ref, computed, onMounted, onBeforeUnmount } from 'vue'
import { withBase } from 'vitepress'
import { Play, Pause, Expand } from 'lucide-vue-next'

defineEmits(['expand'])
const cameras = [
  { name: 'A001', offset: 0, crop: 415 },
  { name: 'B001', offset: 4, crop: 4 },
  { name: 'C001', offset: 9, crop: 857 },
]
const panel = ref(null)
const position = ref(0)
const playing = ref(false)
const buffering = ref(false)
const time = computed(() => 14 + position.value)
const beat = computed(() => Math.exp(-12 * (position.value % .5)))
const clock = seconds => '00:00:' + seconds.toFixed(2).padStart(5, '0')
let observer, frame, last, refillUntil

function stop() {
  cancelAnimationFrame(frame)
  buffering.value = false
  playing.value = false
}

function tick(now) {
  const step = Math.min((now - last) / 1000, .1)
  last = now
  if (buffering.value) {
    if (now >= refillUntil) buffering.value = false
  } else {
    const next = position.value + step
    // Illustrate the shared pause when a camera needs more data.
    if (position.value < 4 && next >= 4) {
      position.value = 4
      buffering.value = true
      refillUntil = now + 1400
    } else {
      position.value = next % 8
    }
  }
  frame = requestAnimationFrame(tick)
}

function toggle() {
  if (playing.value) return stop()
  playing.value = true
  last = performance.now()
  frame = requestAnimationFrame(tick)
}

onMounted(() => {
  const reduced = matchMedia('(prefers-reduced-motion: reduce)')
  observer = new IntersectionObserver(([entry]) => {
    if (!entry.isIntersecting) stop()
    else if (!reduced.matches && !playing.value) toggle()
  }, { threshold: .35 })
  observer.observe(panel.value)
})
onBeforeUnmount(() => {
  observer?.disconnect()
  stop()
})
</script>

<template>
  <div ref="panel" class="monitorShot">
    <div class="topline">
      <span>Playback simulation</span>
      <button class="fullTimeline" @click="$emit('expand')"><Expand /> Full timeline</button>
    </div>
    <div v-for="(cam, i) in cameras" :key="cam.name" class="feed">
      <img :src="withBase('/studio/session.webp')" alt="" loading="lazy"
           :style="{
             top: -cam.crop / 396 * 100 + '%',
             transform: 'translateX(' + (Math.sin(position * .65 + i) * 2 - 17.1) + '%) scale(' +
               (1.03 + .02 * Math.sin(position * .85 + i)) + ')',
             transformOrigin: '50% ' + (cam.crop + 198) / 1254 * 100 + '%',
             filter: 'brightness(' + (1 + beat * .17) + ')'
           }" />
      <div class="readout"><b>{{ cam.name }}</b><span>Source {{ clock(time - cam.offset) }}</span></div>
      <div v-if="buffering" class="refill">{{ i === 1 ? 'Buffering camera B' : 'Holding frame' }}</div>
    </div>
    <div class="transport">
      <button class="transportButton" :aria-label="playing ? 'Pause' : 'Play'" @click="toggle">
        <Pause v-if="playing" /><Play v-else />
      </button>
      <div class="ruler">
        <div class="topline">
          <strong>{{ clock(time) }}</strong>
          <span :class="{ waiting: buffering }">{{ buffering ? 'All feeds paused' : playing ? 'Shared clock' : 'Paused' }}</span>
        </div>
        <input v-model.number="position" type="range" min="0" max="8" step=".01"
               aria-label="Shared timeline playhead" @input="buffering = false" />
      </div>
    </div>
  </div>
</template>

<style scoped>
.monitorShot {
  width: 100%;
  max-width: 460px;
  justify-self: center;
  background: #101927;
  border: 1px solid #354659;
  border-radius: 15px;
  padding: 10px;
  box-shadow: 0 22px 65px #0007;
  font: var(--mono);
}
.topline, .readout, .transport, .fullTimeline {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}
.topline { color: #b6c8dd; padding: 4px 3px 10px }
.fullTimeline { color: white; font-size: 11px }
.feed {
  position: relative;
  overflow: hidden;
  aspect-ratio: 2.12;
  margin-bottom: 5px;
  border-radius: 5px;
  background: #0a111a;
}
.feed img { position: absolute; width: 152%; max-width: none }
.readout {
  position: absolute;
  inset: auto 0 0;
  background: linear-gradient(transparent, #030710df);
  padding: 26px 12px 9px;
  font-size: 11px;
}
.refill {
  position: absolute;
  inset: 0;
  display: grid;
  place-items: center;
  background: #05080f77;
  color: #ffe2ae;
}
.transport { padding: 12px 4px 4px; gap: 15px }
.transportButton {
  display: grid;
  place-items: center;
  width: 40px;
  height: 40px;
  border-radius: 10px;
  background: #2265e9;
}
.ruler { flex: 1 }
.ruler .topline { padding: 0; color: #70ede0 }
.ruler strong { color: white; font-size: 14px }
.ruler input { width: 100%; accent-color: #69d7ff; cursor: ew-resize }
.waiting { color: #ffce84 }
@media (max-width: 400px) {
  .topline { font-size: 10px }
}
</style>
