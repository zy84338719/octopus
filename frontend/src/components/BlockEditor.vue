<template>
  <div class="flex flex-col gap-3">
    <div class="flex items-center justify-between">
      <div class="flex items-center gap-2">
        <span class="text-xs font-semibold text-gray-500 dark:text-gray-400 uppercase tracking-wide">编辑区</span>
        <span class="text-xs text-gray-400">· {{ blocks.length }} 个块</span>
      </div>
      <label class="flex items-center gap-1.5 text-xs text-gray-400 cursor-pointer select-none">
        <input type="checkbox" v-model="rawMode" class="rounded text-blue-500" />
        源码模式
      </label>
    </div>

    <div v-if="rawMode" class="border border-gray-200 dark:border-gray-600 rounded-xl overflow-hidden">
      <div class="bg-gray-50 dark:bg-gray-700/50 px-3 py-2 border-b border-gray-200 dark:border-gray-600 flex items-center justify-between">
        <div class="flex items-center gap-2">
          <svg class="w-3.5 h-3.5 text-gray-400" fill="none" viewBox="0 0 24 24" stroke="currentColor"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M10 20l4-16m4 4l4 4-4 4M6 16l-4-4 4-4"/></svg>
          <span class="text-xs text-gray-500 dark:text-gray-400 font-medium">Go Template 源码</span>
          <span v-if="rawIsJson" class="text-[10px] bg-blue-100 dark:bg-blue-900/40 text-blue-600 dark:text-blue-300 px-1.5 py-0.5 rounded">JSON 格式化</span>
        </div>
        <button v-if="rawIsJson" @click="compactRawJson" class="text-[10px] text-blue-500 hover:text-blue-700">压缩 JSON</button>
      </div>
      <textarea ref="rawArea" v-model="rawContent" rows="12" class="w-full border-0 dark:bg-gray-700 dark:text-gray-200 px-3 py-2 text-sm font-mono focus:outline-none focus:ring-0 resize-none" placeholder="直接编辑 Go Template 源码..." @blur="onRawBlur" />
    </div>

    <div v-else class="flex flex-col gap-2.5">
      <div class="flex items-center gap-1.5 flex-wrap">
        <span class="text-xs text-gray-400 mr-1">插入:</span>
        <button v-for="tool in tools" :key="tool.type" @click="addBlock(tool.type)"
          class="inline-flex items-center gap-1.5 px-2.5 py-1.5 rounded-lg text-xs font-medium transition border"
          :class="tool.btnClass">
          <span class="font-mono font-bold" v-html="tool.icon"></span>
          {{ tool.label }}
        </button>
      </div>

      <TransitionGroup name="block" tag="div" class="flex flex-col gap-2">
        <div v-for="(block, idx) in blocks" :key="block.id"
          class="group relative rounded-xl border transition-all"
          :class="blockClass(block)">
          <div class="flex items-center gap-2 px-3 py-2 border-b rounded-t-xl" :class="blockHeaderClass(block)">
            <span class="w-2 h-2 rounded-full shrink-0" :class="blockDotClass(block)"></span>
            <span class="text-[10px] font-semibold tracking-wide uppercase" :class="blockLabelClass(block)">{{ blockLabel(block) }}</span>
            <template v-if="block.type === 'conditional'">
              <span class="text-[10px] font-bold px-1.5 py-0.5 rounded bg-pink-100 dark:bg-pink-900/40 text-pink-700 dark:text-pink-300">IF</span>
              <input v-model="block.condition" class="text-[11px] font-mono px-2 py-0.5 rounded border border-pink-200 dark:border-pink-700 bg-white dark:bg-gray-800 text-pink-800 dark:text-pink-300 w-40 focus:outline-none focus:ring-1 focus:ring-pink-400" placeholder=".level == 'P0'" />
            </template>
            <template v-if="block.type === 'heading'">
              <select v-model.number="block.level" class="text-[11px] px-1.5 py-0.5 rounded border border-purple-200 dark:border-purple-700 bg-white dark:bg-gray-800 text-purple-700 dark:text-purple-300">
                <option :value="1">H1</option>
                <option :value="2">H2</option>
                <option :value="3">H3</option>
              </select>
            </template>
            <div class="ml-auto flex items-center gap-1 opacity-0 group-hover:opacity-100 transition-opacity">
              <button v-if="idx > 0" @click="moveBlock(idx, -1)" class="w-6 h-6 rounded flex items-center justify-center text-gray-400 hover:bg-gray-100 dark:hover:bg-gray-700 hover:text-gray-600" title="上移">↑</button>
              <button v-if="idx < blocks.length - 1" @click="moveBlock(idx, 1)" class="w-6 h-6 rounded flex items-center justify-center text-gray-400 hover:bg-gray-100 dark:hover:bg-gray-700 hover:text-gray-600" title="下移">↓</button>
              <button @click="duplicateBlock(idx)" class="w-6 h-6 rounded flex items-center justify-center text-gray-400 hover:bg-gray-100 dark:hover:bg-gray-700 hover:text-gray-600" title="复制">⧉</button>
              <button @click="removeBlock(idx)" class="w-6 h-6 rounded flex items-center justify-center text-red-400 hover:bg-red-50 dark:hover:bg-red-900/30 hover:text-red-600" title="删除">×</button>
            </div>
          </div>

          <div class="px-3 py-2">
            <template v-if="block.type === 'text' || block.type === 'heading'">
              <div class="relative">
                <div class="border border-gray-200 dark:border-gray-600 rounded-lg overflow-hidden bg-white dark:bg-gray-800">
                  <div class="flex items-center gap-1 px-2 py-1.5 bg-gray-50 dark:bg-gray-700/60 border-b border-gray-200 dark:border-gray-600 flex-wrap">
                    <span class="text-[10px] text-gray-400 mr-1">插入变量:</span>
                    <button v-for="v in variables" :key="v" @click="insertVar(block, v)"
                      class="text-[10px] px-1.5 py-0.5 rounded bg-amber-50 dark:bg-amber-900/30 text-amber-700 dark:text-amber-300 border border-amber-200 dark:border-amber-700 hover:bg-amber-100 dark:hover:bg-amber-900/50 transition">
                      {{ v }}
                    </button>
                  </div>
                  <textarea v-model="block.content" rows="2" class="w-full border-0 bg-transparent dark:text-gray-200 px-3 py-2 text-sm font-mono focus:outline-none resize-none" :placeholder="block.type === 'heading' ? '标题文字...' : '输入文本，支持 **粗体** 和变量'" @input="syncOutput" />
                  <div v-if="block.content" class="px-3 py-2 border-t border-gray-100 dark:border-gray-700">
                    <JsonViewer v-if="isBlockJson(block)" :data="tryFormatBlockJson(block.content)" />
                    <div v-else class="text-xs leading-relaxed whitespace-pre-wrap break-words">
                      <template v-for="(seg, si) in renderSegments(block.content)" :key="si">
                        <span v-if="seg.type === 'text'" class="text-gray-700 dark:text-gray-300">{{ seg.text }}</span>
                        <span v-else class="bg-amber-100 dark:bg-amber-900/40 text-amber-700 dark:text-amber-300 px-1 py-0.5 rounded font-mono text-[11px] font-medium">{{ seg.text }}</span>
                      </template>
                    </div>
                  </div>
                </div>
              </div>
            </template>

            <template v-if="block.type === 'divider'">
              <div class="flex items-center gap-2 py-1">
                <div class="flex-1 h-px bg-gray-300 dark:bg-gray-600"></div>
                <span class="text-xs text-gray-400">分割线</span>
                <div class="flex-1 h-px bg-gray-300 dark:bg-gray-600"></div>
              </div>
            </template>

            <template v-if="block.type === 'conditional'">
              <div class="space-y-2">
                <div>
                  <div class="flex items-center gap-1.5 mb-1">
                    <span class="text-[10px] font-semibold text-pink-600 dark:text-pink-400">✓ 条件成立</span>
                  </div>
                  <textarea v-model="block.trueContent" rows="2" class="w-full border border-pink-100 dark:border-pink-800 rounded-lg bg-white dark:bg-gray-800 dark:text-gray-200 px-2 py-1.5 text-sm focus:outline-none resize-none font-mono" placeholder="条件成立时显示的内容..." @input="syncOutput" />
                  <div v-if="block.trueContent" class="mt-1 px-2 py-1 bg-pink-50/50 dark:bg-pink-900/10 rounded text-xs leading-relaxed whitespace-pre-wrap">
                    <template v-for="(seg, si) in renderSegments(block.trueContent)" :key="si">
                      <span v-if="seg.type === 'text'" class="text-gray-700 dark:text-gray-300">{{ seg.text }}</span>
                      <span v-else class="bg-amber-100 dark:bg-amber-900/40 text-amber-700 dark:text-amber-300 px-1 py-0.5 rounded font-mono text-[11px] font-medium">{{ seg.text }}</span>
                    </template>
                  </div>
                </div>
                <div>
                  <div class="flex items-center gap-1.5 mb-1">
                    <span class="text-[10px] font-semibold text-gray-500 dark:text-gray-400">✗ 否则</span>
                    <span class="text-[10px] text-gray-400">(可选)</span>
                  </div>
                  <textarea v-model="block.falseContent" rows="2" class="w-full border border-gray-200 dark:border-gray-600 rounded-lg bg-white dark:bg-gray-800 dark:text-gray-200 px-2 py-1.5 text-sm focus:outline-none resize-none font-mono" placeholder="条件不成立时显示的内容..." @input="syncOutput" />
                  <div v-if="block.falseContent" class="mt-1 px-2 py-1 bg-gray-50/50 dark:bg-gray-700/30 rounded text-xs leading-relaxed whitespace-pre-wrap">
                    <template v-for="(seg, si) in renderSegments(block.falseContent)" :key="si">
                      <span v-if="seg.type === 'text'" class="text-gray-700 dark:text-gray-300">{{ seg.text }}</span>
                      <span v-else class="bg-amber-100 dark:bg-amber-900/40 text-amber-700 dark:text-amber-300 px-1 py-0.5 rounded font-mono text-[11px] font-medium">{{ seg.text }}</span>
                    </template>
                  </div>
                </div>
              </div>
            </template>

            <template v-if="block.type === 'list'">
              <div class="space-y-1.5">
                <div v-for="(item, li) in block.items" :key="li" class="flex items-center gap-2">
                  <span class="text-gray-400 text-xs">•</span>
                  <input v-model="block.items![li]" class="flex-1 border-0 bg-transparent dark:text-gray-200 px-0 py-0.5 text-sm focus:outline-none font-mono" @input="syncOutput" />
                  <button @click="removeListItem(block, li)" class="text-red-400 hover:text-red-600 text-xs opacity-0 group-hover:opacity-100 transition-opacity">×</button>
                </div>
                <button @click="block.items!.push(''); syncOutput()" class="text-xs text-blue-500 hover:text-blue-700 flex items-center gap-1 mt-1">
                  <span>+ 添加列表项</span>
                </button>
              </div>
            </template>
          </div>
        </div>
      </TransitionGroup>

      <div v-if="blocks.length === 0" class="text-center py-8 text-gray-400 dark:text-gray-500 border-2 border-dashed border-gray-200 dark:border-gray-700 rounded-xl">
        <p class="text-sm mb-3">点击上方按钮添加内容块，或选择预设模板：</p>
        <div class="flex items-center justify-center gap-2 flex-wrap">
          <button v-for="preset in presets" :key="preset.name" @click="loadPreset(preset)"
            class="text-xs px-3 py-2 rounded-lg border border-gray-200 dark:border-gray-600 bg-white dark:bg-gray-800 text-gray-600 dark:text-gray-300 hover:border-blue-300 dark:hover:border-blue-600 hover:text-blue-600 dark:hover:text-blue-400 transition">
            {{ preset.name }}
          </button>
        </div>
      </div>
    </div>

    <div v-if="blocks.length > 0" class="bg-gray-50 dark:bg-gray-700/50 rounded-lg border border-gray-200 dark:border-gray-600 px-3 py-2">
      <div class="flex items-center justify-between mb-1.5">
        <span class="text-[10px] font-semibold text-gray-500 dark:text-gray-400 uppercase tracking-wide">输出预览</span>
        <button @click="copyOutput" class="text-[10px] text-blue-500 hover:text-blue-700">复制</button>
      </div>
      <JsonViewer v-if="outputIsJson" :data="outputPreview" />
      <pre v-else class="text-xs text-gray-600 dark:text-gray-300 font-mono whitespace-pre-wrap break-all max-h-32 overflow-auto">{{ outputPreview }}</pre>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, watch } from 'vue'
