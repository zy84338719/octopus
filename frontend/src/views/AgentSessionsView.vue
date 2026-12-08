<template>
  <div class="space-y-4">
    <!-- 头部：过滤 -->
    <div class="flex items-center gap-3 flex-wrap">
      <h2 class="text-lg font-bold text-gray-800 dark:text-gray-100">Agent 会话</h2>
      <span class="text-xs text-gray-400 dark:text-gray-500">智能体会话状态跟踪；waiting 态即待人工介入（可在 IM 里回复 ok/deny 确认）</span>
      <button @click="reload"
        class="ml-auto px-3 py-1.5 rounded-lg text-sm bg-white dark:bg-gray-800 shadow text-gray-600 dark:text-gray-300 hover:bg-gray-50 dark:hover:bg-gray-700">
        刷新
      </button>
    </div>

    <div class="bg-white dark:bg-gray-800 rounded-xl shadow p-4 grid grid-cols-2 md:grid-cols-4 gap-3">
      <div>
        <label class="block text-xs text-gray-500 dark:text-gray-400 mb-1">平台</label>
        <input v-model="filter.agent" @keyup.enter="search" class="w-full input-base" placeholder="如 zcode / cc" />
      </div>
      <div>
        <label class="block text-xs text-gray-500 dark:text-gray-400 mb-1">状态</label>
        <select v-model="filter.state" class="w-full input-base">
          <option value="">全部</option>
          <option value="running">运行中</option>
          <option value="waiting_permission">待授权</option>
          <option value="waiting_input">待输入</option>
          <option value="done">已结束</option>
          <option value="error">错误</option>
        </select>
      </div>
      <div>
        <label class="block text-xs text-gray-500 dark:text-gray-400 mb-1">优先级</label>
        <select v-model="filter.priority" class="w-full input-base">
          <option value="">全部</option>
          <option value="urgent">紧急</option>
          <option value="normal">普通</option>
          <option value="info">信息</option>
        </select>
      </div>
      <div class="flex items-end">
        <button @click="search" class="px-4 py-2 text-sm bg-blue-600 text-white rounded-lg hover:bg-blue-700 w-full">查询</button>
      </div>
    </div>

    <!-- 列表 -->
    <div class="bg-white dark:bg-gray-800 rounded-xl shadow overflow-hidden">
      <div v-if="items.length === 0" class="px-6 py-12 text-center text-gray-400 dark:text-gray-500 text-sm">
        暂无会话
      </div>
      <div v-for="s in items" :key="s.id" class="px-5 py-4 border-b border-gray-100 dark:border-gray-700 last:border-b-0">
        <div class="flex items-start gap-3">
          <span class="mt-1.5 w-2 h-2 rounded-full shrink-0" :class="stateDotClass(s.state)"></span>
          <div class="min-w-0 flex-1">
            <div class="flex items-center gap-2 flex-wrap">
              <span class="text-sm font-medium text-gray-800 dark:text-gray-100">{{ s.projectName || s.agent }}</span>
              <span class="px-1.5 py-0.5 rounded text-[10px] font-medium" :class="stateBadgeClass(s.state)">{{ stateLabel(s.state) }}</span>
              <span v-if="s.priority === 'urgent'" class="px-1.5 py-0.5 rounded text-[10px] font-medium bg-red-100 dark:bg-red-900/40 text-red-600 dark:text-red-400">紧急</span>
              <span v-if="s.reminderWorthy" class="px-1.5 py-0.5 rounded text-[10px] font-medium bg-amber-100 dark:bg-amber-900/40 text-amber-600 dark:text-amber-400">待确认</span>
              <span v-if="s.escalatedCount > 0" class="px-1.5 py-0.5 rounded text-[10px] font-medium bg-orange-100 dark:bg-orange-900/40 text-orange-600 dark:text-orange-400">
                已提醒 ×{{ s.escalatedCount }}
              </span>
            </div>
            <pre v-if="s.lastMessage" class="mt-1 text-xs text-gray-500 dark:text-gray-400 whitespace-pre-wrap font-sans line-clamp-3">{{ s.lastMessage }}</pre>
            <div class="mt-1.5 text-[11px] text-gray-400 dark:text-gray-500 flex gap-3 flex-wrap">
              <span>{{ s.agent }}</span>
              <span v-if="s.branch">{{ s.branch }}</span>
              <span class="font-mono">#{{ s.id }}</span>
              <span>{{ formatTime(s.lastEventAt) }}</span>
              <span v-if="s.ackedBy">已确认 by {{ s.ackedBy }}</span>
            </div>
            <!-- 网页端确认（与 IM 指令 ok/deny/done 同一状态机） -->
            <div v-if="isWaiting(s.state) || s.state === 'error'" class="mt-2 flex gap-2">
              <button @click="confirmSession(s, 'ok')"
                class="px-2.5 py-1 rounded-lg text-xs bg-green-600 text-white hover:bg-green-700">✅ 确认放行</button>
              <button @click="confirmSession(s, 'deny')"
                class="px-2.5 py-1 rounded-lg text-xs bg-red-500 text-white hover:bg-red-600">❌ 拒绝</button>
              <button @click="confirmSession(s, 'done')"
                class="px-2.5 py-1 rounded-lg text-xs bg-gray-200 dark:bg-gray-700 text-gray-600 dark:text-gray-300 hover:bg-gray-300 dark:hover:bg-gray-600">✔ 结束</button>
            </div>
          </div>
        </div>
      </div>
    </div>

    <!-- 分页 -->
    <div v-if="total > filter.pageSize" class="flex items-center justify-center gap-3 text-sm">
      <button @click="prevPage" :disabled="filter.page <= 1"
        class="px-3 py-1.5 rounded-lg bg-white dark:bg-gray-800 shadow disabled:opacity-40">上一页</button>
      <span class="text-gray-500 dark:text-gray-400">{{ filter.page }} / {{ totalPages }}</span>
      <button @click="nextPage" :disabled="filter.page >= totalPages"
        class="px-3 py-1.5 rounded-lg bg-white dark:bg-gray-800 shadow disabled:opacity-40">下一页</button>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useAppStore } from '../stores/app'
