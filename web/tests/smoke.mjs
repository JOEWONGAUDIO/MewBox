import { checkLogin, checkProxyAuth } from './access.mjs'
import { checkModeChanges, mockEgress } from './egress.mjs'
import { checkSubscriptionSafety, checkDelayTimeout, checkDelayFeedback } from './probes.mjs'
import { checkUpdates } from './updates.mjs'
import { checkCardAppearance, readSubscriptionCats } from './appearance.mjs'
import './catalog.mjs'
import { checkPhrases, checkLanguages } from './languages.mjs'
import { strict as assert } from 'node:assert'
import { existsSync } from 'node:fs'
import { chromium } from 'playwright-core'

import { mkdtemp, readFile, rm, writeFile } from 'node:fs/promises'
import { join, resolve } from 'node:path'
import { tmpdir } from 'node:os'
import { spawn, spawnSync } from 'node:child_process'
import { randomBytes } from 'node:crypto'
import { createServer } from 'node:net'
import { once } from 'node:events'
import { setTimeout as sleep } from 'node:timers/promises'
async function port() {
  const server = createServer().listen(0, '127.0.0.1')
  await once(server, 'listening')
  const num = server.address().port
  server.close()
  return String(num)
}
const webPort = await port(),
  proxyPort = await port()
const base = 'http://127.0.0.1:' + webPort + '/'
const dir = await mkdtemp(join(tmpdir(), 'mewbox-ui-'))
const synology = process.env.VITE_TARGET === 'synology'
const native = synology || process.env.VITE_TARGET === 'fnos'
const target = native ? process.env.VITE_TARGET : 'docker'
const edition = synology ? 'DSM' : native ? 'fnOS' : 'Docker'
const product = 'MewBox'
const { version } = JSON.parse(await readFile(new URL('../package.json', import.meta.url), 'utf8'))
const dockerfile = await readFile(new URL('../../Dockerfile', import.meta.url), 'utf8')
const manifest = await readFile(new URL('../../packaging/fnos/manifest.in', import.meta.url), 'utf8')
assert.equal(
  dockerfile.match(/org\.opencontainers\.image\.version="([^"]+)"/)?.[1],
  version,
  'Docker version'
)
assert.equal(manifest.match(/^version=(.+)$/m)?.[1], version, 'fnOS version')
const binary = resolve('../.local/ui-test-bin')
const env = {
  ...process.env,
  WEB_PORT: webPort,
  MIXED_PORT: proxyPort,
  DATA_DIR: dir,
  LISTEN_LAN: '0',
  FPK_NATIVE: native ? '1' : '0',
}
const password = randomBytes(24).toString('base64url')
const username = native ? '' : 'MewBox 管理员'
const executablePath =
  process.env.CHROMIUM_EXECUTABLE ||
  [
    '/Applications/Chromium.app/Contents/MacOS/Chromium',
    '/Applications/Google Chrome.app/Contents/MacOS/Google Chrome',
    '/usr/bin/chromium',
    '/usr/bin/google-chrome',
  ].find(existsSync)
