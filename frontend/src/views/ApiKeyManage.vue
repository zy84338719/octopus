<template>
  <div class="space-y-4">
    <!-- 头部 -->
    <div class="flex items-center gap-3">
      <h2 class="text-lg font-bold text-gray-800 dark:text-gray-100">API 密钥</h2>
      <span class="text-xs text-gray-400 dark:text-gray-500">给外部系统发独立调用凭证（X-API-Key），按 key 限流；明文仅创建时显示一次</span>
      <button @click="openCreate"
        class="ml-auto px-3 py-1.5 rounded-lg text-sm font-medium bg-blue-600 text-white hover:bg-blue-700">
        新建密钥
      </button>
    </div>

    <!-- 列表 -->
    <div class="bg-white dark:bg-gray-800 rounded-xl shadow overflow-hidden">
      <div v-if="items.length === 0" class="px-6 py-12 text-center text-gray-400 dark:text-gray-500 text-sm">
        暂无密钥——新建一个给集成方使用
      </div>
      <table v-else class="w-full text-sm">
        <thead>
          <tr class="text-left text-gray-400 dark:text-gray-500 border-b border-gray-100 dark:border-gray-700">
            <th class="px-5 py-3 font-medium">名称</th>
            <th class="px-5 py-3 font-medium">密钥前缀</th>
            <th class="px-5 py-3 font-medium">限流</th>
            <th class="px-5 py-3 font-medium">最近使用</th>
            <th class="px-5 py-3 font-medium">状态</th>
            <th class="px-5 py-3 font-medium text-right">操作</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="k in items" :key="k.id"
            class="border-b border-gray-50 dark:border-gray-700/50 last:border-b-0">
            <td class="px-5 py-3 text-gray-800 dark:text-gray-100">{{ k.name }}</td>
            <td class="px-5 py-3">
              <code class="px-1.5 py-0.5 rounded bg-gray-100 dark:bg-gray-700 text-[11px] text-gray-600 dark:text-gray-300">{{ k.keyPrefix }}…</code>
            </td>
            <td class="px-5 py-3 text-gray-600 dark:text-gray-300">{{ k.rateLimitPerMin > 0 ? k.rateLimitPerMin + '/分钟' : '默认 60/分钟' }}</td>
            <td class="px-5 py-3 text-gray-600 dark:text-gray-300">{{ k.lastUsedAt || '从未使用' }}</td>
            <td class="px-5 py-3">
              <span class="px-1.5 py-0.5 rounded text-[10px] font-medium"
                :class="k.enabled ? 'bg-green-100 dark:bg-green-900/40 text-green-600 dark:text-green-400' : 'bg-gray-100 dark:bg-gray-700 text-gray-400'">
                {{ k.enabled ? '启用' : '停用' }}
              </span>
            </td>
            <td class="px-5 py-3 text-right space-x-3">
              <button @click="toggle(k)" class="text-blue-600 dark:text-blue-400 hover:underline text-xs">{{ k.enabled ? '停用' : '启用' }}</button>
              <button @click="remove(k)" class="text-red-500 hover:underline text-xs">删除</button>
            </td>
          </tr>
        </tbody>
      </table>
    </div>

    <!-- 创建弹层 -->
    <div v-if="showCreate" class="fixed inset-0 bg-black/40 flex items-center justify-center z-50" @click.self="showCreate = false">
      <div class="bg-white dark:bg-gray-800 rounded-xl shadow-xl w-full max-w-lg p-6 space-y-4">
        <h3 class="text-base font-bold text-gray-800 dark:text-gray-100">新建 API 密钥</h3>
        <div>
          <label class="text-xs text-gray-500 dark:text-gray-400">名称（用途标识）</label>
          <input v-model="form.name" class="input-base w-full mt-1" placeholder="如：监控大屏推送" />
        </div>
        <div>
          <label class="text-xs text-gray-500 dark:text-gray-400">调用限流（次/分钟，0 = 默认 60）</label>
          <input v-model.number="form.rateLimitPerMin" type="number" min="0" max="10000" class="input-base w-full mt-1" />
        </div>
        <div class="flex justify-end gap-2 pt-2">
          <button @click="showCreate = false"
            class="px-4 py-2 rounded-lg text-sm bg-gray-100 dark:bg-gray-700 text-gray-600 dark:text-gray-300">取消</button>
          <button @click="create" class="px-4 py-2 rounded-lg text-sm bg-blue-600 text-white hover:bg-blue-700">创建</button>
        </div>
      </div>
    </div>

    <!-- 明文密钥展示弹层（仅此一次） -->
    <div v-if="createdKey" class="fixed inset-0 bg-black/40 flex items-center justify-center z-50">
      <div class="bg-white dark:bg-gray-800 rounded-xl shadow-xl w-full max-w-lg p-6 space-y-4">
        <h3 class="text-base font-bold text-gray-800 dark:text-gray-100">密钥已创建</h3>
        <p class="text-xs text-red-500">⚠ 明文仅此一次显示，关闭后无法再查看——请立即复制保存。</p>
        <div class="flex items-center gap-2">
          <code class="flex-1 px-3 py-2 rounded-lg bg-gray-100 dark:bg-gray-700 text-[12px] break-all text-gray-700 dark:text-gray-200">{{ createdKey }}</code>
          <button @click="copyKey" class="px-3 py-2 rounded-lg text-xs bg-blue-600 text-white hover:bg-blue-700 shrink-0">复制</button>
        </div>
        <div class="text-xs text-gray-500 dark:text-gray-400 space-y-1 pt-1">
          <p>调用方式：<code>curl -H "X-API-Key: &lt;密钥&gt;" -d '{"channelId":1,"content":"hi"}' /api/v2/ext/send/quick</code></p>
          <p>数据可见范围即创建人的通道权限；限流按 key 独立计算，超限返回 429。</p>
        </div>
        <div class="flex justify-end pt-2">
          <button @click="createdKey = ''"
            class="px-4 py-2 rounded-lg text-sm bg-gray-100 dark:bg-gray-700 text-gray-600 dark:text-gray-300">我已保存，关闭</button>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { apiKeyList, apiKeyCreate, apiKeyUpdate, apiKeyDelete, type ApiKey } from '../api/apikey'
