// Renders the app icons in web/public from camera.svg. The PNGs are committed,
// so building the app needs no image tools; run this (`make icons`) only after
// changing camera.svg. It borrows Chromium from the e2e tests' Playwright, so
// run `npm ci` in e2e/ (and `npx playwright install chromium`) first.
import { readFile, writeFile } from 'node:fs/promises'
import { createRequire } from 'node:module'

const require = createRequire(new URL('../../e2e/package.json', import.meta.url))
const { chromium } = require('@playwright/test')

const here = (p) => new URL(p, import.meta.url)
const out = (p) => new URL(`../public/${p}`, import.meta.url)

const BG = '#0c1114'
const glyph = (await readFile(here('camera.svg'), 'utf8')).replace(/<!--[\s\S]*?-->\s*/g, '')
const inner = glyph.slice(glyph.indexOf('>') + 1, glyph.lastIndexOf('</svg>')).trim()

// The camera drawing fills about 370 of its 512 units, a little left of and
// above centre; `scale` sizes it within the icon and the offset centres it.
function icon({ radius, scale }) {
  const t = 256 - 256 * scale
  return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 512 512">
  <rect width="512" height="512" rx="${radius}" fill="${BG}" />
  <g transform="translate(${t + 19 * scale} ${t + 30 * scale}) scale(${scale})">${inner}</g>
</svg>
`
}

const variants = {
  // Shown as is (browser tabs, Android's "any" icon, desktop installs).
  any: icon({ radius: 112, scale: 0.9 }),
  // Android crops maskable icons to a shape of its choosing; everything
  // important stays inside the central circle of radius 0.4 × size.
  maskable: icon({ radius: 0, scale: 0.78 }),
  // iOS rounds the corners itself and shows transparency as black.
  apple: icon({ radius: 0, scale: 0.84 }),
}

await writeFile(out('favicon.svg'), variants.any)

const png = [
  ['icon-192.png', 'any', 192],
  ['icon-512.png', 'any', 512],
  ['icon-maskable-512.png', 'maskable', 512],
  ['apple-touch-icon.png', 'apple', 180],
  ['favicon-32.png', 'any', 32],
]

const browser = await chromium.launch()
try {
  for (const [name, variant, size] of png) {
    const page = await browser.newPage({ viewport: { width: size, height: size } })
    await page.setContent(`<style>html,body{margin:0;background:transparent}svg{display:block;width:${size}px;height:${size}px}</style>${variants[variant]}`)
    await writeFile(out(name), await page.screenshot({ omitBackground: true }))
    await page.close()
    console.log(`web/public/${name}`)
  }
} finally {
  await browser.close()
}
