import { strict as assert } from 'node:assert'
import { catAppearance, createCatPalette } from '../src/subscriptionCats.ts'

const batchSize = 16
function checkBatches(icons) {
  for (let start = 0; start < icons.length; start += batchSize) {
    const batch = icons.slice(start, start + batchSize)
    for (const key of ['pose', 'tone', 'gradient']) {
      const variants = batch.map((icon) => icon[key])
      assert.ok(
        variants.every((v) => v === 0 || !!v),
        'Missing avatar ' + key
      )
      assert.equal(new Set(variants).size, batchSize, 'Repeated avatar ' + key)
    }
  }
  const pairs = icons.map(({ pose, tone }) => pose + '/' + tone)
  assert.equal(new Set(pairs).size, icons.length, 'Repeated avatar pairing')
}

// Exercise a complete rotation without mounting 256 cards in each UI suite.
const order = Array.from({ length: batchSize }, (_, i) => i)
const saved = { poses: order, colors: [...order].reverse() }
assert.deepEqual(createCatPalette(JSON.stringify(saved)), saved)
for (const palette of [saved, createCatPalette('broken'), createCatPalette('{"poses":[0],"colors":[0]}')]) {
  checkBatches(Array.from({ length: batchSize ** 2 }, (_, i) => catAppearance(i + 1, palette)))
}

export async function checkCardAppearance(p, base) {
  const url = base + 'api/state'
  const previous = p.url()
  const viewport = p.viewportSize()
  const snapshot = await (await p.request.get(url, { headers: { 'X-MewBox': 'panel' } })).json()
  const subs = Array.from({ length: batchSize * 2 }, (_, index) => ({
    id: index + 1,
    name: '线路 ' + (index + 1),
    host: 'feed' + (index + 1) + '.example.org',
    count: 12,
    auto: true,
    intervalHours: 24,
    updated: Date.now(),
    used: 1e9,
    total: 4e9,
  }))
  const mock = (route) => route.fulfill({ json: { ...snapshot, subs, subId: 1 } })
  const avatars = p.locator('article.sub svg.mark[data-pose][data-tone]')
  const read = async (visible) => {
    await avatars.nth(visible.length - 1).waitFor()
    const cards = await avatars.evaluateAll((icons) => {
      const ids = Array.from(document.querySelectorAll('svg[id], svg [id]'), (el) => el.id)
      if (new Set(ids).size !== ids.length) throw Error('Duplicate SVG IDs')
      if (document.documentElement.scrollWidth > innerWidth) throw Error('Subscription page overflow')
      return icons.map((icon) => {
        const card = icon.closest('article')
        const name = card.getAttribute('aria-label')
        if (card.scrollWidth > card.clientWidth) throw Error('Overflow in ' + name)
        const { width, height } = icon.getBoundingClientRect()
        const style = getComputedStyle(icon)
        if (!width || !height || style.visibility === 'hidden') throw Error('Hidden icon in ' + name)
        const use = icon.querySelector('use')
        const art = use?.getBBox()
        if (!art?.width || !art.height || use.getAttribute('href') !== '#sub-' + icon.dataset.pose)
          throw Error('Missing or incorrect cat artwork in ' + name)
        if (style.backgroundImage === 'none') throw Error('Missing cat background in ' + name)
        return { name, pose: icon.dataset.pose, tone: icon.dataset.tone, gradient: style.backgroundImage }
      })
    })
    assert.deepEqual(
      cards.map((c) => c.name),
      visible.map((s) => s.name)
    )
    return Object.fromEntries(cards.map(({ name, ...icon }, i) => [visible[i].id, icon]))
  }
  await p.route(url, mock)
  try {
    await p.setViewportSize({ width: 1280, height: 850 })
    await p.goto(base + '#subs')
    const original = await read(subs)
    checkBatches(Object.values(original))
    const search = p.locator('.subscriptions .search input')
    await search.fill('feed6')
    await avatars.nth(1).waitFor({ state: 'detached' })
    assert.deepEqual((await read([subs[5]]))[6], original[6])
    await search.clear()
    assert.deepEqual(await read(subs), original)

    // Change both display names and list positions without changing identity.
    subs.reverse()
    subs[0].name = '已重命名的线路'
    await p.getByRole('article', { name: subs[0].name }).waitFor()
    assert.deepEqual(await read(subs), original)
    await p.setViewportSize({ width: 320, height: 640 })
    await p.reload()
    assert.deepEqual(await read(subs), original)
  } finally {
    await p.unroute(url, mock)
    await p.setViewportSize(viewport)
    await p.goto(previous)
  }
  console.log('Subscription cat poses, colors, search, reordering, rename and reload OK')
}