import { useAppStore } from '../stores/app'

const appStore = useAppStore()

const items = ref<ApiKey[]>([])
const showCreate = ref(false)
const createdKey = ref('')
const form = ref({ name: '', rateLimitPerMin: 0 })

async function reload() {
  try {
    const resp = await apiKeyList()
    items.value = resp.list
  } catch (e) {
    appStore.showToast((e as Error).message, 'error')
  }
}

function openCreate() {
  form.value = { name: '', rateLimitPerMin: 0 }
  showCreate.value = true
}

async function create() {
  if (!form.value.name) return appStore.showToast('请填写名称', 'error')
  try {
    const resp = await apiKeyCreate({
      name: form.value.name,
      rateLimitPerMin: form.value.rateLimitPerMin || 0,
    })
    showCreate.value = false
    createdKey.value = resp.key
    await reload()
  } catch (e) {
    appStore.showToast((e as Error).message, 'error')
  }
}

async function copyKey() {
  try {
    await navigator.clipboard.writeText(createdKey.value)
    appStore.showToast('已复制', 'success')
  } catch {
    appStore.showToast('复制失败，请手动选中复制', 'error')
  }
}

async function toggle(k: ApiKey) {
  try {
    await apiKeyUpdate(k.id, { enabled: !k.enabled })
    await reload()
  } catch (e) {
    appStore.showToast((e as Error).message, 'error')
  }
}

async function remove(k: ApiKey) {
  if (!confirm(`确定删除密钥「${k.name}」？使用该密钥的集成方将立即 401。`)) return
  try {
    await apiKeyDelete(k.id)
    appStore.showToast('已删除', 'success')
    await reload()
  } catch (e) {
    appStore.showToast((e as Error).message, 'error')
  }
}

onMounted(reload)
</script>
