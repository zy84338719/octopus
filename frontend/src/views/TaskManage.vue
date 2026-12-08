<template>
  <div>
    <div class="flex items-center justify-between mb-4">
      <h2 class="text-lg font-semibold text-gray-700 dark:text-gray-200">定时任务</h2>
      <button @click="openModal(null)" class="bg-blue-600 hover:bg-blue-700 text-white text-sm px-4 py-2 rounded-lg transition">+ 新增任务</button>
    </div>

    <div class="mb-4 px-4 py-3 rounded-lg bg-blue-50 dark:bg-blue-900/20 text-sm text-blue-700 dark:text-blue-300">
      调度由 <span class="font-medium">Zeus Task 平台</span>托管：把每个任务的「触发地址」配置为 Zeus Task 中 HTTP 执行器任务的回调地址（推荐 POST），Cron 计划、失败重试与告警均由 Zeus 托管。
    </div>

    <Transition name="slide-down">
      <div v-if="selectedIds.size > 0" class="flex items-center gap-3 bg-blue-50 dark:bg-blue-900/30 border border-blue-200 dark:border-blue-700 rounded-xl px-4 py-2 mb-3">
        <span class="text-sm text-blue-700 dark:text-blue-300 font-medium">已选中 {{ selectedIds.size }} 项</span>
        <button @click="batchDelete" class="text-sm bg-red-500 hover:bg-red-600 text-white px-3 py-1 rounded-lg transition">批量删除</button>
        <button @click="clearSelection" class="text-sm text-gray-500 dark:text-gray-400 hover:text-gray-700 dark:hover:text-gray-200 px-2 py-1 rounded transition">取消选择</button>
      </div>
    </Transition>

    <div class="bg-white dark:bg-gray-800 rounded-xl shadow overflow-x-auto">
      <table class="w-full text-sm">
        <thead class="bg-gray-50 dark:bg-gray-700 text-gray-500 dark:text-gray-400 uppercase text-xs">
          <tr>
            <th class="px-4 py-3 text-left w-10"><input type="checkbox" :checked="isAllSelected" :indeterminate="isIndeterminate" @change="toggleSelectAll" class="rounded text-blue-500 cursor-pointer" /></th>
            <th class="px-4 py-3 text-left">任务名</th>
            <th class="px-4 py-3 text-left">模板 / 通道</th>
            <th class="px-4 py-3 text-left">触发地址（Zeus Task 回调）</th>
            <th class="px-4 py-3 text-left">状态</th>
            <th class="px-4 py-3 text-left">操作</th>
          </tr>
        </thead>
        <tbody>
          <tr v-if="loading"><td colspan="6" class="px-4 py-8 text-center text-gray-400 dark:text-gray-500"><span class="spinner mr-2"></span>加载中...</td></tr>
          <tr v-else-if="tasks.length === 0"><td colspan="6" class="px-4 py-8 text-center text-gray-400 dark:text-gray-500">暂无数据</td></tr>
          <tr v-for="task in tasks" :key="task.id" class="border-t border-gray-100 dark:border-gray-700 hover:bg-gray-50 dark:hover:bg-gray-700/50 transition" :class="selectedIds.has(task.id) ? 'bg-blue-50/50 dark:bg-blue-900/20' : ''">
            <td class="px-4 py-3"><input type="checkbox" :checked="selectedIds.has(task.id)" @change="toggleSelect(task.id)" class="rounded text-blue-500 cursor-pointer" /></td>
            <td class="px-4 py-3 font-medium text-gray-800 dark:text-gray-200">{{ task.name }}</td>
            <td class="px-4 py-3 text-xs text-gray-500 dark:text-gray-400">
              <div>模板 #{{ task.templateId }} <span class="text-gray-300 dark:text-gray-600">→</span> 通道 #{{ task.channelId }}</div>
              <div v-if="lastTriggerText(task)" class="text-gray-400">上次触发：{{ lastTriggerText(task) }}</div>
            </td>
            <td class="px-4 py-3">
              <div class="flex items-center gap-1">
                <code class="bg-gray-100 dark:bg-gray-700 dark:text-gray-300 px-1.5 py-0.5 rounded text-xs text-gray-700 truncate max-w-[220px]">POST /api/v2/task/trigger/{{ task.triggerToken }}</code>
                <button @click="copyTriggerUrl(task.triggerToken)" class="text-xs px-1.5 py-0.5 bg-gray-100 dark:bg-gray-700 rounded hover:bg-gray-200 dark:hover:bg-gray-600 text-gray-500">复制</button>
              </div>
            </td>
            <td class="px-4 py-3">
              <span :class="task.status === '启用' ? 'bg-green-100 text-green-700 dark:bg-green-900/40 dark:text-green-400' : 'bg-gray-100 text-gray-500 dark:bg-gray-700 dark:text-gray-400'" class="px-2 py-0.5 rounded text-xs">{{ task.status }}</span>
            </td>
            <td class="px-4 py-3 flex gap-2 flex-wrap">
              <button @click="openModal(task)" class="text-blue-500 hover:text-blue-700 dark:hover:text-blue-400 text-xs border border-blue-200 dark:border-blue-700 px-3 py-1 rounded">编辑</button>
              <button @click="doTest(task)" class="text-purple-500 hover:text-purple-700 dark:hover:text-purple-400 text-xs border border-purple-200 dark:border-purple-700 px-3 py-1 rounded">立即执行</button>
              <button @click="deleteTarget = task" class="text-red-400 hover:text-red-600 dark:hover:text-red-400 text-xs border border-red-200 dark:border-red-700 px-3 py-1 rounded">删除</button>
            </td>
          </tr>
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

    <!-- 新增/编辑向导 -->
    <ModalFrame v-if="modal.show" :title="modal.isEdit ? '编辑任务' : '新增定时任务'" :step-text="`步骤 ${step} / 3`" @close="modal.show = false">
      <template #steps>
        <StepWizard :steps="['基础', '推送内容', '特殊数据']" :current="step - 1" />
      </template>

      <div class="px-6 py-5 space-y-5">
        <!-- Step 1: 基本信息 -->
        <template v-if="step === 1">
          <div class="grid grid-cols-1 sm:grid-cols-2 gap-4 mt-3">
            <div>
              <label class="block text-xs font-medium text-gray-600 dark:text-gray-400 mb-1">任务名称 *</label>
              <input v-model="form.name" class="input-base" placeholder="如：每日早报推送" />
            </div>
            <div>
              <label class="block text-xs font-medium text-gray-600 dark:text-gray-400 mb-1">状态</label>
              <select v-model="form.status" class="input-base">
                <option value="启用">启用</option>
                <option value="停用">停用</option>
              </select>
            </div>
          </div>
          <div>
            <SectionHeader>假期策略</SectionHeader>
            <div class="mt-3">
              <SegmentedControl v-model="form.holiday_tactics" :options="holidayTactics.map(h => ({ label: h.label, value: h.value }))" />
            </div>
          </div>
        </template>

        <!-- Step 2: 推送内容 -->
        <template v-if="step === 2">
          <div>
            <SectionHeader>消息模板 *</SectionHeader>
            <div class="mt-3">
              <select v-model="form.template_id" class="input-base">
                <option :value="0" disabled>选择消息模板</option>
                <option v-for="tmpl in allTemplates" :key="tmpl.id" :value="tmpl.id">{{ tmpl.name }}<template v-if="tmpl.category"> · {{ tmpl.category }}</template></option>
              </select>
            </div>
          </div>

          <div>
            <SectionHeader>目标通道 *</SectionHeader>
            <div class="mt-3">
              <select v-model="form.channel_id" class="input-base">
                <option :value="0" disabled>选择投递通道</option>
                <option v-for="ch in channels" :key="ch.id" :value="ch.id">{{ ch.name }}（{{ ch.type }}）</option>
              </select>
            </div>
          </div>

          <div>
            <SectionHeader>Digest 聚合窗口（小时，可选）</SectionHeader>
            <div class="mt-3">
              <input v-model.number="form.digest_window_hours" type="number" min="0" class="input-base"
                placeholder="0 = 普通任务；填 24 则到点聚合最近 24h 未消化的站内通知为一条摘要发送" />
              <p class="mt-1 text-[11px] text-gray-400">摘要模板可用变量：digestCount / digestWindow / digestItems</p>
            </div>
          </div>

          <div v-if="templateVars.length > 0">
            <SectionHeader>模板变量赋值</SectionHeader>
            <div class="mt-3 grid grid-cols-1 sm:grid-cols-2 gap-2.5">
              <div v-for="v in templateVars" :key="v.name" class="flex items-center gap-2.5 border border-gray-200 dark:border-gray-600 rounded-lg px-3 py-2 bg-white dark:bg-gray-800">
                <span class="text-xs font-mono text-amber-700 dark:text-amber-300 bg-amber-50 dark:bg-amber-900/30 px-2 py-0.5 rounded font-semibold min-w-[70px] text-center">{{ v.name }}</span>
                <input v-model="variableValues[v.name]" class="flex-1 border-0 bg-transparent dark:text-gray-200 text-sm focus:outline-none" :placeholder="v.description || ('输入 ' + v.name + ' 的值')" />
              </div>
            </div>
          </div>
        </template>

        <!-- Step 3: 特殊数据 -->
        <template v-if="step === 3">
          <div>
            <SectionHeader>内容源变量 (可选)</SectionHeader>
            <div class="mt-3">
              <div v-if="sourcesLoading" class="text-xs text-gray-400">加载中...</div>
              <div v-else class="border border-gray-200 dark:border-gray-600 rounded-lg p-3 max-h-40 overflow-y-auto space-y-2">
                <label v-for="src in allSources" :key="src.type" class="flex items-center gap-2 cursor-pointer">
                  <input type="checkbox" :value="src.type" v-model="selectedSources" @change="onSourceToggle(src)" class="rounded text-blue-500" />
                  <span class="text-xs font-medium text-gray-700 dark:text-gray-300">{{ src.name }}</span>
                  <span class="text-xs text-gray-400">— {{ src.description }}</span>
                </label>
              </div>
            </div>
          </div>
          <div class="px-4 py-3 rounded-lg bg-blue-50 dark:bg-blue-900/20 text-sm text-blue-700 dark:text-blue-300 space-y-1">
            <p class="font-medium">下一步：在 Zeus Task 配置调度</p>
            <p class="text-xs leading-relaxed">创建完成后回到列表，复制该任务的触发地址，在 Zeus Task 新建 HTTP 执行器定时任务并粘贴为回调地址。</p>
          </div>
        </template>
      </div>

      <template #footer>
        <button v-if="step > 1" @click="step--" class="px-4 py-2 text-sm text-gray-500 dark:text-gray-400 border border-gray-200 dark:border-gray-600 rounded-lg hover:bg-gray-50 dark:hover:bg-gray-700 flex items-center gap-1">
          上一步
        </button>
        <button v-if="step < 3" @click="nextStep" class="px-5 py-2 text-sm bg-blue-600 text-white rounded-lg hover:bg-blue-700 flex items-center gap-1">下一步</button>
        <button v-if="step === 3" @click="save" :disabled="modal.saving" class="px-5 py-2 text-sm bg-blue-600 text-white rounded-lg hover:bg-blue-700 disabled:opacity-60 flex items-center gap-2">
          <span v-if="modal.saving" class="spinner"></span>
          {{ modal.isEdit ? '保存' : '创建任务' }}
        </button>
      </template>
    </ModalFrame>

    <DeleteConfirm v-if="deleteTarget" @close="deleteTarget = null" @confirm="doDelete">
      确定要删除任务「{{ deleteTarget!.name }}」吗？此操作不可撤销。
    </DeleteConfirm>

    <DeleteConfirm v-if="batchDeleteConfirm" @close="batchDeleteConfirm = false" @confirm="doBatchDelete">
      确定要删除选中的 <span class="font-bold text-red-500">{{ selectedIds.size }}</span> 个任务吗？此操作不可恢复。
    </DeleteConfirm>
  </div>
