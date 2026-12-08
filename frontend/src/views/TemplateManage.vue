<template>
  <div>
    <div class="flex items-center justify-between mb-4">
      <h2 class="text-lg font-semibold text-gray-700 dark:text-gray-200">消息模板</h2>
      <button @click="openModal(null)" class="bg-blue-600 hover:bg-blue-700 text-white text-sm px-4 py-2 rounded-lg transition">+ 新增模板</button>
    </div>

    <!-- 分类筛选 -->
    <div class="flex gap-2 mb-4 flex-wrap">
      <button v-for="cat in categories" :key="cat.value" @click="filterCategory = filterCategory === cat.value ? '' : cat.value"
        class="px-3 py-1.5 rounded-full text-xs font-medium transition-colors"
        :class="filterCategory === cat.value ? 'bg-blue-600 text-white' : 'bg-gray-100 dark:bg-gray-700 text-gray-600 dark:text-gray-300 hover:bg-gray-200'">
        {{ cat.label }}
      </button>
    </div>

    <div v-if="loading" class="text-center py-10 text-gray-400 dark:text-gray-500"><span class="spinner mr-2"></span>加载中...</div>

    <div v-else>
      <div v-if="filteredTemplates.length === 0" class="bg-white dark:bg-gray-800 rounded-xl shadow p-8 text-center text-gray-400 dark:text-gray-500">暂无模板</div>
      <div class="grid grid-cols-1 md:grid-cols-2 xl:grid-cols-3 gap-4">
        <div v-for="tmpl in filteredTemplates" :key="tmpl.id" class="bg-white dark:bg-gray-800 rounded-xl shadow p-4 border border-transparent hover:border-blue-200 dark:hover:border-blue-700 transition">
          <div class="flex items-start justify-between mb-2">
            <div>
              <p class="font-medium text-gray-800 dark:text-gray-200 text-sm">{{ tmpl.name }}</p>
              <p v-if="tmpl.description" class="text-xs text-gray-400 dark:text-gray-500 mt-0.5">{{ tmpl.description }}</p>
            </div>
            <span class="bg-purple-100 dark:bg-purple-900/40 text-purple-700 dark:text-purple-300 px-2 py-0.5 rounded text-xs ml-2 shrink-0">
              {{ tmpl.category || 'custom' }}
            </span>
          </div>
          <div class="text-xs bg-gray-50 dark:bg-gray-700 border border-gray-100 dark:border-gray-600 rounded-lg p-3 overflow-auto max-h-40 mb-3">
            <template v-for="(seg, i) in renderContent(tmpl.templateContent)" :key="i">
              <span v-if="seg.type === 'text'">{{ seg.text }}</span>
              <span v-else class="bg-amber-100 dark:bg-amber-900/40 text-amber-700 dark:text-amber-300 px-1 py-0.5 rounded font-mono text-[11px] font-medium">{{ seg.text }}</span>
            </template>
          </div>
          <div v-if="tmpl.variables" class="text-xs text-gray-400 mb-2">
            变量: <span v-for="v in parseVars(tmpl.variables)" :key="v.name" class="inline-block bg-gray-100 dark:bg-gray-700 rounded px-1.5 py-0.5 mr-1 mb-0.5">{{ v.name }}</span>
          </div>
          <div class="flex gap-2">
            <button @click="openSend(tmpl)" class="text-green-500 hover:text-green-700 dark:hover:text-green-400 text-xs border border-green-200 dark:border-green-700 px-3 py-1 rounded">发送</button>
            <button @click="openModal(tmpl)" class="text-blue-500 hover:text-blue-700 dark:hover:text-blue-400 text-xs border border-blue-200 dark:border-blue-700 px-3 py-1 rounded">编辑</button>
            <button @click="deleteTarget = tmpl" class="text-red-400 hover:text-red-600 dark:hover:text-red-400 text-xs border border-red-200 dark:border-red-700 px-3 py-1 rounded">删除</button>
          </div>
        </div>
      </div>
    </div>

    <!-- Template 2-Step Wizard Modal -->
    <ModalFrame v-if="modal.show" :title="modal.isEdit ? '编辑模板' : '新增模板'" :step-text="`步骤 ${step} / 2`" width="xl" @close="modal.show = false">
      <template #steps>
        <StepWizard :steps="['基本信息', '消息内容']" :current="step - 1" />
      </template>

      <div class="px-6 py-5 space-y-5">
        <!-- Step 1: Basic Info -->
        <template v-if="step === 1">
          <div>
            <SectionHeader>基本信息</SectionHeader>
            <div class="mt-3 space-y-4">
              <div>
                <label class="block text-xs font-medium text-gray-600 dark:text-gray-400 mb-1">模板名称 *</label>
                <input v-model="form.name" class="input-base" placeholder="如：告警通知模板" />
              </div>
              <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
                <div>
                  <label class="block text-xs font-medium text-gray-600 dark:text-gray-400 mb-1">分类</label>
                  <select v-model="form.category" class="input-base">
                    <option v-for="cat in categories" :key="cat.value" :value="cat.value">{{ cat.label }}</option>
                  </select>
                </div>
                <div>
                  <label class="block text-xs font-medium text-gray-600 dark:text-gray-400 mb-1">描述</label>
                  <input v-model="form.description" class="input-base" placeholder="模板用途说明" />
                </div>
              </div>
            </div>
          </div>

          <div>
            <SectionHeader>变量定义</SectionHeader>
            <div class="mt-2">
              <VariableEditor v-model="form.variables" />
            </div>
          </div>
        </template>

        <!-- Step 2: Block Editor -->
        <template v-if="step === 2">
          <div class="flex items-center gap-2 px-3 py-2 bg-gray-50 dark:bg-gray-700/50 rounded-lg text-xs text-gray-500 dark:text-gray-400">
            <span class="font-medium text-gray-700 dark:text-gray-200">{{ form.name || '未命名模板' }}</span>
            <span class="text-gray-300 dark:text-gray-600">·</span>
            <span>{{ form.category || 'custom' }}</span>
          </div>

          <div class="grid grid-cols-1 lg:grid-cols-5 gap-5">
            <div class="lg:col-span-3">
              <SectionHeader>消息内容</SectionHeader>
              <div class="mt-2">
                <BlockEditor v-model="form.templateContent" :variables="variableNames" />
              </div>
            </div>

            <div class="lg:col-span-2 flex flex-col gap-3">
              <SectionHeader>预览</SectionHeader>
              <div class="bg-white dark:bg-gray-800 border border-gray-200 dark:border-gray-600 rounded-xl overflow-hidden flex-1 min-h-[200px]">
                <div class="p-4">
                  <div v-if="form.templateContent" class="text-sm whitespace-pre-wrap leading-relaxed">
                    <template v-for="(segment, i) in previewSegments" :key="i">
                      <span v-if="segment.type === 'text'" class="text-gray-700 dark:text-gray-300">{{ segment.text }}</span>
                      <span v-else class="bg-amber-100 dark:bg-amber-900/40 text-amber-700 dark:text-amber-300 px-1 py-0.5 rounded font-mono text-xs font-medium">{{ segment.text }}</span>
                    </template>
                  </div>
                  <div v-else class="text-gray-400 dark:text-gray-500 text-sm text-center py-10">在左侧编辑器中添加内容块后预览</div>
                </div>
              </div>
            </div>
          </div>
        </template>
      </div>

      <template #footer>
        <button v-if="step > 1" @click="step--" class="px-4 py-2 text-sm text-gray-500 dark:text-gray-400 border border-gray-200 dark:border-gray-600 rounded-lg hover:bg-gray-50 dark:hover:bg-gray-700 flex items-center gap-1">
          <svg class="w-4 h-4" fill="none" viewBox="0 0 24 24" stroke="currentColor"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M15 19l-7-7 7-7"/></svg>
          上一步
        </button>
        <button v-if="step < 2" @click="nextStep" class="px-5 py-2 text-sm bg-blue-600 text-white rounded-lg hover:bg-blue-700 flex items-center gap-1">
          下一步
          <svg class="w-4 h-4" fill="none" viewBox="0 0 24 24" stroke="currentColor"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M9 5l7 7-7 7"/></svg>
        </button>
        <button v-if="step === 2" @click="save" :disabled="modal.saving" class="px-5 py-2 text-sm bg-blue-600 text-white rounded-lg hover:bg-blue-700 disabled:opacity-60 flex items-center gap-2">
          <span v-if="modal.saving" class="spinner"></span>
          <svg v-else class="w-4 h-4" fill="none" viewBox="0 0 24 24" stroke="currentColor"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M5 13l4 4L19 7"/></svg>
          {{ modal.isEdit ? '保存' : '创建模板' }}
        </button>
      </template>
    </ModalFrame>

    <DeleteConfirm v-if="deleteTarget" @close="deleteTarget = null" @confirm="doDelete">
      确定要删除模板「{{ deleteTarget!.name }}」吗？此操作不可撤销。
    </DeleteConfirm>

    <!-- 发送到通道弹窗 -->
    <ModalFrame v-if="sendModal.show" :title="`发送模板「${sendModal.template?.name}」`" width="lg" @close="sendModal.show = false">
      <div class="px-6 py-5 space-y-4">
        <div>
          <SectionHeader>目标通道</SectionHeader>
          <div class="mt-2 border border-gray-200 dark:border-gray-600 rounded-lg p-2 max-h-36 overflow-y-auto space-y-1">
            <label v-for="ch in sendModal.channels" :key="ch.id"
              class="flex items-center gap-2 px-2 py-1 rounded hover:bg-gray-50 dark:hover:bg-gray-700 cursor-pointer text-sm text-gray-700 dark:text-gray-300">
              <input type="checkbox" :checked="sendModal.selected.includes(ch.id)" @change="toggleSendChannel(ch.id)" />
              {{ ch.name }}
              <span class="text-xs text-gray-400">{{ ch.type }}</span>
            </label>
            <div v-if="sendModal.channels.length === 0" class="text-xs text-gray-400 px-2 py-1">暂无可用通道</div>
          </div>
        </div>

        <div v-if="sendModal.varDefs.length > 0">
          <SectionHeader>模板变量</SectionHeader>
          <div class="mt-2 grid grid-cols-2 gap-3">
            <div v-for="v in sendModal.varDefs" :key="v.name" class="space-y-1">
              <label class="block text-xs font-medium text-gray-600 dark:text-gray-400">
                {{ v.name }}<span v-if="v.required" class="text-red-500">*</span>
              </label>
              <input v-model="sendModal.variables[v.name]" :placeholder="v.description || v.default || ''" class="input-base w-full" />
            </div>
          </div>
        </div>

        <div v-if="sendModal.results.length > 0" class="space-y-1">
          <SectionHeader>发送结果</SectionHeader>
          <div v-for="r in sendModal.results" :key="r.channelId" class="flex items-center gap-2 text-xs px-2 py-1">
            <span :class="r.status === 'success' ? 'text-green-600' : 'text-red-500'">{{ r.status === 'success' ? '✓' : '✗' }}</span>
            <span class="text-gray-700 dark:text-gray-300">{{ r.channelName }}</span>
            <span v-if="r.error" class="text-red-400 truncate">{{ r.error }}</span>
            <span class="text-gray-400 ml-auto">{{ r.duration }}ms</span>
          </div>
        </div>
      </div>

      <template #footer>
        <button @click="sendModal.show = false" class="px-4 py-2 text-sm text-gray-500 dark:text-gray-400 border border-gray-200 dark:border-gray-600 rounded-lg hover:bg-gray-50 dark:hover:bg-gray-700">
          关闭
        </button>
        <button @click="doSend" :disabled="sendModal.sending" class="px-5 py-2 text-sm bg-green-600 text-white rounded-lg hover:bg-green-700 disabled:opacity-60 flex items-center gap-2">
          <span v-if="sendModal.sending" class="spinner"></span>
          {{ sendModal.sending ? '发送中...' : '发送' }}
        </button>
      </template>
    </ModalFrame>
  </div>
