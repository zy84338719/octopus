<template>
  <div>
    <h2 class="text-lg font-semibold text-gray-700 dark:text-gray-200 mb-5">统计概览</h2>

    <div v-if="loading" class="text-center py-10 text-gray-400 dark:text-gray-500"><span class="spinner mr-2"></span>加载中...</div>

    <div v-else>
      <!-- 指标卡片 -->
      <div class="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-4 mb-6">
        <div class="bg-white dark:bg-gray-800 rounded-xl shadow p-5">
          <p class="text-xs text-gray-500 dark:text-gray-400 mb-1">总发送记录</p>
          <p class="text-3xl font-bold text-gray-800 dark:text-gray-100">{{ stats?.total ?? '—' }}</p>
        </div>
        <div class="bg-white dark:bg-gray-800 rounded-xl shadow p-5">
          <p class="text-xs text-gray-500 dark:text-gray-400 mb-1">成功数</p>
          <p class="text-3xl font-bold text-green-600 dark:text-green-400">{{ successCount }}</p>
        </div>
        <div class="bg-white dark:bg-gray-800 rounded-xl shadow p-5">
          <p class="text-xs text-gray-500 dark:text-gray-400 mb-1">成功率</p>
          <p class="text-3xl font-bold text-blue-600 dark:text-blue-400">{{ successRateStr }}</p>
        </div>
        <div class="bg-white dark:bg-gray-800 rounded-xl shadow p-5">
          <p class="text-xs text-gray-500 dark:text-gray-400 mb-1">失败数</p>
          <p class="text-3xl font-bold text-red-500 dark:text-red-400">{{ failCount }}</p>
        </div>
      </div>

      <!-- 运维总览 -->
      <div class="grid grid-cols-1 sm:grid-cols-3 gap-4 mb-6">
        <router-link to="/tickets" class="bg-white dark:bg-gray-800 rounded-xl shadow p-5 hover:ring-2 hover:ring-red-300 dark:hover:ring-red-800 transition-all">
          <p class="text-xs text-gray-500 dark:text-gray-400 mb-1">触发中告警工单</p>
          <p class="text-3xl font-bold" :class="firingTickets > 0 ? 'text-red-500 dark:text-red-400' : 'text-gray-400 dark:text-gray-500'">{{ firingTickets }}</p>
          <p class="text-[11px] text-gray-400 mt-1">{{ firingTickets > 0 ? '有告警正在升级提醒' : '无进行中的告警' }}</p>
        </router-link>
        <router-link to="/sessions" class="bg-white dark:bg-gray-800 rounded-xl shadow p-5 hover:ring-2 hover:ring-amber-300 dark:hover:ring-amber-800 transition-all">
          <p class="text-xs text-gray-500 dark:text-gray-400 mb-1">待确认 Agent 会话</p>
          <p class="text-3xl font-bold" :class="waitingSessions > 0 ? 'text-amber-500 dark:text-amber-400' : 'text-gray-400 dark:text-gray-500'">{{ waitingSessions }}</p>
          <p class="text-[11px] text-gray-400 mt-1">{{ waitingSessions > 0 ? '有会话等待授权/输入' : '无待确认会话' }}</p>
        </router-link>
        <router-link to="/inbox" class="bg-white dark:bg-gray-800 rounded-xl shadow p-5 hover:ring-2 hover:ring-blue-300 dark:hover:ring-blue-800 transition-all">
          <p class="text-xs text-gray-500 dark:text-gray-400 mb-1">收件箱未读</p>
          <p class="text-3xl font-bold" :class="unreadInbox > 0 ? 'text-blue-600 dark:text-blue-400' : 'text-gray-400 dark:text-gray-500'">{{ unreadInbox }}</p>
          <p class="text-[11px] text-gray-400 mt-1">{{ unreadInbox > 0 ? '有未读通知待查看' : '收件箱已清空' }}</p>
        </router-link>
      </div>

      <!-- 快速发送 -->
      <div class="bg-white dark:bg-gray-800 rounded-xl shadow p-5 mb-5">
        <h3 class="text-sm font-semibold text-gray-700 dark:text-gray-200 mb-4">快速发送</h3>
        <div class="grid grid-cols-1 lg:grid-cols-4 gap-3 items-start">
          <ChannelSelector v-model="qs.channelId" label="" hint="" />
          <select v-model="qs.msgType" class="input-base w-full">
            <option value="text">text</option>
            <option value="markdown">markdown</option>
            <option value="card">card（富格式卡片）</option>
          </select>
          <textarea v-model="qs.content" rows="1" class="input-base w-full resize-y" placeholder="消息内容（card 格式约定：# 标题 / - 字段: 值 / [按钮](链接)，无卡片能力通道自动回退 markdown）" />
          <button @click="quickSend" :disabled="qs.sending"
            class="px-4 py-2 bg-blue-600 text-white rounded-lg hover:bg-blue-700 disabled:opacity-50 text-sm">
            {{ qs.sending ? '发送中...' : '发送' }}
          </button>
        </div>
      </div>

      <!-- 图表区域 -->
      <div class="grid grid-cols-1 lg:grid-cols-3 gap-5 mb-5">
        <!-- 发送状态分布 -->
        <div class="lg:col-span-3 bg-white dark:bg-gray-800 rounded-xl shadow p-5">
          <h3 class="text-sm font-semibold text-gray-700 dark:text-gray-200 mb-4">发送状态分布</h3>
          <div v-if="!stats?.stats?.length" class="text-center text-gray-400 dark:text-gray-500 text-sm py-6">暂无数据</div>
          <div v-else class="grid grid-cols-1 sm:grid-cols-3 gap-6">
            <div v-for="item in stats.stats" :key="item.status" class="text-center">
              <div class="text-4xl font-bold mb-1"
                :class="item.status === 'success' ? 'text-green-600 dark:text-green-400' : item.status === 'failed' ? 'text-red-500 dark:text-red-400' : 'text-yellow-500 dark:text-yellow-400'">
                {{ item.count }}
              </div>
              <div class="text-sm text-gray-500 dark:text-gray-400">{{ statusLabel(item.status) }}</div>
              <div class="mt-2 h-2 bg-gray-100 dark:bg-gray-700 rounded-full overflow-hidden">
                <div class="h-full rounded-full transition-all"
                  :class="statusBarClass(item.status)"
                  :style="{ width: barWidth(item.count) + '%' }"></div>
              </div>
            </div>
          </div>
        </div>
      </div>

      <!-- 发送记录详情 -->
      <div class="bg-white dark:bg-gray-800 rounded-xl shadow">
        <div class="px-5 py-4 border-b border-gray-100 dark:border-gray-700 flex items-center justify-between">
          <h3 class="text-sm font-semibold text-gray-700 dark:text-gray-200">最近发送记录</h3>
          <router-link to="/history" class="text-xs text-blue-500 dark:text-blue-400 hover:underline">查看全部</router-link>
        </div>
        <div v-if="recentLoading" class="text-center py-6 text-gray-400 dark:text-gray-500 text-sm"><span class="spinner mr-2"></span>加载中...</div>
        <div v-else-if="recentLogs.length === 0" class="text-center py-6 text-gray-400 dark:text-gray-500 text-sm">暂无发送记录</div>
        <div v-else class="divide-y divide-gray-100 dark:divide-gray-700">
          <div v-for="log in recentLogs" :key="log.id" class="px-5 py-3 flex items-center gap-4">
            <span :class="statusDotClass(log.status)" class="w-2 h-2 rounded-full flex-shrink-0"></span>
            <span class="text-xs text-gray-400 dark:text-gray-500 w-36 flex-shrink-0">{{ log.createdAt }}</span>
            <span class="text-sm text-gray-700 dark:text-gray-300 flex-1 truncate">任务 #{{ log.taskId }}</span>
            <span v-if="log.channelName" class="text-xs text-gray-500 dark:text-gray-400 px-2 py-0.5 bg-gray-100 dark:bg-gray-700 rounded">{{ log.channelName }}</span>
            <span class="text-xs px-2 py-0.5 rounded bg-blue-100 dark:bg-blue-900/40 text-blue-700 dark:text-blue-300">{{ platformStore.getPlatformName(log.platformType) }}</span>
            <span :class="statusBadgeClass(log.status)" class="text-xs px-2 py-0.5 rounded">{{ log.status }}</span>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, onMounted } from 'vue'