</template>

<script setup lang="ts">
import { ref, reactive, computed, onMounted, watch } from 'vue'
import { taskList, taskCreate, taskUpdate, taskDelete, taskTest, type Task, type TaskForm } from '../api/task'
import { channelList, type Channel } from '../api/channel'
import { contentSources, type ContentSource } from '../api/content'
import { templateList, type MsgTemplate } from '../api/template'
import { useToast } from '../stores/app'
import { useAppStore } from '../stores/app'
import { usePagination } from '../composables/usePagination'
import ModalFrame from '../components/ModalFrame.vue'
import StepWizard from '../components/StepWizard.vue'
import SectionHeader from '../components/SectionHeader.vue'
import SegmentedControl from '../components/SegmentedControl.vue'
import DeleteConfirm from '../components/DeleteConfirm.vue'

const toast = useToast()
const appStore = useAppStore()
const { items: tasks, total, page, pageSize, loading, load, prevPage, nextPage } = usePagination<Task>(
  (p, ps) => taskList(p, ps)
)
const deleteTarget = ref<Task | null>(null)
const allSources = ref<ContentSource[]>([])
const sourcesLoading = ref(false)
const allTemplates = ref<MsgTemplate[]>([])
const channels = ref<Channel[]>([])
const selectedSources = ref<string[]>([])

