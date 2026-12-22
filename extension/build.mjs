// Builds the extension for each store from this one folder:
//   node build.mjs  →  dist/chrome/, dist/firefox/ and a zip of each.
// Chrome takes manifest.json as it is. Firefox (and Zen, LibreWolf,
// Floorp) runs the background as a script instead of a service worker and
// needs an add-on id and declares what it sends (Firefox asks your consent).
import { cpSync, mkdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { execFileSync } from 'node:child_process'

const files = ['background.js', 'link.js', 'page.js', 'popup.html', 'popup.js', 'prime-history.js', 'watch.js', 'icons']
const base = JSON.parse(readFileSync('manifest.json', 'utf8'))

const targets = {
  chrome: base,
  firefox: {
    ...base,
    background: { scripts: ['background.js'] },
    // Firefox's default for extensions turns every http request into https
    // (upgrade-insecure-requests), except to localhost: MiSalaTV on another
    // computer of the house answers only http, at 192.168.x.x
    content_security_policy: { extension_pages: "script-src 'self'" },
    browser_specific_settings: {
      gecko: {
        id: 'extension@misala.tv',
        // Firefox asks your consent at install: what plays on streaming
        // sites (the site, the title, the position) goes to your MiSalaTV
        // on this computer, which keeps your history and may send it to
        // Trakt or Simkl if you linked them. Firefox shows that consent since
        // 140, and since 142 on Android: Mozilla's validator warns below 142.
        strict_min_version: '142.0',
        data_collection_permissions: { required: ['browsingActivity', 'websiteContent'] },
      },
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
