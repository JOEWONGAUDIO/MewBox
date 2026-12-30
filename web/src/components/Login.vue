<script setup lang="ts">
import { computed, ref, useTemplateRef, watch } from 'vue'
import {
  LockKeyhole,
  UserRound,
  ShieldCheck,
  ArrowRight,
  Eye,
  EyeOff,
  ChevronDown,
  LoaderCircle,
} from 'lucide-vue-next'
import { authMode, login, lastError, rawError, ready } from '../store'
import { appName, edition, platform } from '../platform'
import { t } from '../i18n'
import LanguageSelect from './LanguageSelect.vue'
import ProxyCat from './ProxyCat.vue'
import icon from '../brand.png'

const setup = computed(() => authMode.value === 'setup')
const usernameInput = useTemplateRef('usernameInput')
const input = useTemplateRef('input')
const confirmationInput = useTemplateRef('confirmationInput')
const username = ref('')
const password = ref('')
const confirmation = ref('')
const focused = ref<'username' | 'password' | 'confirm'>()
const visible = ref(false)
const pending = ref(false)
// The mascot receives only a bounded direction. The password stays in this form.
const look = computed(() => {
  if (!focused.value) return undefined
  const field =
    focused.value === 'username' ? username : focused.value === 'confirm' ? confirmation : password
  return Math.min(1, field.value.length / 10 - 1)
})
function clearForm() {
  visible.value = false
  username.value = password.value = confirmation.value = ''
}
watch(authMode, clearForm)
function valid(value: string, min: number, max: number) {
  const bytes = new TextEncoder().encode(value).length
  return (
    bytes >= min && bytes <= max && !/^\p{White_Space}|\p{White_Space}$|[\p{Cc}\u2028\u2029]/u.test(value)
  )
}
async function submit() {
  if (pending.value || !password.value) return
  visible.value = false
  if (setup.value) {
    if (!valid(username.value, 1, 64)) {
      rawError.value = '管理员账号须为 1 至 64 字节，首尾不能有空格，不能包含换行或控制字符'
      usernameInput.value?.focus()
      return
    }
    if (!valid(password.value, 12, 128)) {
      rawError.value = '管理密码须为 12 至 128 字节，首尾不能有空格，不能包含换行或控制字符'
      input.value?.focus()
      return
    }
    if (password.value !== confirmation.value) {
      rawError.value = '两次输入的密码不一致。'
      confirmationInput.value?.focus()
      return
    }
  }
  pending.value = true
  try {
    if (await login(password.value, username.value)) clearForm()
    else if (!username.value && usernameInput.value) usernameInput.value.focus()
    else input.value?.focus()
  } finally {
    pending.value = false
  }
}
</script>