</template>

<script setup lang="ts">
import { ref, reactive, computed, onMounted } from 'vue'
import { templateList, templateCreate, templateUpdate, templateDelete, type MsgTemplate, type MsgTemplateForm } from '../api/template'
import { channelList, type Channel } from '../api/channel'
import { send, type SendChannelResult } from '../api/send'
import { useToast } from '../stores/app'
import ModalFrame from '../components/ModalFrame.vue'
import StepWizard from '../components/StepWizard.vue'
import SectionHeader from '../components/SectionHeader.vue'
import BlockEditor from '../components/BlockEditor.vue'
import DeleteConfirm from '../components/DeleteConfirm.vue'
import VariableEditor from '../components/VariableEditor.vue'

const toast = useToast()
const templates = ref<MsgTemplate[]>([])
const loading = ref(false)
const deleteTarget = ref<MsgTemplate | null>(null)
const filterCategory = ref('')

const categories = [
  { value: 'alert', label: '告警' },
  { value: 'report', label: '报告' },
  { value: 'notification', label: '通知' },
  { value: 'custom', label: '自定义' },
]

const modal = reactive({ show: false, isEdit: false, saving: false })
const step = ref(1)
const form = reactive<MsgTemplateForm>({ name: '', templateContent: '', variables: '[]', category: 'custom', description: '' })

