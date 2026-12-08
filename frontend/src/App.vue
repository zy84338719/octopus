<template>
  <div class="min-h-screen">
    <div class="min-h-screen bg-gray-100 dark:bg-gray-900 transition-colors duration-300">
    <!-- 顶部标题栏（登录页隐藏） -->
    <header v-if="showChrome" class="bg-blue-600 dark:bg-gray-800 shadow-md transition-colors duration-300">
      <div class="max-w-7xl mx-auto px-6 py-4 flex items-center gap-3">
        <svg class="w-7 h-7 text-white" fill="none" viewBox="0 0 24 24" stroke="currentColor">
          <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M8 9l3 3-3 3m5 0h3M5 20h14a2 2 0 002-2V6a2 2 0 00-2-2H5a2 2 0 00-2 2v12a2 2 0 002 2z"/>
        </svg>
        <h1 class="text-white text-xl font-bold tracking-wide">Octopus 消息平台</h1>
        <span class="ml-auto text-blue-200 dark:text-gray-400 text-sm">调试面板</span>
        <span v-if="userInfo" class="ml-3 text-xs text-blue-100 dark:text-gray-400">
          {{ userInfo.username }}
          <span class="ml-1 px-1.5 py-0.5 rounded text-[10px] font-medium"
            :class="userInfo.role === 'admin' ? 'bg-yellow-500/30 text-yellow-200' : 'bg-white/10 text-blue-200'">
            {{ userInfo.role }}
          </span>
          <button @click="onLogout"
            class="ml-2 text-blue-200 hover:text-white underline underline-offset-2"
            title="退出登录">退出</button>
        </span>

          <!-- 主题切换按钮 -->
          <button @click="toggleTheme"
            class="ml-3 p-2 rounded-lg bg-white/10 hover:bg-white/20 dark:bg-gray-700 dark:hover:bg-gray-600 transition-colors"
            :title="isDark ? '切换到亮色模式' : '切换到暗色模式'">
            <!-- 太阳图标（暗色时显示，点击切换回亮色） -->
            <svg v-if="isDark" class="w-5 h-5 text-yellow-300" fill="currentColor" viewBox="0 0 24 24">
              <path d="M12 2.25a.75.75 0 01.75.75v2.25a.75.75 0 01-1.5 0V3a.75.75 0 01.75-.75zM7.5 12a4.5 4.5 0 119 0 4.5 4.5 0 01-9 0zM18.894 6.166a.75.75 0 00-1.06-1.06l-1.591 1.59a.75.75 0 101.06 1.061l1.591-1.59zM21.75 12a.75.75 0 01-.75.75h-2.25a.75.75 0 010-1.5H21a.75.75 0 01.75.75zM17.834 18.894a.75.75 0 001.06-1.06l-1.59-1.591a.75.75 0 10-1.061 1.06l1.59 1.591zM12 18a.75.75 0 01.75.75V21a.75.75 0 01-1.5 0v-2.25A.75.75 0 0112 18zM7.758 17.303a.75.75 0 00-1.061-1.06l-1.591 1.59a.75.75 0 001.06 1.061l1.591-1.59zM6 12a.75.75 0 01-.75.75H3a.75.75 0 010-1.5h2.25A.75.75 0 016 12zM6.697 7.757a.75.75 0 001.06-1.06l-1.59-1.591a.75.75 0 00-1.061 1.06l1.59 1.591z"/>
            </svg>
            <!-- 月亮图标（亮色时显示，点击切换到暗色） -->
            <svg v-else class="w-5 h-5 text-white" fill="currentColor" viewBox="0 0 24 24">
              <path fill-rule="evenodd" d="M9.528 1.718a.75.75 0 01.162.819A8.97 8.97 0 009 6a9 9 0 009 9 8.97 8.97 0 003.463-.69.75.75 0 01.981.98 10.503 10.503 0 01-9.694 6.46c-5.799 0-10.5-4.701-10.5-10.5 0-4.368 2.667-8.112 6.46-9.694a.75.75 0 01.818.162z" clip-rule="evenodd"/>
            </svg>
          </button>
        </div>
      </header>

      <!-- Tab 导航（登录页隐藏） -->
      <div v-if="showChrome" class="max-w-7xl mx-auto px-6 mt-5">
        <div class="flex gap-1 bg-white dark:bg-gray-800 rounded-xl shadow p-1 w-fit flex-wrap overflow-x-auto max-w-full">
          <router-link v-for="tab in visibleTabs" :key="tab.path" :to="tab.path"
            class="relative px-5 py-2 rounded-lg text-sm font-medium transition-all text-gray-500 dark:text-gray-400 hover:text-gray-800 dark:hover:text-gray-100"
            active-class="bg-blue-600 text-white shadow dark:bg-blue-700">
            {{ tab.label }}
            <span v-if="tab.path === '/inbox' && unreadCount > 0"
              class="absolute -top-1.5 -right-1.5 min-w-[18px] h-[18px] px-1 rounded-full bg-red-500 text-white text-[10px] font-bold flex items-center justify-center">
              {{ unreadCount > 99 ? '99+' : unreadCount }}
            </span>
          </router-link>
        </div>
      </div>

      <!-- 全局提示 -->
      <div class="fixed top-5 right-5 z-50 flex flex-col gap-2">
        <TransitionGroup name="toast">
          <div v-for="t in appStore.toasts" :key="t.id"
            class="px-5 py-3 rounded-lg shadow-lg text-white text-sm max-w-sm"
            :class="t.type === 'success' ? 'bg-green-500 dark:bg-green-600' : 'bg-red-500 dark:bg-red-600'">
            {{ t.msg }}
          </div>
        </TransitionGroup>
      </div>

      <!-- 页面内容 -->
      <div class="max-w-7xl mx-auto px-6 py-6">
        <RouterView />
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, onMounted, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useAppStore } from './stores/app'
import { usePlatformStore } from './stores/platform'
import { useTheme } from './composables/useTheme'
import { get } from './api/request'
import { getMe, logout } from './api/auth'

