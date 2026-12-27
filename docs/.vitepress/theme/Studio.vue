<script setup>
import { ref, computed, onMounted, onBeforeUnmount } from 'vue'
import { withBase } from 'vitepress'
import {
  ArrowDown,
  ArrowDownToLine,
  ArrowUpRight,
  ArrowUp,
  AudioLines,
  Expand,
  FileOutput,
  Github,
  Layers,
  ListChecks,
  Menu,
  MonitorPlay,
  RotateCcw,
  SlidersHorizontal,
  X,
} from 'lucide-vue-next'
import Drift from './Drift.vue'
import Engine from './Engine.vue'
import Delivery from './Delivery.vue'
import '@fontsource/ibm-plex-mono/latin-500.css'
import './studio.css'

const repo = 'https://github.com/Rayan-Refoua/OpenSync'
const preview = repo + '/releases/download/v0.2.1-preview.2/OpenSync-0.2.1-preview.2-windows-x64.zip'
const media = (name) => withBase('/studio/' + name)
const guide = (name) => withBase('/guide/' + name + '.html')
const navigation = [
  ['Workstation', 'tour'],
  ['Playback', 'playback'],
  ['Engine', 'engine'],
  ['Performance', 'performance'],
  ['Compare', 'compare'],
]
const menu = ref(false)
const current = ref(0)
const tour = [
  {
    title: 'Timeline',
    icon: Layers,
    image: 'timeline',
    alt: 'Three concert camera angles and a separate field recording aligned on the OpenSync waveform timeline',
    text: 'Follow live placements on the waveform timeline. Pin a camera, audition two tracks at once or configure up to 16 video feeds for multicam review.',
  },
  {
    title: 'Guided setup',
    icon: SlidersHorizontal,
    image: 'synchronization-setup',
    alt: 'Guided synchronization controls for chronological events and repeated takes',
    text: 'Choose a continuous event or separate takes. Review the proposed tracks, split or merge sources, and set how cautiously OpenSync should match.',
  },
  {
    title: 'Match Review',
    icon: ListChecks,
    image: 'match-review',
    alt: 'Match Review comparing two camera feeds, their waveforms and the reason for manual review',
    text: 'Search a pair by filename. Loop a sound, switch between A and B, and compare the same moment against competing placements. Save your decisions as one revision.',
  },
  {
    title: 'Export',
    icon: FileOutput,
    image: 'export-options',
    alt: 'Premiere XML settings for track order, unmatched recordings and drift correction',
    text: 'Control track order and the destination of unmatched clips. Keep the precise timing in your OpenSync project and export a separate timeline for your editor.',
  },
]
const shot = computed(() => tour[current.value])
const lightbox = ref(null)
const enlarged = ref(tour[0])
function expand(item) {
  enlarged.value = item
  lightbox.value.showModal()
}
const canvas = ref(null)
const stage = ref(null)
const ready = ref(false)
const running = ref(false)
let renderer, observer
onMounted(async () => {
  const reduced = matchMedia('(prefers-reduced-motion: reduce)').matches
  if (!reduced) {
    observer = new IntersectionObserver((entries) => {
      for (const entry of entries) {
        if (!entry.isIntersecting) continue
        entry.target.animate(
          [
            { transform: 'translateY(22px)', opacity: 0.45 },
            { transform: 'none', opacity: 1 },
          ],
          { duration: 570, easing: 'cubic-bezier(.16,1,.3,1)' },
        )
        observer.unobserve(entry.target)
      }
    })
    document.querySelectorAll('.studio .enter').forEach((el) => observer.observe(el))
  }
  if (navigator.connection?.saveData || !window.WebGL2RenderingContext) return
  const image = new Image()
  image.src = media('session.webp')
  try {
    const [tracks] = await Promise.all([
      import('./tracks.js'),
      image.decode(),
      document.fonts.load('500 16px "IBM Plex Mono"'),
    ])
    if (!canvas.value) return
    renderer = tracks.mountTracks(canvas.value, image, (value) => (running.value = value))
    ready.value = true
    if (!reduced && stage.value.getBoundingClientRect().bottom > 0) renderer.replay()
  } catch {
    ready.value = false
  }
})
onBeforeUnmount(() => {
  observer?.disconnect()
  renderer?.dispose()
})
</script>

