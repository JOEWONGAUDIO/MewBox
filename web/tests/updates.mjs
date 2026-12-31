import { strict as assert } from 'node:assert'

export async function checkUpdates(p, base) {
  const stateURL = base + 'api/state'
  const updatesURL = base + 'api/updates'
  const snapshot = await (await p.request.get(stateURL, { headers: { 'X-MewBox': 'panel' } })).json()
  const { updates, appVersion } = snapshot
  assert.equal(updates.frequency, 'weekly')
  assert.equal(updates.available, false)
  const [major, minor, patch] = appVersion.split('.').map(Number)
  const publish = (offset) => {
    updates.latest = [major, minor, patch + offset].join('.')
    updates.available = true
    updates.attemptedAt = updates.checkedAt = Date.now()
  }
  const mockState = (route) => route.fulfill({ json: snapshot })
  const mockUpdates = (route) => {
    const body = route.request().postDataJSON()
    if (body.action === 'frequency') updates.frequency = body.frequency
    if (body.action === 'check') updates.attemptedAt = updates.checkedAt = Date.now()
    if (body.action === 'ignore') updates.ignored = body.version
    return route.fulfill({ json: updates })
  }
  const about = p.locator('.about')
  const frequency = about.locator('select[name=update-frequency]')
  const prompt = p.getByRole('dialog', { name: /发现新版本/ })
  const submit = async (expected, act) => {
    const [response] = await Promise.all([p.waitForResponse(updatesURL), act()])
    assert.equal(response.request().method(), 'POST')
    assert.equal(response.request().headers()['x-mewbox'], 'panel')
    assert.deepEqual(response.request().postDataJSON(), expected)
  }
  const choose = (value) =>
    submit({ action: 'frequency', frequency: value }, () => frequency.selectOption(value))
  const reloadWithoutPrompt = async () => {
    await p.reload()
    assert.equal(await frequency.inputValue(), updates.frequency)
    // Wait for another poll so we catch prompts triggered after the initial render.
    await p.waitForResponse(stateURL)
    assert.equal(await prompt.count(), 0)
  }
  await p.route(stateURL, mockState)
  await p.route(updatesURL, mockUpdates)
  try {
    assert.equal(await frequency.inputValue(), 'weekly')
    for (const value of ['daily', 'monthly', 'never']) await choose(value)
    publish(1)
    await reloadWithoutPrompt()

    // Disabling automated checks still allows an explicit check from About.
    await submit({ action: 'check' }, () => about.getByRole('button', { name: '立即检查' }).click())
    await prompt.waitFor()
    assert.ok((await prompt.innerText()).includes(updates.latest))
    const link = prompt.getByRole('link')
    const releases = 'https://github.com/JOEWONGAUDIO/MewBox/releases/'
    assert.ok(
      [releases + 'tag/' + updates.latest, releases + 'latest'].includes(await link.getAttribute('href'))
    )
    assert.equal(await link.getAttribute('target'), '_blank')
    assert.match(await link.getAttribute('rel'), /noreferrer/)
    await submit({ action: 'ignore', version: updates.latest }, () =>
      prompt.getByRole('button', { name: '忽略此版本' }).click()
    )
    await prompt.waitFor({ state: 'hidden' })
    await choose('weekly')
    await reloadWithoutPrompt()

    // A newer release must wait for an active dialog to close.
    await p.setViewportSize({ width: 320, height: 640 })
    const logout = p.getByRole('dialog', { name: '确认退出登录？' })
    await p.locator('.topbar .logout').click()
    await logout.waitFor()
    publish(2)
    await p.waitForResponse(
      async (r) => r.url() === stateURL && (await r.json()).updates.latest === updates.latest
    )
    await p.waitForResponse(stateURL)
    assert.equal(await p.locator('dialog[open]').count(), 1)
    await logout.getByRole('button', { name: '取消' }).click()
    await prompt.waitFor()
    assert.ok((await prompt.innerText()).includes(updates.latest))
    assert.ok(await prompt.evaluate((el) => el.scrollWidth <= el.clientWidth))
    await prompt.getByRole('button', { name: '稍后提醒' }).click()
    await prompt.waitFor({ state: 'hidden' })
    await reloadWithoutPrompt()
  } finally {
    await p.unroute(updatesURL, mockUpdates)
    await p.unroute(stateURL, mockState)
  }
  console.log('Update check frequency, manual checks, ignore, reminders and modal ordering OK')
}