let browser, server
const errors = []
const catSelector = '.hero svg.proxy-cat[aria-hidden="true"]'
const titles = {
  home: '仪表盘',
  nodes: '代理节点',
  subs: '订阅管理',
  connections: '连接管理',
  rules: '分流规则',
  cores: '内核管理',
  logs: '运行日志',
  settings: '系统设置',
}
async function openPage(width, probeRequests = []) {
  const p = await browser.newPage({
    locale: 'zh-CN',
    viewport: { width, height: 850 },
    reducedMotion: 'no-preference',
  })
  p.setDefaultTimeout(9000)
  await mockEgress(p.context(), probeRequests)
  p.on('pageerror', (e) => errors.push(e.message))
  p.on('console', (m) => {
    if (m.location().url === base + 'api/egress' && m.text().includes('502 (Bad Gateway)')) return
    if (m.type() === 'error') errors.push(m.text())
  })
  p.on('request', (r) => {
    if (!r.url().startsWith(base) && !r.url().startsWith('data:'))
      errors.push('Unexpected request: ' + r.url())
  })
  await p.goto(base)
  await p.waitForSelector('#admin-pwd')
  assert.equal(await p.title(), product)
  assert.equal((await p.locator('.welcome .mark').textContent()).trim(), product)
  assert.ok(
    await p.evaluate(async () => {
      const logo = document.querySelector('.welcome .mark img')
      await logo.decode()
      return (
        logo.naturalWidth === 256 &&
        logo.naturalHeight === 256 &&
        logo.src.startsWith('data:image/png;base64,') &&
        ['icon', 'apple-touch-icon'].every(
          (rel) => document.querySelector(`link[rel="${rel}"]`)?.href === logo.src
        )
      )
    }),
    'The login icon and both browser icons must use the embedded PNG'
  )
  const first = !native && width === 320
  await checkLogin(p, width, first)
  assert.equal(await p.locator('.edition').innerText(), edition)
  assert.equal(await p.locator('#admin-username').count(), native ? 0 : 1)
  assert.equal(await p.locator('#admin-confirm').count(), Number(first))
  if (native) {
    await p.locator('.welcome summary').click()
    const help = await p.locator('.welcome .auth').innerText()
    await p.locator('.welcome summary').click()
    assert.match(help, synology ? /DSM 套件安装向导/ : /飞牛安装向导/)
    assert.doesNotMatch(help, /Docker|admin-password\.txt|挂载/)
  } else {
    assert.equal(await p.locator('.welcome summary').count(), 0)
  }
  const login = async () => {
    if (!native) await p.locator('#admin-username').fill(username)
    await p.locator('#admin-pwd').fill(password)
    await p.getByRole('button', { name: '登录', exact: true }).click()
  }
  if (first) {
    await p.locator('#admin-username').fill(username)
    await p.locator('#admin-pwd').fill(password)
    await p.locator('#admin-confirm').fill('wrong-for-this-test')
    await p.locator('.sign-in').click()
    await p.locator('#login-error').waitFor()
    assert.ok(!existsSync(join(dir, 'admin.json')))
    await p.locator('#admin-confirm').fill(password)
    const [created] = await Promise.all([
      p.waitForResponse(base + 'api/setup'),
      p.locator('.sign-in').click(),
    ])
    assert.equal(created.status(), 200)
    assert.ok((await created.json()).consentRequired)
    assert.ok(!existsSync(join(dir, 'admin-password.txt')))
    assert.ok(!(await readFile(join(dir, 'admin.json'), 'utf8')).includes(password))
  } else await login()
  if (width === 320) {
    const input = p.locator('#consent-phrase')
    const agree = p.getByRole('button', { name: '同意并进入' })
    await input.waitFor()
    await p.getByText(/代理端口默认无需认证.*可信的局域网/).waitFor()
    await p.locator('.notice li').filter({ hasText: 'ipnet.coffee' }).filter({ hasText: '自动' }).waitFor()
    assert.equal(await p.locator('.dashboard').count(), 0)
    assert.equal(await agree.isEnabled(), false)
    await input.fill('错误的文字')
    assert.equal(await agree.isEnabled(), false)
    await p.getByRole('button', { name: '退出登录' }).click()
    await p.locator('#admin-pwd').waitFor()
    if (!native) {
      assert.equal(await p.locator('#admin-confirm').count(), 0)
      if (process.env.SCREENSHOTS) {
        await p.setViewportSize({ width: 1280, height: 850 })
        await p.screenshot({ path: join(process.env.SCREENSHOTS, 'account.png') })
        await p.setViewportSize({ width, height: 850 })
      }
    }
    await login()
    await input.waitFor()
    await p.reload()
    await input.waitFor()
    assert.equal(await input.inputValue(), '')
    assert.equal(await p.evaluate(() => document.documentElement.scrollWidth > innerWidth), false)
    if (process.env.SCREENSHOTS) {
      await p.setViewportSize({ width: 1280, height: 850 })
      await p.screenshot({ path: join(process.env.SCREENSHOTS, 'consent.png') })
      await p.setViewportSize({ width, height: 850 })
    }
    await checkPhrases(p)
    assert.deepEqual(probeRequests, [], 'Probes must not run before the user has entered the dashboard')
    await input.fill('我知道需要自备节点')
    await agree.click()
  }
  await p.waitForSelector('.dashboard')
  await p.locator('.egress-ip').waitFor()
  assert.equal(await p.locator('.brand strong').textContent(), product)
  assert.ok(
    await p.evaluate(
      () => document.querySelector('.brand img').src === document.querySelector('link[rel="icon"]').href
    )
  )
  assert.equal(await p.locator('.foot-row small').textContent(), product + ' · v' + version)
  return p
}

