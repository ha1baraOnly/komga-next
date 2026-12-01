import { execFileSync } from 'node:child_process'
import { createHash } from 'node:crypto'
import { mkdir, readFile, writeFile } from 'node:fs/promises'
import { dirname, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { parseArgs } from 'node:util'
import { brotliCompressSync, constants, gzipSync } from 'node:zlib'
import { build, version as viteVersion } from 'vite'

const { values } = parseArgs({
  options: {
    root: { type: 'string', default: fileURLToPath(new URL('..', import.meta.url)) },
    out: { type: 'string' },
    revision: { type: 'string' },
    check: { type: 'boolean', default: false },
  },
})
const root = resolve(values.root)
const result = await build({
  root,
  configFile: resolve(root, 'vite.config.ts'),
  logLevel: 'warn',
  build: { write: false, emptyOutDir: false, reportCompressedSize: false },
})
const outputs = (Array.isArray(result) ? result : [result]).flatMap((item) => item.output)
const chunks = outputs.filter((item) => item.type === 'chunk')
const byName = new Map(chunks.map((chunk) => [chunk.fileName, chunk]))
const sizes = new Map(chunks.map((chunk) => {
  const code = Buffer.from(chunk.code)
  return [chunk.fileName, {
    raw: code.length,
    gzip: gzipSync(code, { level: 9 }).length,
    brotli: brotliCompressSync(code, { params: { [constants.BROTLI_PARAM_QUALITY]: 11 } }).length,
  }]
}))
function closure(seeds) {
  const found = new Set()
  function visit(name) {
    if (found.has(name) || !byName.has(name)) return
    found.add(name)
    for (const dependency of byName.get(name).imports) visit(dependency)
  }
  for (const seed of seeds) visit(seed)
  return [...found].sort()
}
function total(names) {
  return names.reduce((sum, name) => {
    for (const encoding of ['raw', 'gzip', 'brotli']) sum[encoding] += sizes.get(name)[encoding]
    return sum
  }, { raw: 0, gzip: 0, brotli: 0 })
}
function packageName(id) {
  const normalized = id.replaceAll('\\', '/')
  const dependency = normalized.match(/\/node_modules\/((?:@[^/]+\/)?[^/]+)/)
  if (dependency) return dependency[1]
  if (normalized.includes('/vendor/dita-reader/')) return '@d-i-t-a/reader'
  const source = normalized.split('/src/')[1]
  return source ? 'app/' + source.split('/')[0] : 'build-runtime'
}
function modules(names) {
  return names.flatMap((name) => Object.entries(byName.get(name).modules))
}
const entryFiles = chunks.filter((chunk) => chunk.isEntry).map((chunk) => chunk.fileName)
const initial = closure(entryFiles)
const routes = {}
for (const component of [
  'LoginView', 'ClaimView', 'DashboardView', 'BrowseLibraries', 'BrowseBooks',
  'BrowseSeries', 'SearchView', 'DivinaReader', 'EpubReader', 'LibraryEditDialog',
]) {
  const chunk = chunks.find((item) =>
    Object.keys(item.modules).some((id) => id.endsWith('/' + component + '.tsx')),
  )
  if (chunk) {
    const files = closure([...entryFiles, chunk.fileName])
    routes[component] = { files, bytes: total(files) }
  }
}
const forbiddenInitial = modules(initial).map(([id]) => id).filter((id) =>
  /\/(?:react-hook-form|zod|@hookform|@d-i-t-a)\//.test(id) ||
  /\/vendor\/dita-reader\//.test(id) ||
  /\/(?:LibraryEditDialog|LoginView|ClaimView)\.tsx$/.test(id),
)
const cycles = new Set()
function detectCycles(name, chain = []) {
  const at = chain.indexOf(name)
  if (at !== -1) {
    cycles.add([...chain.slice(at), name].join(' -> '))
    return
  }
  for (const dependency of byName.get(name)?.imports ?? []) {
    if (byName.has(dependency)) detectCycles(dependency, [...chain, name])
  }
}
// Cycle inspection only needs reachable startup chunks, where vendor order matters.
for (const entry of entryFiles) detectCycles(entry)
const initialPackages = {}
for (const [id, details] of modules(initial)) {
  const name = packageName(id)
  initialPackages[name] = (initialPackages[name] ?? 0) + (details.renderedLength ?? 0)
}
let revision = values.revision
if (!revision) revision = execFileSync('git', ['rev-parse', 'HEAD'], { cwd: root, encoding: 'utf8' }).trim()
const dirty = execFileSync('git', ['status', '--porcelain', '--', '.'], { cwd: root, encoding: 'utf8' }).trim() !== ''
const report = {
  schemaVersion: 1,
  revision,
  dirty,
  node: process.version,
  vite: viteVersion,
  lockSha256: createHash('sha256').update(await readFile(resolve(root, 'package-lock.json'))).digest('hex'),
  notes: [
    'JS only; gzip level 9 and Brotli quality 11 are computed independently for every chunk.',
    'Route sizes include the full static dependency closure plus the HTML entry closure.',
    'Package attribution is rendered module size before final minification, not exact transferred bytes.',
    'This analysis writes no build assets; browser transfer and readiness require the production runner.',
  ],
  initial: { files: initial, bytes: total(initial) },
  routes,
  allJs: { count: chunks.length, bytes: total([...byName.keys()]) },
  forbiddenInitial,
  initialChunkCycles: [...cycles],
  initialPackagesBeforeMinification: Object.fromEntries(Object.entries(initialPackages).sort((a, b) => b[1] - a[1])),
  chunks: chunks.map((chunk) => ({
    file: chunk.fileName,
    isEntry: chunk.isEntry,
    imports: chunk.imports,
    dynamicImports: chunk.dynamicImports,
    bytes: sizes.get(chunk.fileName),
    modules: Object.keys(chunk.modules).map((id) => id.replace(root + '/', '')),
  })),
}
if (values.out) {
  const out = resolve(values.out)
  await mkdir(dirname(out), { recursive: true })
  await writeFile(out, JSON.stringify(report, null, 2) + '\n')
}
console.log(JSON.stringify({
  revision, dirty, initial: report.initial, routes, allJs: report.allJs,
  forbiddenInitial, initialChunkCycles: report.initialChunkCycles,
}, null, 2))
if (values.check && (forbiddenInitial.length || cycles.size)) process.exitCode = 1
