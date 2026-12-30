import { strict as assert } from 'node:assert'

async function submit(p, base, action, button) {
  const [response] = await Promise.all([
    p.waitForResponse((r) => r.url() === base + 'api/action' && r.request().postDataJSON().action === action),
    button.click(),
  ])
  assert.equal(response.status(), 200, action)
  return response.json()
}

export async function checkDelayTimeout(p, base) {
  const selector = (s) => 'input[name="delayTimeout"][value="' + s + '"]'
  assert.ok(await p.locator(selector(5)).isChecked())
  for (const seconds of [10, 15, 5]) {
    const button = p.locator(selector(seconds) + ' + span')
    const saved = await submit(p, base, 'delay.timeout', button)
    assert.equal(saved.delayTimeout, seconds)
    if (seconds === 15) await p.reload()
    await p.locator(selector(seconds) + ':enabled:checked').waitFor({ state: 'attached' })
  }
}

export async function checkSubscriptionSafety(p, base) {
  const click = (name) => p.getByRole('button', { name, exact: true }).click()
  const cert = p.locator('#skip-cert-verify')
  const card = p.getByRole('article', { name: 'TLS test' })
  const save = async (enabled) => {
    const data = await submit(p, base, 'sub.save', p.locator('button[form="subscription-form"]'))
    await cert.waitFor({ state: 'hidden' })
    const sub = data.subs.find((s) => s.name === 'TLS test')
    assert.equal(sub.skipCertVerify, enabled)
    assert.equal(sub.notices, 3)
    assert.equal(sub.skipped, 0)
    assert.equal(sub.count, 2)
    assert.deepEqual(
      data.nodes.map((n) => n.name),
      ['VMess test', 'TLS test node']
    )
    assert.doesNotMatch(JSON.stringify(data), /fake-secret/)
    await card.locator('.notice-count').filter({ hasText: '已过滤 3 条服务商提示' }).waitFor()
    assert.equal(await card.locator('.cert-risk').isVisible(), enabled)
    return sub.updated
  }

  // The feed itself requests insecure TLS. Importing it must still default to strict validation.
  const names = [
    '大量节点超时请「更新订阅」',
    '更新需要在官网「激活订阅」',
    '禁止使用「订阅托管 / 转换」',
    'VMess test',
  ]
  const yaml = [
    'proxies:',
    ...names.map(
      (name) =>
        '  - {name: "' +
        name +
        '", type: vmess, server: edge.example, port: 8000, uuid: 28fccdd8-94ec-4ae2-8a7b-cbee05343031}'
    ),
    '  - {name: TLS test node, type: trojan, server: edge.example, port: 443, password: fake-secret, skip-cert-verify: true}',
  ].join('\n')
  await click('添加订阅')
  await p.getByLabel('订阅名称', { exact: true }).fill('TLS test')
  await click('Clash YAML')
  await p.locator('#paste-profile').fill(yaml)
  assert.equal(await cert.isChecked(), false)
  const updated = await save(false)

  await click('编辑订阅 TLS test')
  await cert.click()
  await p.locator('dialog .question').filter({ hasText: /HTTPS/ }).waitFor()
  await p.locator('#cancel-skip-cert').click()
  assert.equal(await cert.isChecked(), false)
  await cert.click()
  await p.locator('#confirm-skip-cert').click()
  assert.ok(await cert.isChecked())
  assert.equal(await save(true), updated, 'Editing a cached subscription must keep the original import')
  await p.reload()
  await card.locator('.cert-risk').waitFor()
  await click('添加订阅')
  assert.equal(await cert.isChecked(), false, 'The override must be scoped to one subscription')
  await p.keyboard.press('Escape')
  await click('编辑订阅 TLS test')
  assert.ok(await cert.isChecked())
  await click('HTTPS 订阅')
  assert.equal(await cert.isChecked(), false, 'Changing the source must reset certificate exceptions')
  await click('保留来源')
  assert.ok(await cert.isChecked())
  await cert.uncheck()
  assert.equal(await save(false), updated)
  await click('删除订阅 TLS test')
  await p.locator('dialog .danger').click()
  await p.getByText('添加第一份订阅').waitFor()
}

const reasons = [
  ['certificate', '证书错误', 'Certificate'],
  ['timeout', '连接超时', 'Timeout'],
  ['dns', 'DNS 错误', 'DNS'],
  ['connection', '连接失败', 'Connection'],
  ['protocol', '协议错误', 'Protocol'],
  ['unavailable', '失败', 'Failed'],
]

