<script setup lang="ts">
import { t, locale } from '../i18n'
import { computed, ref } from 'vue'
import {
  ArrowUpRight,
  CircleAlert,
  CircleCheck,
  Clock3,
  Copy,
  Monitor,
  MonitorSmartphone,
  Smartphone,
  Terminal,
  AppWindow,
} from 'lucide-vue-next'
import { copyProxyAddress, copyText, navigate, proxyAddress, state } from '../store'
import { platform } from '../platform'

const emit = defineEmits<{ editAddress: [] }>()
const testURL = 'http://check.mewbox.test/'
const devices = [
  { value: 'phone', name: '手机', icon: Smartphone },
  { value: 'computer', name: '电脑', icon: Monitor },
  { value: 'app', name: '应用', icon: AppWindow },
]
const device = ref('app')
const protocol = ref('HTTP')
const loopback = computed(() =>
  /^(?:127(?:\.\d{1,3}){3}|(?:[a-z0-9-]+\.)*localhost\.?|\[?::1\]?)$/i.test(state.host)
)
const status = computed(() => {
  if (!state.online) return t('管理服务离线')
  if (state.stale) return t('内核状态待刷新')
  return state.running
    ? t('{engine} 运行中', { engine: state.engine })
    : t('{engine} 已停止', { engine: state.engine })
})
const ready = computed(() => state.online && !state.stale && state.running)
const lastTest = computed(() =>
  state.lastCheck > 0 ? new Date(state.lastCheck).toLocaleString(locale.value, { hour12: false }) : ''
)

const command = computed(() => {
  // Only interpolate an ordinary host literal and a validated numeric port into the shell command.
  const { host, port } = state
  if (!/^(?:[a-z0-9][a-z0-9.-]*|\[[a-f0-9:]+\])$/i.test(host) || host === '0.0.0.0' || host === '[::]')
    return ''
  if (!Number.isInteger(port) || port < 1 || port > 65535) return ''
  const scheme = protocol.value === 'HTTP' ? 'http' : 'socks5h'
  // Supplying just the username makes curl ask for the password interactively.
  const credentials = state.proxyAuth ? ' --proxy-user nas' : ''
  return `curl -q --noproxy "" --proxy "${scheme}://${host}:${port}"${credentials} --max-time 12 --fail ${testURL}`
})
</script>

