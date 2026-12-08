<template>
  <div>
    <div class="grid grid-cols-1 xl:grid-cols-2 gap-6">
      <div>
        <div class="flex items-center justify-between mb-4">
          <h2 class="text-lg font-semibold text-gray-700 dark:text-gray-200">消息平台列表</h2>
          <button @click="openModal(null)" class="bg-blue-600 hover:bg-blue-700 text-white text-sm px-4 py-2 rounded-lg transition">+ 自定义平台</button>
        </div>
        <div class="bg-white dark:bg-gray-800 rounded-xl shadow overflow-x-auto">
          <table class="w-full text-sm">
            <thead class="bg-gray-50 dark:bg-gray-700 text-gray-500 dark:text-gray-400 uppercase text-xs">
              <tr>
                <th class="px-4 py-3 text-left">名称</th>
                <th class="px-4 py-3 text-left">请求方法</th>
                <th class="px-4 py-3 text-left">加签方式</th>
                <th class="px-4 py-3 text-left">类型</th>
                <th class="px-4 py-3 text-left">操作</th>
              </tr>
            </thead>
            <tbody>
              <tr v-if="loading"><td colspan="5" class="px-4 py-8 text-center text-gray-400 dark:text-gray-500"><span class="spinner mr-2"></span>加载中...</td></tr>
              <tr v-else-if="platforms.length === 0"><td colspan="5" class="px-4 py-8 text-center text-gray-400 dark:text-gray-500">暂无平台数据</td></tr>
              <tr v-for="pt in platforms" :key="pt.id" class="border-t border-gray-100 dark:border-gray-700 hover:bg-gray-50 dark:hover:bg-gray-700/50 transition">
                <td class="px-4 py-3">
                  <div class="flex items-center gap-2">
                    <img v-if="pt.icon" :src="pt.icon" class="w-5 h-5 rounded object-cover" @error="($event.target as HTMLImageElement).style.display='none'" />
                    <span class="font-medium text-gray-800 dark:text-gray-200">{{ pt.name }}</span>
                  </div>
                  <p v-if="pt.desc" class="text-xs text-gray-400 dark:text-gray-500 mt-0.5">{{ pt.desc }}</p>
                </td>
                <td class="px-4 py-3"><span class="bg-purple-100 dark:bg-purple-900/40 text-purple-700 dark:text-purple-300 px-2 py-0.5 rounded text-xs">{{ pt.httpMethod || 'POST' }}</span></td>
                <td class="px-4 py-3"><span class="text-xs text-gray-500 dark:text-gray-400">{{ signMethodLabel(pt.signatureMethod) }}</span></td>
                <td class="px-4 py-3">
                  <span v-if="pt.isSystem" class="bg-blue-100 dark:bg-blue-900/40 text-blue-700 dark:text-blue-300 px-2 py-0.5 rounded text-xs">系统</span>
                  <span v-else class="bg-gray-100 dark:bg-gray-700 text-gray-500 dark:text-gray-400 px-2 py-0.5 rounded text-xs">自建</span>
                </td>
                <td class="px-4 py-3 flex gap-2">
                  <button @click="openModal(pt)" :disabled="pt.isSystem" class="text-blue-500 hover:text-blue-700 dark:hover:text-blue-400 text-xs border border-blue-200 dark:border-blue-700 px-3 py-1 rounded disabled:opacity-40 disabled:cursor-not-allowed">编辑</button>
                  <button @click="deleteTarget = pt" :disabled="pt.isSystem" class="text-red-400 hover:text-red-600 dark:hover:text-red-400 text-xs border border-red-200 dark:border-red-700 px-3 py-1 rounded disabled:opacity-40 disabled:cursor-not-allowed">删除</button>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>

      <div>
        <h2 class="text-lg font-semibold text-gray-700 dark:text-gray-200 mb-4">消息 Payload 预览</h2>
        <div class="bg-white dark:bg-gray-800 rounded-xl shadow p-5 space-y-4">
          <div>
            <label class="block text-xs font-medium text-gray-600 dark:text-gray-400 mb-1">选择平台</label>
            <select v-model="preview.platformId" class="input-base">
              <option :value="0">请选择平台</option>
              <option v-for="pt in platforms" :key="pt.id" :value="pt.type">{{ pt.name }}</option>
            </select>
          </div>
          <div>
            <label class="block text-xs font-medium text-gray-600 dark:text-gray-400 mb-1">消息内容</label>
            <textarea v-model="preview.content" rows="4" class="input-mono" placeholder="输入消息内容..."></textarea>
          </div>
          <div>
            <label class="block text-xs font-medium text-gray-600 dark:text-gray-400 mb-1">消息格式</label>
            <select v-model="preview.msgType" class="input-base">
              <option value="text">text</option>
              <option value="markdown">markdown</option>
            </select>
          </div>
          <button @click="doPreview" :disabled="preview.loading" class="w-full px-4 py-2 text-sm bg-indigo-600 text-white rounded-lg hover:bg-indigo-700 disabled:opacity-60 flex items-center justify-center gap-2">
            <span v-if="preview.loading" class="spinner"></span>预览 Payload
          </button>
          <div v-if="preview.result !== null">
            <label class="block text-xs font-medium text-gray-600 dark:text-gray-400 mb-1">渲染结果</label>
            <pre class="text-xs bg-gray-50 dark:bg-gray-700 rounded-lg p-4 overflow-auto whitespace-pre-wrap text-gray-700 dark:text-gray-300 border border-gray-200 dark:border-gray-600 max-h-64">{{ JSON.stringify(preview.result, null, 2) }}</pre>
          </div>
          <div v-if="preview.error" class="text-xs text-red-500 dark:text-red-400 bg-red-50 dark:bg-red-900/30 rounded p-3">{{ preview.error }}</div>
        </div>
      </div>
    </div>

    <!-- Platform 2-Step Wizard Modal -->
    <ModalFrame v-if="modal.show" :title="modal.isEdit ? '编辑平台' : '创建自定义平台'" :step-text="`步骤 ${step} / 2`" @close="modal.show = false">
      <template #steps>
        <StepWizard :steps="['基本信息', '高级配置']" :current="step - 1" />
      </template>

      <div class="px-6 py-5 space-y-5">
        <!-- Step 1 -->
        <template v-if="step === 1">
          <div>
            <SectionHeader>基础信息</SectionHeader>
            <div class="grid grid-cols-1 sm:grid-cols-2 gap-4 mt-3">
              <div>
                <label class="block text-xs font-medium text-gray-600 dark:text-gray-400 mb-1">平台名称 *</label>
                <input v-model="form.name" class="input-base" placeholder="如：自建钉钉" />
              </div>
              <div>
                <label class="block text-xs font-medium text-gray-600 dark:text-gray-400 mb-1">图标 URL</label>
                <input v-model="form.icon" class="input-base" placeholder="https://..." />
              </div>
            </div>
            <div class="mt-3">
              <label class="block text-xs font-medium text-gray-600 dark:text-gray-400 mb-1">描述</label>
              <input v-model="form.desc" class="input-base" placeholder="平台描述" />
            </div>
          </div>

          <div>
            <SectionHeader>通信配置</SectionHeader>
            <div class="grid grid-cols-1 sm:grid-cols-2 gap-4 mt-3">
              <div>
                <label class="block text-xs font-medium text-gray-600 dark:text-gray-400 mb-1">HTTP 方法</label>
                <select v-model="form.http_method" class="input-base">
                  <option value="POST">POST</option>
                  <option value="GET">GET</option>
                </select>
              </div>
              <div>
                <label class="block text-xs font-medium text-gray-600 dark:text-gray-400 mb-1">加签方式</label>
                <select v-model="form.signature_method" class="input-base">
                  <option value="none">无需加签</option>
                  <option value="hmac_sha256_query">HMAC-SHA256 (URL参数) · 钉钉</option>
                  <option value="hmac_sha256_header">HMAC-SHA256 (Header) · 飞书</option>
                  <option value="lanxin_sign_body">HMAC-SHA256 (Body注入) · 蓝信</option>
                  <option value="token_header">Bearer Token</option>
                  <option value="keyword_check">关键词校验</option>
                </select>
              </div>
            </div>
          </div>
        </template>

        <!-- Step 2 -->
        <template v-if="step === 2">
          <div>
            <SectionHeader>Payload 模板</SectionHeader>
            <div class="mt-3">
              <textarea v-model="form.payload_templates" rows="5" class="input-mono" placeholder='{"text": {"content": "{{message}}"} }'></textarea>
              <p class="text-xs text-gray-400 mt-1">内置变量：<code class="bg-gray-100 dark:bg-gray-700 px-1 rounded" v-pre>{{message}}</code> <code class="bg-gray-100 dark:bg-gray-700 px-1 rounded" v-pre>{{title}}</code></p>
            </div>
          </div>

          <div>
            <SectionHeader>请求头配置</SectionHeader>
            <div class="mt-3">
              <textarea v-model="form.default_headers" rows="3" class="input-mono" placeholder='{"Content-Type": "application/json"}'></textarea>
            </div>
          </div>

          <div>
            <SectionHeader>配置项描述</SectionHeader>
            <div class="mt-3">
              <textarea v-model="form.config_schema" rows="4" class="input-mono" placeholder='[{"key": "access_token", "label": "Access Token", "required": true, "type": "text"}]'></textarea>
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
          {{ modal.isEdit ? '保存' : '创建' }}
        </button>
      </template>
    </ModalFrame>

    <DeleteConfirm v-if="deleteTarget" @close="deleteTarget = null" @confirm="doDelete">
      确定要删除平台「{{ deleteTarget!.name }}」吗？此操作不可撤销。
    </DeleteConfirm>
  </div>
