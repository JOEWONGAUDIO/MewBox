// Each consecutive block of 16 subscription IDs uses each pose and tone once.
// Rotate the color order between blocks to visit all 256 pairs before repeating.
const poses = [
  'box',
  'hello',
  'nap',
  'wink',
  'peek',
  'hug',
  'reach',
  'hang',
  'shy',
  'music',
  'yarn',
  'read',
  'fish',
  'chef',
  'sunny',
  'fly',
]
const gradients = [
  '#56d3ff, #3159ee',
  '#ffbca0, #f36586',
  '#66e5cf, #009f9e',
  '#caacff, #7752de',
  '#ffdf80, #f78b30',
  '#ff9acf, #cd4dac',
  '#86bdff, #4654bd',
  '#cde984, #3fa76b',
  '#ffbd77, #e64449',
  '#9de4ff, #1489ae',
  '#84a0ff, #5935c8',
  '#fbc2df, #9662d8',
  '#ffdb65, #d69921',
  '#86edda, #2988ef',
  '#9dc0d9, #42567b',
  '#c4e66d, #489b91',
]

type Palette = { poses: number[]; colors: number[] }
function shuffle(length: number) {
  const order = Array.from({ length }, (_, i) => i)
  for (let i = length - 1; i > 0; i--) {
    const j = Math.floor(Math.random() * (i + 1))
    ;[order[i], order[j]] = [order[j], order[i]]
  }
  return order
}

function permutation(values: unknown, n: number) {
  return (
    Array.isArray(values) &&
    values.length === n &&
    new Set(values).size === n &&
    values.every((i) => Number.isInteger(i) && i >= 0 && i < n)
  )
}

export function createCatPalette(saved?: string | null): Palette {
  if (saved) {
    try {
      const p = JSON.parse(saved)
      if (permutation(p?.poses, poses.length) && permutation(p?.colors, gradients.length)) return p
    } catch {
      /* Replace an invalid stored palette. */
    }
  }
  return { poses: shuffle(poses.length), colors: shuffle(gradients.length) }
}

export function catAppearance(id: number, palette: Palette) {
  const offset = id - 1
  const slot = offset % poses.length
  const round = Math.floor(offset / poses.length)
  const pose = id ? poses[palette.poses[slot]] : 'box'
  const tone = id ? palette.colors[(slot + round) % gradients.length] : 0
  return { pose, tone, gradient: 'linear-gradient(145deg, ' + gradients[tone] + ')' }
}