const selectedIds = ref<Set<number>>(new Set())
const batchDeleteConfirm = ref(false)

const isAllSelected = computed(() => tasks.value.length > 0 && tasks.value.every(t => selectedIds.value.has(t.id)))
const isIndeterminate = computed(() => !isAllSelected.value && tasks.value.some(t => selectedIds.value.has(t.id)))

function toggleSelect(id: number) { const s = new Set(selectedIds.value); if (s.has(id)) s.delete(id); else s.add(id); selectedIds.value = s }
function toggleSelectAll() { selectedIds.value = isAllSelected.value ? new Set() : new Set(tasks.value.map(t => t.id)) }
function clearSelection() { selectedIds.value = new Set() }
function batchDelete() { if (selectedIds.value.size > 0) batchDeleteConfirm.value = true }

async function doBatchDelete() {
  const ids = Array.from(selectedIds.value)
  const results = await Promise.allSettled(ids.map(id => taskDelete(id)))
  const ok = results.filter(r => r.status === 'fulfilled').length
  const fail = results.filter(r => r.status === 'rejected').length
  batchDeleteConfirm.value = false; selectedIds.value = new Set()
  if (fail === 0) toast.success(`批量删除成功，共删除 ${ok} 个任务`); else toast.error(`删除完成：成功 ${ok} 个，失败 ${fail} 个`)
  load()
}