const filteredTemplates = computed(() => {
  if (!filterCategory.value) return templates.value
  return templates.value.filter(t => t.category === filterCategory.value)
})

const variableNames = computed(() => {
  try {
    const defs = JSON.parse(form.variables || '[]')
    return defs.map((d: { name: string }) => d.name)
  } catch {
    return []
  }
})

function parseVars(varsStr: string): { name: string }[] {
  try { return JSON.parse(varsStr) } catch { return [] }
}

function renderContent(content: string) {
  if (!content) return []
  const segments: { type: 'text' | 'var'; text: string }[] = []
  const regex = /\{\{\s*\.(\w+)(?:\s*\|\s*\w+)?\s*\}\}/g
  let lastIndex = 0
  let match: RegExpExecArray | null
  while ((match = regex.exec(content)) !== null) {
    if (match.index > lastIndex) {
      segments.push({ type: 'text', text: content.slice(lastIndex, match.index) })
    }
    segments.push({ type: 'var', text: '.' + match[1] })
    lastIndex = regex.lastIndex
  }
  if (lastIndex < content.length) {
    segments.push({ type: 'text', text: content.slice(lastIndex) })
  }
  return segments
}

const previewSegments = computed(() => renderContent(form.templateContent))

async function load() {
  loading.value = true
  try {
    const data = await templateList()
    templates.value = data.list || []
  } catch (e: unknown) { toast.error((e as Error).message) } finally { loading.value = false }
}

