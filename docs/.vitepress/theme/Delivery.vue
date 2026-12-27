<script setup>
import Contribute from './Contribute.vue'
import { ref } from 'vue'
import { withBase } from 'vitepress'
import {
  ArrowDownToLine,
  ArrowUpRight,
  AudioLines,
  Check,
  ChevronDown,
  Copy,
  FileOutput,
  Layers,
} from 'lucide-vue-next'
defineProps({ repo: String, preview: String })
const comparisons = [
  [
    'Start with',
    'Camera files, audio files or folders',
    'Original recordings or Premiere XML',
    'XML or AAF from your editor',
  ],
  [
    'Match by sound',
    'Acoustic fingerprints, waveform checks and competing offsets',
    'Shared audio across cameras and recorders',
    'Waveform matching and clip ordering',
  ],
  [
    'Missing audio',
    'Optional file-time estimates in chronological mode',
    'Requires shared audio to synchronize',
    'Smart placement using clip order and recording time',
  ],
  [
    'Review the result',
    'A/B video and audio, evidence, undo and saved revisions',
    'Review the synced timeline and troubleshoot clips',
    'Review clip order and refine synchronization settings',
  ],
  ['Editor handoff', 'Premiere XML and OpenTimelineIO', 'Premiere XML or media files', 'XML and AAF'],
  [
    'Availability',
    'Free and open source · Windows x64',
    'Legacy software · limited maintenance announced in 2023',
    'Windows and macOS · free tier and paid licenses',
  ],
]
const faqs = [
  [
    'Can I synchronize cameras without matching timecode?',
    'Yes. OpenSync looks for shared audio, so a camera scratch track and an external recorder can start at different times. Keep the continuous recorder in the project. It can connect short clips that never overlap each other.',
  ],
  [
    'How do I sync a concert or a music video?',
    'Use Chronological event for a continuous performance. For a music video, use Clips / takes and include the playback master. A repeated chorus can create several plausible positions. Check a unique cue in Match Review before placing a take.',
  ],
  [
    'What happens to silent or unmatched clips?',
    'In chronological mode, eligible clips can receive a separate file-time estimate using nearby recordings. Estimates carry their own status. You can keep unresolved clips at the end or export them separately for review.',
  ],
  [
    'Does OpenSync change my video speed?',
    'Video retains its original playback speed. For eligible drifting audio-only recordings, choose your early and late tolerances. Export can write a new corrected WAV alongside the original and reference it in the timeline.',
  ],
  [
    'Can I use OpenSync offline on client footage?',
    'Yes. The native engine analyzes media locally. The portable Windows package includes FFmpeg and FFprobe. If you use a build without those tools, install them locally or download them at setup.',
  ],
  [
    'Which version should I download?',
    'The Preview 2 package includes the redesigned workstation, live timeline and Match Review V2 shown here. Version 0.2.0 is the stable Windows build. Both include the desktop application and command-line engine.',
  ],
]
const command = 'opensync-cli sync --folders CameraA CameraB Audio --output Session'
const copied = ref(false)
const commandText = ref(null)
async function copyCommand() {
  try {
    await navigator.clipboard.writeText(command)
    copied.value = true
    setTimeout(() => (copied.value = false), 2000)
  } catch {
    window.getSelection().selectAllChildren(commandText.value)
  }
}
</script>