<template>
  <section class="card access" aria-labelledby="access-title">
    <header class="split">
      <h2 class="card-title row" id="access-title">
        <MonitorSmartphone :size="19" />
        {{ t('设备接入') }}
      </h2>
      <span class="pill" :class="{ inactive: !ready }">
        <i></i>
        {{ status }}
      </span>
    </header>
    <div class="summary">
      <div class="endpoint">
        <code>{{ proxyAddress }}</code>
        <button
          class="icon-btn"
          :title="t('复制接入地址')"
          :aria-label="t('复制接入地址')"
          @click="copyProxyAddress"
        >
          <Copy :size="15" />
        </button>
      </div>
      <span>{{ platform.access(state.port) }}</span>
    </div>
    <div v-if="loopback || !command" class="warning row">
      <CircleAlert :size="16" />
      <span>
        {{ loopback ? t('当前是回环地址，仅 NAS 本机可用。') : t('当前地址无法生成测试命令。') }}
        {{ t('其他设备请使用 NAS 的局域网 IPv4 地址。') }}
      </span>
      <button class="link-btn" @click="emit('editAddress')">{{ t('修改地址') }}</button>
    </div>
    <div class="steps">
      <section>
        <div class="split">
          <h3>
            <b>1</b>
            {{ t('配置手动代理') }}
          </h3>
          <div class="segment" role="group" :aria-label="t('接入设备')">
            <button
              v-for="item in devices"
              :key="item.value"
              :aria-pressed="device === item.value"
              @click="device = item.value"
            >
              <component :is="item.icon" :size="14" />
              {{ t(item.name) }}
            </button>
          </div>
        </div>
        <p v-if="device === 'phone'">
          {{ t('连接家中 Wi-Fi，在当前网络详情中选择手动 HTTP 代理，分别填写上方地址和端口。') }}
        </p>
        <p v-else-if="device === 'computer'">
          {{ t('在系统网络设置中选择手动 HTTP 代理，分别填写上方地址和端口，保存后重新打开浏览器。') }}
        </p>
        <template v-else>
          <p>{{ t('在应用中选择 HTTP 或 SOCKS5。使用 SOCKS5 时，请让代理解析域名。') }}</p>
          <dl class="app-fields">
            <div>
              <dt>{{ t('服务器') }}</dt>
              <dd>{{ state.host }}</dd>
            </div>
            <div>
              <dt>{{ t('端口') }}</dt>
              <dd>{{ state.port }}</dd>
            </div>
            <div v-if="state.proxyAuth">
              <dt>{{ t('代理用户名') }}</dt>
              <dd>nas</dd>
            </div>
          </dl>
        </template>
        <p v-if="state.proxyAuth">
          {{ t('请启用代理认证，输入用户名 nas 和在此面板设置的代理密码。') }}
        </p>
        <p v-else>{{ t('只需填写地址和端口。若有「代理认证」选项，请将其关闭。') }}</p>
      </section>
      <section>
        <div class="split">
          <h3>
            <b>2</b>
            {{ t('验证接入') }}
          </h3>
          <a
            v-if="ready"
            class="btn primary"
            :href="testURL"
            target="_blank"
            rel="noopener noreferrer"
            referrerpolicy="no-referrer"
          >
            {{ t('打开测试页') }}
            <ArrowUpRight :size="15" />
          </a>
          <button v-else-if="state.online && !state.stale" class="btn" @click="navigate('home')">
            {{ t('前往仪表盘') }}
          </button>
        </div>
        <p v-if="!state.online || state.stale">
          {{ t('暂时无法确认代理状态，请检查 NAS 连接并等待状态刷新。') }}
        </p>
        <p v-else-if="!state.running">{{ t('请在仪表盘启动代理，再用接入设备访问下方网址。') }}</p>
        <p v-else>
          {{
            t(
              '在已配置代理的应用中打开下方网址。若仅在其他应用中设置了代理，当前浏览器的测试结果无法反映该应用的接入情况。'
            )
          }}
        </p>
        <div class="endpoint">
          <code>{{ testURL }}</code>
          <button
            class="icon-btn"
            :title="t('复制测试网址')"
            :aria-label="t('复制测试网址')"
            @click="copyText(testURL, t('测试网址'))"
          >
            <Copy :size="15" />
          </button>
        </div>
        <div class="result row" role="status">
          <template v-if="lastTest">
            <CircleCheck :size="16" />
            <span>
              {{ t('最近通过 {time}', { time: lastTest }) }}
              <template v-if="state.lastProtocol">· {{ state.lastProtocol }}</template>
              <template v-if="state.lastClient">
                · {{ t('来源 {client}', { client: state.lastClient }) }}
              </template>
            </span>
          </template>
          <template v-else>
            <Clock3 :size="15" />
            {{ t('尚未收到设备测试请求') }}
          </template>
        </div>
      </section>
    </div>
    <details class="help">
      <summary>{{ t('无法联网怎么排查？') }}</summary>
      <p v-if="state.proxyAuth">
        <strong>{{ t('HTTP 407 或 SOCKS5 认证失败') }}</strong>
        　{{
          t('请确认客户端支持用户名和密码认证，且使用最新的代理密码。忘记密码可以在「代理认证」中重设。')
        }}
      </p>
      <p>
        <strong>{{ t('连接超时') }}</strong>
        　{{ t('检查仪表盘运行状态、客户端是否能访问 NAS 的混合端口，以及防火墙和网络隔离设置。') }}
      </p>
      <p>
        <strong>{{ t('接入测试成功但网站打不开') }}</strong>
        　{{ t('检查应用的 DNS 设置、分流规则和节点可用性，再用新连接测试目标网站。') }}
      </p>
    </details>
    <div v-if="command" class="terminal">
      <div class="split">
        <div class="row">
          <h3>
            <Terminal :size="16" />
            {{ t('终端自检') }}
          </h3>
          <div class="segment" role="group" :aria-label="t('测试协议')">
            <button
              v-for="item in ['HTTP', 'SOCKS5']"
              :key="item"
              :aria-pressed="protocol === item"
              @click="protocol = item"
            >
              {{ item }}
            </button>
          </div>
        </div>
        <button class="btn" @click="copyText(command, t('测试命令'))">
          <Copy :size="14" />
          {{ t('复制测试命令') }}
        </button>
      </div>
      <code>{{ command }}</code>
      <p>{{ t('在接入设备的终端运行。Windows 请使用命令提示符。') }}</p>
      <p v-if="state.proxyAuth">{{ t('运行后按提示输入代理密码。命令中不包含密码。') }}</p>
    </div>
  </section>