const route = useRoute()
const router = useRouter()
const appStore = useAppStore()
const platformStore = usePlatformStore()
const { isDark, toggleTheme, initTheme } = useTheme()

interface UserInfo {
  userId: string
  username: string
  role: string
}

const userInfo = ref<UserInfo | null>(null)
const unreadCount = ref(0)
let unreadTimer: ReturnType<typeof setInterval> | null = null

// 登录页不渲染顶栏与页签
const showChrome = computed(() => route.path !== '/login')

// 收件箱未读角标：路由切换 + 60s 兜底轮询（复用统一请求层，401 自续期）
async function refreshUnread() {
  if (!userInfo.value) return
  try {
    unreadCount.value = await get<number>('/api/v2/inbox/unread_count')
  } catch { /* 静默：角标刷新失败不打扰 */ }
}

function startUnreadPolling() {
  if (unreadTimer) return
  unreadTimer = setInterval(refreshUnread, 60_000)
}

const tabs = [
  { path: '/dashboard', label: '统计概览' },
  { path: '/platform', label: '平台管理', admin: true },
  { path: '/channels', label: '通道管理' },
  { path: '/subscribers', label: '订阅偏好' },
  { path: '/apikeys', label: 'API 密钥' },
  { path: '/tasks', label: '定时任务' },
  { path: '/templates', label: '消息模板' },
  { path: '/content', label: '内容预览' },
  { path: '/history', label: '发送历史' },
  { path: '/tickets', label: '告警工单' },
  { path: '/sessions', label: 'Agent 会话' },
  { path: '/inbox', label: '收件箱' },
  { path: '/docs', label: 'API 文档' },
]

const visibleTabs = computed(() => {
  if (userInfo.value?.role === 'admin') return tabs
  return tabs.filter(t => !t.admin)
})

async function loadUser() {
  try {
    userInfo.value = await getMe()
    if (userInfo.value) {
      await refreshUnread()
      startUnreadPolling()
    }
  } catch { /* ignore */ }
}

async function onLogout() {
  await logout()
  userInfo.value = null
  unreadCount.value = 0
  router.replace('/login')
}

// 路由切换时刷新角标（读完收件箱回来角标即消）
watch(() => route.path, () => {
  if (showChrome.value) refreshUnread()
})

onMounted(() => {
  initTheme()
  if (showChrome.value) loadUser()
  platformStore.loadPlatforms()
})
</script>

<style>
.toast-enter-active { transition: all 0.3s ease-out; }
.toast-leave-active { transition: all 0.2s ease-in; }
.toast-enter-from { opacity: 0; transform: translateX(30px); }
.toast-leave-to { opacity: 0; transform: translateX(30px); }
</style>
