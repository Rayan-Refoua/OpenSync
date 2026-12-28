import { defineConfig } from 'vitepress'

const origin = 'https://rayan-refoua.github.io/OpenSync/'
const app = {
  '@context': 'https://schema.org',
  '@type': 'SoftwareApplication',
  name: 'OpenSync',
  applicationCategory: 'MultimediaApplication',
  operatingSystem: 'Windows x64',
  url: origin,
  image: origin + 'studio/timeline.webp',
  description: 'Open-source multicamera synchronization workstation for aligning video and sound, reviewing placements and exporting Premiere XML or OpenTimelineIO.',
  softwareVersion: '0.2.0',
  downloadUrl: 'https://github.com/Rayan-Refoua/OpenSync/releases/tag/v0.2.0',
  license: 'https://www.gnu.org/licenses/gpl-3.0.html',
  offers: { '@type': 'Offer', price: '0', priceCurrency: 'USD' }
}

export default defineConfig({
  title: 'OpenSync',
  description: 'OpenSync documentation',
  base: '/OpenSync/',
  cleanUrls: false,
  shouldPreload: link => !link.includes('/tracks.'),
  lang: 'en-US',
  sitemap: {
    hostname: origin,
    transformItems: items => items.filter(item => !item.url.endsWith('404.html'))
  },
  head: [['link', { rel: 'icon', href: '/OpenSync/favicon.ico' }], ['link', { rel: 'icon', href: '/OpenSync/mark.svg' }]],
  transformHead({ pageData }) {
    if (pageData.isNotFound) return []
    const path = pageData.relativePath.replace(/index[.]md$/, '').replace(/[.]md$/, '.html')
    const url = new URL(path, origin).href
    const tags = [
      ['link', { rel: 'canonical', href: url }],
      ['meta', { property: 'og:url', content: url }],
      ['meta', { property: 'og:title', content: pageData.title }],
      ['meta', { property: 'og:type', content: 'website' }],
      ['meta', { property: 'og:image', content: origin + 'studio/share.jpg' }],
      ['meta', { name: 'twitter:card', content: 'summary_large_image' }]
    ]
    if (!path) tags.push(
      ['meta', { property: 'og:description', content: pageData.description }],
      ['meta', { name: 'theme-color', content: '#080c14' }],
      ['script', { type: 'application/ld+json' }, JSON.stringify(app)]
    )
    return tags
  },
  themeConfig: {
    search: { provider: 'local' },
    nav: [
      { text: 'Guide', link: '/guide/workflow' },
      { text: 'Engine', link: '/guide/engine' },
      { text: 'Reference', link: '/guide/reference' }
    ],
    sidebar: [
      { text: 'Start here', items: [
        { text: 'Overview', link: '/' },
        { text: 'Editor guide · V2', link: '/guide/workflow' },
        { text: 'Terms and evidence', link: '/guide/terms' }
      ] },
      { text: 'How OpenSync works', items: [
        { text: 'Engine stages', link: '/guide/engine' },
        { text: 'Timing and chronology', link: '/guide/timing' },
        { text: 'Projects and export', link: '/guide/projects' },
        { text: 'Desktop workstation', link: '/guide/desktop' },
        { text: 'Performance and I/O', link: '/guide/performance' }
      ] },
      { text: 'Development', items: [
        { text: 'Technology and code map', link: '/guide/technology' },
        { text: 'Testing and limitations', link: '/guide/testing' },
        { text: 'History and research', link: '/guide/history' },
        { text: 'Documentation reference', link: '/guide/reference' }
      ] }
    ],
    socialLinks: [{ icon: 'github', link: 'https://github.com/Rayan-Refoua/OpenSync' }],
    footer: { message: 'OpenSync is under active development.' }
  }
})