function openModal(tmpl: MsgTemplate | null) {
  modal.isEdit = !!tmpl
  step.value = 1
  if (tmpl) {
    Object.assign(form, { id: tmpl.id, name: tmpl.name, templateContent: tmpl.templateContent || '', variables: tmpl.variables || '[]', category: tmpl.category || 'custom', description: tmpl.description || '' })
  } else {
    Object.assign(form, { id: undefined, name: '', templateContent: '', variables: '[]', category: 'custom', description: '' })
  }
  modal.show = true
}

function nextStep() {
  if (!form.name) return toast.error('请填写模板名称')
  step.value++
}

async function save() {
  if (!form.name) return toast.error('请填写模板名称')
  if (!form.templateContent) return toast.error('请填写消息内容')
  modal.saving = true
  try {
    if (modal.isEdit) await templateUpdate(form)
    else await templateCreate(form)
    toast.success(modal.isEdit ? '更新成功' : '创建成功')
    modal.show = false
    load()
  } catch (e: unknown) { toast.error((e as Error).message) } finally { modal.saving = false }
}

async function doDelete() {
  if (!deleteTarget.value) return
  try {
    await templateDelete(deleteTarget.value.id)
    toast.success('删除成功')
    deleteTarget.value = null
    load()
  } catch (e: unknown) { toast.error((e as Error).message) }
}

// ─── 模板发送到通道 ──────────────────────────────────────────────

interface VarDef { name: string; required?: boolean; default?: string; description?: string }

const sendModal = reactive({
  show: false,
  sending: false,
  template: null as MsgTemplate | null,
  channels: [] as Channel[],
  selected: [] as number[],
  varDefs: [] as VarDef[],
  variables: {} as Record<string, string>,
  results: [] as SendChannelResult[],
})

async function openSend(tmpl: MsgTemplate) {
  sendModal.template = tmpl
  sendModal.selected = []
  sendModal.variables = {}
  sendModal.results = []
  try {
    sendModal.varDefs = JSON.parse(tmpl.variables || '[]')
  } catch {
    sendModal.varDefs = []
  }
  for (const v of sendModal.varDefs) {
    if (v.default) sendModal.variables[v.name] = v.default
  }
  if (sendModal.channels.length === 0) {
    try {
      const resp = await channelList({ pageSize: 200 })
      // prometheus/zeus 为接入通道，不能作为主动发送目标
      sendModal.channels = (resp.list || []).filter(c => c.type !== 'prometheus' && c.type !== 'zeus')
    } catch { /* ignore */ }
  }
  sendModal.show = true
}

function toggleSendChannel(id: number) {
  const idx = sendModal.selected.indexOf(id)
  if (idx >= 0) sendModal.selected.splice(idx, 1)
  else sendModal.selected.push(id)
}

async function doSend() {
  if (!sendModal.template) return
  if (sendModal.selected.length === 0) return toast.error('请选择目标通道')
  for (const v of sendModal.varDefs) {
    if (v.required && !v.default && !sendModal.variables[v.name]?.trim()) {
      return toast.error(`请填写必填变量 ${v.name}`)
    }
  }
  sendModal.sending = true
  try {
    const resp = await send({
      templateId: sendModal.template.id,
      channelIds: sendModal.selected,
      variables: sendModal.variables,
    })
    sendModal.results = resp.results || []
    if (resp.failed > 0) toast.error(`${resp.success}/${resp.total} 个通道发送成功`)
    else toast.success('全部发送成功')
    load()
  } catch (e: unknown) {
    toast.error((e as Error).message)
  } finally {
    sendModal.sending = false
  }
}

onMounted(() => { load() })
</script>
