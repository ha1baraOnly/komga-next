import assert from 'node:assert/strict'
import { mkdtemp, readFile, writeFile, mkdir, rm, access } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import test from 'node:test'
import { brotliDecompressSync, gunzipSync } from 'node:zlib'
import { precompress } from './precompress.mjs'

test('precompression preserves source bytes, includes reader resources, and is reproducible', async (t) => {
  const root = await mkdtemp(join(tmpdir(), 'komga-static-assets-'))
  t.after(() => rm(root, { recursive: true, force: true }))
  await mkdir(join(root, 'assets'))
  const js = Buffer.from('console.log("content hash asset");\n'.repeat(100))
  const css = Buffer.from('body { color: black; }\n'.repeat(100))
  const asset = join(root, 'assets/app-AbCd1234.js')
  const reader = join(root, 'assets/ReadiumCSS-before.css-AbCd1234.resource')
  const image = join(root, 'assets/image-AbCd1234.png')
  await writeFile(asset, js)
  await writeFile(reader, css)
  await writeFile(image, Buffer.alloc(4096))
  const result = await precompress(root)
  assert.equal(result.files, 2)
  for (const [file, source] of [[asset, js], [reader, css]]) {
    assert.deepEqual(await readFile(file), source)
    assert.deepEqual(gunzipSync(await readFile(file + '.gz')), source)
    assert.deepEqual(brotliDecompressSync(await readFile(file + '.br')), source)
  }
  await assert.rejects(access(image + '.gz'))
  const first = await readFile(asset + '.br')
  await precompress(root)
  assert.deepEqual(await readFile(asset + '.br'), first)
  await assert.rejects(access(asset + '.gz.gz'))
})

test('rerunning after an asset shrinks removes stale encoded representations', async (t) => {
  const root = await mkdtemp(join(tmpdir(), 'komga-static-assets-'))
  t.after(() => rm(root, { recursive: true, force: true }))
  const asset = join(root, 'index.html')
  await writeFile(asset, '<p>application</p>'.repeat(300))
  await precompress(root)
  await access(asset + '.gz')
  await writeFile(asset, '<p>small</p>')
  assert.equal((await precompress(root)).files, 0)
  assert.equal(await readFile(asset, 'utf8'), '<p>small</p>')
  await assert.rejects(access(asset + '.gz'))
  await assert.rejects(access(asset + '.br'))
})
