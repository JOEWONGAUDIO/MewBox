<script setup lang="ts">
import { t, locale, consentPhrase as phrase } from '../i18n'
import LanguageSelect from './LanguageSelect.vue'
import { computed, onMounted, ref, useTemplateRef, watch } from 'vue'
import { Network, ShieldCheck, KeyRound, Globe2, ArrowRight } from 'lucide-vue-next'
import { acceptConsent, lastError, logout } from '../store'
import { appName } from '../platform'
import icon from '../brand.png'
import Globe from './Globe.vue'

const input = ref('')
const pending = ref<'accept' | 'exit' | null>(null)
const mismatch = computed(() => !phrase.value.startsWith(input.value))
watch(locale, () => {
  input.value = ''
})
const title = useTemplateRef('title')
onMounted(() => title.value?.focus({ preventScroll: true }))

async function submit(action: 'accept' | 'exit') {
  if (pending.value || (action === 'accept' && input.value !== phrase.value)) return
  pending.value = action
  try {
    if (action === 'accept') await acceptConsent(input.value)
    else await logout()
  } finally {
    pending.value = null
  }
}
</script>

<template>
  <main class="welcome">
    <section class="card notice" role="dialog" aria-modal="true" aria-labelledby="consent-title">
      <header>
        <Globe />
        <img :src="icon" width="44" height="44" alt="" />
        {{ appName }}
      </header>
      <form @submit.prevent="submit('accept')">
        <div class="split">
          <h1 ref="title" id="consent-title" tabindex="-1">{{ t('使用声明') }}</h1>
          <LanguageSelect compact />
        </div>
        <ul>
          <li>
            <Network :size="18" />
            <span>
              {{
                t('{app} 在 NAS 上管理代理并转发流量。软件不提供节点或订阅，也不为第三方服务担保。', {
                  app: appName,
                })
              }}
            </span>
          </li>
          <li>
            <ShieldCheck :size="18" />
            <span>{{ t('请遵守当地法律和网络使用规定。只导入你信任的配置，并自行承担使用风险。') }}</span>
          </li>
          <li>
            <KeyRound :size="18" />
            <span>
              {{
                t(
                  '请妥善保管订阅链接和密码。代理端口默认无需认证，请仅向可信的局域网设备开放，切勿映射到公网。'
                )
              }}
            </span>
          </li>
          <li>
            <Globe2 :size="18" />
            <span>
              {{
                t(
                  '打开仪表盘时，{app} 会自动向 ipnet.coffee 查询出口 IP。代理停止时，该服务会看到 NAS 的直连公网 IP。',
                  {
                    app: appName,
                  }
                )
              }}
              {{ t('NAS 默认每周向 GitHub 检查一次更新，可在系统设置中关闭。') }}
            </span>
          </li>
        </ul>
        <label for="consent-phrase">
          {{ t('请输入以下文字') }}
          <strong>{{ phrase }}</strong>
        </label>
        <input
          id="consent-phrase"
          class="field"
          v-model="input"
          :placeholder="t('输入上方文字')"
          autocomplete="off"
          autocapitalize="off"
          autocorrect="off"
          :spellcheck="false"
          :aria-invalid="mismatch"
          :disabled="!!pending"
          aria-describedby="consent-help"
          required
        />
        <p id="consent-help" class="muted" aria-live="polite" :class="{ error: mismatch || lastError }">
          {{
            lastError ||
            (mismatch
              ? t('输入的文字与上方短语不一致')
              : t('确认记录保存在这台 NAS 上，换浏览器也无需重复确认。'))
          }}
        </p>
        <div class="actions">
          <button type="button" class="btn" :disabled="!!pending" @click="submit('exit')">
            {{ pending === 'exit' ? t('正在退出…') : t('退出登录') }}
          </button>
          <button type="submit" class="btn primary" :disabled="!!pending || input !== phrase">
            {{ pending === 'accept' ? t('正在保存…') : t('同意并进入') }}
            <ArrowRight :size="16" />
          </button>
        </div>
      </form>
    </section>
  </main>
</template>

<style scoped>
.welcome {
  min-height: 100dvh;
  display: grid;
  grid-template-columns: minmax(0, 510px);
  place-content: center;
  padding: 22px 16px;
  background: radial-gradient(ellipse at top, var(--tint), transparent 74%);
}
.notice {
  --gutter: clamp(20px, 5vw, 34px);
  border: 0;
  border-radius: 23px;
  overflow: hidden;
  max-height: calc(100dvh - 44px);
  overflow-y: auto;
  overscroll-behavior: contain;
  box-shadow: 0 18px 65px #16317314;
}
header {
  position: relative;
  isolation: isolate;
  overflow: hidden;
  display: flex;
  align-items: center;
  gap: 11px;
  padding: 24px var(--gutter);
  font-size: 25px;
  letter-spacing: -0.8px;
  font-weight: 750;
  color: #fff;
  background: linear-gradient(120deg, #2858ec, #4a9bfe);
}
.globe {
  position: absolute;
  z-index: -1;
  right: -18%;
  top: -15%;
  height: 160%;
  opacity: 0.84;
  mask-image: linear-gradient(100deg, transparent 2%, black 68%);
}
form {
  padding: 26px var(--gutter) 30px;
}
.split {
  flex-wrap: wrap;
}
h1 {
  font-size: 21px;
  outline: 0;
}
ul {
  padding: 16px 0 20px;
  border-bottom: 1px solid var(--line);
  margin-bottom: 18px;
  display: grid;
  gap: 12px;
}
li {
  display: flex;
  align-items: flex-start;
  gap: 12px;
  line-height: 1.7;
}
li svg {
  color: var(--blue);
  margin-top: 3px;
}
strong {
  color: var(--blue);
  display: block;
  margin-top: 4px;
  overflow-wrap: anywhere;
}
.field {
  width: 100%;
  height: 44px;
  margin: 9px 0;
  font-size: 16px;
}
.muted {
  font-size: 12px;
}
.error {
  color: var(--red);
}
.actions {
  margin-top: 22px;
  display: flex;
  gap: 12px;
}
.btn {
  min-height: 44px;
  height: auto;
  white-space: normal;
  font-size: 14px;
  flex: 1;
}
.primary {
  flex: 1.6;
}
@media (max-width: 400px) {
  .btn {
    padding-inline: 6px;
    font-size: 13px;
  }
  form,
  header {
    padding-block: 18px;
  }
  li {
    font-size: 13px;
    gap: 9px;
  }
}
</style>
