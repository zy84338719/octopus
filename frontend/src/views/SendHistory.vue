<template>
  <div>
    <div class="flex items-center justify-between mb-4">
      <h2 class="text-lg font-semibold text-gray-700 dark:text-gray-200">发送历史</h2>
      <button @click="exportCsv" class="flex items-center gap-1.5 text-sm bg-green-600 hover:bg-green-700 text-white px-4 py-2 rounded-lg transition">
        <svg class="w-4 h-4" fill="none" viewBox="0 0 24 24" stroke="currentColor"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M12 10v6m0 0l-3-3m3 3l3-3m2 8H7a2 2 0 01-2-2V5a2 2 0 012-2h5.586a1 1 0 01.707.293l5.414 5.414a1 1 0 01.293.707V19a2 2 0 01-2 2z"/></svg>
        导出 CSV
      </button>
    </div>

    <!-- 筛选条件 -->
    <div class="bg-white dark:bg-gray-800 rounded-xl shadow p-4 mb-5">
      <div class="grid grid-cols-2 md:grid-cols-4 gap-3">
        <div>
          <label class="block text-xs text-gray-500 dark:text-gray-400 mb-1">状态</label>
          <select v-model="filter.status" class="w-full input-base">
            <option value="">全部</option>
            <option value="success">成功</option>
            <option value="failed">失败</option>
            <option value="pending">待投递</option>
            <option value="sending">投递中</option>
          </select>
        </div>
        <div>
          <label class="block text-xs text-gray-500 dark:text-gray-400 mb-1">平台类型</label>
          <select v-model="filter.platformType" class="w-full input-base">
            <option :value="0">全部</option>
            <option v-for="opt in platformOptions" :key="opt.value" :value="opt.value">{{ opt.label }}</option>
          </select>
        </div>
        <div>
          <label class="block text-xs text-gray-500 dark:text-gray-400 mb-1">开始日期</label>
          <input type="date" v-model="filter.startTime"
            class="w-full input-base" />
        </div>
        <div>
          <label class="block text-xs text-gray-500 dark:text-gray-400 mb-1">结束日期</label>
          <input type="date" v-model="filter.endTime"
            class="w-full input-base" />
        </div>
      </div>
      <div class="flex gap-2 mt-3">
        <button @click="search" class="px-4 py-2 text-sm bg-blue-600 text-white rounded-lg hover:bg-blue-700">搜索</button>
        <button @click="resetFilter" class="px-4 py-2 text-sm border border-gray-200 dark:border-gray-600 text-gray-600 dark:text-gray-400 rounded-lg hover:bg-gray-50 dark:hover:bg-gray-700">重置</button>
      </div>
    </div>

    <!-- 列表 -->
    <div class="bg-white dark:bg-gray-800 rounded-xl shadow overflow-x-auto">
      <table class="w-full text-sm">
        <thead class="bg-gray-50 dark:bg-gray-700 text-gray-500 dark:text-gray-400 uppercase text-xs">
          <tr>
            <th class="px-4 py-3 text-left">时间</th>
            <th class="px-4 py-3 text-left">任务</th>
            <th class="px-4 py-3 text-left">通道</th>
            <th class="px-4 py-3 text-left">平台</th>
            <th class="px-4 py-3 text-left">状态</th>
            <th class="px-4 py-3 text-left">状态码</th>
            <th class="px-4 py-3 text-left">耗时</th>
            <th class="px-4 py-3 text-left">详情</th>
          </tr>
        </thead>
        <tbody>
          <tr v-if="loading"><td colspan="8" class="px-4 py-8 text-center text-gray-400 dark:text-gray-500"><span class="spinner mr-2"></span>加载中...</td></tr>
          <tr v-else-if="logs.length === 0"><td colspan="8" class="px-4 py-8 text-center text-gray-400 dark:text-gray-500">暂无数据</td></tr>
          <template v-for="log in logs" :key="log.id">
            <tr class="border-t border-gray-100 dark:border-gray-700 hover:bg-gray-50 dark:hover:bg-gray-700/50 cursor-pointer transition" @click="toggleExpand(log.id)">
              <td class="px-4 py-3 text-xs text-gray-500 dark:text-gray-400">{{ log.createdAt }}</td>
              <td class="px-4 py-3 font-medium text-gray-800 dark:text-gray-200">{{ log.taskId }}</td>
              <td class="px-4 py-3">
                <span v-if="log.channelName" class="text-xs text-gray-700 dark:text-gray-300">{{ log.channelName }}</span>
                <span v-else class="text-xs text-gray-400">—</span>
              </td>
              <td class="px-4 py-3"><span class="bg-blue-100 dark:bg-blue-900/40 text-blue-700 dark:text-blue-300 px-2 py-0.5 rounded text-xs">{{ platformStore.getPlatformName(log.platformType) }}</span></td>
              <td class="px-4 py-3">
                <span :class="statusClass(log.status)" class="px-2 py-0.5 rounded text-xs">{{ statusLabel(log.status) }}</span>
              </td>
              <td class="px-4 py-3 text-xs">
                <span v-if="log.statusCode" :class="log.statusCode >= 200 && log.statusCode < 300 ? 'bg-green-100 text-green-700 dark:bg-green-900/40 dark:text-green-400' : 'bg-red-100 text-red-700 dark:bg-red-900/40 dark:text-red-400'" class="px-2 py-0.5 rounded text-xs">{{ log.statusCode }}</span>
                <span v-else class="text-gray-400">—</span>
              </td>
              <td class="px-4 py-3 text-xs text-gray-500 dark:text-gray-400">{{ log.duration || '—' }}</td>
              <td class="px-4 py-3 text-xs text-blue-500 dark:text-blue-400">{{ expandedId === log.id ? '收起 ▲' : '展开 ▼' }}</td>
            </tr>
            <tr v-if="expandedId === log.id" class="bg-gray-50 dark:bg-gray-700/50 border-t border-gray-100 dark:border-gray-700">
              <td colspan="8" class="px-4 py-4">
                <div class="grid grid-cols-1 md:grid-cols-2 gap-4">
                  <div>
                    <p class="text-xs font-semibold text-gray-600 dark:text-gray-400 mb-1">请求体</p>
                    <pre class="text-xs bg-white dark:bg-gray-800 border border-gray-200 dark:border-gray-600 rounded-lg p-3 overflow-auto max-h-48 whitespace-pre-wrap dark:text-gray-300">{{ tryFormatJson(log.requestBody) }}</pre>
                  </div>
                  <div>
                    <p class="text-xs font-semibold text-gray-600 dark:text-gray-400 mb-1">响应体</p>
                    <pre class="text-xs bg-white dark:bg-gray-800 border border-gray-200 dark:border-gray-600 rounded-lg p-3 overflow-auto max-h-48 whitespace-pre-wrap dark:text-gray-300">{{ tryFormatJson(log.responseBody) }}</pre>
                  </div>
                  <div v-if="log.errorMsg" class="md:col-span-2">
                    <p class="text-xs font-semibold text-red-600 mb-1">错误信息</p>
                    <pre class="text-xs bg-red-50 dark:bg-red-900/30 border border-red-200 dark:border-red-800 rounded-lg p-3 whitespace-pre-wrap text-red-700 dark:text-red-400">{{ log.errorMsg }}</pre>
                  </div>
                </div>
              </td>
            </tr>
          </template>
        </tbody>
      </table>
      <div class="px-4 py-3 flex justify-between items-center text-sm text-gray-500 dark:text-gray-400 border-t border-gray-100 dark:border-gray-700">
        <span>共 {{ total }} 条</span>
        <div class="flex gap-2">
          <button @click="prevPage" :disabled="page <= 1" class="px-3 py-1 border dark:border-gray-600 rounded disabled:opacity-40 dark:text-gray-300">上一页</button>
          <span class="px-3 py-1">{{ page }}</span>
          <button @click="nextPage" :disabled="page * pageSize >= total" class="px-3 py-1 border dark:border-gray-600 rounded disabled:opacity-40 dark:text-gray-300">下一页</button>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, reactive, computed, onMounted } from 'vue'