<template>
  <div class="welcome" :class="{ setup }">
    <div class="sky" aria-hidden="true">
      <svg viewBox="0 0 1600 1000" preserveAspectRatio="none" focusable="false">
        <defs>
          <linearGradient id="sky-sheen" x1="0" x2="1" y1="0" y2=".95">
            <stop stop-color="#fff" stop-opacity=".04" />
            <stop offset=".5" stop-color="#a0edff" stop-opacity=".26" />
            <stop offset="1" stop-color="#fff" stop-opacity=".02" />
          </linearGradient>
          <linearGradient id="sky-deep" x2=".9" y2=".35">
            <stop stop-color="#a6bfff" stop-opacity=".27" />
            <stop offset=".52" stop-color="#a4c4ff" stop-opacity=".04" />
            <stop offset="1" stop-color="#7de5ff" stop-opacity=".25" />
          </linearGradient>
        </defs>
        <path fill="url(#sky-sheen)" d="M0 0H1600V92C1225 4 1110 11 731 241S203 550 0 459Z" />
        <path fill="url(#sky-deep)" d="M0 726C410 563 667 1077 1222 658S1648 152 1700 120V1100H0Z" />
        <path fill="url(#sky-sheen)" d="M0 907C525 628 857 1070 1600 552V1000H0Z" />
        <g stroke="#defaff" stroke-width="1.3" fill="none">
          <path opacity=".24" d="M0 418C383 573 765 -2 1132 0" />
          <path opacity=".15" d="M-10 764C408 589 719 1061 1234 660S1648 152 1700 128" />
          <path opacity=".21" d="M0 985C540 641 892 1124 1620 496" />
        </g>
      </svg>
    </div>
    <header>
      <div class="branding">
        <div class="mark">
          <img :src="icon" alt="" width="40" height="40" />
          {{ appName }}
        </div>
        <span class="edition">{{ edition }}</span>
      </div>
      <LanguageSelect compact />
    </header>
    <main>
      <section
        class="auth"
        v-if="ready"
        :class="{ account: authMode !== 'password' }"
        aria-labelledby="signin-title"
      >
        <ProxyCat class="mascot" :progress="1" peek :look="look" :covered="visible" />
        <h1 id="signin-title">{{ setup ? t('创建管理员账号') : t('管理员登录') }}</h1>
        <form
          @submit.prevent="submit"
          @input="rawError = ''"
          :aria-describedby="lastError ? 'login-error' : undefined"
        >
          <div v-if="authMode !== 'password'" class="secret">
            <UserRound :size="19" aria-hidden="true" />
            <input
              id="admin-username"
              ref="usernameInput"
              v-model="username"
              type="text"
              autocomplete="username"
              :placeholder="t('管理员账号')"
              :aria-label="t('管理员账号')"
              autocapitalize="none"
              autocorrect="off"
              spellcheck="false"
              :readonly="pending"
              @focus="focused = 'username'"
              @blur="focused = undefined"
              required
            />
          </div>
          <div class="secret">
            <LockKeyhole :size="19" aria-hidden="true" />
            <input
              id="admin-pwd"
              ref="input"
              v-model="password"
              :autocomplete="setup ? 'new-password' : 'current-password'"
              :type="visible ? 'text' : 'password'"
              :placeholder="setup ? t('设置密码') : t('请输入密码')"
              :aria-label="setup ? t('设置密码') : t('登录密码')"
              :aria-describedby="setup ? 'password-tip' : undefined"
              autocapitalize="none"
              autocorrect="off"
              spellcheck="false"
              :maxlength="setup ? undefined : 128"
              :readonly="pending"
              @focus="focused = 'password'"
              @blur="focused = undefined"
              required
            />
            <button
              type="button"
              class="reveal"
              :aria-label="visible ? t('隐藏密码') : t('显示密码')"
              :aria-pressed="visible"
              :disabled="pending"
              @mousedown.prevent
              @click="visible = !visible"
            >
              <component :is="visible ? EyeOff : Eye" :size="20" />
            </button>
          </div>
          <template v-if="setup">
            <div class="secret">
              <ShieldCheck :size="19" aria-hidden="true" />
              <input
                id="admin-confirm"
                ref="confirmationInput"
                v-model="confirmation"
                autocomplete="new-password"
                :type="visible ? 'text' : 'password'"
                :placeholder="t('确认密码')"
                :aria-label="t('确认密码')"
                autocapitalize="none"
                autocorrect="off"
                spellcheck="false"
                :readonly="pending"
                @focus="focused = 'confirm'"
                @blur="focused = undefined"
                required
              />
            </div>
            <p id="password-tip">{{ t('密码长度为 12 至 128 字节。') }}</p>
          </template>
          <p id="login-error" role="alert" v-if="lastError">{{ lastError }}</p>
          <button type="submit" class="sign-in" :disabled="pending">
            <span v-if="setup">{{ pending ? t('正在创建…') : t('创建并登录') }}</span>
            <span v-else>{{ pending ? t('正在登录…') : t('登录') }}</span>
            <component :is="pending ? LoaderCircle : ArrowRight" :size="19" aria-hidden="true" />
          </button>
        </form>
        <details v-if="authMode === 'password'">
          <summary>
            {{ t('首次登录帮助') }}
            <ChevronDown :size="15" aria-hidden="true" />
          </summary>
          <p>
            {{
              platform.initialFile
                ? t('首次登录请在 NAS 挂载的文件夹中打开 {file} 查看初始密码。', {
                    file: platform.initialFile,
                  })
                : platform.login
            }}
          </p>
        </details>
      </section>
      <span v-else role="status">{{ t('正在连接管理服务…') }}</span>
    </main>
  </div>
</template>

