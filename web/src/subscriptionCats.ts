// The NAS persists these indices. Append new artwork without reordering entries.
export type CatAvatar = { pose: number; tone: number }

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

// Version 0.1.4 stored shuffled orders in the browser. Retain its original
// mapping for the one-time import and as a stable fallback for older servers.
function slots(id: number) {
  const offset = Math.max(0, id - 1)
  return { pose: offset % 16, tone: (offset + Math.floor(offset / 16)) % 16 }
}

function permutation(values: unknown): values is number[] {
  return (
    Array.isArray(values) &&
    values.length === 16 &&
    new Set(values).size === 16 &&
    values.every((i) => Number.isInteger(i) && i >= 0 && i < 16)
  )
}

export function legacyAvatars(ids: number[], key: string): Record<number, CatAvatar> {
  try {
    const palette = JSON.parse(localStorage.getItem(key) ?? 'null')
    if (permutation(palette?.poses) && permutation(palette?.colors)) {
      return Object.fromEntries(
        ids.map((id) => {
          const { pose, tone } = slots(id)
          return [id, { pose: palette.poses[pose], tone: palette.colors[tone] }]
        })
      )
    }
  } catch {
    // The NAS can assign missing avatars even if storage is blocked or malformed.
  }
  return {}
}

export function catAppearance(id: number, avatar?: CatAvatar | null) {
  const { pose, tone } = avatar ?? slots(id)
  return { pose: poses[pose], tone, gradient: 'linear-gradient(145deg, ' + gradients[tone] + ')' }
}