async function checkSidebarVersion(p) {
  const url = base + 'api/state'
  const response = await p.request.get(url, { headers: { 'X-MewBox': 'panel' } })
  const snapshot = await response.json()
  assert.equal(snapshot.appVersion, version, 'Server version must match the package')
  const footer = p.locator('.sidebar .foot-row')
  const about = p.locator('.settings .about:last-child')
  await about.getByRole('heading', { name: '关于 MewBox' }).waitFor()
  await about.getByText('JoeWongAudio', { exact: true }).waitFor()
  assert.equal(await about.locator('.pill').innerText(), 'v' + version)
  const repo = 'https://github.com/JOEWONGAUDIO/MewBox'
  for (const [label, href] of [
    ['GitHub 项目', repo],
    ['查看更新', repo + '/releases'],
  ]) {
    const link = about.getByRole('link', { name: label })
    assert.equal(await link.getAttribute('href'), href)
    assert.equal(await link.getAttribute('target'), '_blank')
    assert.match(await link.getAttribute('rel'), /noreferrer/)
  }
  // Simulate a service upgrade and a legacy server without reloading the tab.
  const mock = (route) => route.fulfill({ json: snapshot })
  await p.route(url, mock)
  try {
    snapshot.appVersion = '9.8.7'
    await footer.getByText(product + ' · v9.8.7', { exact: true }).waitFor()
    await about.getByText('v9.8.7', { exact: true }).waitFor()
    delete snapshot.appVersion
    await footer.getByText(product + ' · v' + version, { exact: true }).waitFor()
    await about.getByText('v' + version, { exact: true }).waitFor()
  } finally {
    await p.unroute(url, mock)
  }
  console.log(edition + ' sidebar and About versions, links, live update and fallback OK')
}

async function checkAppearance(p) {
  const selected = p.locator('input[name=theme]:checked')
  const system = async (colorScheme) => {
    await p.emulateMedia({ colorScheme })
    await p.waitForFunction((value) => document.documentElement.dataset.theme === value, colorScheme)
    assert.equal(await selected.inputValue(), 'system')
  }
  await system('dark')
  await p.locator('.interval label').filter({ hasText: '1 秒' }).first().click()
  await p.reload()
  await selected.waitFor({ state: 'attached' })
  assert.equal(await p.locator('html').getAttribute('data-theme'), 'dark')
  await system('light')
  await p.locator('.themes label').filter({ hasText: '浅色' }).click()
  await p.emulateMedia({ colorScheme: 'dark' })
  await p.reload()
  await selected.waitFor({ state: 'attached' })
  assert.equal(await selected.inputValue(), 'light')
  assert.equal(await p.locator('html').getAttribute('data-theme'), 'light')
  await p.locator('.themes label').filter({ hasText: '跟随系统' }).click()
  await system('dark')
  await system('light')
}

async function checkMemoryDisplay(p) {
  const url = base + 'api/state'
  const card = p.locator('.stat').filter({ hasText: '内存占用' })
  const value = card.locator('.val')
  const snapshot = await (await p.request.get(url, { headers: { 'X-MewBox': 'panel' } })).json()
  assert.ok(snapshot.running)
  // Exercise the UI independently of the OS running the browser tests.
  const mock = (route) => route.fulfill({ json: snapshot })
  await p.route(url, mock)
  try {
    Object.assign(snapshot, { memory: 48 * 1024 * 1024, sampledAt: Date.now(), stale: false })
    await value.filter({ hasText: /48\.0\s*MB/ }).waitFor()
    snapshot.memory = 0
    snapshot.sampledAt++
    await value.filter({ hasText: '—' }).waitFor()
    assert.equal(await card.locator(':scope > svg').count(), 0)
  } finally {
    await p.unroute(url, mock)
  }
}

async function layouts() {
  const p = await openPage(320)
  const failures = []
  for (const [route, title] of Object.entries(titles)) {
    await p.goto(base + '#' + route)
    await p.getByRole('heading', { name: title, exact: true, level: 1 }).waitFor()
    assert.equal(await p.title(), title + ' · ' + product)
    if (native)
      assert.doesNotMatch(await p.locator('main').innerText(), /Docker|容器|端口映射|admin-password\.txt/)
    if (synology) assert.doesNotMatch(await p.locator('main').innerText(), /飞牛|fnOS/)
    for (const width of [320, 360, 390, 768, 826, 960, 961, 1024, 1280, 1440]) {
      await p.setViewportSize({ width, height: 850 })
      const issues = await p.evaluate((selector) => {
        const problems = []
        if (document.documentElement.scrollWidth > innerWidth) problems.push('horizontal overflow')
        if (document.querySelector('.dashboard')) {
          const cats = document.querySelectorAll(selector)
          const rect = cats[0]?.getBoundingClientRect()
          if (cats.length !== 1 || !rect?.width || !rect.height) {
            problems.push('missing or duplicate proxy cat')
          } else {
            for (const control of document.querySelectorAll('.hero .power-line, .hero .hero-meta button')) {
              const box = control.getBoundingClientRect()
              const dx = Math.min(box.right, rect.right) - Math.max(box.left, rect.left)
              const dy = Math.min(box.bottom, rect.bottom) - Math.max(box.top, rect.top)
              if (dx > 0.5 && dy > 0.5)
                problems.push('proxy cat overlaps ' + (control.ariaLabel || control.className))
            }
          }
        }
        for (const row of document.querySelectorAll('tbody tr')) {
          const cells = Array.from(row.querySelectorAll('.metric'), (el) => el.getBoundingClientRect())
          if (cells.some((c, i) => i > 0 && c.left < cells[i - 1].right - 1)) {
            problems.push('connection metrics overlap')
            break
          }
        }
        return problems
      }, catSelector)
      if (issues.length) failures.push({ route, width, issues })
    }
  }
  await checkSidebarVersion(p)
  await checkAppearance(p)
  await checkUpdates(p, base)
  await checkCardAppearance(p, base, target)
  await p.close()
  assert.deepEqual(failures, [])
  console.log('Layout OK: 8 pages × 10 widths')
}

