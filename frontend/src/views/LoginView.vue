<template>
  <div class="min-h-screen flex items-center justify-center bg-gray-100 dark:bg-gray-900 px-4">
    <!-- 密码过期阻断页 -->
    <div v-if="mustChange" class="w-full max-w-sm bg-white dark:bg-gray-800 rounded-2xl shadow-xl p-8 space-y-5 text-center">
      <svg class="w-12 h-12 mx-auto text-amber-500" fill="none" viewBox="0 0 24 24" stroke="currentColor">
        <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2"
          d="M12 9v2m0 4h.01M12 3l9.09 16H2.91L12 3z" />
      </svg>
      <h2 class="text-lg font-bold text-gray-800 dark:text-gray-100">密码已过期或被重置</h2>
      <p class="text-sm text-gray-500 dark:text-gray-400">
        请先前往 <strong>Zeus IAM 平台</strong>修改密码，然后返回此处重新登录。
      </p>
      <button @click="resetAndRetry"
        class="w-full py-2.5 rounded-lg bg-blue-600 hover:bg-blue-700 text-white font-medium transition-colors">
        重新登录
      </button>
    </div>

    <!-- 正常登录表单 -->
    <div v-else class="w-full max-w-sm bg-white dark:bg-gray-800 rounded-2xl shadow-xl p-8 space-y-5">
      <div class="flex flex-col items-center gap-2">
        <svg class="w-10 h-10 text-blue-600 dark:text-blue-400" fill="none" viewBox="0 0 24 24" stroke="currentColor">
          <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2"
            d="M8 9l3 3-3 3m5 0h3M5 20h14a2 2 0 002-2V6a2 2 0 00-2-2H5a2 2 0 00-2 2v12a2 2 0 002 2z" />
        </svg>
        <h1 class="text-xl font-bold text-gray-800 dark:text-gray-100">Octopus 消息平台</h1>
        <p class="text-xs text-gray-400">统一账号认证由 Zeus 平台提供</p>
      </div>

      <form class="space-y-4" @submit.prevent="onSubmit">
        <div class="space-y-1">
          <label class="block text-sm font-medium text-gray-700 dark:text-gray-300">用户名</label>
          <input v-model="username" autocomplete="username"
            class="w-full px-3 py-2 rounded-lg border border-gray-300 dark:border-gray-600 bg-white dark:bg-gray-700 text-gray-800 dark:text-gray-100 focus:outline-none focus:ring-2 focus:ring-blue-500"
            placeholder="Zeus 账号" />
        </div>

        <div class="space-y-1">
          <label class="block text-sm font-medium text-gray-700 dark:text-gray-300">密码</label>
          <input v-model="password" type="password" autocomplete="current-password"
            class="w-full px-3 py-2 rounded-lg border border-gray-300 dark:border-gray-600 bg-white dark:bg-gray-700 text-gray-800 dark:text-gray-100 focus:outline-none focus:ring-2 focus:ring-blue-500"
            placeholder="••••••••" />
        </div>

        <div v-if="captcha.enabled" class="space-y-1">
          <label class="block text-sm font-medium text-gray-700 dark:text-gray-300">图形验证码</label>
          <div class="flex items-center gap-2">
            <input v-model="captchaValue"
              class="flex-1 px-3 py-2 rounded-lg border border-gray-300 dark:border-gray-600 bg-white dark:bg-gray-700 text-gray-800 dark:text-gray-100 focus:outline-none focus:ring-2 focus:ring-blue-500"
              placeholder="输入验证码" />
            <img v-if="captcha.imageBase64" :src="captcha.imageBase64" alt="验证码"
              class="h-10 rounded cursor-pointer border border-gray-200 dark:border-gray-600"
              title="点击刷新" @click="loadCaptcha" />
          </div>
        </div>

        <div v-if="totpStage" class="space-y-1">
          <label class="block text-sm font-medium text-gray-700 dark:text-gray-300">两步验证码</label>
          <input v-model="totpCode" inputmode="numeric" maxlength="10"
            class="w-full px-3 py-2 rounded-lg border border-gray-300 dark:border-gray-600 bg-white dark:bg-gray-700 text-gray-800 dark:text-gray-100 focus:outline-none focus:ring-2 focus:ring-blue-500 tracking-widest"
            placeholder="6 位动态码或恢复码" />
        </div>

        <p v-if="errorMsg" class="text-sm text-red-500">{{ errorMsg }}</p>

        <button type="submit" :disabled="submitting"
          class="w-full py-2.5 rounded-lg bg-blue-600 hover:bg-blue-700 disabled:opacity-50 text-white font-medium transition-colors">
          {{ submitting ? '登录中…' : (totpStage ? '验证并登录' : '登录') }}
        </button>
      </form>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, onMounted } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import {
  getCaptcha, login, totpVerify, loginStoreTokens, clearTokens,
  type CaptchaResp,
} from '../api/auth'

const route = useRoute()
const router = useRouter()

const username = ref('')
const password = ref('')
const captcha = ref<CaptchaResp>({ enabled: false, captchaId: '', imageBase64: '' })
const captchaValue = ref('')
const totpStage = ref(false)
const totpCode = ref('')
const tmpToken = ref('')
const mustChange = ref(false)
const errorMsg = ref('')
const submitting = ref(false)

async function loadCaptcha() {
  try {
    captcha.value = await getCaptcha()
  } catch { /* ignore */ }
}

onMounted(loadCaptcha)

async function onSubmit() {
  errorMsg.value = ''
  if (totpStage.value) {
    if (!totpCode.value) { errorMsg.value = '请输入两步验证码'; return }
    submitting.value = true
    try {
      const data = await totpVerify(totpCode.value, tmpToken.value)
      await loginStoreTokens(data)
      finish()
    } catch (e) {
      errorMsg.value = e instanceof Error ? e.message : '验证失败'
    } finally {
      submitting.value = false
    }
    return
  }

  if (!username.value || !password.value) { errorMsg.value = '请输入用户名和密码'; return }
  submitting.value = true
  try {
    const data = await login({
      username: username.value,
      password: password.value,
      captchaId: captcha.value.enabled ? captcha.value.captchaId : undefined,
      captchaValue: captcha.value.enabled ? captchaValue.value : undefined,
    })
    if (data.totpRequired) {
      // 两步验证中态：不落正式 token，进入验证码输入阶段
      tmpToken.value = data.tmpToken
      totpStage.value = true
      return
    }
    await loginStoreTokens(data)
    if (data.mustChangePassword) {
      // 阻断进入主界面：密码已过期/被重置，必须先去 zeus IAM 改密再重新登录
      mustChange.value = true
      submitting.value = false
      return
    }
    finish()
  } catch (e) {
    errorMsg.value = e instanceof Error ? e.message : '登录失败'
    if (captcha.value.enabled) {
      captchaValue.value = ''
      loadCaptcha()
    }
  } finally {
    submitting.value = false
  }
}

function finish() {
  const redirect = typeof route.query.redirect === 'string' ? route.query.redirect : '/dashboard'
  router.replace(redirect)
}

function resetAndRetry() {
  clearTokens()
  mustChange.value = false
  username.value = ''
  password.value = ''
  captchaValue.value = ''
  totpStage.value = false
  totpCode.value = ''
  tmpToken.value = ''
  loadCaptcha()
}
</script>
