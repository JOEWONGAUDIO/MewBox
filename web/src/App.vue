<script setup lang="ts">
import { t } from './i18n'
import { ref, watch, watchEffect } from 'vue'
import {
  LayoutDashboard,
  Globe2,
  FolderClosed,
  Cable,
  ListFilter,
  Cpu,
  ScrollText,
  Settings2,
  Bell,
  Moon,
  Sun,
  Menu,
  X,
  Activity,
  Check,
  CircleAlert,
  Server,
  ChevronRight,
  Ellipsis,
  PanelLeftClose,
  PanelLeftOpen,
} from 'lucide-vue-next'
import {
  state,
  action,
  now,
  isDark,
  authenticated,
  consentRequired,
  logout,
  message,
  toastFailed,
  pages,
  page,
  navigate,
  unread,
  subscription,
  remaining,
  type Page,
} from './store'
import { appName, appVersion } from './platform'
import icon from './brand.png'
import Modal from './components/Modal.vue'
import Login from './components/Login.vue'
import Consent from './components/Consent.vue'
import Dashboard from './pages/Dashboard.vue'
import Nodes from './pages/Nodes.vue'
import Connections from './pages/Connections.vue'
import Subscriptions from './pages/Subscriptions.vue'
import Cores from './pages/Cores.vue'
import Rules from './pages/Rules.vue'
import Logs from './pages/Logs.vue'
import Settings from './pages/Settings.vue'
const views = {
  home: Dashboard,
  nodes: Nodes,
  subs: Subscriptions,
  connections: Connections,
  rules: Rules,
  cores: Cores,
  logs: Logs,
  settings: Settings,
}
const icons = {
  home: LayoutDashboard,
  nodes: Globe2,
  subs: FolderClosed,
  connections: Cable,
  rules: ListFilter,
  cores: Cpu,
  logs: ScrollText,
  settings: Settings2,
}
const groups: Page[][] = [
  ['home', 'nodes', 'subs', 'connections', 'rules'],
  ['cores', 'logs', 'settings'],
]
const drawer = ref(false),
  mini = ref(false),
  demo = ref(false),
  inbox = ref(false)