import { type MessageBlock, type BlockType, createBlock, blocksToTemplate, templateToBlocks, DEFAULT_VARIABLES } from '../utils/block'
import JsonViewer from './JsonViewer.vue'

interface Preset {
  name: string
  blocks: Partial<MessageBlock>[]
}

const presets: Preset[] = [
  {
    name: '告警通知',
    blocks: [
      { type: 'heading', content: '{{ .service_name }} 告警通知', level: 2 },
      { type: 'text', content: '**服务**: {{ .service_name }}\n**级别**: {{ .level }}\n**内容**: {{ .message }}' },
      { type: 'divider' },
      { type: 'text', content: '发送时间: {{ .time }}' },
    ],
  },
  {
    name: '日报摘要',
    blocks: [
      { type: 'heading', content: '{{ .title }}', level: 2 },
      { type: 'text', content: '{{ .content }}' },
      { type: 'divider' },
      { type: 'text', content: '— 来自 {{ .hostname }}' },
    ],
  },
  {
    name: '条件告警',
    blocks: [
      { type: 'heading', content: '{{ .service_name }}', level: 2 },
      { type: 'conditional', condition: ".level == 'P0'", trueContent: '🚨 **紧急告警** 请立即处理！', falseContent: 'ℹ️ 一般告警，请关注' },
      { type: 'text', content: '**详情**: {{ .message }}' },
    ],
  },
  {
    name: '列表报告',
    blocks: [
      { type: 'heading', content: '{{ .title }}', level: 2 },
      { type: 'list', items: ['{{ .item_1 }}', '{{ .item_2 }}', '{{ .item_3 }}'] },
      { type: 'text', content: '总计: {{ .count }} 条' },
    ],
  },
]