</template>

<style scoped>
.access {
  grid-column: 1 / -1;
  min-width: 0;
  padding: var(--pad);
  font-size: 13px;
  overflow-wrap: anywhere;
  color: var(--muted);
}
.access .split {
  flex-wrap: wrap;
  gap: 10px;
}
h2,
h3 {
  color: var(--text);
}
h2 svg,
.link-btn {
  color: var(--blue);
}
.pill.inactive {
  color: var(--muted);
  background: var(--soft);
}
.pill i {
  width: 6px;
  height: 6px;
  border-radius: 50%;
  background: currentColor;
}
.summary,
.endpoint,
h3,
.segment,
.segment button {
  display: flex;
  align-items: center;
}
.summary {
  flex-wrap: wrap;
  margin-top: 13px;
  gap: 3px 12px;
}
.endpoint {
  color: var(--text);
  min-width: 0;
  gap: 2px;
}
code {
  font:
    13px/1.6 ui-monospace,
    monospace;
  user-select: all;
}
.summary code {
  font-size: 15px;
  font-weight: 600;
}
.warning {
  flex-wrap: wrap;
  margin-top: 8px;
  color: color-mix(in srgb, #ce7906 78%, var(--text));
}
.warning span {
  flex: 1 1 185px;
}
.steps {
  margin-top: 16px;
  padding: 19px 0;
  border-block: 1px solid var(--line);
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
}
.steps section:first-child {
  padding-right: var(--pad);
}
.steps section + section {
  padding-left: var(--pad);
  border-left: 1px solid var(--line);
}
h3 {
  gap: 7px;
  font-size: 14px;
  font-weight: 600;
}
h3 b {
  display: grid;
  place-items: center;
  color: var(--blue);
  background: var(--tint);
  width: 20px;
  height: 20px;
  font-size: 12px;
  border-radius: 6px;
}
.segment {
  padding: 3px;
  gap: 2px;
  border-radius: 10px;
  background: var(--soft);
}
.segment button {
  gap: 4px;
  border-radius: 7px;
  padding: 5px 9px;
  font-size: 12px;
  font-weight: 550;
}
.segment button[aria-pressed='true'] {
  color: var(--blue);
  background: var(--panel);
  box-shadow: 0 1px 4px #17244418;
}
p {
  margin-top: 10px;
  line-height: 1.7;
}
.btn {
  color: var(--text);
  height: 34px;
  padding: 0 11px;
}
.btn.primary {
  color: #fff;
}
.result {
  margin-top: 4px;
  gap: 6px;
  font-size: 12px;
}
.result .lucide-circle-check {
  color: var(--green);
}
.app-fields {
  display: flex;
  gap: 12px 22px;
  flex-wrap: wrap;
  margin: 12px 0 0;
}
.app-fields dd {
  font-size: 14px;
  color: var(--text);
  margin: 3px 0 0;
  user-select: all;
}
.help {
  margin-top: 14px;
}
.help summary {
  color: var(--blue);
  cursor: pointer;
}
.help strong {
  margin-inline-end: 0.5em;
  color: var(--text);
}
.terminal {
  margin-top: 18px;
}
.terminal code {
  display: block;
  margin-top: 12px;
  background: var(--soft);
  padding: 10px 12px;
  border-radius: 10px;
  color: var(--text);
  font-size: 12px;
}
.terminal p {
  font-size: 12px;
  margin-top: 7px;
}
.terminal .row {
  flex-wrap: wrap;
  gap: 14px;
}
@container (max-width:760px) {
  .steps {
    grid-template-columns: minmax(0, 1fr);
    gap: 18px;
    padding: 16px 0;
  }
  .steps section:first-child {
    padding-right: 0;
  }
  .steps section + section {
    border-left: 0;
    border-top: 1px solid var(--line);
    padding: 16px 0 0;
  }
}
@container (max-width:400px) {
  .access {
    padding: 16px;
  }
  .segment button {
    padding-inline: 6px;
  }
  .terminal .btn {
    width: 100%;
  }
}
@container (max-width:330px) {
  .segment button svg {
    display: none;
  }
  .segment button {
    padding-inline: 8px;
  }
}
</style>