async function setAutoStart(p, enabled, running) {
  const toggle = (checked) => p.getByRole('switch', { name: '开机后自动开启代理', checked })
  const [response] = await Promise.all([
    p.waitForResponse(
      (r) => r.url() === base + 'api/action' && r.request().postDataJSON()?.action === 'autostart'
    ),
    enabled ? toggle(false).press('Space') : toggle(true).click(),
  ])
  assert.ok(response.ok())
  assert.equal(response.request().postDataJSON().enabled, enabled)
  const saved = await response.json()
  assert.equal(saved.autoStart, enabled)
  assert.equal(saved.running, running)
  await toggle(enabled).waitFor()
  await p.reload()
  await toggle(enabled).waitFor()
  assert.ok(await p.evaluate(() => !JSON.stringify(localStorage).includes('autoStart')))
}

async function deviceAccess(p, engine) {
  const card = p.locator('section[aria-labelledby="access-title"]')
  const click = (name) => card.getByRole('button', { name, exact: true }).click()
  const endpoint = '127.0.0.1:' + proxyPort
  const url = 'http://check.mewbox.test/'
  await card.getByText(engine + ' 运行中').waitFor()
  if (!native) assert.match(await card.innerText(), /7890\/TCP.*9090\/TCP/)
  await setAutoStart(p, false, true)
  await card.getByText(engine + ' 运行中').waitFor()
  // The server uses random ports and shares saved display settings across viewports.
  const hostInput = p.getByLabel('NAS 地址')
  const portInput = p.getByLabel('混合端口')
  assert.equal(await portInput.isEditable(), !native)
  if (native) {
    assert.equal(await portInput.inputValue(), proxyPort)
    await p.getByText(synology ? /DSM 套件的代理端口固定为 7890/ : /飞牛应用设置/).waitFor()
  } else await portInput.fill(proxyPort)
  if (!native || (await hostInput.inputValue()) !== '127.0.0.1') {
    await hostInput.fill('')
    await p.getByRole('button', { name: '保存地址' }).click()
  }
  await card.getByText(endpoint, { exact: true }).waitFor()
  await card.getByText(/当前是回环地址/).waitFor()
  await click('应用')
  assert.deepEqual(await card.locator('.app-fields dd').allTextContents(), ['127.0.0.1', proxyPort])
  await card.getByText(/只需填写地址和端口/).waitFor()
  await card.getByText('无法联网怎么排查？').click()
  await card.getByText('接入测试成功但网站打不开').waitFor()
  await click('电脑')
  await card.getByText(/在系统网络设置中/).waitFor()
  await click('手机')
  await card.getByText(/Wi-Fi/).waitFor()
  await click('SOCKS5')
  const command = `curl -q --noproxy "" --proxy "socks5h://${endpoint}" --max-time 12 --fail ${url}`
  // Verify the copy action without touching the desktop clipboard or logging the copied value.
  await p.evaluate((expected) => {
    Object.defineProperty(navigator, 'clipboard', {
      configurable: true,
      value: {
        writeText: async (text) => {
          window.copiedExpectedCommand = text === expected
        },
      },
    })
  }, command)
  await click('复制测试命令')
  assert.ok(await p.evaluate(() => window.copiedExpectedCommand))
  await p.evaluate(() => {
    delete navigator.clipboard
  })
  await click('HTTP')
  assert.ok((await card.locator('.terminal code').innerText()) === command.replace('socks5h:', 'http:'))
  const link = card.getByRole('link', { name: '打开测试页' })
  assert.equal(await link.getAttribute('href'), url)
  assert.equal(await link.getAttribute('referrerpolicy'), 'no-referrer')

  const headers = { 'X-MewBox': 'panel' }
  const before = await p.request.get(base + 'api/state', { headers })
  const { lastCheck, nativePort, port } = await before.json()
  assert.equal(nativePort ?? 0, native ? Number(proxyPort) : 0)
  assert.equal(port, Number(proxyPort))
  const result = card.getByRole('status')
  if (!lastCheck) await result.filter({ hasText: '尚未收到设备测试请求' }).waitFor()
  const retired = await p.request.post(base + 'api/proxy-password', { headers, data: {} })
  assert.equal(retired.status(), 404)
  await retired.dispose()
  // Each device starts without credentials or an admin session. Check both mixed-port protocols.
  let previous = lastCheck
  for (const scheme of ['http', 'socks5']) {
    const locale = scheme === 'http' ? 'zh-CN' : 'en-US'
    const device = await browser.newContext({ locale, proxy: { server: scheme + '://' + endpoint } })
    try {
      await device.route('**/*', (route) =>
        route.request().url() === url ? route.continue() : route.abort()
      )
      const tab = await device.newPage()
      tab.setDefaultTimeout(9000)
      const response = await tab.goto(url)
      assert.equal(response?.status(), 200)
      await tab
        .getByRole('heading', {
          name: scheme === 'http' ? '设备已接入 NAS 代理' : 'Connected to the NAS proxy',
        })
        .waitFor()
      assert.equal(response.headers()['content-language'], scheme === 'http' ? 'zh-CN' : 'en')
      assert.doesNotMatch(await tab.locator('body').innerText(), /通过代理认证/)
      assert.ok((await tab.title()).endsWith(product))
    } finally {
      await device.close()
    }
    const poll = await p.waitForResponse(
      async (r) => r.url() === base + 'api/state' && r.ok() && (await r.json()).lastCheck > previous
    )
    previous = (await poll.json()).lastCheck
    await result
      .filter({ hasText: new RegExp('最近通过.*' + scheme.toUpperCase() + '.*127\\.0\\.0\\.1') })
      .waitFor()
  }
  await checkProxyAuth(p, base, engine)
  console.log(engine + ' device check and optional authentication OK')
}