import { sendLogStats, sendLogList, type SendStats, type SendLog } from '../api/sendlog'
import { sendQuick } from '../api/send'
import { get } from '../api/request'
import type { AlertTicketListResp } from '../api/ticket'
import type { AgentSessionListResp } from '../api/agent'
import { useToast } from '../stores/app'
import { usePlatformStore } from '../stores/platform'
import ChannelSelector from '../components/ChannelSelector.vue'

const toast = useToast()
const platformStore = usePlatformStore()
const stats = ref<SendStats | null>(null)
const loading = ref(false)
const recentLogs = ref<SendLog[]>([])
const recentLoading = ref(false)

// 运维总览：firing 工单 / 待确认会话 / 未读收件箱
const firingTickets = ref(0)
const waitingSessions = ref(0)
const unreadInbox = ref(0)

async function loadOpsOverview() {
  try {
    const [tickets, sessions, inbox] = await Promise.all([
      get<AlertTicketListResp>('/api/v2/alert/ticket/list?status=firing&pageSize=1'),
      get<AgentSessionListResp>('/api/v2/agent/session/list?state=waiting_permission&pageSize=1')
        .then(async r => {
          // waiting_permission + waiting_input 两态合计
          const w2 = await get<AgentSessionListResp>('/api/v2/agent/session/list?state=waiting_input&pageSize=1')
          return { total: r.total + w2.total }
        }),
      get<{ count: number }>('/api/v2/inbox/unread_count'),
    ])
    firingTickets.value = tickets.total
    waitingSessions.value = sessions.total
    unreadInbox.value = inbox.count
  } catch { /* 总览失败不打扰主统计 */ }
}

