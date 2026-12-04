// Fails when the built app bundle contains three.js or @react-three code.
// The 3D scene belongs to the website only; the app must stay light.
// Builds nothing itself: run `npm run build --workspace clocess-app` first.
// Usage: node scripts/check-no-three.mjs [distDir]   (default: app/dist)
import { existsSync, readdirSync, readFileSync, statSync } from 'node:fs'
import { join, relative, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

const root = resolve(fileURLToPath(new URL('..', import.meta.url)))
const dist = resolve(root, process.argv[2] ?? 'app/dist')

// three keeps these property and global names even when minified and tree-shaken
const MARKERS = [
  { name: 'three.js global', re: /__THREE__|__THREE_DEVTOOLS__/ },
  { name: '@react-three package', re: /@react-three\// },
  {
    name: 'three.js class flag',
    re: /\bis(Object3D|BufferGeometry|BufferAttribute|Vector2|Vector3|Vector4|Matrix3|Matrix4|Quaternion|Euler|WebGLRenderer|ShaderMaterial|Scene|PerspectiveCamera)\b/,
  },
]

function files(dir) {
  return readdirSync(dir).flatMap((name) => {
    const path = join(dir, name)
    return statSync(path).isDirectory() ? files(path) : [path]
  })
}

if (!existsSync(dist)) {
  console.error(`check-no-three: ${relative(root, dist)} does not exist, build the app first`)
  process.exit(2)
}

const scanned = files(dist).filter((f) => /\.(m?js|map)$/.test(f))
if (scanned.length === 0) {
  console.error(`check-no-three: no .js files in ${relative(root, dist)}, build the app first`)
  process.exit(2)
}

const hits = []
for (const file of scanned) {
  const text = readFileSync(file, 'utf8')
  for (const { name, re } of MARKERS) {
    const m = text.match(re)
    if (m) hits.push(`${relative(root, file)}: ${name} (${m[0]})`)
  }
}

if (hits.length) {
  console.error('check-no-three: three.js code found in the app bundle:')
  for (const h of hits) console.error(`  ${h}`)
  process.exit(1)
}

console.log(`check-no-three: ok, ${scanned.length} file(s) in ${relative(root, dist)} have no three.js code`)
