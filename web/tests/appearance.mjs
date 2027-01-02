import { strict as assert } from 'node:assert'
import { catAppearance } from '../src/subscriptionCats.ts'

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

// Hold the ID constant to catch regressions that ignore the stored pair.
const avatarAt = (i) => ({
  pose: (i + 5) % batchSize,
  tone: (i + 9 + 3 * Math.floor(i / batchSize)) % batchSize,
})
checkBatches(Array.from({ length: batchSize ** 2 }, (_, i) => catAppearance(7, avatarAt(i))))
assert.deepEqual(catAppearance(7), catAppearance(7, null))

export async function readSubscriptionCats(p, selector, visible) {
  const avatars = p.locator(selector + ' svg.mark[data-pose][data-tone]')
  await avatars.nth(visible.length - 1).waitFor()
  const cards = await avatars.evaluateAll((icons) => {
    const ids = Array.from(document.querySelectorAll('svg[id], svg [id]'), (el) => el.id)
    if (new Set(ids).size !== ids.length) throw Error('Duplicate SVG IDs')
    if (document.documentElement.scrollWidth > innerWidth) throw Error('Subscription page overflow')
    return icons.map((icon) => {
      const card = icon.closest('article.sub, .usage .plan')
      const name = card.getAttribute('aria-label') ?? card.querySelector('strong').textContent
      if (card.scrollWidth > card.clientWidth) throw Error('Overflow in ' + name)
      const { width, height } = icon.getBoundingClientRect()
      const style = getComputedStyle(icon)
      if (!width || !height || style.visibility === 'hidden') throw Error('Hidden icon in ' + name)
      const use = icon.querySelector('use')
      const art = use?.getBBox()
      if (!art?.width || !art.height || use.getAttribute('href') !== '#sub-' + icon.dataset.pose)
        throw Error('Missing or incorrect cat artwork in ' + name)
      if (style.backgroundImage === 'none') throw Error('Missing cat background in ' + name)
      return {
        name,
        pose: icon.dataset.pose,
        tone: Number(icon.dataset.tone),
        gradient: style.backgroundImage,
      }
    })
  })
  assert.deepEqual(
    cards.map(({ name, pose, tone }) => ({ name, pose, tone })),
    visible.map(({ id, name, avatar }) => {
      for (const value of [avatar?.pose, avatar?.tone]) {
        assert.ok(
          Number.isInteger(value) && value >= 0 && value < batchSize,
          'Missing or invalid saved avatar'
        )
      }
      const { pose, tone } = catAppearance(id, avatar)
      return { name, pose, tone }
    })
  )
  return Object.fromEntries(cards.map(({ name, ...icon }, i) => [visible[i].id, icon]))
}

export async function checkCardAppearance(p, base, target) {
  const url = base + 'api/state'
  const previous = p.url()
  const viewport = p.viewportSize()
  const snapshot = await (await p.request.get(url, { headers: { 'X-MewBox': 'panel' } })).json()
  const subs = Array.from({ length: batchSize * 2 }, (_, index) => ({
    id: index + 1,
    avatar: avatarAt(index),
    name: '线路 ' + (index + 1),
    host: 'feed' + (index + 1) + '.example.org',
    count: 12,
    auto: true,
    intervalHours: 24,
    updated: Date.now(),
    used: 1e9,
    total: 4e9,
  }))
  let active = subs[0]
  const mock = (route) => route.fulfill({ json: { ...snapshot, subs, subId: active.id } })
  const read = (visible) => readSubscriptionCats(p, 'article.sub', visible)
  const avatars = p.locator('article.sub svg.mark')
  await p.route(url, mock)
  try {
    await p.setViewportSize({ width: 1280, height: 850 })
    await p.goto(base + '#subs')
    const original = await read(subs)
    checkBatches(Object.values(original))
    const checkUsage = async () => {
      await p.locator('.usage .plan').getByText(active.name, { exact: true }).waitFor()
      const usage = await readSubscriptionCats(p, '.usage .plan', [active])
      assert.deepEqual(usage[active.id], original[active.id])
    }
    await p.goto(base + '#home')
    await checkUsage()
    active = subs.at(-1)
    await checkUsage()
    await p.goto(base + '#subs')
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
    // A different 0.1.4 browser palette must not override saved avatars.
    const key = `mewbox.${target}.subscriptionCats`
    const order = Array.from({ length: batchSize }, (_, i) => i)
    await p.evaluate(
      ({ key, order }) => localStorage.setItem(key, JSON.stringify({ poses: order, colors: order })),
      { key, order }
    )
    await p.setViewportSize({ width: 320, height: 640 })
    await p.reload()
    assert.deepEqual(await read(subs), original)
    await p.goto(base + '#home')
    await checkUsage()
    await p.evaluate((key) => localStorage.removeItem(key), key)
    await p.reload()
    await checkUsage()

    // A 0.1.4 installation has IDs and a browser palette but no saved avatars.
    // Include IDs above 16 to exercise the old background rotation.
    const palette = { poses: [...order].reverse(), colors: [...order.slice(3), ...order.slice(0, 3)] }
    await p.evaluate(({ key, palette }) => localStorage.setItem(key, JSON.stringify(palette)), {
      key,
      palette,
    })
    const action = base + 'api/action'
    const migrations = []
    await p.route(action, (route) => {
      const body = route.request().postDataJSON()
      migrations.push(body)
      for (const sub of subs) sub.avatar = body.avatars[sub.id]
      return mock(route)
    })
    try {
      for (const sub of subs) sub.avatar = null
      await p.reload()
      await p.locator('.usage .plan svg.mark').waitFor()
      assert.equal(migrations.length, 1)
      const [migration] = migrations
      assert.equal(migration.action, 'sub.avatars')
      assert.equal(migration.revision, snapshot.revision)
      assert.deepEqual(migration.avatars[1], { pose: 15, tone: 3 })
      assert.deepEqual(migration.avatars[17], { pose: 15, tone: 4 })
      assert.deepEqual(migration.avatars[32], { pose: 0, tone: 3 })
      await readSubscriptionCats(p, '.usage .plan', [active])
      await p.evaluate((key) => localStorage.removeItem(key), key)
      await p.reload()
      await p.goto(base + '#subs')
      checkBatches(Object.values(await read(subs)))
      assert.equal(migrations.length, 1, 'A saved avatar must never be migrated again')
    } finally {
      await p.unroute(action)
    }
  } finally {
    await p.unroute(url, mock)
    await p.setViewportSize(viewport)
    await p.goto(previous)
  }
  console.log(
    'Saved subscription cats match dashboard after switching, search, rename, reordering and reload'
  )
}
