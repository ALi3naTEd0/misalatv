// What goes to the stores: the build, unpacked.
import test from 'node:test'
import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { existsSync, readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'

const root = fileURLToPath(new URL('..', import.meta.url))

test('each build has every file its manifest and menu name, and no tests', () => {
  execFileSync('node', ['build.mjs'], { cwd: root })
  for (const name of ['chrome', 'firefox']) {
    const dir = `${root}dist/${name}/`, m = JSON.parse(readFileSync(dir + 'manifest.json', 'utf8'))
    const files = [...Object.values(m.icons), ...Object.values(m.action.default_icon), m.action.default_popup, 'popup.js',
      ...m.content_scripts.flatMap(c => c.js), ...(m.background.scripts || [m.background.service_worker])]
    for (const f of files) assert.ok(existsSync(dir + f), `${name}: ${f} is missing`)
    assert.ok(!existsSync(dir + 'test'))
    assert.ok(m.permissions.join() === 'storage', 'a new permission makes the browsers ask everyone again')
    if (name === 'firefox') {
      assert.equal(m.browser_specific_settings.gecko.id, 'extension@misala.tv')
      assert.equal(m.background.service_worker, undefined)
    }
  }
})
