// Render Natural Earth's 1:110m land polygons into a dotted orthographic globe.
// This runs at build time, so the browser never needs the map data or a CDN.
import { createRequire } from 'node:module'
const require = createRequire(import.meta.url)
const atlas = require('world-atlas/land-110m.json')
const { feature } = require('topojson-client')
const shapes = feature(atlas, atlas.objects.land).features[0].geometry.coordinates
const rings = shapes.map((poly) => {
  const p = poly[0],
    x = p.map((c) => c[0]),
    y = p.map((c) => c[1])
  return { p, minX: Math.min(...x), maxX: Math.max(...x), minY: Math.min(...y), maxY: Math.max(...y) }
})
function isLand(x, y) {
  return rings.some((r) => {
    if (x < r.minX || x > r.maxX || y < r.minY || y > r.maxY) return false
    let inside = false
    const p = r.p
    for (let i = 0, j = p.length - 1; i < p.length; j = i++) {
      const [xi, yi] = p[i],
        [xj, yj] = p[j]
      if (yi > y !== yj > y && x < ((xj - xi) * (y - yi)) / (yj - yi) + xi) inside = !inside
    }
    return inside
  })
}
const angles = Math.PI / 180
export function globe() {
  const sin = Math.sin(angles * 28),
    cos = Math.cos(angles * 28)
  const pixels = []
  for (let i = 0; i < 91; i++) {
    let row = ''
    for (let j = 0; j < 91; j++) {
      const x = (j - 45) / 45,
        y = (45 - i) / 45
      const z = Math.sqrt(1 - x * x - y * y)
      if (isNaN(z)) {
        row += ' '
        continue
      }
      const lat = Math.asin(y * cos + sin * z) / angles
      const lon = ((Math.atan2(x, z * cos - y * sin) / angles + 109 + 540) % 360) - 180
      row += isLand(lon, lat) ? '1' : ' '
    }
    pixels.push(row.trimEnd())
  }
  return pixels
}
