<template>
  <div class="space-y-3">
    <div v-for="field in parsedFields" :key="field.key" class="space-y-1">
      <label class="block text-sm font-medium text-gray-700 dark:text-gray-300">
        {{ field.label }}
        <span v-if="field.required" class="text-red-500">*</span>
      </label>

      <template v-if="field.type === 'select'">
        <select :value="getConfigValue(field.key)"
          @change="setConfigValue(field.key, ($event.target as HTMLSelectElement).value)"
          class="input-base w-full">
          <option value="" disabled>请选择</option>
          <option v-for="opt in field.options" :key="opt" :value="opt">{{ opt }}</option>
        </select>
      </template>

      <template v-else-if="field.type === 'multiselect'">
        <div class="flex flex-wrap gap-2">
          <label v-for="opt in field.options" :key="opt"
            class="flex items-center gap-1.5 px-2.5 py-1 rounded-lg border text-sm cursor-pointer transition-colors"
            :class="getMultiValue(field.key).includes(opt)
              ? 'border-blue-500 bg-blue-50 text-blue-700 dark:bg-blue-900/30 dark:text-blue-300'
              : 'border-gray-200 text-gray-600 hover:border-gray-300 dark:border-gray-600 dark:text-gray-300'">
            <input type="checkbox" class="hidden" :checked="getMultiValue(field.key).includes(opt)"
              @change="toggleMultiValue(field.key, opt)" />
            {{ opt }}
          </label>
        </div>
      </template>

      <template v-else-if="field.type === 'channels'">
        <div class="border border-gray-200 dark:border-gray-600 rounded-lg p-2 max-h-40 overflow-y-auto space-y-1">
          <label v-for="ch in channelOptions" :key="ch.id"
            class="flex items-center gap-2 px-2 py-1 rounded hover:bg-gray-50 dark:hover:bg-gray-700 cursor-pointer text-sm text-gray-700 dark:text-gray-300">
            <input type="checkbox" :checked="getChannelIds(field.key).includes(ch.id)"
              @change="toggleChannelId(field.key, ch.id)" />
            {{ ch.name }}
            <span class="text-xs text-gray-400">{{ ch.type }}</span>
          </label>
          <div v-if="channelOptions.length === 0" class="text-xs text-gray-400 px-2 py-1">
            暂无可用通道，请先创建其他类型的通道
          </div>
        </div>
      </template>

      <template v-else-if="field.type === 'templates'">
        <select :value="getConfigValue(field.key)"
          @change="setConfigValue(field.key, ($event.target as HTMLSelectElement).value ? Number(($event.target as HTMLSelectElement).value) : '')"
          class="input-base w-full">
          <option value="">默认模板</option>
          <option v-for="t in templateOptions" :key="t.id" :value="t.id">{{ t.name }}</option>
        </select>
      </template>

      <template v-else-if="field.type === 'boolean'">
        <label class="flex items-center gap-2">
          <input type="checkbox" :checked="getConfigValue(field.key) === 'true'"
            @change="setConfigValue(field.key, ($event.target as HTMLInputElement).checked ? 'true' : 'false')" />
          <span class="text-sm text-gray-600 dark:text-gray-400">{{ field.label }}</span>
        </label>
      </template>

      <template v-else-if="field.type === 'textarea'">
        <textarea :value="getConfigValue(field.key)"
          @input="setConfigValue(field.key, ($event.target as HTMLTextAreaElement).value)"
          :placeholder="field.placeholder || ''"
          class="input-base w-full h-24 resize-y" />
      </template>

      <template v-else-if="field.type === 'json'">
        <textarea :value="getConfigValue(field.key)"
          @input="setConfigValue(field.key, ($event.target as HTMLTextAreaElement).value)"
          placeholder='{"key": "value"}'
          class="input-base w-full h-20 font-mono text-sm resize-y" />
      </template>

      <template v-else-if="field.type === 'password'">
        <input :value="getConfigValue(field.key)"
          @input="setConfigValue(field.key, ($event.target as HTMLInputElement).value)"
          type="password" :placeholder="field.placeholder || ''" class="input-base w-full" />
      </template>

      <template v-else>
        <input :value="getConfigValue(field.key)"
          @input="setConfigValue(field.key, ($event.target as HTMLInputElement).value)"
          :type="field.type === 'number' ? 'number' : 'text'"
          :placeholder="field.placeholder || ''" class="input-base w-full" />
      </template>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, watch, ref, onMounted } from 'vue'
import { channelList, isIngestType, type Channel } from '../api/channel'
import { templateList, type MsgTemplate } from '../api/template'

interface ConfigField {
  key: string
  label: string
  type: string
  required?: boolean
  default?: string | number | boolean
  options?: string[]
  placeholder?: string
}

const props = defineProps<{
  configSchema?: string
  modelValue?: string
}>()

const emit = defineEmits<{
  'update:modelValue': [value: string]
}>()

const configObj = ref<Record<string, unknown>>({})
const channelOptions = ref<Channel[]>([])
const templateOptions = ref<MsgTemplate[]>([])

watch(() => props.modelValue, (val) => {
  if (val) {
    try {
      configObj.value = JSON.parse(val)
    } catch { /* ignore */ }
  }
}, { immediate: true })

const parsedFields = computed<ConfigField[]>(() => {
  if (!props.configSchema) return []
  try {
    const schema = JSON.parse(props.configSchema)
    return schema.fields || []
  } catch {
    return []
  }
})

function getConfigValue(key: string): string {
  const val = configObj.value[key]
  if (val === undefined || val === null) return ''
  return String(val)
}

function setConfigValue(key: string, value: unknown) {
  configObj.value[key] = value
  emit('update:modelValue', JSON.stringify(configObj.value))
}

// multiselect：存储为逗号分隔字符串
function getMultiValue(key: string): string[] {
  const val = configObj.value[key]
  if (typeof val !== 'string' || !val) return []
  return val.split(',').filter(Boolean)
}

function toggleMultiValue(key: string, opt: string) {
  const cur = getMultiValue(key)
  const idx = cur.indexOf(opt)
  if (idx >= 0) cur.splice(idx, 1)
  else cur.push(opt)
  setConfigValue(key, cur.join(','))
}

// channels：存储为通道 ID 数组（排除接入类通道，避免相互引用）
function getChannelIds(key: string): number[] {
  const val = configObj.value[key]
  return Array.isArray(val) ? val.map(Number).filter(n => n > 0) : []
}

function toggleChannelId(key: string, id: number) {
  const cur = getChannelIds(key)
  const idx = cur.indexOf(id)
  if (idx >= 0) cur.splice(idx, 1)
  else cur.push(id)
  setConfigValue(key, cur)
}

onMounted(async () => {
  const types = new Set(parsedFields.value.map(f => f.type))
  if (types.has('channels')) {
    try {
      const resp = await channelList({ pageSize: 200 })
      // 接入类通道（prometheus/zeus/agent）不能作为投递目标
      channelOptions.value = (resp.list || []).filter(c => !isIngestType(c.type))
    } catch { /* ignore */ }
  }
  if (types.has('templates')) {
    try {
      const resp = await templateList()
      templateOptions.value = resp.list || []
    } catch { /* ignore */ }
  }
})
</script>
