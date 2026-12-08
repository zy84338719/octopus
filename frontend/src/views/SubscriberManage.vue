<template>
  <div class="space-y-4">
    <!-- 头部 -->
    <div class="flex items-center gap-3">
      <h2 class="text-lg font-bold text-gray-800 dark:text-gray-100">订阅偏好</h2>
      <span class="text-xs text-gray-400 dark:text-gray-500">路由规则 actions.subscribers 按「人」投递：解析为各自偏好通道；免打扰窗口内非紧急通知跳过</span>
      <button @click="openCreate"
        class="ml-auto px-3 py-1.5 rounded-lg text-sm font-medium bg-blue-600 text-white hover:bg-blue-700">
        新增订阅人
      </button>
    </div>

    <!-- 列表 -->
    <div class="bg-white dark:bg-gray-800 rounded-xl shadow overflow-hidden">
      <div v-if="items.length === 0" class="px-6 py-12 text-center text-gray-400 dark:text-gray-500 text-sm">
        暂无订阅人
      </div>
      <table v-else class="w-full text-sm">
        <thead>
          <tr class="text-left text-gray-400 dark:text-gray-500 border-b border-gray-100 dark:border-gray-700">
            <th class="px-5 py-3 font-medium">用户</th>
            <th class="px-5 py-3 font-medium">偏好通道</th>
            <th class="px-5 py-3 font-medium">订阅来源</th>
            <th class="px-5 py-3 font-medium">免打扰</th>
            <th class="px-5 py-3 font-medium">状态</th>
            <th class="px-5 py-3 font-medium text-right">操作</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="s in items" :key="s.id"
            class="border-b border-gray-50 dark:border-gray-700/50 last:border-b-0">
            <td class="px-5 py-3">
              <div class="text-gray-800 dark:text-gray-100">{{ s.displayName || s.uid }}</div>
              <div class="text-[11px] text-gray-400">{{ s.uid }}</div>
            </td>
            <td class="px-5 py-3 text-gray-600 dark:text-gray-300">{{ channelNames(s.channels) }}</td>
            <td class="px-5 py-3">
              <span v-if="s.sources.length === 0" class="text-gray-400">全部</span>
              <span v-else class="flex gap-1 flex-wrap">
                <span v-for="src in s.sources" :key="src"
                  class="px-1.5 py-0.5 rounded text-[10px] bg-gray-100 dark:bg-gray-700 text-gray-500 dark:text-gray-400">{{ src }}</span>
              </span>
            </td>
            <td class="px-5 py-3 text-gray-600 dark:text-gray-300">{{ s.quiet || '—' }}</td>
            <td class="px-5 py-3">
              <span class="px-1.5 py-0.5 rounded text-[10px] font-medium"
                :class="s.enabled ? 'bg-green-100 dark:bg-green-900/40 text-green-600 dark:text-green-400' : 'bg-gray-100 dark:bg-gray-700 text-gray-400'">
                {{ s.enabled ? '启用' : '停用' }}
              </span>
            </td>
            <td class="px-5 py-3 text-right space-x-3">
              <button @click="openEdit(s)" class="text-blue-600 dark:text-blue-400 hover:underline text-xs">编辑</button>
              <button @click="remove(s)" class="text-red-500 hover:underline text-xs">删除</button>
            </td>
          </tr>
        </tbody>
      </table>
    </div>

    <!-- 编辑弹层 -->
    <div v-if="showModal" class="fixed inset-0 bg-black/40 flex items-center justify-center z-50" @click.self="showModal = false">
      <div class="bg-white dark:bg-gray-800 rounded-xl shadow-xl w-full max-w-lg p-6 space-y-4">
        <h3 class="text-base font-bold text-gray-800 dark:text-gray-100">
          {{ editing ? '编辑订阅人' : '新增订阅人' }}
        </h3>

        <div>
          <label class="text-xs text-gray-500 dark:text-gray-400">用户 ID（zeus iam userId）</label>
          <input v-model="form.uid" :disabled="editing !== null" class="input-base w-full mt-1" placeholder="如：zhangyi" />
        </div>
        <div>
          <label class="text-xs text-gray-500 dark:text-gray-400">显示名（可选）</label>
          <input v-model="form.displayName" class="input-base w-full mt-1" placeholder="如：张奕" />
        </div>
        <div>
          <label class="text-xs text-gray-500 dark:text-gray-400">偏好通道（多选）</label>
          <div class="mt-1 max-h-36 overflow-y-auto rounded-lg border border-gray-200 dark:border-gray-600 p-2 space-y-1">
            <label v-for="ch in allChannels" :key="ch.id" class="flex items-center gap-2 text-sm">
              <input type="checkbox" :value="ch.id" v-model="form.channels" class="rounded" />
              <span class="text-gray-700 dark:text-gray-200">{{ ch.name }}</span>
              <span class="text-[10px] text-gray-400">{{ ch.type }}</span>
            </label>
          </div>
        </div>
        <div>
          <label class="text-xs text-gray-500 dark:text-gray-400">订阅来源（不选 = 全部）</label>
          <div class="mt-1 flex gap-3 flex-wrap">
            <label v-for="src in allSources" :key="src" class="flex items-center gap-1.5 text-sm">
              <input type="checkbox" :value="src" v-model="form.sources" class="rounded" />
              <span class="text-gray-700 dark:text-gray-200">{{ src }}</span>
            </label>
          </div>
        </div>
        <div class="grid grid-cols-2 gap-3">
          <div>
            <label class="text-xs text-gray-500 dark:text-gray-400">免打扰开始（HH:MM）</label>
            <input v-model="form.quietStart" type="time" class="input-base w-full mt-1" />
          </div>
          <div>
            <label class="text-xs text-gray-500 dark:text-gray-400">免打扰结束（HH:MM）</label>
            <input v-model="form.quietEnd" type="time" class="input-base w-full mt-1" />
          </div>
        </div>
        <label class="flex items-center gap-2 text-sm text-gray-700 dark:text-gray-200">
          <input type="checkbox" v-model="form.enabled" class="rounded" /> 启用
        </label>

        <div class="flex justify-end gap-2 pt-2">
          <button @click="showModal = false"
            class="px-4 py-2 rounded-lg text-sm bg-gray-100 dark:bg-gray-700 text-gray-600 dark:text-gray-300">取消</button>
          <button @click="save"
            class="px-4 py-2 rounded-lg text-sm bg-blue-600 text-white hover:bg-blue-700">保存</button>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { subscriberList, subscriberCreate, subscriberUpdate, subscriberDelete, type Subscriber } from '../api/subscriber'
