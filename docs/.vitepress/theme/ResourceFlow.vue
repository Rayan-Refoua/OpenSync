<script setup>
import { ref, computed, onMounted, onBeforeUnmount } from 'vue'
import { HardDrive, Cpu, Database, Pause, Play, AudioLines, Layers } from 'lucide-vue-next'

const props = defineProps({ mode: Number })
const count = ref(16)
const paused = ref(false)
const panel = ref(null)
const streams = computed(() => props.mode === 0 ? 1 : 2)
let observer
onMounted(() => {
  observer = new IntersectionObserver(([entry]) => {
    panel.value?.classList.toggle('active', entry.isIntersecting)
  })
  observer.observe(panel.value)
})
onBeforeUnmount(() => observer?.disconnect())
</script>

<template>
  <div ref="panel" class="rack" :class="{ paused }">
    <div class="controls">
      <span class="demo">Illustrative workload</span>
      <label>CPU workers
        <select v-model.number="count">
          <option v-for="n in [8,16,32]" :key="n">{{n}}</option>
        </select>
      </label>
      <button @click="paused=!paused"><Play v-if="paused"/><Pause v-else/>{{paused?'Resume':'Pause'}}</button>
    </div>
    <div class="machine" :key="mode">
      <div class="unit disk">
        <strong><HardDrive/>{{mode===2?'SSD':mode===1?'2 HDDs':'HDD'}}</strong>
        <div class="platter" :class="{solid:mode===2}">
          <i v-for="n in 12" :key="n" :style="{'--i':n}"></i>
        </div>
        <div class="read" v-for="n in streams" :key="n">
          {{mode===1?'Disk 0'+n:'Read 0'+n}}<b></b>
        </div>
      </div>
      <div class="bus" aria-hidden="true"><i v-for="n in streams" :key="n"></i></div>
      <div class="unit memory">
        <strong><Database/>RAM</strong>
        <div class="cells"><i v-for="n in 32" :key="n" :style="{'--i':n}"></i></div>
        <small>Audio blocks</small>
      </div>
      <div class="bus" aria-hidden="true"><i v-for="n in 6" :key="n"></i></div>
      <div class="unit processor">
        <strong><Cpu/>CPU <small>{{count}} workers</small></strong>
        <div class="cores" :class="{dense:count===32}">
          <div v-for="n in count" :key="n" class="core" :style="{'--i':n}">
            {{String(n).padStart(2,'0')}}<span></span>
          </div>
        </div>
        <small>Parallel fingerprinting</small>
      </div>
      <div class="bus" aria-hidden="true"><i v-for="n in 4" :key="n"></i></div>
      <div class="unit results">
        <strong><Layers/>Index</strong>
        <div class="fingerprints"><i v-for="n in 9" :key="n" :style="{'--i':n}"></i></div>
        <small>Landmarks</small>
      </div>
    </div>
    <div class="reuse"><AudioLines/>The same audio read also feeds the timeline waveforms.</div>
  </div>
</template>

