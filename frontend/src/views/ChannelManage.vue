<template>
  <div class="space-y-6">
    <div class="flex items-center justify-between">
      <h2 class="text-lg font-semibold text-gray-800 dark:text-gray-200">通道管理</h2>
      <button @click="openCreate" class="px-4 py-2 bg-blue-600 text-white rounded-lg hover:bg-blue-700 text-sm">
        + 新建通道
      </button>
    </div>

    <!-- 类型筛选 -->
    <div class="flex gap-2 flex-wrap">
      <button v-for="t in allTypes" :key="t.type" @click="filterType = filterType === t.type ? '' : t.type"
        class="px-3 py-1.5 rounded-full text-xs font-medium transition-colors"
        :class="filterType === t.type ? 'bg-blue-600 text-white' : 'bg-gray-100 dark:bg-gray-700 text-gray-600 dark:text-gray-300 hover:bg-gray-200'">
        {{ t.name }}
      </button>
    </div>

    <!-- 通道列表 -->
    <div class="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-3 gap-4">
      <div v-for="ch in filteredChannels" :key="ch.id"
        class="bg-white dark:bg-gray-800 rounded-xl shadow p-4 space-y-2 border border-gray-100 dark:border-gray-700">
        <div class="flex items-center justify-between">
          <span class="font-medium text-gray-800 dark:text-gray-200">{{ ch.name }}</span>
          <span class="text-xs px-2 py-0.5 rounded-full"
            :class="ch.status === 1 ? 'bg-green-100 text-green-700 dark:bg-green-900/30 dark:text-green-400' : 'bg-gray-100 text-gray-500'">
            {{ ch.status === 1 ? '启用' : '停用' }}
          </span>
        </div>
        <div class="text-xs text-gray-500 dark:text-gray-400">
          类型: <span class="font-medium">{{ typeNameMap[ch.type] || ch.type }}</span>
        </div>
        <div v-if="ch.description" class="text-xs text-gray-400 truncate">{{ ch.description }}</div>
        <!-- 接入地址（prometheus / zeus / agent 接入通道） -->
        <div v-if="isIngestType(ch.type) && alertToken(ch)" class="space-y-1">
          <div class="text-xs text-gray-400 dark:text-gray-500">{{ ingestLabel(ch.type) }}</div>
          <div class="flex items-center gap-1">
            <code class="text-xs bg-gray-100 dark:bg-gray-700 px-2 py-1 rounded flex-1 truncate text-gray-600 dark:text-gray-300">
              POST /api/v2/webhook/alert/{{ alertToken(ch) }}
            </code>
            <button @click="copyAlertUrl(alertToken(ch))" class="text-xs px-2 py-1 bg-gray-100 dark:bg-gray-700 rounded hover:bg-gray-200 dark:hover:bg-gray-600 text-gray-500">
              复制
            </button>
          </div>
        </div>
        <!-- 微信 ClawBot 扫码绑定（未绑定时显示） -->
        <div v-if="ch.type === 'weixin_claw' && !isClawBound(ch)" class="pt-2">
          <button @click="startClawBind(ch)" class="text-xs px-3 py-1 bg-amber-50 text-amber-600 rounded hover:bg-amber-100 dark:bg-amber-900/30 dark:text-amber-400 border border-amber-200 dark:border-amber-700">
            扫码绑定微信
          </button>
        </div>
        <!-- 微信 ClawBot 绑定二维码弹层 -->
        <div v-if="clawBind.show && clawBind.channelId" class="fixed inset-0 z-50 flex items-center justify-center bg-black/50" @click.self="clawBind.show = false">
          <div class="bg-white dark:bg-gray-800 rounded-xl shadow-xl p-6 w-80 text-center space-y-3">
            <h3 class="text-base font-semibold text-gray-800 dark:text-gray-200">扫码绑定微信</h3>
            <img v-if="clawBind.qrImg" :src="clawBind.qrImg" class="mx-auto w-56 h-56" alt="二维码" />
            <p class="text-xs text-gray-400">{{ clawBind.statusText }}</p>
            <button @click="clawBind.show = false" class="text-xs text-gray-400 hover:text-gray-600 dark:hover:text-gray-300">关闭</button>
          </div>
        </div>

        <div class="flex gap-2 pt-2">
          <button @click="testChannel(ch)" class="text-xs px-3 py-1 bg-green-50 text-green-600 rounded hover:bg-green-100 dark:bg-green-900/30 dark:text-green-400">
            测试
          </button>
          <button @click="openEdit(ch)" class="text-xs px-3 py-1 bg-blue-50 text-blue-600 rounded hover:bg-blue-100 dark:bg-blue-900/30 dark:text-blue-400">
            编辑
          </button>
          <button @click="deleteChannel(ch)" class="text-xs px-3 py-1 bg-red-50 text-red-600 rounded hover:bg-red-100 dark:bg-red-900/30 dark:text-red-400">
            删除
          </button>
        </div>
      </div>
    </div>

    <div v-if="filteredChannels.length === 0" class="text-center text-gray-400 py-12">
      暂无通道数据
    </div>

    <!-- 创建/编辑弹窗 -->
    <div v-if="showModal" class="fixed inset-0 bg-black/50 flex items-center justify-center z-50" @click.self="showModal = false">
      <div class="bg-white dark:bg-gray-800 rounded-2xl shadow-xl w-full max-w-lg max-h-[80vh] overflow-y-auto p-6 space-y-4">
        <h3 class="text-lg font-semibold text-gray-800 dark:text-gray-200">
          {{ editingChannel ? '编辑通道' : '新建通道' }}
        </h3>

        <div class="space-y-1">
          <label class="block text-sm font-medium text-gray-700 dark:text-gray-300">通道名称</label>
          <input v-model="form.name" class="input-base w-full" placeholder="输入通道名称" />
        </div>

        <div class="space-y-1">
          <label class="block text-sm font-medium text-gray-700 dark:text-gray-300">通道类型</label>
          <select v-model="form.type" class="input-base w-full" :disabled="!!editingChannel">
            <option value="" disabled>选择类型</option>
            <option v-for="t in allTypes" :key="t.type" :value="t.type">{{ t.name }}</option>
          </select>
        </div>

        <div class="space-y-1">
          <label class="block text-sm font-medium text-gray-700 dark:text-gray-300">描述</label>
          <input v-model="form.description" class="input-base w-full" placeholder="可选" />
        </div>

        <div class="space-y-1">
          <label class="block text-sm font-medium text-gray-700 dark:text-gray-300">状态</label>
          <select v-model="form.status" class="input-base w-full">
            <option :value="1">启用</option>
            <option :value="0">停用</option>
          </select>
        </div>

        <!-- 动态配置表单 -->
        <div v-if="form.type" class="border-t pt-4 dark:border-gray-700">
          <h4 class="text-sm font-medium text-gray-700 dark:text-gray-300 mb-3">通道配置</h4>
          <ChannelConfigForm :configSchema="getConfigSchema(form.type)" v-model="form.config" />
        </div>

        <!-- 接入通道路由规则编辑（P1：match/actions/dedup/escalate 可视化编排） -->
        <div v-if="form.type && isIngestType(form.type)" class="border-t pt-4 dark:border-gray-700">
          <h4 class="text-sm font-medium text-gray-700 dark:text-gray-300 mb-3">路由规则</h4>
          <RoutingRulesEditor v-model="form.config" />
        </div>

        <div class="flex gap-3 pt-4">
          <button @click="showModal = false" class="flex-1 px-4 py-2 bg-gray-100 dark:bg-gray-700 text-gray-600 dark:text-gray-300 rounded-lg hover:bg-gray-200">
            取消
          </button>
          <button @click="submitForm" :disabled="submitting"
            class="flex-1 px-4 py-2 bg-blue-600 text-white rounded-lg hover:bg-blue-700 disabled:opacity-50">
            {{ submitting ? '保存中...' : '保存' }}
          </button>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, reactive, computed, onMounted } from 'vue'