</template>

<script setup lang="ts">
import { ref, reactive, onMounted } from 'vue'
import { platformList, platformCreate, platformUpdate, platformDelete, platformPreview, type Platform, type PlatformForm } from '../api/platform'
import { useToast } from '../stores/app'
import { usePlatformStore } from '../stores/platform'
import ModalFrame from '../components/ModalFrame.vue'
import StepWizard from '../components/StepWizard.vue'
import SectionHeader from '../components/SectionHeader.vue'
import DeleteConfirm from '../components/DeleteConfirm.vue'

const toast = useToast()
const platformStore = usePlatformStore()
const platforms = ref<Platform[]>([])
const loading = ref(false)
const deleteTarget = ref<Platform | null>(null)
const preview = reactive({ platformId: 0, content: '', msgType: 'text', loading: false, result: null as unknown, error: '' })

const modal = reactive({ show: false, isEdit: false, saving: false })
const step = ref(1)
const form = reactive<PlatformForm>({
  name: '', desc: '', icon: '', http_method: 'POST', signature_method: 'none',
  payload_templates: '', default_headers: '', config_schema: ''
})

const SIGN_METHOD_LABELS: Record<string, string> = {
  none: '无需加签', hmac_sha256_query: 'HMAC-SHA256 (URL参数)', hmac_sha256_header: 'HMAC-SHA256 (Header)',
  lanxin_sign_body: 'HMAC-SHA256 (Body注入)', token_header: 'Bearer Token', keyword_check: '关键词校验',
}
function signMethodLabel(method: string) { return SIGN_METHOD_LABELS[method] || method || 'none' }