<style scoped>
.welcome {
  --gap-top: clamp(18px, 4vh, 36px);
  --cat: min(74%, 322px);
  position: relative;
  isolation: isolate;
  color-scheme: light;
  min-height: 100vh;
  min-height: 100dvh;
  display: grid;
  grid-template: minmax(0, 1fr) / minmax(0, 1fr);
  color: white;
}
.sky {
  position: fixed;
  z-index: -1;
  inset: 0;
  overflow: hidden;
  pointer-events: none;
  background:
    radial-gradient(ellipse 76% 87% at 99% 0%, #50e0ff 0%, #1cbaff 38%, transparent 84%),
    radial-gradient(ellipse 60% 74% at 4% 104%, #4330e9 0%, transparent 99%),
    linear-gradient(146deg, #135bf0 0%, #0b80fc 44%, #1a56ee 82%, #352ce2 100%);
}
.sky svg {
  width: 100%;
  height: 100%;
}
header {
  position: absolute;
  z-index: 1;
  top: calc(var(--gap-top) + env(safe-area-inset-top));
  inset-inline: clamp(18px, 3.4vw, 64px);
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}
.branding {
  display: flex;
  align-items: center;
  gap: 12px;
}
.edition {
  font-size: 13px;
  font-weight: 600;
  background: #073f9559;
  border: 1px solid #ffffff42;
  padding: 2px 9px;
  border-radius: 8px;
}
.mark {
  display: flex;
  align-items: center;
  gap: 11px;
  font-size: 24px;
  line-height: 1;
  font-weight: 740;
  letter-spacing: -0.9px;
  text-shadow: 0 1px 6px #193db125;
}
.mark img {
  display: block;
  border-radius: 23%;
  box-shadow:
    inset 0 0 0 1px #fff6,
    0 2px 12px #112caa33;
}
header :deep(.compact .picker) {
  border: 1px solid #ffffff54;
  background: #08429255;
  color: white;
  border-radius: 999px;
  min-height: 38px;
  gap: 8px;
  font-size: 13px;
  padding-inline: 14px;
  backdrop-filter: blur(12px);
}
header :deep(.compact .picker:hover),
header :deep(.compact .picker:focus-within) {
  background: #08409570;
  outline-color: #fff;
}
header :deep(.compact .picker svg) {
  color: inherit;
}
header :deep(select) {
  color: #192849;
  background: #fff;
}
main {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  place-items: center;
  padding: calc(220px + var(--gap-top) + env(safe-area-inset-top)) 18px
    calc(96px + env(safe-area-inset-bottom));
}
.auth {
  position: relative;
  width: min(100%, 430px);
  border-radius: 28px;
  background: white;
  color: #16264b;
  padding: 53px 40px 23px;
  box-shadow:
    0 36px 92px -18px #001a8f69,
    0 12px 30px -12px #091f9d49;
  text-align: center;
}
.auth.account {
  padding-bottom: 37px;
}
.mascot {
  position: absolute;
  bottom: 100%;
  left: 50%;
  width: var(--cat);
  height: auto;
  display: block;
  transform: translate(-50%, 16.61%);
  pointer-events: none;
  user-select: none;
}
h1 {
  font-size: 27px;
  line-height: 1.3;
  letter-spacing: -0.65px;
  font-weight: 710;
  margin-bottom: 28px;
}
:lang(zh) h1 {
  letter-spacing: 0.04em;
}
.secret {
  color: #7386a6;
  display: flex;
  position: relative;
  align-items: center;
  border-radius: 15px;
  background: #f5f8fe;
  box-shadow: inset 0 0 0 1px #e0e8f6;
  padding-left: 17px;
  transition:
    box-shadow 0.18s,
    background-color 0.18s;
}
.secret + .secret {
  margin-top: 14px;
}
.secret input:last-child {
  padding-right: 17px;
}
#password-tip {
  color: #5e7396;
  font-size: 13px;
  text-align: left;
  margin: 10px 2px 0;
}
input {
  min-width: 0;
  width: 100%;
  height: 54px;
  outline: 0;
  border: 0;
  border-radius: inherit;
  padding: 0 0 0 12px;
  font-size: 16px;
  background: transparent;
  color: #172c54;
  caret-color: #136af7;
}
input:focus-visible {
  outline: none;
}
input::placeholder {
  font-size: 15px;
  color: #6c7e9e;
}
input::-ms-reveal {
  display: none;
}
.secret:focus-within {
  background: #fff;
  box-shadow:
    inset 0 0 0 1.5px #317af9,
    0 0 0 4px #2b7af812;
  color: #206bee;
}
.reveal {
  height: 46px;
  width: 46px;
  margin-inline: 2px 5px;
  flex: none;
  color: #8394b1;
  border-radius: 12px;
}
.reveal:hover:not(:disabled) {
  color: #1a63ef;
}
[role='alert'] {
  margin: 11px 2px 0;
  color: #c8324a;
  font-size: 13px;
  text-align: left;
}
.sign-in {
  display: flex;
  width: 100%;
  height: 53px;
  align-items: center;
  justify-content: center;
  gap: 9px;
  margin-top: 19px;
  border-radius: 15px;
  background: linear-gradient(112deg, #1749ef 0%, #0a77fc 57%, #06a6f7 100%);
  color: white;
  font-size: 16px;
  font-weight: 620;
  box-shadow: 0 8px 17px -5px #1760ef70;
  transition:
    transform 0.2s,
    box-shadow 0.2s,
    filter 0.2s;
}
.sign-in:hover:not(:disabled) {
  color: white;
  filter: brightness(1.05);
  transform: translateY(-1px);
  box-shadow: 0 11px 23px -5px #1760ef70;
}
.sign-in:active:not(:disabled) {
  transform: translateY(1px);
}
.sign-in:focus-visible {
  outline-color: #82b5ff;
}
.sign-in:disabled {
  opacity: 0.8;
}
.sign-in:disabled svg {
  animation: spin 1s linear infinite;
}
@keyframes spin {
  to {
    transform: rotate(360deg);
  }
}
details {
  margin-top: 18px;
  font-size: 13px;
  color: #5e7396;
}
summary {
  width: fit-content;
  margin-inline: auto;
  list-style: none;
  display: flex;
  gap: 4px;
  align-items: center;
  justify-content: center;
  cursor: pointer;
  padding: 7px;
  border-radius: 7px;
}
summary::-webkit-details-marker {
  display: none;
}
summary:hover,
summary:focus-visible {
  color: #175be7;
}
summary svg {
  transition: transform 0.2s;
}
details[open] svg {
  transform: rotate(180deg);
}
details p {
  padding: 7px 0 4px;
  line-height: 1.65;
  overflow-wrap: anywhere;
}
@media (max-width: 480px) {
  .branding {
    gap: 8px;
  }
  .edition {
    font-size: 11px;
    padding: 2px 6px;
  }
  .mark {
    font-size: 21px;
    gap: 8px;
  }
  .mark img {
    width: 34px;
    height: 34px;
  }
  header :deep(.compact .picker) {
    padding-inline: 10px;
    gap: 5px;
    min-height: 35px;
  }
  .auth {
    border-radius: 23px;
    padding: 46px clamp(20px, 6.6vw, 31px) 17px;
  }
  .auth.account {
    padding-bottom: 26px;
  }
  h1 {
    font-size: 24px;
    margin-bottom: 22px;
  }
  main {
    padding-block: calc(188px + var(--gap-top) + env(safe-area-inset-top))
      calc(75px + env(safe-area-inset-bottom));
  }
}
@media (max-width: 375px) {
  header {
    inset-inline: 12px;
  }
  .mark {
    gap: 5px;
    font-size: 18px;
  }
  .mark img {
    width: 29px;
    height: 29px;
  }
  .setup h1 {
    font-size: 20px;
  }
  header :deep(.compact .picker) {
    padding-inline: 7px;
    gap: 3px;
    font-size: 12px;
  }
}
@media (min-height: 626px) and (max-height: 810px) {
  .setup {
    --cat: min(67%, 258px);
  }
  .setup main {
    padding-block: calc(184px + env(safe-area-inset-top)) calc(27px + env(safe-area-inset-bottom));
  }
  .setup .auth {
    padding-block: 40px 26px;
  }
  .setup h1 {
    margin-bottom: 20px;
  }
}
@media (max-height: 625px) {
  .welcome {
    --cat: min(58%, 225px);
    --gap-top: 12px;
  }
  main {
    padding-block: calc(163px + env(safe-area-inset-top)) calc(25px + env(safe-area-inset-bottom));
  }
  .auth {
    padding-block: 37px 13px;
  }
  .auth.account {
    padding-bottom: 23px;
  }
  .secret + .secret {
    margin-top: 10px;
  }
  h1 {
    margin-bottom: 17px;
    font-size: 23px;
  }
  .secret input,
  .sign-in {
    height: 46px;
  }
  .sign-in,
  details {
    margin-top: 12px;
  }
}
@media (max-height: 470px) and (min-width: 560px) {
  .welcome {
    --cat: 155px;
  }
  main {
    padding-block: calc(94px + env(safe-area-inset-top)) calc(16px + env(safe-area-inset-bottom));
  }
  .auth {
    width: min(60%, 396px);
    padding: 27px 28px 9px;
  }
  .auth.account {
    padding-bottom: 16px;
  }
  .setup h1 {
    margin-bottom: 9px;
  }
  .setup .secret input,
  .setup .reveal,
  .setup .sign-in {
    height: 38px;
  }
  .setup .secret + .secret {
    margin-top: 8px;
  }
  .setup .sign-in {
    margin-top: 8px;
  }
  .setup .auth.account {
    padding-bottom: 12px;
  }
  #password-tip {
    font-size: 12px;
    margin-top: 6px;
  }
  header .mark {
    font-size: 19px;
    gap: 6px;
  }
  .mark img {
    width: 30px;
    height: 30px;
  }
  h1 {
    font-size: 21px;
    margin-bottom: 14px;
  }
  details {
    margin-top: 9px;
  }
}
</style>