function loadPreset(preset: Preset) {
  blocks.value = preset.blocks.map(b => createBlock(b.type!, b))
  syncOutput()
}

const props = withDefaults(defineProps<{
  modelValue: string
  variables?: string[]
}>(), {
  variables: () => DEFAULT_VARIABLES,
})

const emit = defineEmits<{
  (e: 'update:modelValue', val: string): void
}>()

const variables = computed(() => props.variables)

const blocks = ref<MessageBlock[]>([])
const rawMode = ref(false)
const rawContent = ref('')
const rawArea = ref<HTMLTextAreaElement | null>(null)

const outputPreview = computed(() => blocksToTemplate(blocks.value))

const rawIsJson = computed(() => isJsonString(rawContent.value))
const outputIsJson = computed(() => isJsonString(outputPreview.value))

function isJsonString(s: string): boolean {
  if (!s || !s.trim()) return false
  try { const v = JSON.parse(s); return typeof v === 'object' && v !== null } catch { return false }
}

function tryFormatJsonStr(s: string): string {
  try { return JSON.stringify(JSON.parse(s), null, 2) } catch { return s }
}

function compactJsonStr(s: string): string {
  try { return JSON.stringify(JSON.parse(s)) } catch { return s }
}

function isBlockJson(block: MessageBlock): boolean {
  return isJsonString(block.content)
}

