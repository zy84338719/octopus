<template>
  <div class="space-y-4">
    <!-- 头部：过滤 -->
    <div class="flex items-center gap-3 flex-wrap">
      <h2 class="text-lg font-bold text-gray-800 dark:text-gray-100">告警工单</h2>
      <span class="text-xs text-gray-400 dark:text-gray-500">firing 工单持续升级提醒；误报可手动关单（升级链随之停止）</span>
      <button @click="reload"
        class="ml-auto px-3 py-1.5 rounded-lg text-sm bg-white dark:bg-gray-800 shadow text-gray-600 dark:text-gray-300 hover:bg-gray-50 dark:hover:bg-gray-700">
        刷新
      </button>
    </div>

    <div class="bg-white dark:bg-gray-800 rounded-xl shadow p-4 grid grid-cols-2 md:grid-cols-4 gap-3">
      <div>
        <label class="block text-xs text-gray-500 dark:text-gray-400 mb-1">状态</label>
        <select v-model="filter.status" class="w-full input-base">
          <option value="">全部</option>
          <option value="firing">触发中</option>
          <option value="resolved">已恢复</option>
        </select>
      </div>
      <div>
        <label class="block text-xs text-gray-500 dark:text-gray-400 mb-1">来源</label>
        <select v-model="filter.source" class="w-full input-base">
          <option value="">全部</option>
          <option value="prometheus">Prometheus</option>
          <option value="grafana">Grafana</option>
          <option value="zeus">Zeus</option>
        </select>
      </div>
      <div class="col-span-2 flex items-end">
        <button @click="search" class="px-4 py-2 text-sm bg-blue-600 text-white rounded-lg hover:bg-blue-700 w-full">查询</button>
      </div>
    </div>

    <!-- 列表 -->
    <div class="bg-white dark:bg-gray-800 rounded-xl shadow overflow-hidden">
      <div v-if="items.length === 0" class="px-6 py-12 text-center text-gray-400 dark:text-gray-500 text-sm">
        暂无工单
      </div>
      <div v-for="t in items" :key="t.id" class="px-5 py-4 border-b border-gray-100 dark:border-gray-700 last:border-b-0">
        <div class="flex items-start gap-3">
          <span class="mt-1.5 w-2 h-2 rounded-full shrink-0"
            :class="t.status === 'firing' ? 'bg-red-500 animate-pulse' : 'bg-gray-300 dark:bg-gray-600'"></span>
          <div class="min-w-0 flex-1">
            <div class="flex items-center gap-2 flex-wrap">
              <span class="text-sm font-medium text-gray-800 dark:text-gray-100">{{ t.title }}</span>
              <span class="px-1.5 py-0.5 rounded text-[10px] font-medium"
                :class="t.status === 'firing' ? 'bg-red-100 dark:bg-red-900/40 text-red-600 dark:text-red-400' : 'bg-gray-100 dark:bg-gray-700 text-gray-500 dark:text-gray-400'">
                {{ t.status === 'firing' ? '触发中' : '已恢复' }}
              </span>
              <span v-if="t.severity" class="px-1.5 py-0.5 rounded text-[10px] font-medium bg-gray-100 dark:bg-gray-700 text-gray-500 dark:text-gray-400">
                {{ t.severity }}
              </span>
              <span v-if="t.suppressedCount > 0" class="px-1.5 py-0.5 rounded text-[10px] font-medium bg-blue-100 dark:bg-blue-900/40 text-blue-600 dark:text-blue-400">
                去重抑制 ×{{ t.suppressedCount }}
              </span>
              <span v-if="t.escalatedCount > 0" class="px-1.5 py-0.5 rounded text-[10px] font-medium bg-orange-100 dark:bg-orange-900/40 text-orange-600 dark:text-orange-400">
                已升级 ×{{ t.escalatedCount }}
              </span>
            </div>
            <div class="mt-1.5 text-[11px] text-gray-400 dark:text-gray-500 flex gap-3 flex-wrap">
              <span>{{ t.source }}</span>
              <span class="font-mono">{{ t.fingerprint.slice(0, 12) }}</span>
              <span>首见 {{ formatTime(t.firstSeenAt) }}</span>
              <span>最后通知 {{ formatTime(t.lastNotifiedAt) }}</span>
              <span v-if="t.resolvedAt">恢复 {{ formatTime(t.resolvedAt) }}</span>
            </div>
          </div>
          <button v-if="t.status === 'firing'" @click="openResolve(t)"
            class="shrink-0 text-xs text-red-500 hover:underline">手动关单</button>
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

    <!-- 关单弹窗 -->
    <div v-if="resolveTarget" class="fixed inset-0 bg-black/40 flex items-center justify-center z-50" @click.self="resolveTarget = null">
      <div class="bg-white dark:bg-gray-800 rounded-xl shadow-xl w-full max-w-md p-6 space-y-4">
        <h3 class="text-base font-bold text-gray-800 dark:text-gray-100">手动关单</h3>
        <p class="text-sm text-gray-500 dark:text-gray-400">
          「{{ resolveTarget.title }}」将置为已恢复，升级提醒随之停止。误报告警可用此操作终结。
        </p>
        <div>
          <label class="text-xs text-gray-500 dark:text-gray-400">关单原因（可选）</label>
          <input v-model="resolveReason" class="input-base w-full mt-1" placeholder="如：维护窗口内预期告警" />
        </div>
        <div class="flex justify-end gap-2 pt-2">
          <button @click="resolveTarget = null"
            class="px-4 py-2 rounded-lg text-sm bg-gray-100 dark:bg-gray-700 text-gray-600 dark:text-gray-300">取消</button>
          <button @click="doResolve"
            class="px-4 py-2 rounded-lg text-sm bg-red-500 text-white hover:bg-red-600">确认关单</button>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { alertTicketList, alertTicketResolve, type AlertTicket } from '../api/ticket'
import { useAppStore } from '../stores/app'

const appStore = useAppStore()

const items = ref<AlertTicket[]>([])
const total = ref(0)
const filter = ref({ status: 'firing', source: '', page: 1, pageSize: 20 })
const resolveTarget = ref<AlertTicket | null>(null)
const resolveReason = ref('')

const totalPages = computed(() => Math.max(1, Math.ceil(total.value / filter.value.pageSize)))

function formatTime(ms: number): string {
  return new Date(ms).toLocaleString('zh-CN', { hour12: false })
}

async function reload() {
  const resp = await alertTicketList({ ...filter.value })
  items.value = resp.list
  total.value = resp.total
}

function search() { filter.value.page = 1; reload() }
function prevPage() { if (filter.value.page > 1) { filter.value.page--; reload() } }
function nextPage() { if (filter.value.page < totalPages.value) { filter.value.page++; reload() } }

function openResolve(t: AlertTicket) {
  resolveTarget.value = t
  resolveReason.value = ''
}

async function doResolve() {
  if (!resolveTarget.value) return
  try {
    await alertTicketResolve(resolveTarget.value.id, resolveReason.value || undefined)
    appStore.showToast('已关单', 'success')
    resolveTarget.value = null
    await reload()
  } catch (e) {
    appStore.showToast((e as Error).message, 'error')
  }
}

onMounted(reload)
</script>
