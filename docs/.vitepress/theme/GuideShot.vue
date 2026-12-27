<script setup>
import { withBase } from 'vitepress'
defineProps({
  name: { type: String, required: true },
  alt: { type: String, required: true },
  caption: { type: String, required: true }
})
</script>

<template>
  <figure class="guide-shot">
    <a :href="withBase('/guide/' + name + '.webp')" target="_blank" rel="noopener"
       :aria-label="'Open full-size screenshot in a new tab. ' + alt">
      <img :src="withBase('/guide/' + name + '.webp')" :alt="alt" loading="lazy" decoding="async">
    </a>
    <figcaption>{{ caption }}</figcaption>
  </figure>
</template>

<style scoped>
.guide-shot {
  margin: 24px auto 28px;
  max-width: 100%;
}
.guide-shot a {
  display: block;
  width: fit-content;
  max-width: 100%;
  margin: auto;
  border-radius: 9px;
  overflow: hidden;
  border: 1px solid var(--vp-c-divider);
  box-shadow: 0 6px 24px #0001;
  cursor: zoom-in;
}
.guide-shot a:hover { border-color: var(--vp-c-brand-1) }
.guide-shot img {
  display: block;
  width: auto;
  height: auto;
  max-height: 740px;
  max-width: 100%;
}
.guide-shot figcaption {
  font-size: 14px;
  line-height: 1.65;
  color: var(--vp-c-text-2);
  margin: 10px auto 0;
  text-align: center;
  max-width: 68ch;
}
</style>
