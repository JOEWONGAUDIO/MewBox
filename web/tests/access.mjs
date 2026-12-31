import { strict as assert } from 'node:assert'
import { join } from 'node:path'
import { randomBytes } from 'node:crypto'

export async function checkLogin(p, width, setup) {
  const field = p.locator('#admin-pwd')
  const cat = p.locator('.mascot')
  assert.equal(await field.getAttribute('type'), 'password')
  assert.equal(await field.getAttribute('autocomplete'), setup ? 'new-password' : 'current-password')
  assert.equal(await p.locator('.auth h1').innerText(), setup ? '创建管理员账号' : '管理员登录')
  assert.equal(await p.locator('.auth label').count(), 0)
  assert.equal(await cat.getAttribute('aria-hidden'), 'true')
  if (width !== 320) return
  for (const [w, h] of [
    [320, 568],
    [844, 390],
    [1440, 900],
    [390, 844],
  ]) {
    await p.setViewportSize({ width: w, height: h })
    const ok = await p.evaluate((setup) => {
      const rect = (s) => document.querySelector(s).getBoundingClientRect()
      const { scrollWidth, scrollHeight } = document.documentElement
      const bg = rect('.sky'),
        mascot = rect('.mascot'),
        card = rect('.auth'),
        title = rect('.auth h1')
      return (
        scrollWidth <= innerWidth &&
        (setup || scrollHeight <= innerHeight) &&
        bg.width === innerWidth &&
        bg.height === innerHeight &&
        mascot.top >= 0 &&
        mascot.bottom > card.top &&
        mascot.bottom < title.top &&
        card.left >= 0 &&
        card.right <= innerWidth
      )
    }, setup)
    assert.ok(ok, 'Login layout at ' + w + 'x' + h)
  }
  await field.focus()
  const glance = () => p.locator('.mascot .glance').first().getAttribute('style')
  const before = await glance()
  await field.fill('MewBox Demo')
  assert.notEqual(await glance(), before)
  await p.locator('.reveal').click()
  assert.equal(await field.getAttribute('type'), 'text')
  await p.locator('.mascot.covered').waitFor()
  await p.waitForFunction(() => {
    const card = document.querySelector('.auth').getBoundingClientRect()
    const arms = [...document.querySelectorAll('.mascot .foreleg')]
    const eyes = [...document.querySelectorAll('.mascot .glance')]
    return (
      arms.length === 2 &&
      arms.every((el, i) => {
        const arm = el.getBoundingClientRect()
        const eye = eyes[i].getBoundingClientRect()
        return arm.top < eye.top && arm.bottom > card.top && arm.left < eye.left && arm.right > eye.right
      })
    )
  })
  if (setup) assert.equal(await p.locator('#admin-confirm').getAttribute('type'), 'text')
  await p.locator('.reveal').click()
  assert.equal(await field.getAttribute('type'), 'password')
  await p.emulateMedia({ reducedMotion: 'reduce' })
  assert.ok(await cat.evaluate((el) => el.getAnimations({ subtree: true }).length === 0))
  await p.emulateMedia({ reducedMotion: 'no-preference' })
  await field.fill('')
  await p.setViewportSize({ width, height: 850 })
}

export async function checkProxyAuth(p, base, engine) {
  const toggle = p.locator('#proxy-auth-toggle')
  const save = p.locator('button[form="proxy-auth-form"]')
  const pwd = p.locator('#proxy-password')
  const repeat = p.locator('#proxy-password-repeat')
  const reuse = p.locator('#proxy-auth-use-new')
  const terminal = p.locator('.terminal code')
  const first = randomBytes(16).toString('hex')
  const second = randomBytes(16).toString('hex')
  const commit = async (enabled) => {
    const [response] = await Promise.all([
      p.waitForResponse(
        (r) => r.url() === base + 'api/action' && r.request().postDataJSON()?.action === 'proxy.auth'
      ),
      save.click(),
    ])
    assert.equal(response.status(), 200)
    const data = await response.json()
    assert.equal(data.running, true)
    assert.equal(data.proxyAuth, enabled)
    assert.equal(data.hasProxyPassword, true)
    assert.equal(data.engine, engine.toLowerCase())
    assert.equal(data.lastCheck, 0)
    await save.waitFor({ state: 'hidden' })
    assert.equal(await toggle.getAttribute('aria-checked'), String(enabled))
    const exposed =
      JSON.stringify(data) +
      (await p.evaluate(
        () => document.body.innerText + JSON.stringify(localStorage) + JSON.stringify(sessionStorage)
      ))
    assert.ok(!exposed.includes(first) && !exposed.includes(second))
  }
  assert.equal(await toggle.getAttribute('aria-checked'), 'false')
  await toggle.click()
  if (await reuse.count()) await reuse.check()
  await pwd.fill('short')
  await repeat.fill('short')
  await save.click()
  await p.locator('#proxy-auth-form [role="alert"]').waitFor()
  await pwd.fill(first)
  await repeat.fill(second)
  await save.click()
  await p.getByText('两次输入的密码不一致。').waitFor()
  await repeat.fill(first)
  await commit(true)
  await p.reload()
  await p.waitForSelector('#proxy-auth-change')
  assert.match(await terminal.innerText(), /--proxy-user nas/)
  assert.equal(await p.locator('.auth-details code').innerText(), 'nas')
  if (process.env.SCREENSHOTS && engine === 'Concord') {
    await toggle.evaluate((el) => el.scrollIntoView({ block: 'center' }))
    await p.screenshot({ path: join(process.env.SCREENSHOTS, 'proxy-auth.png') })
  }
  await p.goto(base + '#home')
  await p.locator('.hero .auth-badge').waitFor()
  await p.goto(base + '#settings')
  await p.locator('#proxy-auth-change').click()
  assert.equal(await pwd.inputValue(), '')
  await pwd.fill(second)
  await repeat.fill(second)
  await commit(true)
  await toggle.click()
  await commit(false)
  await toggle.click()
  assert.equal(await reuse.isChecked(), false)
  assert.equal(await pwd.count(), 0)
  await commit(true)
  await toggle.click()
  await commit(false)
  assert.doesNotMatch(await terminal.innerText(), /--proxy-user/)
}
