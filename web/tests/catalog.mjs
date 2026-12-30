import { strict as assert } from 'node:assert'
import { readFile, readdir } from 'node:fs/promises'
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'

// Verify that the catalogs bundled in each offline panel agree on format.
// A missing variable would silently drop a node name, port or counter.
const src = fileURLToPath(new URL('../src', import.meta.url))
const dir = join(src, 'i18n')
const keys = new Map()
const tokens = (s) => [...new Set(s.match(/\{\w+\}/g) || [])].sort()
const index = await readFile(join(dir, 'index.ts'), 'utf8')
for (const name of (await readdir(dir)).filter(
  (n) => n.endsWith('.ts') && !['index.ts', 'locale.ts'].includes(n)
)) {
  assert.ok(index.includes('./' + name.slice(0, -3)), 'Unregistered catalog ' + name)
  const { default: messages } = await import('../src/i18n/' + name)
  for (const [key, translations] of Object.entries(messages)) {
    assert.ok(!keys.has(key), 'Duplicate message in ' + name + ' and ' + keys.get(key) + ' · ' + key)
    assert.equal(translations.length, 4, key)
    for (const value of translations) {
      assert.ok(value.trim(), 'Missing translation · ' + key)
      assert.deepEqual(tokens(value), tokens(key), name + ' · ' + key)
    }
    keys.set(key, name)
  }
}
for (const sub of ['', 'pages', 'components', 'i18n']) {
  for (const name of await readdir(join(src, sub))) {
    if (!/\.(vue|ts)$/.test(name)) continue
    const text = await readFile(join(src, sub, name), 'utf8')
    for (const [, source] of text.matchAll(/\bt\(\s*'([^'\n]+)'/g)) {
      assert.ok(keys.has(source), 'Missing message in ' + name + ' · ' + source)
    }
  }
}
console.log(keys.size + ' unique messages with complete translations and matching placeholders')