import { sendLogList, type SendLog } from '../api/sendlog'
import { useToast } from '../stores/app'
import { usePlatformStore } from '../stores/platform'
import { usePagination } from '../composables/usePagination'

const toast = useToast()
const platformStore = usePlatformStore()
const expandedId = ref<number | null>(null)

const platformOptions = computed(() =>
  Object.entries(platformStore.platformMap).map(([type, name]) => ({ value: Number(type), label: name }))
)

const filter = reactive({ platformType: 0, status: '', startTime: '', endTime: '' })

const { items: logs, total, page, pageSize, loading, load, prevPage, nextPage } = usePagination<SendLog>(
  (p, ps) => sendLogList({
    page: p,
    pageSize: ps,
    ...(filter.status ? { status: filter.status } : {}),
    ...(filter.platformType ? { platformType: filter.platformType } : {}),
    ...(filter.startTime ? { startTime: filter.startTime } : {}),
    ...(filter.endTime ? { endTime: filter.endTime + ' 23:59:59' } : {}),
  }),
  20
)

function statusClass(s: string) {
  if (s === 'success') return 'bg-green-100 text-green-700 dark:bg-green-900/40 dark:text-green-400'
  if (s === 'pending' || s === 'sending') return 'bg-blue-100 text-blue-700 dark:bg-blue-900/40 dark:text-blue-400'
  return 'bg-red-100 text-red-700 dark:bg-red-900/40 dark:text-red-400'
}
function statusLabel(s: string) {
  if (s === 'success') return '✓ 成功'
  if (s === 'pending') return '⏳ 待投递'
  if (s === 'sending') return '↗ 投递中'
  return '✗ 失败'
}

function toggleExpand(id: number) {
  expandedId.value = expandedId.value === id ? null : id
}

function tryFormatJson(str: string): string {
  if (!str) return str
  try { return JSON.stringify(JSON.parse(str), null, 2) } catch { return str }
}

function search() { page.value = 1; load() }
function resetFilter() {
  filter.platformType = 0
  filter.status = ''
  filter.startTime = ''
  filter.endTime = ''
  search()
}

// ==================== 导出 CSV ====================
function exportCsv() {
  if (logs.value.length === 0) {
    toast.error('当前无数据可导出')
    return
  }
  const headers = ['ID', '时间', '任务ID', '平台类型', '状态', '状态码', '耗时(ms)', '错误信息']
  const rows = logs.value.map(log => [
    log.id,
    log.createdAt,
    log.taskId,
    log.platformType,
    log.status,
    log.statusCode || '',
    log.duration || '',
    (log.errorMsg || '').replace(/"/g, '""'),
  ])

  const csvContent = [headers, ...rows]
    .map(row => row.map(cell => `"${cell}"`).join(','))
    .join('\n')

  const bom = '\uFEFF' // UTF-8 BOM，避免 Excel 中文乱码
  const blob = new Blob([bom + csvContent], { type: 'text/csv;charset=utf-8;' })
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = `发送历史_${new Date().toISOString().slice(0, 10)}.csv`
  document.body.appendChild(a)
  a.click()
  document.body.removeChild(a)
  URL.revokeObjectURL(url)
  toast.success(`已导出 ${logs.value.length} 条记录`)
}

onMounted(() => { load() })
</script>