async function uriSubscription(p) {
  const click = (name) => p.getByRole('button', { name, exact: true }).click()
  const save = () => p.locator('button[form="subscription-form"]').click()
  const links = [
    'trojan://uri-test-only@edge.example:443?security=tls#URI-A',
    'ss://aes-128-gcm:uri-test-only@edge.example:8443#URI-B',
  ]
  const card = p.getByRole('article', { name: '链接线路' })
  await click('添加订阅')
  await p.getByLabel('订阅名称', { exact: true }).fill('链接线路')
  await click('Base64 / URI')
  await p.locator('#paste-profile').fill(links.join('\n'))
  await save()
  await card.getByText('2 个节点').waitFor()
  await card.getByRole('button', { name: '重新导入' }).click()
  await click('Base64 / URI')
  const encoded = Buffer.from(links[1]).toString('base64')
  await p.locator('#subscription-form input[type=file]').setInputFiles({
    name: 'links.b64',
    mimeType: 'text/plain',
    buffer: Buffer.from(encoded),
  })
  await p.waitForFunction((text) => document.querySelector('#paste-profile')?.value === text, encoded)
  await save()
  await card.getByText('1 个节点').waitFor()
  await p.reload()
  await card.getByText('1 个节点').waitFor()
  assert.ok(
    await p.evaluate((text) => {
      const visible = document.body.innerText + JSON.stringify(localStorage) + JSON.stringify(sessionStorage)
      return !visible.includes('uri-test-only') && !visible.includes(text)
    }, encoded)
  )
  await click('删除订阅 链接线路')
  await p.locator('dialog .danger').click()
  await p.getByText('添加第一份订阅').waitFor()
}

