import { strict as assert } from 'node:assert'
import { join } from 'node:path'
import { mockEgress } from './egress.mjs'

const picker = '[data-testid="language-select"]'
const settings = { 'zh-CN': '系统设置', 'zh-TW': '系統設定', en: 'Settings', ja: '設定', ko: '시스템 설정' }
const phrases = {
  'zh-TW': '我知道需要自備節點',
  en: 'I need my own nodes',
  ja: 'ノードは自分で用意します',
  ko: '노드는 직접 준비합니다',
}
async function hasLanguage(p, code) {
  await p.waitForFunction((lang) => document.documentElement.lang === lang, code)
}
async function simulateSystem(p, languages) {
  await p.evaluate((list) => {
    Object.defineProperty(navigator, 'languages', { configurable: true, value: list })
    window.dispatchEvent(new Event('languagechange'))
  }, languages)
}
export async function checkPhrases(p) {
  const input = p.locator('#consent-phrase')
  const button = p.locator('.notice [type=submit]')
  for (const [lang, phrase] of Object.entries(phrases)) {
    await p.selectOption(picker, lang)
    await hasLanguage(p, lang)
    assert.equal(await p.locator('label[for=consent-phrase] strong').textContent(), phrase)
    assert.equal(await input.inputValue(), '')
    assert.ok(await button.isDisabled())
    await input.fill(phrase)
    assert.ok(await button.isEnabled())
    assert.ok(await p.evaluate(() => document.documentElement.scrollWidth <= innerWidth))
  }
  await p.selectOption(picker, 'system')
  await hasLanguage(p, 'zh-CN')
}

export async function checkLanguages(browser, base, password, routes, errors, username, target) {
  for (const [requested, expected] of [
    ['zh-HK', 'zh-TW'],
    ['ja-JP', 'ja'],
    ['ko-KR', 'ko'],
    ['fr-FR', 'en'],
  ]) {
    const p = await browser.newPage({ locale: requested, viewport: { width: 320, height: 760 } })
    await mockEgress(p.context())
    p.setDefaultTimeout(7000)
    await p.goto(base)
    await p.waitForSelector('#admin-pwd')
    await hasLanguage(p, expected)
    assert.equal(await p.inputValue(picker), 'system')
    assert.ok(await p.evaluate(() => document.documentElement.scrollWidth <= innerWidth))
    await p.close()
  }

  const context = await browser.newContext({ locale: 'en-US', viewport: { width: 1280, height: 850 } })
  await mockEgress(context)
  const p = await context.newPage()
  p.setDefaultTimeout(8000)
  p.on('pageerror', (e) => errors.push(e.message))
  const changes = []
  p.on('request', (r) => {
    if (!r.url().startsWith(base) && !r.url().startsWith('data:'))
      errors.push('Unexpected request: ' + r.url())
    if (r.url() === base + 'api/action') changes.push(r.url())
  })
  await p.goto(base)
  await p.waitForSelector('#admin-pwd')
  await hasLanguage(p, 'en')
  await simulateSystem(p, ['de-DE', 'zh-Hant', 'en'])
  await hasLanguage(p, 'zh-TW')
  await simulateSystem(p, ['zh-Hans-HK'])
  await hasLanguage(p, 'zh-CN')
  await p.selectOption(picker, 'en')
  await p.reload()
  await p.waitForSelector('#admin-pwd')
  assert.equal(await p.inputValue(picker), 'en')
  const savedLanguages = await p.evaluate(() =>
    Object.keys(localStorage).filter((key) => /^mewbox\..+\.language$/.test(key))
  )
  assert.deepEqual(savedLanguages, [`mewbox.${target}.language`])
  if (username) await p.fill('#admin-username', username)
  await p.fill('#admin-pwd', 'incorrect-test-password')
  await p.click('button[type=submit]')
  await p.getByText(username ? 'Incorrect admin username or password' : 'Incorrect admin password').waitFor()
  await p.selectOption(picker, 'ja')
  await p
    .getByText(username ? '管理者名またはパスワードが正しくありません' : '管理パスワードが正しくありません')
    .waitFor()
  await p.fill('#admin-pwd', password)
  await p.click('button[type=submit]')
  await p.waitForSelector('.dashboard')
  const get = async (route) => {
    await p.goto(base + '#' + route)
    await p.waitForFunction(
      (r) =>
        location.hash === '#' + r &&
        !!document.querySelector('.topbar h1') &&
        document.title.startsWith(document.querySelector('.topbar h1').textContent),
      route
    )
    await p.evaluate(
      () => new Promise((resolve) => requestAnimationFrame(() => requestAnimationFrame(resolve)))
    )
  }
  await get('settings')
  const tab = await p.context().newPage()
  await tab.goto(base)
  await tab.waitForSelector('.dashboard')
  const issues = []
  for (const [lang, title] of Object.entries(settings)) {
    await get('settings')
    await p.selectOption(picker, lang)
    await hasLanguage(p, lang)
    await hasLanguage(tab, lang)
    assert.equal(await p.locator('.topbar h1').innerText(), title)
    assert.equal(await p.title(), title + ' · MewBox')
    assert.equal(await p.locator(picker + ' option').count(), 6)
    for (const route of routes) {
      await get(route)
      if (route === 'home') await p.locator('.egress-ip').waitFor()
      for (const width of [320, 390, 1024, 1280]) {
        await p.setViewportSize({ width, height: 850 })
        const problems = await p.evaluate((lang) => {
          const found = []
          if (document.documentElement.scrollWidth > innerWidth) found.push('horizontal overflow')
          if (lang === 'en') {
            const main = document.body.cloneNode(true)
            main.querySelectorAll('option,script,style,svg').forEach((el) => el.remove())
            const untranslated = main.textContent.match(/[\u3400-\u9fff]+/g)
            if (untranslated) found.push(...untranslated.slice(0, 5))
          }
          const labels = Array.from(document.querySelectorAll('button,input,select'), (e) =>
            [e.title, e.placeholder, e.ariaLabel].join(' ')
          ).join(' ')
          if (lang === 'en' && /[\u3400-\u9fff]/.test(labels))
            found.push('untranslated label', labels.slice(0, 160))
          if (/\{\w+\}/.test(document.body.innerText)) found.push('placeholder')
          return found
        }, lang)
        if (problems.length) issues.push({ lang, route, width, problems })
        if (process.env.SCREENSHOTS && ['settings', 'home'].includes(route) && [1280, 390].includes(width)) {
          await p.screenshot({
            path: join(process.env.SCREENSHOTS, lang + '-' + width + '-' + route + '.png'),
          })
        }
      }
    }
  }
  await get('settings')
  await simulateSystem(p, ['zh-TW'])
  assert.equal(await p.inputValue(picker), 'ko')
  await hasLanguage(p, 'ko')
  await p.selectOption(picker, 'system')
  await hasLanguage(p, 'zh-TW')
  await simulateSystem(p, ['en-GB'])
  await hasLanguage(p, 'en')
  await p.reload()
  await p.waitForSelector(picker)
  assert.equal(await p.inputValue(picker), 'system')
  assert.deepEqual(changes, [])
  assert.deepEqual(issues, [])
  await tab.close()
  await context.close()
  console.log('Language detection, fallback, live switching, storage and 5 locales × 8 pages × 4 widths OK')
}
