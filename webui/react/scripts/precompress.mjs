import { readdir, readFile, rm, writeFile } from 'node:fs/promises'
import { resolve, join } from 'node:path'
import { fileURLToPath, pathToFileURL } from 'node:url'
import { brotliCompressSync, constants, gzipSync } from 'node:zlib'

const textAsset = /\.(?:js|css|html|json|svg|txt|xml|webmanifest|resource)$/i

async function listFiles(directory) {
  const files = []
  for (const entry of await readdir(directory, { withFileTypes: true })) {
    const name = join(directory, entry.name)
    if (entry.isDirectory()) files.push(...await listFiles(name))
    else if (entry.isFile()) files.push(name)
  }
  return files.sort()
}

// Normal Vite builds empty dist first. Removing each source's previous sidecars
// also makes standalone reruns safe after editing or shrinking a text asset.
export async function precompress(directory, minimumBytes = 1024) {
  const totals = { files: 0, sourceBytes: 0, gzipBytes: 0, brotliBytes: 0 }
  for (const file of await listFiles(directory)) {
    if (!textAsset.test(file)) continue
    await Promise.all([rm(file + '.gz', { force: true }), rm(file + '.br', { force: true })])
    const source = await readFile(file)
    if (source.length < minimumBytes) continue
    const gzip = gzipSync(source, { level: 9 })
    const brotli = brotliCompressSync(source, {
      params: { [constants.BROTLI_PARAM_QUALITY]: 11 },
    })
    let compressed = false
    for (const [suffix, bytes, total] of [
      ['.gz', gzip, 'gzipBytes'],
      ['.br', brotli, 'brotliBytes'],
    ]) {
      if (bytes.length >= source.length) continue
      await writeFile(file + suffix, bytes)
      totals[total] += bytes.length
      compressed = true
    }
    if (compressed) {
      totals.files += 1
      totals.sourceBytes += source.length
    }
  }
  return totals
}

if (process.argv[1] && pathToFileURL(resolve(process.argv[1])).href === import.meta.url) {
  const directory = process.argv[2]
    ? resolve(process.argv[2])
    : fileURLToPath(new URL('../../dist/', import.meta.url))
  const totals = await precompress(directory)
  console.log('Static precompression:', JSON.stringify(totals))
}