import { channelList, channelCreate, channelUpdate, channelDelete, channelTest, channelTypes, channelTypeNames, channelClawQRCode, channelClawQRCodePNG, channelClawBindStatus, isIngestType, type Channel, type ChannelTypeInfo, type ChannelForm } from '../api/channel'
import { useAppStore } from '../stores/app'
import ChannelConfigForm from '../components/ChannelConfigForm.vue'
import RoutingRulesEditor from '../components/RoutingRulesEditor.vue'

const appStore = useAppStore()

const channels = ref<Channel[]>([])
const allTypes = ref<ChannelTypeInfo[]>([])
const filterType = ref('')
const showModal = ref(false)
const editingChannel = ref<Channel | null>(null)
const submitting = ref(false)

const typeNameMap = channelTypeNames

const clawBind = reactive({ show: false, channelId: 0, qrImg: '', qrcode: '', statusText: '', timer: 0 as unknown as ReturnType<typeof setInterval> })

function isClawBound(ch: Channel): boolean {
  try {
    const cfg = JSON.parse(ch.config || '{}')
    return !!cfg.bot_token
  } catch {
    return false
  }
}

async function startClawBind(ch: Channel) {
  clawBind.show = true
  clawBind.channelId = ch.id
  clawBind.statusText = '获取二维码中…'
  clawBind.qrImg = ''
  clawBind.qrcode = ''
  try {
    const data = await channelClawQRCode(ch.id)
    clawBind.qrcode = data.qrcode
    // 二维码图片（PNG 接口，带鉴权，转 blob 展示）
    clawBind.qrImg = URL.createObjectURL(await channelClawQRCodePNG(ch.id, data.url))
    clawBind.statusText = '请用微信扫码'
    pollClawStatus(ch.id)
  } catch (e) {
    clawBind.statusText = (e as Error).message
  }
}