function tryFormatBlockJson(content: string): string {
  return tryFormatJsonStr(content)
}

function compactRawJson() {
  rawContent.value = compactJsonStr(rawContent.value)
}

watch(() => props.modelValue, (val) => {
  const parsed = templateToBlocks(val)
  if (parsed.length > 0 || val.trim() === '') {
    blocks.value = parsed
  }
  rawContent.value = tryFormatJsonStr(val)
}, { immediate: true })

function syncOutput() {
  const out = blocksToTemplate(blocks.value)
  emit('update:modelValue', isJsonString(out) ? compactJsonStr(out) : out)
}

function onRawBlur() {
  const compacted = compactJsonStr(rawContent.value)
  emit('update:modelValue', compacted)
  blocks.value = templateToBlocks(compacted)
}

const tools: { type: BlockType; label: string; icon: string; btnClass: string }[] = [
  { type: 'heading', label: '标题', icon: 'H', btnClass: 'bg-purple-50 dark:bg-purple-900/30 border-purple-200 dark:border-purple-700 text-purple-700 dark:text-purple-300 hover:bg-purple-100 dark:hover:bg-purple-900/50' },
  { type: 'text', label: '文本', icon: 'T', btnClass: 'bg-blue-50 dark:bg-blue-900/30 border-blue-200 dark:border-blue-700 text-blue-700 dark:text-blue-300 hover:bg-blue-100 dark:hover:bg-blue-900/50' },
  { type: 'list', label: '列表', icon: '•', btnClass: 'bg-green-50 dark:bg-green-900/30 border-green-200 dark:border-green-700 text-green-700 dark:text-green-300 hover:bg-green-100 dark:hover:bg-green-900/50' },
  { type: 'divider', label: '分割线', icon: '—', btnClass: 'bg-gray-50 dark:bg-gray-700 border-gray-200 dark:border-gray-600 text-gray-600 dark:text-gray-400 hover:bg-gray-100 dark:hover:bg-gray-600' },
  { type: 'conditional', label: '条件', icon: 'IF', btnClass: 'bg-pink-50 dark:bg-pink-900/30 border-pink-200 dark:border-pink-700 text-pink-700 dark:text-pink-300 hover:bg-pink-100 dark:hover:bg-pink-900/50' },
]

function addBlock(type: BlockType) {
  const defaults: Partial<MessageBlock> = {}
  if (type === 'heading') defaults.content = '标题'
  if (type === 'text') defaults.content = ''
  if (type === 'list') defaults.items = ['']
  if (type === 'conditional') { defaults.condition = ".level == 'P0'"; defaults.trueContent = '紧急告警'; defaults.falseContent = '' }
  blocks.value.push(createBlock(type, defaults))
  syncOutput()
}