async function load() {
  loading.value = true
  try { const data = await platformList(); platforms.value = data.list || [] }
  catch (e: unknown) { toast.error((e as Error).message) }
  finally { loading.value = false }
}

function openModal(pt: Platform | null) {
  modal.isEdit = !!pt
  step.value = 1
  if (pt) {
    Object.assign(form, { type: pt.type, name: pt.name, desc: pt.desc || '', icon: pt.icon || '', http_method: pt.httpMethod || 'POST', signature_method: pt.signatureMethod || 'none', payload_templates: pt.payloadTemplates || '', default_headers: pt.defaultHeaders || '', config_schema: pt.configSchema || '' })
  } else {
    Object.assign(form, { type: undefined, name: '', desc: '', icon: '', http_method: 'POST', signature_method: 'none', payload_templates: '', default_headers: '', config_schema: '' })
  }
  modal.show = true
}

function nextStep() {
  if (step.value === 1 && !form.name) return toast.error('请填写平台名称')
  step.value++
}

async function save() {
  if (!form.name) return toast.error('请填写平台名称')
  modal.saving = true
  try {
    if (modal.isEdit) await platformUpdate(form); else await platformCreate(form)
    toast.success(modal.isEdit ? '更新成功' : '创建成功')
    modal.show = false; platformStore.invalidate(); load()
  } catch (e: unknown) { toast.error((e as Error).message) }
  finally { modal.saving = false }
}

async function doDelete() {
  if (!deleteTarget.value) return
  try { await platformDelete(Number(deleteTarget.value.type)); toast.success('删除成功'); deleteTarget.value = null; platformStore.invalidate(); load() }
  catch (e: unknown) { toast.error((e as Error).message) }
}

async function doPreview() {
  if (!preview.platformId) return toast.error('请选择平台')
  if (!preview.content) return toast.error('请输入消息内容')
  preview.loading = true; preview.result = null; preview.error = ''
  try { preview.result = await platformPreview({ platform_type: preview.platformId, content: preview.content, msg_type: preview.msgType }) }
  catch (e: unknown) { preview.error = (e as Error).message }
  finally { preview.loading = false }
}

onMounted(load)
</script>