<template>
  <div class="studio" id="top" @keydown.esc="menu = false">
    <header class="mast">
      <div class="wrap bar">
        <a class="brand" href="#top" @click="menu = false"
          ><img :src="withBase('/mark.svg')" alt="" width="42" height="35" />OpenSync</a
        >
        <nav :class="{ opened: menu }" id="site-nav" aria-label="Product" @click="menu = false">
          <a v-for="[label, id] in navigation" :key="id" :href="'#' + id">{{ label }}</a>
          <a :href="guide('workflow')">Docs <ArrowUpRight /></a>
        </nav>
        <div class="barActions">
          <a :href="repo" class="gh" aria-label="OpenSync on GitHub"><Github /> <span>GitHub</span></a>
          <a class="mini glass" href="#download" @click="menu = false"><ArrowDownToLine /> Download</a>
          <button
            class="burger"
            aria-controls="site-nav"
            :aria-expanded="menu"
            aria-label="Toggle navigation"
            @click="menu = !menu"
          >
            <X v-if="menu" /><Menu v-else />
          </button>
        </div>
      </div>
    </header>
    <main>
      <section class="intro">
        <div class="wrap hero">
          <div class="lead">
            <div class="eyebrow"><AudioLines /> Multicam audio &amp; video sync</div>
            <h1>Every angle.<br /><span>One timeline.</span></h1>
            <p>
              OpenSync is a free, open-source workstation for syncing cameras and external audio. Inspect
              every match and send an aligned timeline to your editor.
            </p>
            <div class="actions">
              <a class="primary" :href="preview" download><ArrowDownToLine /> Download for Windows</a>
              <a href="#tour" class="secondary glass"><MonitorPlay /> Explore the app</a>
            </div>
            <div class="build">
              v0.2.1 Preview 2 <i /> Windows x64 <i /> <a href="#download">Stable release <ArrowDown /></a>
            </div>
          </div>
          <div ref="stage" class="stage">
            <div class="drawing" :class="{ ready }">
              <img
                class="poster"
                :src="media('tracks.webp')"
                alt="Three camera tracks and an audio recorder aligned at a shared playhead"
                fetchpriority="high"
              />
              <canvas ref="canvas" aria-hidden="true" @webglcontextlost="ready = false"></canvas>
              <div class="syncHead" aria-hidden="true"><span>00:00:14:00</span></div>
            </div>
            <button v-if="ready" class="replay glass" :disabled="running" @click="renderer.replay()">
              <RotateCcw />{{ running ? 'Aligning…' : 'Replay sync' }}
            </button>
          </div>
        </div>
      </section>

      <section id="tour" class="wrap tour">
        <div class="tourHead">
          <div class="switcher glass" aria-label="Workstation screenshots" role="group">
            <button
              v-for="(item, i) in tour"
              :key="item.title"
              :aria-pressed="current === i"
              @click="current = i"
            >
              <component :is="item.icon" />{{ item.title }}
            </button>
          </div>
          <button class="zoom" @click="expand(shot)"><Expand /> Full screen</button>
        </div>
        <h2 class="sr">Tour the OpenSync workstation</h2>
        <button class="frame" aria-label="Enlarge the selected workstation screenshot" @click="expand(shot)">
          <img
            :src="media(shot.image + '.webp')"
            :alt="shot.alt"
            width="1800"
            height="1000"
            :key="shot.image"
          />
        </button>
        <div class="caption">
          <p aria-live="polite">{{ shot.text }}</p>
          <small>Preview 2 · Generated demo media</small>
        </div>
      </section>
      <section id="playback" class="wrap block playback">
        <div class="enter">
          <div class="eyebrow"><MonitorPlay /> Multicamera playback</div>
          <h2>One playhead.<br />Every angle in sync.</h2>
          <p>
            Watch the same beat from every active camera before you export. Scrub to a drum hit,
            pin the stage camera and compare the other angles against the field recorder.
          </p>
          <h3>Playback waits for the cameras</h3>
          <p>
            All feeds follow the same timeline clock. OpenSync buffers them together, corrects
            small timing differences and pauses for a shared refill when a feed runs low.
            If the refill times out, playback stops. Each tile shows its timing difference and buffer.
          </p>
          <h3>Live proxies from your originals</h3>
          <p>
            With supported 4K footage, OpenSync builds lightweight H.264 previews in RAM as you watch.
            A 16:9 camera plays at 640 × 360 in the monitor, with the original frame timing.
            Your export references the full-resolution video.
          </p>
          <p class="rawNote">
            Camera RAW playback depends on decoder support. If your format fails to decode,
            use a compatible transcode with matching frame timing and audio.
          </p>
          <a class="more" :href="guide('workflow')+'#monitor-and-audition'">Monitor and audition guide <ArrowUpRight /></a>
        </div>
        <button class="frame monitorShot" @click="expand(tour[0])" aria-label="Open the full multicamera timeline">
          <img :src="withBase('/guide/timeline.webp')" alt="Three concert cameras at the same playhead with source times and buffer indicators" loading="lazy" width="1600" height="1020" />
          <span><Expand /> Full timeline</span>
        </button>
      </section>
      <Engine @expand="expand(tour[2])" />
      <Drift />
      <Delivery :repo="repo" :preview="preview" />
    </main>
    <footer class="wrap">
      <a href="#top" class="brand"
        ><img :src="withBase('/mark.svg')" width="34" height="28" alt="" />OpenSync</a
      >
      <a :href="guide('workflow')">Documentation</a><a :href="guide('testing')">Known limits</a
      ><a :href="repo + '/issues'">Report an issue</a
      ><a :href="withBase('/site-licenses.txt')">Site licenses</a><a :href="repo">GitHub <ArrowUpRight /></a
      ><a href="#top" aria-label="Back to top"><ArrowUp /></a>
    </footer>
    <dialog ref="lightbox" @click.self="lightbox.close()" :aria-label="enlarged.title">
      <div>
        <strong>{{ enlarged.title }}</strong
        ><button aria-label="Close screenshot" @click="lightbox.close()"><X /></button>
      </div>
      <img :src="media(enlarged.image + '.webp')" :alt="enlarged.alt" />
    </dialog>
  </div>
</template>