export async function checkDelayFeedback(p, base) {
  // Keep the test core offline. Mirror the mock probe results on every poll so that
  // rendering after a fresh snapshot is tested as well as the immediate response.
  const stateURL = base + 'api/state'
  const delayURL = base + 'api/delay'
  const snapshot = await (await p.request.get(stateURL, { headers: { 'X-MewBox': 'panel' } })).json()
  const original = snapshot.nodes
  snapshot.nodes = [...reasons, ['working']].map(([name], i) => ({
    ...original[i % original.length],
    name,
    selected: i === 0,
    delay: 0,
    delayReason: '',
  }))
  snapshot.subs.find((sub) => sub.id === snapshot.subId).count = snapshot.nodes.length
  const calls = []
  await p.route(stateURL, (route) => route.fulfill({ json: snapshot }))
  await p.route(delayURL, (route) => {
    const { name } = route.request().postDataJSON()
    const peer = snapshot.nodes.find((n) => n.name === name)
    const result =
      name === 'working' || calls.includes(name)
        ? { delay: 42, delayReason: '' }
        : { delay: -1, delayReason: name }
    calls.push(name)
    Object.assign(peer, result)
    return route.fulfill({ json: result })
  })

  async function verify(lang) {
    const failed = p.locator('.node .delay.failed')
    await failed.nth(reasons.length - 1).waitFor()
    assert.deepEqual(
      (await failed.allInnerTexts()).map((s) => s.trim()),
      reasons.map((r) => r[lang])
    )
    const details = await failed.evaluateAll((buttons) => buttons.map((b) => b.title))
    assert.ok(details.every(Boolean))
    if (lang === 2) assert.doesNotMatch(details.join(' '), /[\u3400-\u9fff]/)
    await p.locator('.failure-summary summary').click()
    const entries = await p.locator('.failure-summary p').allInnerTexts()
    assert.equal(entries.length, reasons.length)
    for (const detail of details) assert.ok(entries.some((entry) => entry.includes(detail)))
    assert.ok(await p.evaluate(() => document.documentElement.scrollWidth <= innerWidth))
    const overlaps = await p.locator('.node').evaluateAll(
      (cards) =>
        cards.filter((el) => {
          const protocol = el.querySelector('.select-node small')
          if (!protocol?.innerText.trim() || !protocol.offsetWidth) return true
          const range = document.createRange()
          range.selectNodeContents(protocol)
          const a = range.getBoundingClientRect()
          const b = el.querySelector('.delay').getBoundingClientRect()
          return a.top < b.bottom && b.top < a.bottom && a.right > b.left + 1
        }).length
    )
    assert.equal(overlaps, 0, 'Delay status must leave the protocol readable')
  }

  try {
    await p.reload()
    const pending = p.locator('.delay.pending').first()
    await pending.waitFor()
    const gray = await pending.evaluate((el) => getComputedStyle(el).color)
    await p.getByRole('button', { name: '全部测速', exact: true }).click()
    await verify(1)
    assert.deepEqual(calls.sort(), snapshot.nodes.map((n) => n.name).sort())
    const success = p.locator('.delay').filter({ hasText: '42 ms' })
    await success.waitFor()
    await p.waitForFunction(() => {
      const color = getComputedStyle(document.querySelector('.delay.failed')).color
      const [r, g, b] = color.match(/\d+/g).map(Number)
      return r > g && r > b
    })
    const red = await p
      .locator('.delay.failed')
      .first()
      .evaluate((el) => getComputedStyle(el).color)
    const green = await success.evaluate((el) => getComputedStyle(el).color)
    assert.equal(new Set([gray, red, green]).size, 3)

    await p.goto(base + '#settings')
    await p.selectOption('[data-testid=language-select]', 'en')
    await p.goto(base + '#nodes')
    await verify(2)
    await p.locator('.delay.failed').first().click()
    await success.nth(1).waitFor()
    assert.equal(await p.locator('.delay.failed').count(), reasons.length - 1)
    await p.goto(base + '#settings')
    await p.selectOption('[data-testid=language-select]', 'system')
  } finally {
    await p.unroute(delayURL)
    await p.unroute(stateURL)
  }
  await p.goto(base + '#nodes')
  await p.reload()
  await p.locator('.node.selected').filter({ hasText: '日本 02' }).waitFor()
}