const modal = reactive({ show: false, isEdit: false, saving: false })
const step = ref(1)
const form = reactive({ id: 0, name: '', status: '启用', holiday_tactics: '不操作', template_id: 0, channel_id: 0, digest_window_hours: 0 })

const templateVars = computed(() => {
  const tmpl = allTemplates.value.find(t => t.id === form.template_id)
  if (!tmpl || !tmpl.variables) return [] as { name: string; description?: string }[]
  try { return JSON.parse(tmpl.variables) as { name: string; description?: string }[] } catch { return [] as { name: string; description?: string }[] }
})
const variableValues = reactive<Record<string, string>>({})

watch(() => form.template_id, () => {
  for (const k of Object.keys(variableValues)) delete variableValues[k]
  for (const v of templateVars.value) if (!(v.name in variableValues)) variableValues[v.name] = ''
})

const holidayTactics = [
  { value: '不操作', label: '不操作' },
  { value: '跳过', label: '跳过' },
  { value: '延长', label: '延长' },
]

function buildVariables(): string {
  const vars: Record<string, string> = {}
  for (const [k, v] of Object.entries(variableValues)) if (v) vars[k] = v
  return JSON.stringify(vars)
}

function copyTriggerUrl(token: string) {
  const url = `${window.location.origin}/api/v2/task/trigger/${token}`
  navigator.clipboard.writeText(url).then(() => appStore.showToast('已复制到剪贴板', 'success')).catch(() => appStore.showToast('复制失败', 'error'))
}

