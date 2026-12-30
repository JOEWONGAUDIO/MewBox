import { strict as assert } from 'node:assert'

// Register on the whole context before the first navigation, including language
// tests with multiple tabs. The live panel must never probe a public IP in CI.
export async function mockEgress(context, requests = []) {
  await context.route('**/api/egress*', (route) => {
    const request = route.request()
    assert.equal(request.method(), 'POST')
    const { running, revision, since } = request.postDataJSON()
    assert.ok(revision > 0 && Number.isInteger(since))
    requests.push(running)
    return route.fulfill({
      json: {
        ip: running ? '203.0.113.16' : '2001:db8:abcd:beef:1234:5678:9012:abcd',
        country: running ? 'JP' : 'CN',
        organization: 'Example Broadband',
        asn: 'AS64500',
        types: [running ? '住宅' : '未知'],
        checkedAt: Date.now(),
        via: running ? 'proxy' : 'direct',
      },
    })
  })
}

export async function checkModeChanges(p, base) {
  const egress = p.locator('.hero .egress')
  const ip = egress.locator('.egress-ip')
  const mode = (name) => p.getByRole('button', { name, exact: true }).click()
  const probe = base + 'api/egress'

  // A failed lookup clears the old IP and recovers without another click.
  await p.route(
    probe,
    (route) => route.fulfill({ status: 502, json: { error: '出口查询失败，请稍后重试' } }),
    { times: 1 }
  )
  await mode('直连')
  await p.locator('.hero-meta').filter({ hasText: 'DIRECT' }).waitFor()
  await egress.getByRole('alert').waitFor()
  assert.equal(await ip.count(), 0)
  assert.equal(await egress.getByRole('button', { name: /查询/ }).count(), 0)
  await ip.waitFor({ timeout: 12000 })

  // Return a response from a previous route after the new route is active.
  const delayed = Promise.withResolvers()
  const changes = await egress.evaluateHandle((el) => {
    const ips = []
    const observer = new MutationObserver(() => ips.push(el.querySelector('.egress-ip')?.textContent))
    observer.observe(el, { childList: true, subtree: true, characterData: true })
    return { observer, ips }
  })
  await p.route(
    probe,
    async (route) => {
      await delayed.promise
      await route.fulfill({
        json: {
          ip: '203.0.113.99',
          organization: 'Old route',
          asn: 'AS64501',
          types: ['未知'],
          checkedAt: Date.now(),
          via: 'proxy',
        },
      })
    },
    { times: 1 }
  )
  try {
    await Promise.all([p.waitForRequest(probe), mode('全局')])
    assert.equal(await ip.count(), 0)
    await mode('规则')
    await p.getByRole('button', { name: '规则', exact: true, pressed: true }).waitFor()
  } finally {
    delayed.resolve()
  }
  await ip.filter({ hasText: '203.0.113.16' }).waitFor()
  await p.waitForResponse(base + 'api/state')
  const flashed = await changes.evaluate(({ observer, ips }) => {
    observer.disconnect()
    return ips.includes('203.0.113.99')
  })
  await changes.dispose()
  assert.equal(flashed, false, 'Delayed responses must not display an IP from an earlier route')
  assert.equal(await ip.innerText(), '203.0.113.16')
}