import { agentSessionList, agentSessionConfirm, type AgentSession } from '../api/agent'

const appStore = useAppStore()

const items = ref<AgentSession[]>([])
const total = ref(0)
const filter = ref({ agent: '', state: '', priority: '', page: 1, pageSize: 20 })

const totalPages = computed(() => Math.max(1, Math.ceil(total.value / filter.value.pageSize)))

function stateDotClass(state: string): string {
  if (state === 'waiting_permission') return 'bg-red-500 animate-pulse'
  if (state === 'waiting_input') return 'bg-amber-500 animate-pulse'
  if (state === 'error') return 'bg-red-700'
  if (state === 'done') return 'bg-gray-300 dark:bg-gray-600'
  return 'bg-green-500'
}

function stateBadgeClass(state: string): string {
  if (state === 'waiting_permission') return 'bg-red-100 dark:bg-red-900/40 text-red-600 dark:text-red-400'
  if (state === 'waiting_input') return 'bg-amber-100 dark:bg-amber-900/40 text-amber-600 dark:text-amber-400'
  if (state === 'error') return 'bg-red-100 dark:bg-red-900/40 text-red-700 dark:text-red-400'
  if (state === 'done') return 'bg-gray-100 dark:bg-gray-700 text-gray-500 dark:text-gray-400'
  return 'bg-green-100 dark:bg-green-900/40 text-green-600 dark:text-green-400'
}

function stateLabel(state: string): string {
  const map: Record<string, string> = {
    running: '运行中',
    waiting_permission: '待授权',
    waiting_input: '待输入',
    done: '已结束',
    error: '错误',
  }
  return map[state] || state
}

function formatTime(ms: number): string {
  return new Date(ms).toLocaleString('zh-CN', { hour12: false })
}

async function reload() {
  const resp = await agentSessionList({ ...filter.value })
  items.value = resp.list
  total.value = resp.total
}

function search() { filter.value.page = 1; reload() }
function prevPage() { if (filter.value.page > 1) { filter.value.page--; reload() } }
function nextPage() { if (filter.value.page < totalPages.value) { filter.value.page++; reload() } }

function isWaiting(state: string): boolean {
  return state === 'waiting_permission' || state === 'waiting_input'
}

async function confirmSession(s: AgentSession, action: 'ok' | 'deny' | 'done') {
  let reason = ''
  if (action === 'deny') {
    reason = prompt(`拒绝会话 #${s.id}（${s.projectName || s.agent}），原因（可选）：`) ?? ''
    if (reason === null) return
  } else {
    const labels: Record<string, string> = { ok: '确认放行', done: '结束' }
    if (!confirm(`确定对会话 #${s.id}（${s.projectName || s.agent}）执行「${labels[action]}」？`)) return
  }
  try {
    const resp = await agentSessionConfirm(s.id, action, reason)
    appStore.showToast(resp.message || '已确认', 'success')
    await reload()
  } catch (e) {
    appStore.showToast((e as Error).message, 'error')
  }
}

onMounted(reload)
</script>