function lastTriggerText(task: Task): string {
  if (!task.triggerTime) return ''
  return new Date(task.triggerTime).toLocaleString('zh-CN')
}

async function loadChannels() {
  try {
    const resp = await channelList({ pageSize: 200 })
    // 接入类通道（prometheus/zeus/agent）不能作为投递目标
    channels.value = (resp.list || []).filter((c: Channel) => c.type !== 'prometheus' && c.type !== 'zeus' && c.type !== 'agent')
  } catch { /* ignore */ }
}
async function loadTemplates() { try { const data = await templateList(); allTemplates.value = data.list || [] } catch (e) { console.error(e) } }
async function loadSources() { sourcesLoading.value = true; try { const data = await contentSources(); allSources.value = data.list || [] } catch (e) { console.error(e) } finally { sourcesLoading.value = false } }

function onSourceToggle(_src: ContentSource) {
  // 勾选的内容源在执行时由后端注入变量（specialData），前端仅维护勾选状态
}

function nextStep() {
  if (step.value === 1 && !form.name) return toast.error('请填写任务名称')
  if (step.value === 2) {
    if (!form.template_id) return toast.error('请选择消息模板')
    if (!form.channel_id) return toast.error('请选择目标通道')
  }
  step.value++
}

function openModal(task: Task | null) {
  modal.isEdit = !!task
  step.value = 1
  if (task) {
    Object.assign(form, { id: task.id, name: task.name, status: task.status || '启用', holiday_tactics: task.holidayTactics || '不操作', template_id: task.templateId || 0, channel_id: task.channelId || 0, digest_window_hours: task.digestWindowHours || 0 })
    // 回填已有变量
    try {
      const saved = JSON.parse(task.variables || '{}') as Record<string, string>
      for (const v of (() => { try { return JSON.parse((allTemplates.value.find(t => t.id === form.template_id)?.variables) || '[]') as { name: string }[] } catch { return [] } })()) {
        if (saved[v.name]) variableValues[v.name] = saved[v.name]
      }
    } catch { /* ignore */ }
  } else {
    Object.assign(form, { id: 0, name: '', status: '启用', holiday_tactics: '不操作', template_id: 0, channel_id: 0, digest_window_hours: 0 })
  }
  modal.show = true
}

async function save() {
  if (!form.name) return toast.error('请填写任务名称')
  modal.saving = true
  try {
    const body: TaskForm = {
      name: form.name,
      status: String(form.status),
      holidayTactics: String(form.holiday_tactics),
      templateId: Number(form.template_id),
      channelId: Number(form.channel_id),
      variables: buildVariables(),
      digestWindowHours: Number(form.digest_window_hours) || 0,
    }
    if (modal.isEdit) { body.id = form.id; await taskUpdate(body) }
    else await taskCreate(body)
    toast.success(modal.isEdit ? '更新成功' : '创建成功')
    modal.show = false; load()
  } catch (e: unknown) { toast.error((e as Error).message) } finally { modal.saving = false }
}

async function doTest(task: Task) {
  try {
    const r = await taskTest(task.id)
    if (r.executed) toast.success(`任务「${task.name}」已执行`)
    else toast.success(`任务「${task.name}」已跳过（假期策略）`)
  } catch (e: unknown) { toast.error((e as Error).message) }
}

async function doDelete() {
  if (!deleteTarget.value) return
  try { await taskDelete(deleteTarget.value.id); toast.success('删除成功'); deleteTarget.value = null; load() }
  catch (e: unknown) { toast.error((e as Error).message) }
}

onMounted(() => { load(); loadChannels(); loadTemplates(); loadSources() })
</script>