<template>
  <section class="band">
    <div class="wrap delivery enter">
      <div>
        <div class="eyebrow"><FileOutput /> Editor handoff</div>
        <h2>Take the sync<br />into your edit.</h2>
        <p>
          Keep source media intact. Save timing models, evidence and review history with your project. Reopen
          it to try another export or revisit a decision.
        </p>
        <a :href="withBase('/guide/projects.html')" class="more">Project and export guide <ArrowUpRight /></a>
      </div>
      <div class="formats">
        <div>
          <strong>.xml</strong>
          <p><b>Adobe Premiere Pro</b>Transfer track order, clip positions and source ranges via FCP7 XML.</p>
        </div>
        <div>
          <strong>.otio</strong>
          <p><b>OpenTimelineIO</b>Use external media references and optionally separate unresolved clips.</p>
        </div>
        <div>
          <strong>.wav</strong>
          <p>
            <b>Audio drift correction</b>Write corrected copies of eligible drifting audio. Keep the video at
            its recorded speed.
          </p>
        </div>
      </div>
    </div>
  </section>

  <section class="wrap block" id="compare">
    <div class="eyebrow"><Layers /> Workflow comparison</div>
    <h2>An open-source alternative<br />to PluralEyes and Syncaila.</h2>
    <p class="summary">
      Compare how you start a project, resolve uncertain clips and return to your editor. OpenSync runs
      locally on Windows, with the same Go engine in the desktop app and CLI.
    </p>
    <div
      class="tableBox"
      tabindex="0"
      role="region"
      aria-label="Feature comparison, scroll horizontally for more tools"
    >
      <table>
        <thead>
          <tr>
            <th scope="col">Workflow</th>
            <th scope="col"><img :src="withBase('/mark.svg')" width="27" alt="" /> OpenSync</th>
            <th scope="col">
              <a href="https://www.maxon.net/en/product-detail/red-giant/pluraleyes" rel="external">
                <img :src="withBase('/studio/pluraleyes.png')" width="27" height="27" alt="" /> PluralEyes
              </a>
            </th>
            <th scope="col">
              <a href="https://syncaila.com/" rel="external">
                <img :src="withBase('/studio/syncaila.png')" width="27" height="27" alt="" /> Syncaila 3
              </a>
            </th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="row in comparisons" :key="row[0]">
            <th scope="row">{{ row[0] }}</th>
            <td v-for="item in row.slice(1)" :key="item">{{ item }}</td>
          </tr>
        </tbody>
      </table>
    </div>
    <div class="sources">
      Feature references
      <a href="https://help.maxon.net/rg/en-us/Content/html/Pluraleyes-troubleshoot-the-sync.html"
        >PluralEyes sync ↗</a
      >
      <a href="https://help.maxon.net/rg/en-us/Content/html/Pluraleyes-export-to-premiere-pro.html"
        >Premiere export ↗</a
      >
      <a href="https://www.maxon.net/en/article/pluraleyes-to-enter-limited-maintenance-mode"
        >Maxon notice ↗</a
      >
      <a href="https://syncaila.com/">Syncaila ↗</a>
      <a href="https://syncaila.com/download">Version history ↗</a>
    </div>
  </section>

  <section class="wrap faq">
    <div>
      <div class="eyebrow"><AudioLines /> Field notes</div>
      <h2>Questions<br />from the edit.</h2>
    </div>
    <div>
      <details v-for="[q, a] in faqs" :key="q">
        <summary>{{ q }}<ChevronDown /></summary>
        <p>{{ a }}</p>
      </details>
    </div>
  </section>

  <Contribute :repo="repo" />
  <section id="download" class="ending">
    <div class="wrap">
      <img :src="withBase('/mark.svg')" width="82" height="67" alt="" />
      <h2>Sync your first session.</h2>
      <p>Free for personal and commercial projects. Windows x64 · GPL-3.0-or-later</p>
      <div class="actions">
        <a :href="preview" class="primary" download><ArrowDownToLine /> Download Preview 2</a>
        <a :href="repo + '/releases/tag/v0.2.0'" class="secondary glass">Stable v0.2.0 <ArrowUpRight /></a>
      </div>
      <p class="setup">
        Extract the ZIP and open <code>opensync.exe</code>. For batch work, use the included CLI.
      </p>
      <div class="cli">
        <code ref="commandText">{{ command }}</code
        ><button aria-label="Copy CLI example" @click="copyCommand">
          <Check v-if="copied" /><Copy v-else />
        </button>
      </div>
    </div>
  </section>
</template>