const qs = ref({ channelId: 0, msgType: 'text', content: '', sending: false })

async function quickSend() {
  if (!qs.value.channelId || !qs.value.content.trim()) {
    toast.error('请选择通道并填写内容')
    return
  }
  qs.value.sending = true
  try {
    const resp = await sendQuick({ channelId: qs.value.channelId, content: qs.value.content, msgType: qs.value.msgType })
    if (resp.status === 'success') {
      toast.success('发送成功')
      qs.value.content = ''
    } else {
      toast.error(resp.error || '发送失败')
    }
    load()
  } catch (e: unknown) {
    toast.error((e as Error).message)
  } finally {
    qs.value.sending = false
  }
}

const successCount = computed(() => {
  if (!stats.value?.stats) return '—'
  const s = stats.value.stats.find(i => i.status === 'success')
  return s ? s.count : 0
})

const failCount = computed(() => {
  if (!stats.value?.stats) return '—'
  const s = stats.value.stats.find(i => i.status === 'failed')
  return s ? s.count : 0
})

const successRateStr = computed(() => {
  if (!stats.value || !stats.value.total) return '—'
  const sc = stats.value.stats.find(i => i.status === 'success')
  if (!sc) return '0.0%'
  return ((sc.count / stats.value.total) * 100).toFixed(1) + '%'
})

function barWidth(count: number): number {
  if (!stats.value?.stats?.length) return 0
  const max = Math.max(...stats.value.stats.map(i => i.count))
  return max > 0 ? Math.round((count / max) * 100) : 0
}

function statusLabel(s: string) {
  if (s === 'success') return '成功'
  if (s === 'skipped') return '跳过'
  return '失败'
}

function statusBarClass(s: string) {
  if (s === 'success') return 'bg-green-500'
  if (s === 'skipped') return 'bg-yellow-400'
  return 'bg-red-400'
}

function statusDotClass(s: string) {
  if (s === 'success') return 'bg-green-500'
  if (s === 'skipped') return 'bg-yellow-400'
  return 'bg-red-500'
}

function statusBadgeClass(s: string) {
  if (s === 'success') return 'bg-green-100 text-green-700 dark:bg-green-900/40 dark:text-green-400'
  if (s === 'skipped') return 'bg-yellow-100 text-yellow-700 dark:bg-yellow-900/40 dark:text-yellow-400'
  return 'bg-red-100 text-red-700 dark:bg-red-900/40 dark:text-red-400'
}

async function load() {
  loading.value = true
  recentLoading.value = true
  try {
    const [statsData, logsData] = await Promise.all([
      sendLogStats(),
      sendLogList({ page: 1, pageSize: 10 }),
    ])
    stats.value = statsData
    recentLogs.value = logsData?.list || []
  } catch (e: unknown) {
    toast.error((e as Error).message)
  } finally {
    loading.value = false
    recentLoading.value = false
  }
}

onMounted(() => { load(); loadOpsOverview() })
</script>