function go(p: Page) {
  navigate(p)
  drawer.value = false
  inbox.value = false
}
const tabLabels: Partial<Record<Page, string>> = {
  home: '首页',
  nodes: '代理',
  subs: '订阅',
  connections: '连接',
}
watchEffect(() => {
  const title = consentRequired.value ? t('使用声明') : authenticated.value ? pages[page.value] : ''
  document.title = title ? title + ' · ' + appName : appName
})
watch(
  [page, authenticated, consentRequired],
  () => {
    scrollTo(0, 0)
    drawer.value = false
    inbox.value = false
    demo.value = false
  },
  { immediate: true }
)
function openSettings() {
  demo.value = false
  go('settings')
}
function openInbox() {
  inbox.value = true
  unread.value = false
}
</script>
<template>
  <Consent v-if="consentRequired" />
  <Login v-else-if="!authenticated" />
  <div v-else class="layout" :class="{ mini, drawer }">
    <div class="backdrop" v-if="drawer" @click="drawer = false" />
    <aside class="sidebar" @keydown.esc="drawer = false">
      <div class="brand-row">
        <button class="brand" :aria-label="t('{app} 首页', { app: appName })" @click="go('home')">
          <img :src="icon" width="40" height="40" alt="" />
          <strong>{{ appName }}</strong>
        </button>
        <button class="mobile icon-btn" @click="drawer = false" :aria-label="t('关闭菜单')">
          <X :size="20" />
        </button>
      </div>
      <nav :aria-label="t('主导航')">
        <section v-for="(group, i) in groups" :key="i">
          <button
            v-for="item in group"
            :key="item"
            :title="pages[item]"
            :aria-current="page === item ? 'page' : undefined"
            @click="go(item)"
          >
            <component :is="icons[item]" :size="20" />
            <span>{{ pages[item] }}</span>
          </button>
        </section>
      </nav>
      <div class="side-foot">
        <button class="nas" @click="go('settings')" :title="t('代理地址设置')">
          <span class="machine">
            <Server :size="22" />
            <i />
          </span>
          <span class="machine-label">
            <strong>{{ t('NAS 服务') }}</strong>
            <small>{{ state.host }}</small>
          </span>
          <ChevronRight :size="15" />
        </button>
        <div class="foot-row">
          <small>{{ appName }} · {{ appVersion }}</small>
          <button class="icon-btn" :aria-label="mini ? t('展开侧栏') : t('收起侧栏')" @click="mini = !mini">
            <component :is="mini ? PanelLeftOpen : PanelLeftClose" :size="17" />
          </button>
        </div>
      </div>
    </aside>
    <main>
      <header class="topbar">
        <div class="row">
          <button class="mobile icon-btn" @click="drawer = true" :aria-label="t('打开菜单')">
            <Menu :size="22" />
          </button>
          <h1>{{ pages[page] }}</h1>
        </div>
        <div class="top-actions">
          <button class="demo" @click="demo = true">
            <Activity :size="15" />
            {{
              state.busy
                ? t('处理中…')
                : !state.online
                  ? t('已离线')
                  : state.stale
                    ? t('采样异常')
                    : t('已连接')
            }}
          </button>
          <div class="divider" />
          <button
            class="icon-btn"
            :title="isDark ? t('切换到浅色') : t('切换到深色')"
            :aria-label="isDark ? t('切换到浅色') : t('切换到深色')"
            @click="state.theme = isDark ? 'light' : 'dark'"
          >
            <component :is="isDark ? Sun : Moon" :size="20" />
          </button>
          <button class="icon-btn bell" :aria-label="t('通知')" @click="openInbox">
            <Bell :size="20" />
            <i v-if="unread" />
          </button>
        </div>
      </header>
      <div v-if="!state.online || state.stale || (!state.running && state.wanted)" class="warn" role="alert">
        <template v-if="!state.online">{{ t('与 NAS 的连接已中断，当前显示上次状态。') }}</template>
        <template v-else-if="state.stale">{{ t('暂时无法获取内核数据，正在重试。') }}</template>
        <template v-else-if="state.retryAt">
          {{
            state.retryAt > now
              ? t('内核已停止，{seconds} 秒后自动重试。', {
                  seconds: Math.ceil((state.retryAt - now) / 1000),
                })
              : t('内核已停止，正在尝试恢复。')
          }}
          <button class="link-btn" :disabled="state.busy" @click="action('stop')">{{ t('取消恢复') }}</button>
        </template>
        <template v-else>{{ t('内核未能运行，请检查配置后重新启动。') }}</template>
      </div>
      <component :is="views[page]" />
    </main>
    <div class="bottom-bar mobile">
      <button
        v-for="item in groups[0].slice(0, 4)"
        :key="item"
        :aria-current="page === item ? 'page' : undefined"
        @click="go(item)"
      >
        <component :is="icons[item]" :size="20" />
        {{ t(tabLabels[item] ?? pages[item]) }}
      </button>
      <button @click="drawer = true" :class="{ current: !groups[0].slice(0, 4).includes(page) }">
        <Ellipsis :size="20" />
        {{ t('更多') }}
      </button>
    </div>
    <Transition name="toast">
      <div v-if="message" class="toast" role="status">
        <CircleAlert v-if="toastFailed" class="toast-error" :size="17" />
        <Check v-else :size="17" />
        {{ message }}
      </div>
    </Transition>
    <Modal v-if="demo" :title="t('管理服务')" @close="demo = false">
      <p>
        {{ state.online ? t('已连接到 NAS。') : t('未能连接到 NAS。') }}
        {{ t('管理操作会影响使用这台 NAS 的所有设备。') }}
      </p>
      <p class="muted" style="margin-top: 10px">
        {{
          state.proxyAuth
            ? t('HTTP 和 SOCKS5 代理需要认证。请在系统设置中查看接入说明。')
            : t('HTTP 和 SOCKS5 代理无需认证。请在系统设置中查看接入地址和端口。')
        }}
      </p>
      <template #footer>
        <button class="btn" @click="logout">{{ t('退出登录') }}</button>
        <button class="btn primary" @click="openSettings">{{ pages.settings }}</button>
      </template>
    </Modal>
    <Modal v-if="inbox" :title="t('通知中心')" @close="inbox = false">
      <button class="notice" @click="go('subs')">
        <FolderClosed :size="20" />
        <div>
          <b>{{ subscription.name }}</b>
          <p class="muted">
            {{
              !state.subId
                ? t('导入第一份 Clash 配置')
                : !subscription.expire
                  ? t('未提供到期时间')
                  : remaining(subscription)
                    ? t('还剩 {days} 天到期', { days: remaining(subscription) })
                    : t('已到期')
            }}
          </p>
        </div>
        <ChevronRight />
      </button>
      <button class="notice" @click="go('cores')">
        <Cpu :size="20" />
        <div>
          <b>{{ pages.cores }}</b>
          <p class="muted">{{ t('当前选择 {engine}，可在内核管理中切换。', { engine: state.engine }) }}</p>
        </div>
        <ChevronRight />
      </button>
    </Modal>
  </div>