async function interactions(width) {
  const probeRequests = []
  const p = await openPage(width, probeRequests)
  const state = async () =>
    (await p.request.get(base + 'api/state', { headers: { 'X-MewBox': 'panel' } })).json()
  const button = (name) => p.getByRole('button', { name, exact: true })
  const act = async (name) => button(name).click()
  const confirm = async (cls = 'primary') => p.locator('dialog .' + cls).click()
  const go = async (route) => {
    if (width <= 960) await act('更多')
    await p.locator('nav button[title="' + titles[route] + '"]').click()
    await p.getByRole('heading', { level: 1, name: titles[route] }).waitFor()
  }
  const home = async () => (width <= 960 ? act('首页') : go('home'))
  const hero = () => p.locator('.hero-meta').innerText()
  const cat = p.locator(catSelector)
  const progress = () => cat.evaluate((node) => Number(node.dataset.progress))
  const egress = p.locator('.hero .egress')
  const proxyIP = egress.locator('.egress-ip').filter({ hasText: '203.0.113.16' })
  const directIP = egress.locator('.egress-ip').filter({ hasText: '2001:db8:' })

  // Start observing before the action so even a slow test driver captures intermediate frames.
  async function catChange(from, to, trigger, reduced = false) {
    const trace = await cat.evaluateHandle((node) => {
      const values = [Number(node.dataset.progress)]
      const observer = new MutationObserver(() => values.push(Number(node.dataset.progress)))
      observer.observe(node, { attributeFilter: ['data-progress'] })
      return { node, observer, values }
    })
    await trigger()
    await p.waitForFunction(
      ([selector, end]) => Number(document.querySelector(selector)?.dataset.progress) === end,
      [catSelector, to]
    )
    const values = await cat.evaluate((current, record) => {
      record.observer.disconnect()
      return current === record.node ? record.values : null
    }, trace)
    await trace.dispose()
    assert.ok(values, 'The proxy cat SVG was replaced during the action')
    assert.equal(values[0], from)
    assert.equal(values.at(-1), to)
    assert.ok(values.every((v) => v >= 0 && v <= 1))
    const inBetween = values.some((v) => v > 0 && v < 1)
    if (from === to) assert.ok(values.every((v) => v === from))
    else assert.equal(inBetween, !reduced, 'Unexpected proxy cat transition')
  }

  const capture = async (name) => {
    if (process.env.SCREENSHOTS) {
      await p.mouse.move(1, 1)
      await p.locator('.toast').waitFor({ state: 'hidden' })
      await p.waitForTimeout(240)
      await p.screenshot({ path: join(process.env.SCREENSHOTS, width + '-' + name + '.png') })
    }
  }
  assert.equal(await progress(), 0)
  await directIP.waitFor()
  await capture('empty')
  assert.deepEqual(probeRequests, [false])
  assert.equal(await egress.getByRole('button', { name: /查询/ }).count(), 0)
  await egress.getByText('未知', { exact: true }).waitFor()
  assert.equal(await p.evaluate(() => document.documentElement.scrollWidth > innerWidth), false)
  await go('settings')
  await checkDelayTimeout(p, base)
  await setAutoStart(p, true, false)
  assert.match(
    await p.locator('#startup-help').innerText(),
    synology ? /DSM 套件中心/ : native ? /飞牛系统/ : /容器/
  )
  await capture('settings')
  await home()
  await act('导入订阅')
  await button('添加订阅').first().click()
  await p.locator('dialog input[type=text]').first().fill('家庭线路')
  const interval = p.getByLabel('更新周期（小时）')
  assert.equal(await interval.inputValue(), '24')
  await interval.fill('0')
  assert.equal(await interval.evaluate((el) => el.checkValidity()), false)
  await interval.fill('6')
  await capture('interval')
  const auto = p.getByRole('checkbox', { name: '自动更新' })
  await auto.uncheck()
  assert.equal(await interval.count(), 0)
  await auto.check()
  assert.equal(await interval.inputValue(), '6')
  await act('Clash YAML')
  assert.equal(await interval.count(), 0)
  const routeName = '日本 02 东京 · 流媒体'
  const yaml = [
    'proxies:',
    ' - {name: 香港 01, type: http, server: 10.0.0.20, port: 9000}',
    ` - {name: ${routeName}, type: http, server: 10.0.0.21, port: 9001, password: sample-secret}`,
    ' - {name: 新加坡 03 家庭备用线路 · 高速流媒体专线, type: socks5, server: 10.0.0.22, port: 9002}',
  ].join('\n')
  await capture('import')
  await p.locator('#paste-profile').fill(yaml)
  await confirm()
  await p.locator('article.sub').waitFor()
  const created = await state()
  assert.equal(created.subs.length, 1)
  assert.equal(created.subId, created.subs[0].id)
  const savedCats = await readSubscriptionCats(p, 'article.sub', created.subs)
  await home()
  assert.deepEqual(await readSubscriptionCats(p, '.usage .plan', created.subs), savedCats)
  await catChange(0, 1, () => act('启动代理'))
  await button('停止代理').waitFor()
  await proxyIP.waitFor()
  assert.equal(probeRequests.at(-1), true)
  if (width > 960) {
    await checkMemoryDisplay(p)
    await go('settings')
    await deviceAccess(p, 'Concord')
    await home()
  }
  await p.getByLabel('流量时间范围').selectOption('300')
  await act('更换当前节点')
  await act('选择 ' + routeName)
  await p.locator('.node.selected').filter({ hasText: '日本 02' }).waitFor()
  const lines = await p
    .locator('.select-node b')
    .filter({ hasText: '新加坡 03' })
    .evaluate((el) => el.getBoundingClientRect().height / parseFloat(getComputedStyle(el).lineHeight))
  assert.ok(Math.abs(lines - 2) < 0.1, 'Expected the long node name to occupy two lines')
  await capture('nodes')
  await checkDelayFeedback(p, base)
  await act('收藏 ' + routeName)
  await p.locator('.star.starred').waitFor()
  await go('cores')
  const cards = p.locator('.cards .engine')
  assert.deepEqual(await cards.locator('h2').allTextContents(), ['Concord', 'Mihomo'])
  assert.equal(await p.locator('.engine.selected h2').textContent(), 'Concord')
  const [firstBox, secondBox] = await Promise.all([cards.first().boundingBox(), cards.last().boundingBox()])
  if (width > 720) assert.ok(firstBox.x < secondBox.x && firstBox.y === secondBox.y)
  else assert.ok(firstBox.y < secondBox.y)
  await act('查看版本信息')
  assert.deepEqual(await p.locator('dialog .split b').allTextContents(), ['Concord', 'Mihomo'])
  assert.match(
    await p.locator('dialog').innerText(),
    synology ? /DSM 套件中心更新 MewBox/ : native ? /MewBox/ : /Docker 镜像/
  )
  await p.keyboard.press('Escape')
  await act('切换至 Mihomo')
  await p.keyboard.press('Escape')
  assert.match(await p.locator('.overview').innerText(), /Concord/)
  await act('切换至 Mihomo')
  await confirm()
  await p.locator('.overview').filter({ hasText: 'Mihomo' }).waitFor()
  await p.reload()
  assert.match(await p.locator('.overview').innerText(), /Mihomo[\s\S]*日本 02/)
  if (width <= 960) {
    await go('settings')
    await deviceAccess(p, 'Mihomo')
  }
  await home()
  assert.equal(await progress(), 1)
  assert.ok((await hero()).includes(routeName))
  if (width > 960) {
    const node = p.locator('.hero-meta .route').first()
    assert.ok(
      await node.evaluate((el) => el.scrollWidth <= el.clientWidth && el.scrollHeight <= el.clientHeight + 1),
      'Expected the dashboard to fit the selected node name'
    )
  }
  await p.waitForFunction(() => document.querySelector('.rate b')?.textContent !== '—')
  assert.equal((await p.locator('.hero .power-line h2').innerText()).trim(), '运行中')
  await proxyIP.waitFor()
  await capture('home')
  await egress.getByText('住宅', { exact: true }).waitFor()
  assert.match(await egress.innerText(), /203\.0\.113\.16/)
  assert.match(await egress.innerText(), /Example Broadband/)
  const count = probeRequests.length
  await p.waitForResponse(base + 'api/state')
  assert.equal(probeRequests.length, count, 'Routine traffic refresh must not trigger another IP lookup')
  await capture('egress')
  await checkModeChanges(p, base)
  await p.locator('.hero-meta').filter({ hasText: '日本 02' }).waitFor()
  await catChange(1, 1, async () => {
    await act('停止代理')
    await act('取消')
    await p.locator('dialog').waitFor({ state: 'hidden' })
  })
  const stop = async () => {
    await act('停止代理')
    await confirm('danger')
  }
  await catChange(1, 0, stop)
  await button('启动代理').waitFor()
  await directIP.waitFor()
  assert.equal(probeRequests.at(-1), false)
  await capture('stopped')
  if (width <= 960) {
    await p.emulateMedia({ reducedMotion: 'reduce' })
    await catChange(0, 1, () => act('启动代理'), true)
    await catChange(1, 0, stop, true)
    await p.emulateMedia({ reducedMotion: 'no-preference' })
  }
  await go('rules')
  await act('添加规则')
  await p.locator('dialog input.field').fill('demo.example')
  await confirm()
  await act('删除规则 demo.example')
  await confirm('danger')
  await button('删除规则 demo.example').waitFor({ state: 'hidden' })
  await go('logs')
  // Switching languages must not translate user data, change the route,
  // mutate the configuration or leave existing events in the old locale.
  const before = await state()
  await go('settings')
  await p.selectOption('[data-testid=language-select]', 'en')
  await p.goto(base + '#logs')
  await p.locator('ol code').filter({ hasText: 'Selected proxy: 日本 02' }).first().waitFor()
  assert.match(await p.locator('ol').innerText(), /Subscription #\d+ · Imported: 3 · Skipped: 0/)
  await p.goto(base + '#subs')
  await p.locator('article.sub').filter({ hasText: '家庭线路' }).waitFor()
  await p.goto(base + '#settings')
  await p.selectOption('[data-testid=language-select]', 'system')
  const after = await state()
  assert.equal(after.revision, before.revision)
  assert.deepEqual(after.subs[0].avatar, created.subs[0].avatar)
  assert.deepEqual(after.rules, before.rules)
  assert.deepEqual(after.subs, before.subs)
  await go('logs')
  await act('暂停更新')
  await act('继续更新')
  await act('清空')
  await confirm('danger')
  await p.getByText('暂无日志').waitFor()
  await go('settings')
  assert.equal(await p.getByRole('link', { name: '打开测试页' }).count(), 0)
  const addr = width > 960 ? '192.168.100.215' : '192.168.100.216'
  await p.getByLabel('NAS 地址').fill(addr)
  await act('保存地址')
  await p.locator('code').filter({ hasText: addr }).first().waitFor()
  assert.doesNotMatch(await p.locator('main').innerText(), /代理凭据|显示代理密码/)
  assert.equal(await p.locator('button[aria-label*="代理密码"]').count(), 0)
  await act('切换到深色')
  await p.reload()
  await home()
  assert.ok((await hero()).includes(addr + ':' + proxyPort))
  assert.equal(await p.locator('.hero .auth-badge').count(), 0)
  assert.equal(await p.locator('html').getAttribute('data-theme'), 'dark')
  const preferences = `mewbox.${target}.preferences`
  assert.equal(await p.evaluate((key) => JSON.parse(localStorage.getItem(key))?.theme, preferences), 'dark')
  assert(!(await p.evaluate(() => JSON.stringify(localStorage).includes('sample-secret'))))
  await go('subs')
  await act('删除订阅 家庭线路')
  await confirm('danger')
  await p.getByText('添加第一份订阅').waitFor()
  await uriSubscription(p)
  await checkSubscriptionSafety(p, base)
  await go('cores')
  await act('切换至 Concord')
  await confirm()
  await p.locator('.overview').filter({ hasText: 'Concord' }).waitFor()
  await go('settings')
  if (width <= 960) {
    await act('修改管理密码')
    const fields = p.locator('#change-password input')
    const replacement = 'new-credential-for-test'
    await fields.first().fill(replacement)
    await fields.last().fill(replacement)
    await confirm()
    if (!native) await p.locator('#admin-username').fill(username)
    await p.locator('#admin-pwd').fill(replacement)
    await act('登录')
    await p.locator('.layout .topbar').waitFor()
  }
  const headerLogout = p.locator('.topbar').getByRole('button', { name: '退出登录' })
  await headerLogout.click()
  const dialog = p.getByRole('dialog', { name: '确认退出登录？' })
  await dialog.getByText(/代理服务不受影响/).waitFor()
  assert.equal(await dialog.getByRole('button', { name: '系统设置' }).count(), 0)
  await dialog.getByRole('button', { name: '取消' }).click()
  await dialog.waitFor({ state: 'hidden' })
  if (width > 960) await p.locator('.account .logout').click()
  else await headerLogout.click()
  await dialog.getByRole('button', { name: '退出登录' }).click()
  await p.locator('#admin-pwd').waitFor()
  await p.close()
  console.log('Interactive flows OK at ' + width + 'px')
}
try {
  if (native) {
    const init = spawnSync(binary, ['init-admin'], { env, input: password, timeout: 10000 })
    assert.equal(init.status, 0, 'Unable to initialize the installation password')
  }
  // Keep scheduled checks offline even after consent and during long browser runs.
  const checkedAt = Date.now()
  await writeFile(
    join(dir, 'updates.json'),
    JSON.stringify({ frequency: 'weekly', latest: version, ignored: '', checkedAt, attemptedAt: checkedAt })
  )
  browser = await chromium.launch({ executablePath, headless: true })
  server = spawn(binary, ['serve'], { env, stdio: ['ignore', 'ignore', 'inherit'] })
  for (let i = 0; i < 120; i++) {
    try {
      if ((await fetch(base + 'healthz')).ok) break
    } catch {}
    await sleep(100)
  }
  const passwordFile = join(dir, 'admin-password.txt')
  assert.ok(!existsSync(join(dir, 'proxy-password.txt')))
  assert.ok(!existsSync(passwordFile))
  assert.equal(existsSync(join(dir, 'admin.json')), native)
  if (process.env.SCREENSHOTS) {
    const p = await browser.newPage({ locale: 'zh-CN', viewport: { width: 1280, height: 850 } })
    await mockEgress(p.context())
    await p.goto(base)
    await p.waitForSelector('#admin-pwd')
    await p.screenshot({ path: join(process.env.SCREENSHOTS, 'login.png') })
    await p.locator('.reveal').click()
    await p.waitForTimeout(580)
    await p.screenshot({ path: join(process.env.SCREENSHOTS, 'covered.png') })
    await p.locator('.reveal').click()
    await p.setViewportSize({ width: 390, height: 844 })
    await p.waitForTimeout(580)
    await p.screenshot({ path: join(process.env.SCREENSHOTS, 'login-mobile.png') })
    await p.close()
  }
  await layouts()
  await checkLanguages(browser, base, password, Object.keys(titles), errors, username, target)
  for (const width of [1280, 390]) await interactions(width)
  assert.deepEqual(errors, [])
  console.log('No unexpected browser errors or external requests')
} finally {
  await browser?.close()
  if (server?.exitCode === null) {
    server.kill()
    await once(server, 'exit')
  }
  await rm(dir, { recursive: true, force: true })
}
