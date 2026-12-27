<script setup>
import { ref, computed } from 'vue'
import { withBase } from 'vitepress'
import { Cpu, HardDrive, Database, ListChecks, Maximize, Fingerprint, ArrowUpRight } from 'lucide-vue-next'

defineEmits(['expand'])
const drives = [
  {
    label: 'One HDD',
    headline: 'One disk head. One read at a time.',
    text: 'Ten files competing for a mechanical drive can spend more time seeking than reading. OpenSync schedules source reads in blocks on each detected HDD. CPU workers keep processing the audio already in memory.',
    sources: ['HDD 01'],
  },
  {
    label: 'Two HDDs',
    headline: 'Two disks can work together.',
    text: 'When Windows identifies separate physical disks, each gets its own read queue. Partitions of the same disk share a queue. Camera A can stream from one drive while Camera B streams from the other.',
    sources: ['HDD 01', 'HDD 02'],
  },
  {
    label: 'SSD',
    headline: 'Let throughput decide.',
    text: 'Fast storage can benefit from concurrent reads. On eligible MP4 and MOV files OpenSync can also read audio directly. If a second fingerprint reader slows sustained throughput, automatic mode can return to one.',
    sources: ['SSD 01'],
  },
]
const driveIndex = ref(0)
const drive = computed(() => drives[driveIndex.value])
function signal(row) {
  return Array.from({ length: 104 }, (_, i) => {
    const a = Math.abs(Math.sin(i * 12.23 + row) * Math.cos(i * 0.087) * 30)
    return 'M' + i * 3 + ' ' + (row - a) + 'v' + 2 * a
  }).join('')
}
</script>

