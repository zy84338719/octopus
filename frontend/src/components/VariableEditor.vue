<template>
  <div class="space-y-3">
    <div class="flex items-center justify-between">
      <label class="block text-sm font-medium text-gray-700 dark:text-gray-300">模板变量</label>
      <button @click="addVar" type="button"
        class="text-xs px-2 py-1 bg-blue-50 text-blue-600 rounded hover:bg-blue-100 dark:bg-blue-900/30 dark:text-blue-400">
        + 添加变量
      </button>
    </div>

    <div v-if="variables.length === 0" class="text-sm text-gray-400 italic py-2">
      暂无变量定义，点击"添加变量"开始
    </div>

    <div v-for="(v, i) in variables" :key="i"
      class="grid grid-cols-12 gap-2 items-start p-2 bg-gray-50 dark:bg-gray-800/50 rounded-lg">
      <div class="col-span-3">
        <input v-model="v.name" placeholder="变量名" class="input-base w-full text-sm" />
      </div>
      <div class="col-span-2">
        <select v-model="v.type" class="input-base w-full text-sm">
          <option value="string">string</option>
          <option value="number">number</option>
          <option value="boolean">boolean</option>
        </select>
      </div>
      <div class="col-span-3">
        <input v-model="v.default" placeholder="默认值" class="input-base w-full text-sm" />
      </div>
      <div class="col-span-2 flex items-center gap-1 pt-1">
        <input type="checkbox" v-model="v.required" class="rounded" />
        <span class="text-xs text-gray-500">必填</span>
      </div>
      <div class="col-span-2 flex items-center gap-1">
        <input v-model="v.description" placeholder="描述" class="input-base w-full text-sm" />
        <button @click="removeVar(i)" type="button" class="text-red-400 hover:text-red-600 text-lg px-1">&times;</button>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, watch } from 'vue'

export interface VariableDef {
  name: string
  type: string
  required: boolean
  default: string
  description: string
}

const props = defineProps<{
  modelValue?: string
}>()

const emit = defineEmits<{
  'update:modelValue': [value: string]
}>()

const variables = ref<VariableDef[]>([])

watch(() => props.modelValue, (val) => {
  if (val) {
    try {
      variables.value = JSON.parse(val)
    } catch { /* ignore */ }
  }
}, { immediate: true })

function sync() {
  emit('update:modelValue', JSON.stringify(variables.value))
}

function addVar() {
  variables.value.push({ name: '', type: 'string', required: false, default: '', description: '' })
  sync()
}

function removeVar(i: number) {
  variables.value.splice(i, 1)
  sync()
}

watch(variables, sync, { deep: true })
</script>