import { channelList, type Channel } from '../api/channel'
import { useAppStore } from '../stores/app'

const appStore = useAppStore()

const items = ref<Subscriber[]>([])
const allChannels = ref<Channel[]>([])
const showModal = ref(false)
const editing = ref<Subscriber | null>(null)

const allSources = ['agent', 'prometheus', 'grafana', 'zeus']

const emptyForm = () => ({
  uid: '',
  displayName: '',
  channels: [] as number[],
  sources: [] as string[],
  quietStart: '',
  quietEnd: '',
  enabled: true,
})
const form = ref(emptyForm())

function channelNames(ids: number[]): string {
  if (ids.length === 0) return '—'
  return ids
    .map(id => allChannels.value.find(c => c.id === id)?.name || `#${id}`)
    .join('、')
}

function hhmmToMin(v: string): number | undefined {
  if (!v) return undefined
  const [h, m] = v.split(':').map(Number)
  if (Number.isNaN(h) || Number.isNaN(m)) return undefined
  return h * 60 + m
}

function minToHHMM(min?: number): string {
  if (min === undefined) return ''
  const h = Math.floor(min / 60), m = min % 60
  return `${String(h).padStart(2, '0')}:${String(m).padStart(2, '0')}`
}

async function reload() {
  try {
    const resp = await subscriberList()
    items.value = resp.list
    const chans = await channelList({ pageSize: 200 })
    allChannels.value = chans.list
  } catch (e) {
    appStore.showToast((e as Error).message, 'error')
  }
}

function openCreate() {
  editing.value = null
  form.value = emptyForm()
  showModal.value = true
}

function openEdit(s: Subscriber) {
  editing.value = s
  form.value = {
    uid: s.uid,
    displayName: s.displayName,
    channels: [...s.channels],
    sources: [...s.sources],
    quietStart: minToHHMM(s.quietStartMin),
    quietEnd: minToHHMM(s.quietEndMin),
    enabled: s.enabled,
  }
  showModal.value = true
}

async function save() {
  if (!form.value.uid) return appStore.showToast('请填写用户 ID', 'error')
  const body = {
    displayName: form.value.displayName,
    channels: form.value.channels,
    sources: form.value.sources,
    quietStartMin: hhmmToMin(form.value.quietStart),
    quietEndMin: hhmmToMin(form.value.quietEnd),
    enabled: form.value.enabled,
  }
  try {
    if (editing.value) {
      await subscriberUpdate(editing.value.id, body)
    } else {
      await subscriberCreate({ uid: form.value.uid, ...body })
    }
    appStore.showToast('保存成功', 'success')
    showModal.value = false
    await reload()
  } catch (e) {
    appStore.showToast((e as Error).message, 'error')
  }
}

async function remove(s: Subscriber) {
  try {
    await subscriberDelete(s.id)
    appStore.showToast('已删除', 'success')
    await reload()
  } catch (e) {
    appStore.showToast((e as Error).message, 'error')
  }
}

onMounted(reload)
</script>