<template>
  <section id="engine" class="block wrap">
    <div class="heading enter">
      <div>
        <div class="eyebrow"><Fingerprint /> Native Go engine</div>
        <h2>Find the sound<br />the cameras share.</h2>
      </div>
      <p>
        One mic picks up the crowd. Another hears the stage. OpenSync searches for patterns that survive the
        difference, then checks where those patterns agree over time.
      </p>
    </div>
    <div class="engineGrid enter">
      <article>
        <svg viewBox="0 0 320 144" aria-hidden="true" class="spec">
          <defs>
            <pattern id="bins" width="47" height="27" patternUnits="userSpaceOnUse">
              <rect width="44" height="24" rx="1" opacity=".14" />
              <path d="M1 4h31m-12 8h20M6 20h15" stroke="#90d5ff" stroke-width="4" opacity=".55" />
            </pattern>
          </defs>
          <rect y="9" width="320" height="126" fill="url(#bins)" />
          <path d="M37 54L93 94L142 34L205 74L268 44" fill="none" stroke="#adfaff" stroke-width="1.3" />
          <circle
            v-for="[x, y] in [
              [37, 54],
              [93, 94],
              [142, 34],
              [205, 74],
              [268, 44],
            ]"
            :key="x"
            :cx="x"
            :cy="y"
            r="4"
            fill="white"
          />
        </svg>
        <h3>Acoustic fingerprints</h3>
        <p>
          Landmarks in the audio point to likely offsets. A second search across frequency bands and time
          windows helps recover short or distant recordings.
        </p>
      </article>
      <article>
        <svg viewBox="0 0 320 144" aria-hidden="true" class="signals">
          <path
            v-for="row in [41, 104]"
            :key="row"
            :d="signal(row)"
            stroke="currentColor"
            stroke-width="2"
            :opacity="row === 41 ? 1 : 0.6"
          />
          <rect
            v-for="x in [32, 136, 250]"
            :key="x"
            :x="x"
            y="6"
            width="38"
            height="132"
            rx="4"
            fill="#699eff"
            fill-opacity=".12"
            stroke="#7ab3ff"
          />
        </svg>
        <h3>Independent checks</h3>
        <p>
          Reserved audio windows test the proposed timing. A competing offset that also fits a repeated chorus
          can stay open for human review.
        </p>
      </article>
      <article>
        <svg viewBox="0 0 320 144" aria-hidden="true" class="graph">
          <path
            d="M32 79L112 24L208 59L278 27M112 24L137 116L208 59L267 114L137 116L32 79L208 59"
            stroke="currentColor"
            stroke-width="1.6"
            fill="none"
          />
          <path d="M267 114L278 27" stroke="#ffbb74" stroke-dasharray="4 5" />
          <g
            v-for="p in [
              [32, 79],
              [112, 24],
              [208, 59],
              [137, 116],
              [267, 114],
              [278, 27],
            ]"
            :key="p[0]"
          >
            <circle :cx="p[0]" :cy="p[1]" r="15" fill="#182741" stroke="currentColor" />
            <circle :cx="p[0]" :cy="p[1]" r="5" fill="#e1efff" />
          </g>
        </svg>
        <h3>Timing across tracks</h3>
        <p>
          A continuous recorder can connect cameras that never overlap. The engine checks timing paths for
          conflicts and models how device clocks drift.
        </p>
      </article>
    </div>
    <a class="more" :href="withBase('/guide/engine.html')">Inside the sync engine <ArrowUpRight /></a>
  </section>

  <section class="band">
    <div class="wrap review enter">
      <div class="reviewCopy">
        <div class="eyebrow"><ListChecks /> Match Review</div>
        <h2>Which chorus<br />was it?</h2>
        <p>
          When the same sound fits more than one place, follow the evidence. See why a match needs attention
          and compare the two recordings at the proposed offset.
        </p>
        <ul>
          <li><kbd>S</kbd>Switch audio between camera A and B</li>
          <li><kbd>E</kbd>Sample a different part of the overlap</li>
          <li><kbd>F</kbd>Confirm or place, then advance</li>
          <li><kbd>X</kbd>Reject this offset and check the next</li>
        </ul>
        <a class="more" :href="withBase('/guide/desktop.html')">Review and save revisions <ArrowUpRight /></a>
      </div>
      <button class="detail" aria-label="View full Match Review screenshot" @click="$emit('expand')">
        <img
          :src="withBase('/studio/match-review.webp')"
          loading="lazy"
          alt="Matching concert camera feeds with separate clocks, evidence and waveforms"
          width="1800"
          height="1000"
        />
        <span class="glass"><Maximize /> View full workspace</span>
      </button>
    </div>
  </section>

  <section class="wrap block" id="performance">
    <div class="heading enter">
      <div>
        <div class="eyebrow"><Cpu /> Workstation performance</div>
        <h2>Keep the cores busy.<br />Go easy on the disk.</h2>
      </div>
      <p>
        OpenSync splits long recordings into blocks for parallel fingerprinting. It controls disk access
        separately, so a slow drive can feed several CPU workers from buffered audio.
      </p>
    </div>
    <div class="hardware enter">
      <div>
        <div class="switcher glass" role="group" aria-label="Storage examples">
          <button
            v-for="(d, i) in drives"
            :key="d.label"
            :aria-pressed="i === driveIndex"
            @click="driveIndex = i"
          >
            {{ d.label }}
          </button>
        </div>
        <div aria-live="polite">
          <h3>{{ drive.headline }}</h3>
          <p>{{ drive.text }}</p>
        </div>
      </div>
      <div class="schema" aria-hidden="true" :key="drive.label">
        <div class="diskStack">
          <div v-for="name in drive.sources" :key="name" class="chip"><HardDrive />{{ name }}</div>
        </div>
        <div class="flow"><i v-for="n in driveIndex ? 2 : 1" :key="n"></i></div>
        <div class="chip ram"><Database />Buffer</div>
        <div class="flow"><i v-for="n in 4" :key="n"></i></div>
        <div class="workers">
          <div v-for="n in 4" :key="n"><Cpu /> Worker {{ n }}</div>
        </div>
      </div>
    </div>
    <div class="notes">
      <div>
        <h3>Measure and adapt</h3>
        <p>
          For long uncached reads, automatic mode compares one reader with two. If decoded audio throughput
          drops by more than 5% over a 20-second trial, new jobs go back to one reader.
        </p>
      </div>
      <div>
        <h3>Reuse the audio</h3>
        <p>
          The timeline can build waveform peaks from audio already streaming through the engine. A bounded
          working set keeps long recordings manageable. Persistent analysis caching is optional.
        </p>
      </div>
      <div>
        <h3>Set your own limits</h3>
        <p>
          Choose automatic, one reader, or up to two fingerprint readers. Set memory and worker budgets,
          background activity, and video decoding limits to leave room for your editor.
        </p>
      </div>
    </div>
    <a class="more" :href="withBase('/guide/performance.html')"
      >Performance and storage details <ArrowUpRight
    /></a>
  </section>
</template>