</template>
<style scoped>
.warn {
  background: color-mix(in srgb, var(--red) 9%, var(--panel));
  color: var(--red);
  border-radius: 12px;
  padding: 12px 18px;
  margin-bottom: 15px;
}
.machine-label {
  min-width: 0;
}
.machine-label small {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.layout {
  --sidebar: 222px;
  --mx: clamp(24px, 2.4vw, 44px);
}
.sidebar {
  position: fixed;
  inset: 0 auto 0 0;
  z-index: 21;
  background: var(--panel);
  width: var(--sidebar);
  display: flex;
  flex-direction: column;
  overflow: auto;
  border-right: 1px solid var(--line);
  padding: 0 16px;
  scrollbar-width: none;
}
.brand-row,
.brand,
.topbar,
.top-actions,
.nas,
.foot-row,
.demo,
.notice {
  display: flex;
  align-items: center;
}
.brand-row {
  min-height: 93px;
  padding-left: 9px;
  justify-content: space-between;
}
.brand img {
  flex: none;
  filter: drop-shadow(0 2px 3px #17244814);
}
.brand strong {
  font-size: 23px;
  letter-spacing: -0.8px;
  margin-left: 10px;
  font-weight: 750;
}
nav {
  margin-top: 10px;
}
nav section {
  display: grid;
  gap: 6px;
}
nav section + section {
  border-top: 1px solid var(--line);
  margin-top: 20px;
  padding-top: 20px;
}
nav button {
  display: flex;
  align-items: center;
  gap: 14px;
  min-height: 47px;
  padding: 7px 15px;
  text-align: left;
  overflow-wrap: anywhere;
  color: color-mix(in srgb, var(--muted) 74%, var(--text));
  font-size: 15px;
  font-weight: 500;
  border-radius: 12px;
}
nav button:hover,
.nas:hover {
  background: var(--soft);
}
nav [aria-current],
nav [aria-current]:hover {
  background: var(--tint);
  color: var(--blue);
  font-weight: 650;
}
nav [aria-current] svg {
  stroke-width: 2.2;
}
.side-foot {
  margin-top: auto;
  padding: 32px 0 12px;
}
.nas {
  width: 100%;
  border: 1px solid var(--line);
  gap: 10px;
  padding: 14px 10px;
  border-radius: 14px;
  text-align: left;
  color: var(--muted);
}
.machine {
  display: grid;
  place-items: center;
  width: 35px;
  height: 35px;
  background: var(--soft);
  position: relative;
  border-radius: 10px;
}
.machine i,
.bell i {
  position: absolute;
  right: -1px;
  bottom: 0;
  border: 2px solid var(--panel);
  width: 11px;
  height: 11px;
  background: #26bf8b;
  border-radius: 50%;
}
.machine-label {
  display: grid;
  gap: 2px;
  flex: 1;
  font-size: 13px;
}
.machine-label strong {
  color: var(--text);
  font-weight: 600;
}
.machine-label small {
  font-size: 11.5px;
}
.foot-row {
  justify-content: space-between;
  padding-left: 5px;
  margin-top: 8px;
  color: var(--weak);
}
.foot-row small {
  font-size: 11px;
}
main {
  margin-left: var(--sidebar);
  padding: 0 var(--mx) 40px;
}
main > * {
  max-width: 1460px;
  margin-inline: auto;
}
.topbar {
  gap: 8px;
  justify-content: space-between;
  height: 92px;
}
h1 {
  font-size: 26px;
  line-height: 1.2;
  letter-spacing: -0.8px;
  font-weight: 675;
}
.top-actions {
  flex-shrink: 0;
  gap: 9px;
}
.top-actions .icon-btn {
  color: var(--text);
  border-radius: 50%;
  width: 36px;
  height: 36px;
}
.top-actions .icon-btn:hover {
  background: var(--panel);
  color: var(--blue);
}
.demo {
  font-size: 12px;
  background: var(--panel);
  color: var(--muted);
  border: 1px solid var(--line);
  padding: 6px 12px;
  gap: 6px;
  border-radius: 24px;
  font-weight: 500;
}
.divider {
  height: 18px;
  width: 1px;
  background: color-mix(in srgb, var(--line), var(--muted) 14%);
  margin-inline: 9px 3px;
}
.bell {
  position: relative;
}
.bell i {
  width: 10px;
  height: 10px;
  top: 5px;
  right: 6px;
  background: var(--blue);
  border-color: var(--bg);
}
.notice {
  text-align: left;
  gap: 12px;
  width: 100%;
  padding: 14px 0;
}
.notice > div,
.toast {
  overflow-wrap: anywhere;
  min-width: 0;
}
.notice + .notice {
  border-top: 1px solid var(--line);
}
.notice > svg:first-child {
  color: var(--blue);
}
.notice > svg:last-child {
  width: 15px;
  color: var(--weak);
  margin-left: auto;
}
.toast {
  position: fixed;
  bottom: 32px;
  left: 50%;
  transform: translateX(-50%);
  background: #15203aef;
  color: white;
  padding: 12px 18px;
  border-radius: 13px;
  display: flex;
  align-items: center;
  gap: 9px;
  max-width: 90%;
  width: max-content;
  z-index: 70;
  box-shadow: 0 4px 25px #15203a27;
}
.toast svg {
  color: #8cfadb;
}
.toast svg.toast-error {
  color: #ff9da8;
}
.toast-enter-active,
.toast-leave-active {
  transition: opacity 0.18s;
}
.toast-enter-from,
.toast-leave-to {
  opacity: 0;
}
.mobile,
.backdrop {
  display: none;
}
@media (min-width: 1550px) {
  .layout {
    --sidebar: 244px;
  }
}
@media (min-width: 961px) {
  .mini {
    --sidebar: 80px;
  }
  .mini .sidebar {
    padding: 0 11px;
  }
  .mini :is(nav span, .brand strong, .machine-label, .nas > svg, .foot-row small) {
    display: none;
  }
  .mini :is(nav button, .brand-row, .nas, .foot-row) {
    justify-content: center;
    padding-inline: 0;
  }
  .mini .nas {
    border: none;
  }
}
@media (max-width: 1110px) and (min-width: 961px) {
  .layout:not(.mini) {
    --sidebar: 194px;
  }
  .sidebar {
    padding-inline: 12px;
  }
  .brand-row {
    padding-left: 4px;
  }
  .brand strong {
    font-size: 20px;
  }
}
@media (max-width: 960px) {
  .mobile {
    display: inline-flex;
  }
  .topbar {
    height: 78px;
  }
  .sidebar {
    display: none;
    position: fixed;
    width: 252px;
  }
  .drawer .sidebar {
    display: flex;
  }
  .brand-row {
    min-height: 72px;
  }
  .drawer .backdrop {
    display: block;
    position: fixed;
    inset: 0;
    z-index: 20;
    background: #0b173858;
    backdrop-filter: blur(3px);
  }
  main {
    margin: 0;
    padding-bottom: calc(95px + env(safe-area-inset-bottom));
  }
  .toast {
    bottom: calc(84px + env(safe-area-inset-bottom));
  }
  .bottom-bar {
    position: fixed;
    bottom: 0;
    z-index: 10;
    width: 100%;
    justify-content: space-around;
    background: var(--panel);
    padding: 8px 0 calc(7px + env(safe-area-inset-bottom));
    border-top: 1px solid var(--line);
  }
  .bottom-bar button {
    display: grid;
    justify-items: center;
    align-content: center;
    gap: 4px;
    font-size: 11px;
    width: 19%;
    min-height: 46px;
    color: var(--muted);
  }
  .bottom-bar button[aria-current],
  .bottom-bar button.current {
    color: var(--blue);
    font-weight: 650;
  }
  .foot-row button {
    display: none;
  }
  .foot-row {
    margin-bottom: 12px;
  }
}
@media (max-width: 720px) {
  .layout {
    --mx: 15px;
  }
  .topbar {
    min-height: 69px;
    height: auto;
    padding-block: 10px;
  }
  .topbar > .row {
    margin-left: -6px;
    gap: 4px;
  }
  h1 {
    font-size: 21px;
  }
  .top-actions {
    gap: 2px;
  }
  .divider {
    display: none;
  }
  .demo {
    font-size: 11px;
    padding: 5px 8px;
    margin-right: 5px;
  }
  .demo svg {
    display: none;
  }
}
@media (max-width: 378px) {
  h1 {
    font-size: 18px;
  }
  .top-actions .icon-btn {
    width: 32px;
  }
  .demo {
    margin-right: 0;
    padding-inline: 6px;
  }
}
</style>
