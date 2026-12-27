<script setup>
import { ref, onMounted, onBeforeUnmount, watch } from 'vue'
import { withBase } from 'vitepress'
import {
  ArrowUpRight,
  GitPullRequest,
  Clapperboard,
  Microscope,
  Lightbulb,
  Pause,
  Play,
  Github,
} from 'lucide-vue-next'

const props = defineProps({ repo: String })
const topics = [
  {
    label: 'Send a pull request',
    icon: GitPullRequest,
    color: '#54deff',
    text: 'Improve the Go engine, desktop tools, exports or documentation. Fork the repo, push a branch and open a pull request with a test or a before-and-after example.',
    href: props.repo + '/compare',
  },
  {
    label: 'Test a large project',
    icon: Clapperboard,
    color: '#ffb86a',
    text: 'Try a long shoot or a multicamera edit. Share the clip count, storage setup, runtime and any placements you had to fix.',
    title: 'Large project test',
    body: 'OpenSync version and hardware\n\nClip count, duration, formats and storage\n\nSettings and elapsed time\n\nExpected and observed placements\n\nAnonymized logs or steps to reproduce',
  },
  {
    label: 'Share research',
    icon: Microscope,
    color: '#b59aff',
    text: 'Found a paper, a matching technique or a useful benchmark? Tell us which recording problem it could solve.',
    title: 'Research lead',
    body: 'Paper, implementation or experiment\n\nRecording problem it addresses\n\nHow to test it against OpenSync',
  },
  {
    label: 'Suggest an improvement',
    icon: Lightbulb,
    color: '#5ce6b8',
    text: 'A shortcut you miss, a confusing setting or a trick from the edit room can help everyone who uses OpenSync.',
    title: 'Workflow idea',
    body: 'What were you trying to do?\n\nWhere did the workflow slow you down?\n\nWhat would help?',
  },
]
function destination(item) {
  if (item.href) return item.href
  const query = new URLSearchParams({ title: item.title + ' — ', body: item.body })
  return props.repo + '/issues/new?' + query
}
const stage = ref(null)
const canvas = ref(null)
const ready = ref(false)
const paused = ref(false)
const selected = ref(-1)
let scene,
  observer,
  visible = false,
  loading = false
function update() {
  scene?.update(visible && !paused.value, selected.value)
}
watch([selected, paused], update)
onMounted(() => {
  paused.value = matchMedia('(prefers-reduced-motion: reduce)').matches
  observer = new IntersectionObserver(
    async ([entry]) => {
      visible = entry.isIntersecting
      update()
      if (!visible || scene || loading || navigator.connection?.saveData) return
      loading = true
      try {
        const { createScene } = await import('./contributions.js')
        if (!canvas.value) return
        scene = createScene(canvas.value, topics, withBase('/mark.svg'))
        ready.value = true
        update()
      } catch {
        ready.value = false
      }
    },
    { rootMargin: '0px' },
  )
  observer.observe(stage.value)
})
onBeforeUnmount(() => {
  observer?.disconnect()
  scene?.dispose()
})
</script>

<template>
  <section id="contribute" class="band">
    <div class="wrap block invitation">
      <div>
        <div class="eyebrow"><GitPullRequest /> Open source · GPL-3.0-or-later</div>
        <h2>Help shape OpenSync.</h2>
        <p>
          Developers, editors, testers and researchers are all welcome. If you have an idea or a fix, we'd
          love to see it.
        </p>
        <div class="topics">
          <a
            v-for="(item, i) in topics"
            :key="item.label"
            :href="destination(item)"
            :style="{ '--accent': item.color }"
            @pointerenter="selected = i"
            @pointerleave="selected = -1"
            @focus="selected = i"
            @blur="selected = -1"
          >
            <component :is="item.icon" />
            <div>
              <h3>{{ item.label }}</h3>
              <p>{{ item.text }}</p>
            </div>
            <ArrowUpRight />
          </a>
        </div>
        <div class="actions">
          <a class="primary" :href="repo + '/fork'"><Github /> Fork on GitHub</a>
          <a class="secondary glass" :href="repo + '#contributing'">Contributor notes <ArrowUpRight /></a>
        </div>
        <p class="privacy">For client projects, share anonymized details and keep private media offline.</p>
      </div>
      <div ref="stage" class="artwork">
        <img :src="withBase('/studio/contribute.webp')" alt="" loading="lazy" :hidden="ready" />
        <canvas ref="canvas" :hidden="!ready" aria-hidden="true"></canvas>
        <button
          v-if="ready"
          class="glass"
          @click="paused = !paused"
        >
          <Play v-if="paused" /><Pause v-else />{{ paused ? 'Play animation' : 'Pause animation' }}
        </button>
      </div>
    </div>
  </section>
</template>

<style scoped>
.invitation {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 4%;
  align-items: center;
}
.invitation h2 {
  margin-bottom: 20px;
}
.topics {
  margin-top: 30px;
}
.topics a {
  display: grid;
  grid-template-columns: 24px 1fr 20px;
  align-items: start;
  gap: 16px;
  border-top: 1px solid var(--line);
  padding: 19px 0;
}
.topics a:hover,
.topics a:focus-visible {
  background: linear-gradient(90deg, color-mix(in srgb, var(--accent) 8%, transparent), transparent);
}
.topics a svg {
  color: var(--accent);
  width: 22px;
  height: 22px;
}
.topics h3 {
  font-size: 19px;
  margin-bottom: 6px;
}
.topics p {
  font-size: 15px;
  max-width: 62ch;
}
.invitation .privacy {
  font-size: 13px;
  margin-top: 18px;
}
.artwork {
  position: relative;
  isolation: isolate;
  aspect-ratio: 1;
  align-self: center;
}
.artwork:before {
  content: '';
  position: absolute;
  inset: -10%;
  z-index: -1;
  background: radial-gradient(ellipse, #044d8e66, transparent 65%);
}
.artwork canvas,
.artwork img {
  width: 100%;
  height: 100%;
  position: absolute;
  inset: 0;
}
.artwork [hidden] {
  display: none;
}
.artwork button {
  position: absolute;
  bottom: 0;
  right: 0;
  font: var(--mono);
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 8px 14px;
  border-radius: 22px;
  color: #c3d6ec;
}
@media (max-width: 850px) {
  .invitation {
    display: flex;
    flex-direction: column-reverse;
    gap: 30px;
  }
  .artwork {
    width: min(100%, 480px);
    margin-bottom: 20px;
  }
  .artwork button { bottom: -20px; }
}
</style>
