<template>
  <div class="space-y-4">
    <!-- 头部：过滤 + 全部已读 -->
    <div class="flex items-center gap-3 flex-wrap">
      <h2 class="text-lg font-bold text-gray-800 dark:text-gray-100">站内收件箱</h2>
      <span v-if="unreadCount > 0" class="px-2 py-0.5 rounded-full bg-red-500 text-white text-xs font-medium">
        {{ unreadCount }} 未读
      </span>

      <label class="ml-auto flex items-center gap-1.5 text-sm text-gray-600 dark:text-gray-300">
        <input type="checkbox" v-model="filter.unreadOnly" @change="reload" class="rounded" />
        只看未读
      </label>
      <select v-model="filter.source" @change="reload"
        class="text-sm rounded-lg border border-gray-300 dark:border-gray-600 bg-white dark:bg-gray-700 px-2 py-1.5">
        <option value="">全部来源</option>
        <option value="agent">Agent</option>
        <option value="prometheus">Prometheus</option>
        <option value="grafana">Grafana</option>
        <option value="zeus">Zeus</option>
      </select>
      <button @click="markAllRead" :disabled="unreadCount === 0"
        class="px-3 py-1.5 rounded-lg text-sm font-medium bg-blue-600 text-white hover:bg-blue-700 disabled:opacity-40 disabled:cursor-not-allowed">
        全部已读
      </button>
    </div>

    <!-- 列表 -->
    <div class="bg-white dark:bg-gray-800 rounded-xl shadow overflow-hidden">
      <div v-if="items.length === 0" class="px-6 py-12 text-center text-gray-400 dark:text-gray-500 text-sm">
        暂无通知
      </div>
      <div v-for="item in items" :key="item.id"
        class="px-5 py-4 border-b border-gray-100 dark:border-gray-700 last:border-b-0"
        :class="item.read ? '' : 'bg-blue-50/60 dark:bg-blue-900/20'">
        <div class="flex items-start gap-3">
          <span class="mt-1 w-2 h-2 rounded-full shrink-0"
            :class="item.read ? 'bg-gray-300 dark:bg-gray-600' : priorityDotClass(item.priority)"></span>
          <div class="min-w-0 flex-1">
            <div class="flex items-center gap-2 flex-wrap">
              <span class="text-sm font-medium text-gray-800 dark:text-gray-100">{{ item.title }}</span>
              <span class="px-1.5 py-0.5 rounded text-[10px] font-medium bg-gray-100 dark:bg-gray-700 text-gray-500 dark:text-gray-400">
                {{ item.source }}
              </span>
              <span v-if="item.priority === 'urgent'" class="px-1.5 py-0.5 rounded text-[10px] font-medium bg-red-100 dark:bg-red-900/40 text-red-600 dark:text-red-400">
                紧急
              </span>
            </div>
            <pre class="mt-1 text-xs text-gray-500 dark:text-gray-400 whitespace-pre-wrap font-sans">{{ item.content }}</pre>
            <div class="mt-1.5 text-[11px] text-gray-400 dark:text-gray-500">
              {{ formatTime(item.createdAt) }} · {{ item.channelName }}
            </div>
          </div>
          <button v-if="!item.read" @click="markRead(item)"
            class="shrink-0 text-xs text-blue-600 dark:text-blue-400 hover:underline">标为已读</button>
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
import { inboxList, inboxRead, type InboxItem } from '../api/inbox'
import { useAppStore } from '../stores/app'

const appStore = useAppStore()

const items = ref<InboxItem[]>([])
const total = ref(0)
const unreadCount = ref(0)
const filter = ref({ unreadOnly: false, source: '', page: 1, pageSize: 20 })

const totalPages = computed(() => Math.max(1, Math.ceil(total.value / filter.value.pageSize)))

function priorityDotClass(priority: string): string {
  if (priority === 'urgent') return 'bg-red-500'
  if (priority === 'normal') return 'bg-blue-500'
  return 'bg-green-500'
}

function formatTime(ms: number): string {
  return new Date(ms).toLocaleString('zh-CN', { hour12: false })
}

async function reload() {
  try {
    const resp = await inboxList({ ...filter.value })
    items.value = resp.list
    total.value = resp.total
    unreadCount.value = resp.unreadCount
  } catch (e) {
    appStore.showToast((e as Error).message, 'error')
  }
}

async function markRead(item: InboxItem) {
  try {
    await inboxRead([item.id])
    item.read = true
    unreadCount.value = Math.max(0, unreadCount.value - 1)
  } catch (e) {
    appStore.showToast((e as Error).message, 'error')
  }
}

async function markAllRead() {
  try {
    const resp = await inboxRead(undefined, true)
    appStore.showToast(`已标记 ${resp.marked} 条为已读`, 'success')
    await reload()
  } catch (e) {
    appStore.showToast((e as Error).message, 'error')
  }
}

function prevPage() {
  if (filter.value.page > 1) { filter.value.page--; reload() }
}
function nextPage() {
  if (filter.value.page < totalPages.value) { filter.value.page++; reload() }
}

onMounted(reload)
</script>
