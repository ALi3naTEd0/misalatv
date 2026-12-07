// Builds the extension for each store from this one folder:
//   node build.mjs  →  dist/chrome/, dist/firefox/ and a zip of each.
// Chrome takes manifest.json as it is. Firefox (and Zen, LibreWolf,
// Floorp) runs the background as a script instead of a service worker and
// needs an add-on id; MAIN-world content scripts need Firefox 128.
import { cpSync, mkdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { execFileSync } from 'node:child_process'

const files = ['background.js', 'link.js', 'page.js', 'popup.html', 'popup.js', 'watch.js', 'icons']
const base = JSON.parse(readFileSync('manifest.json', 'utf8'))

const targets = {
  chrome: base,
  firefox: {
    ...base,
    background: { scripts: ['background.js'] },
    browser_specific_settings: {
      gecko: { id: 'extension@misala.tv', strict_min_version: '128.0' },
    },
  },
}

rmSync('dist', { recursive: true, force: true })
for (const [name, manifest] of Object.entries(targets)) {
  const dir = `dist/${name}`
  mkdirSync(dir, { recursive: true })
  for (const f of files) cpSync(f, `${dir}/${f}`, { recursive: true })
  writeFileSync(`${dir}/manifest.json`, JSON.stringify(manifest, null, 2) + '\n')
  execFileSync('zip', ['-qr', `../misalatv-${name}-${base.version}.zip`, '.'], { cwd: dir })
  console.log(`${dir}  dist/misalatv-${name}-${base.version}.zip`)
}