<style scoped>
.rack {
  margin-top: 28px;
  font: var(--mono);
  color: #b6c7df;
}
.controls, .controls label, .controls button, .unit strong, .reuse, .read {
  display: flex;
  align-items: center;
  gap: 9px;
}
.controls { justify-content: flex-end; gap: 18px; margin-bottom: 20px; flex-wrap: wrap }
.demo { margin-right: auto; color: #9eb4cf }
.controls select, .controls button {
  padding: 6px 10px;
  border: 1px solid #91bded44;
  border-radius: 7px;
  color: white;
  background: #101c2d;
}
.controls button { min-width: 95px }
.machine {
  display: grid;
  grid-template-columns: 1fr .44fr 1.15fr .55fr 2.5fr .44fr 1fr;
  align-items: center;
  background: radial-gradient(ellipse at 60% 50%, #05c3b421, transparent 70%);
}
.unit {
  --ink: #6ae1ff;
  color: var(--ink);
  padding: 15px;
  border-radius: 14px;
  border: 1px solid color-mix(in srgb, var(--ink) 35%, transparent);
  background: linear-gradient(140deg, #ffffff0f, transparent), #09121fd9;
  box-shadow: inset 0 1px #ffffff18, 0 8px 26px #0004;
}
.unit strong { font-size: 15px; font-weight: 600 }
.unit small { display: block; margin-top: 12px; color: #b3c5df; font-size: 11px }
.processor strong small { margin: 0 0 0 auto }
.memory { --ink: #bd9dff }
.processor { --ink: #5af5d6; box-shadow: 0 0 42px #07f0cf18, inset 0 1px #ffffff1a }
.results { --ink: #ffc274 }
.platter {
  margin: 18px auto;
  width: 76px;
  height: 76px;
  border-radius: 50%;
  border: 1px solid #64defb70;
  position: relative;
  background: radial-gradient(circle,#9ff6ff 0 6%,#102b44 7% 18%,#317596 19% 21%,transparent 22%),
    repeating-radial-gradient(circle,#6edfff33 0 1px,transparent 2px 6px);
}
.platter:not(.solid):before {
  content: '';
  position: absolute;
  inset: 0;
  border-radius: inherit;
  background: conic-gradient(transparent 65%, #64eaff77, transparent);
  animation: spin 1.8s linear infinite;
}
.platter:not(.solid) i { display: none }
.platter.solid { display: grid; grid-template-columns: repeat(4,1fr); gap: 4px; background: none; border: 0 }
.read { font-size: 11px; white-space: nowrap; margin-top: 5px }
.read b { height: 4px; flex: 1; background: #55e5ff; animation: load 1.8s infinite alternate; transform-origin: left }
.cells, .cores { display: grid; gap: 5px; margin-top: 16px; grid-template-columns: repeat(4,1fr) }
.cells { grid-template-columns: repeat(8,1fr); gap: 3px }
.cells i, .solid i {
  height: 20px;
  border-radius: 2px;
  background: var(--ink);
  animation: block 2.6s calc(var(--i) * -.23s) infinite;
}
.solid i { height: auto }
.core {
  display: flex;
  align-items: center;
  gap: 7px;
  padding: 9px 7px;
  font-size: 11px;
  border: 1px solid #56fefb38;
  border-radius: 5px;
  background: #0c3034;
  animation: busy 2.8s calc(var(--i) * -.51s) infinite;
}
.core span {
  flex: 1;
  height: 5px;
  background: #5af5d6;
  transform-origin: left;
  animation: load 1.4s calc(var(--i) * -.33s) infinite alternate;
}
.dense .core { padding: 4px 6px }
.bus { display: grid; gap: 12px }
.bus i {
  height: 2px;
  background: #63cff530;
  overflow: hidden;
}
.bus i:after {
  content: '';
  display: block;
  height: 100%;
  background: linear-gradient(90deg, transparent, #71e9ff 65%, white 70%, transparent 76%);
  animation: send 1.15s linear infinite;
}
.bus i:nth-child(even):after { animation-delay: -.6s }
.bus i:nth-child(3n):after { animation-delay: -.92s }
.fingerprints { display: grid; gap: 5px; margin-top: 16px }
.fingerprints i {
  height: 6px;
  background: repeating-linear-gradient(90deg, #ffc274 0 5px,transparent 5px 8px,#ffbd5b88 8px 17px,transparent 17px 21px);
  animation: write 3s calc(var(--i) * -.33s) infinite;
}
.reuse { margin-top: 24px; color: #a7dcee }
@keyframes spin { to { transform: rotate(360deg) } }
@keyframes load { 0% { transform: scaleX(.56) } 60% { transform: scaleX(.98) } 100% { transform: scaleX(.8) } }
@keyframes busy { 0%,100% { background:#0b222d } 40%,80% { background:#12504b } }
@keyframes block { 0%,100% { opacity:.22 } 25%,70% { opacity:.94 } }
@keyframes send { from { transform:translateX(-90%) } to { transform:translateX(90%) } }
@keyframes write { 0% { opacity:.22; transform: scaleX(.6) } 30%,90% { opacity:1; transform:none } }
.rack:not(.active) *, .rack.paused *, .rack:not(.active) *:after, .rack.paused *:after, .rack:not(.active) *:before, .rack.paused *:before { animation-play-state: paused }
@media (max-width: 900px) {
  .machine { grid-template-columns: 1fr 30px 1fr }
  .processor, .results { grid-column: 1/-1 }
  .processor { padding: 12px }
  .bus:nth-child(4),.bus:nth-child(6) { grid-column: 1/-1; height: 32px; display:flex; justify-content:space-evenly }
  .bus:nth-child(4) i,.bus:nth-child(6) i { width: 2px; height: 100% }
  .bus:nth-child(4) i:after,.bus:nth-child(6) i:after { background:linear-gradient(transparent,#80eeff,transparent); animation-name: down }
  .unit { padding: 10px }
  .fingerprints { grid-template-columns: repeat(3,1fr) }
  .controls { gap: 8px; justify-content: space-between }
  .demo { width:100% }
  .core { padding: 6px 4px; gap: 4px }
}
@keyframes down { from {transform:translateY(-100%)} to {transform:translateY(100%)} }
@media (prefers-reduced-motion: reduce) { .controls button {display:none} }
</style>