function pollClawStatus(channelId: number) {
  clearInterval(clawBind.timer)
  clawBind.timer = setInterval(async () => {
    if (!clawBind.show || !clawBind.qrcode) {
      clearInterval(clawBind.timer)
      return
    }
    try {
      const body = await channelClawBindStatus(channelId, clawBind.qrcode)
      if (body.status === 'confirmed') {
        clearInterval(clawBind.timer)
        clawBind.statusText = '绑定成功'
        clawBind.show = false
        appStore.showToast('微信绑定成功', 'success')
        loadChannels()
      }
    } catch { /* 轮询失败继续 */ }
  }, 2000)
}

function ingestLabel(type: string): string {
  if (type === 'zeus') return 'Zeus 任务接入地址:'
  if (type === 'agent') return '智能体接入地址（hook 推送）:'
  return 'Alertmanager/Grafana 接入地址:'
}

const form = ref<ChannelForm & { status: number }>({
  name: '',
  type: '',
  description: '',
  config: '{}',
  status: 1,
})

const filteredChannels = computed(() => {
  if (!filterType.value) return channels.value
  return channels.value.filter(c => c.type === filterType.value)
})

function getConfigSchema(type: string): string {
  const t = allTypes.value.find(tt => tt.type === type)
  return t?.configSchema || '{}'
}

async function loadChannels() {
  try {
    const resp = await channelList()
    channels.value = resp.list || []
  } catch { /* ignore */ }
}

async function loadTypes() {
  try {
    const resp = await channelTypes()
    allTypes.value = resp.types || []
  } catch { /* ignore */ }
}

function openCreate() {
  editingChannel.value = null
  form.value = { name: '', type: '', description: '', config: '{}', status: 1 }
  showModal.value = true
}

function openEdit(ch: Channel) {
  editingChannel.value = ch
  form.value = {
    id: ch.id,
    name: ch.name,
    type: ch.type,
    description: ch.description,
    config: ch.config,
    status: ch.status,
  }
  showModal.value = true
}

async function submitForm() {
  if (!form.value.name || !form.value.type) {
    appStore.showToast('请填写名称和类型', 'error')
    return
  }
  submitting.value = true
  try {
    if (editingChannel.value) {
      await channelUpdate(form.value)
      appStore.showToast('更新成功', 'success')
    } else {
      await channelCreate(form.value)
      appStore.showToast('创建成功', 'success')
    }
    showModal.value = false
    await loadChannels()
  } catch (e: unknown) {
    appStore.showToast((e as Error).message, 'error')
  } finally {
    submitting.value = false
  }
}

async function deleteChannel(ch: Channel) {
  if (!confirm(`确定删除通道"${ch.name}"？`)) return
  try {
    await channelDelete(ch.id)
    appStore.showToast('删除成功', 'success')
    await loadChannels()
  } catch (e: unknown) {
    appStore.showToast((e as Error).message, 'error')
  }
}

async function testChannel(ch: Channel) {
  try {
    const resp = await channelTest(ch.id)
    appStore.showToast(resp.message || (resp.success ? '测试成功' : '测试失败'), resp.success ? 'success' : 'error')
  } catch (e: unknown) {
    appStore.showToast((e as Error).message, 'error')
  }
}

// prometheus 接入通道的 token 明文存放在 config 中（URL 即凭证，与钉钉机器人一致）
function alertToken(ch: Channel): string {
  try {
    const cfg = JSON.parse(ch.config || '{}')
    return cfg.token || ''
  } catch {
    return ''
  }
}

function copyAlertUrl(token: string) {
  const url = `${window.location.origin}/api/v2/webhook/alert/${token}`
  navigator.clipboard.writeText(url).then(() => {
    appStore.showToast('已复制到剪贴板', 'success')
  }).catch(() => {
    appStore.showToast('复制失败', 'error')
  })
}

onMounted(() => {
  loadChannels()
  loadTypes()
})
</script>