function removeBlock(idx: number) {
  blocks.value.splice(idx, 1)
  syncOutput()
}

function moveBlock(idx: number, dir: number) {
  const to = idx + dir
  if (to < 0 || to >= blocks.value.length) return
  const arr = [...blocks.value]
  const tmp = arr[idx]
  arr[idx] = arr[to]
  arr[to] = tmp
  blocks.value = arr
  syncOutput()
}

function duplicateBlock(idx: number) {
  const copy = { ...blocks.value[idx], id: createBlock('text').id }
  if (copy.items) copy.items = [...copy.items]
  blocks.value.splice(idx + 1, 0, copy)
  syncOutput()
}

function removeListItem(block: MessageBlock, idx: number) {
  block.items!.splice(idx, 1)
  syncOutput()
}

function insertVar(block: MessageBlock, v: string) {
  const tag = `{{ .${v} }}`
  block.content = block.content ? block.content + ' ' + tag : tag
  syncOutput()
}

interface Segment { type: 'text' | 'var'; text: string }

function renderSegments(content: string): Segment[] {
  if (!content) return []
  const segments: Segment[] = []
  const re = /\{\{\s*\.(\w+)(?:\s*\|\s*\w+)?\s*\}\}/g
  let lastIndex = 0
  let match: RegExpExecArray | null
  while ((match = re.exec(content)) !== null) {
    if (match.index > lastIndex) {
      segments.push({ type: 'text', text: content.slice(lastIndex, match.index) })
    }
    segments.push({ type: 'var', text: '.' + match[1] })
    lastIndex = re.lastIndex
  }
  if (lastIndex < content.length) {
    segments.push({ type: 'text', text: content.slice(lastIndex) })
  }
  return segments
}

function blockLabel(block: MessageBlock): string {
  const labels: Record<BlockType, string> = { heading: '标题', text: '文本', divider: '分割线', conditional: '条件分支', list: '列表' }
  return labels[block.type]
}

function blockClass(block: MessageBlock): string {
  const base: Record<BlockType, string> = {
    heading: 'bg-white dark:bg-gray-800 border-purple-200 dark:border-purple-700',
    text: 'bg-white dark:bg-gray-800 border-gray-200 dark:border-gray-600',
    divider: 'bg-white dark:bg-gray-800 border-gray-200 dark:border-gray-600',
    conditional: 'bg-pink-50/50 dark:bg-pink-900/10 border-pink-200 dark:border-pink-700',
    list: 'bg-white dark:bg-gray-800 border-green-200 dark:border-green-700',
  }
  return base[block.type]
}

function blockHeaderClass(block: MessageBlock): string {
  const base: Record<BlockType, string> = {
    heading: 'bg-purple-50 dark:bg-purple-900/20 border-purple-100 dark:border-purple-800',
    text: 'bg-gray-50 dark:bg-gray-700/50 border-gray-100 dark:border-gray-600',
    divider: 'bg-gray-50 dark:bg-gray-700/50 border-gray-100 dark:border-gray-600',
    conditional: 'bg-pink-100/50 dark:bg-pink-900/20 border-pink-100 dark:border-pink-800',
    list: 'bg-green-50 dark:bg-green-900/20 border-green-100 dark:border-green-800',
  }
  return base[block.type]
}

function blockDotClass(block: MessageBlock): string {
  const base: Record<BlockType, string> = {
    heading: 'bg-purple-500',
    text: 'bg-blue-500',
    divider: 'bg-gray-400',
    conditional: 'bg-pink-500',
    list: 'bg-green-500',
  }
  return base[block.type]
}

function blockLabelClass(block: MessageBlock): string {
  const base: Record<BlockType, string> = {
    heading: 'text-purple-600 dark:text-purple-400',
    text: 'text-blue-600 dark:text-blue-400',
    divider: 'text-gray-500 dark:text-gray-400',
    conditional: 'text-pink-600 dark:text-pink-400',
    list: 'text-green-600 dark:text-green-400',
  }
  return base[block.type]
}

function copyOutput() {
  navigator.clipboard.writeText(outputPreview.value)
}
</script>

<style scoped>
.block-enter-active { transition: all 0.25s ease-out; }
.block-leave-active { transition: all 0.15s ease-in; }
.block-enter-from { opacity: 0; transform: translateY(-10px); }
.block-leave-to { opacity: 0; transform: translateX(20px); }
.block-move { transition: transform 0.2s ease; }
</style>
