<template>
  <div class="space-y-1">
    <label v-if="label" class="block text-sm font-medium text-gray-700 dark:text-gray-300">{{ label }}</label>
    <select :value="modelValue" @change="$emit('update:modelValue', Number(($event.target as HTMLSelectElement).value))"
      class="input-base w-full">
      <option value="" disabled>选择通道</option>
      <optgroup v-for="group in groupedChannels" :key="group.type" :label="group.typeName">
        <option v-for="ch in group.channels" :key="ch.id" :value="ch.id">
          {{ ch.name }}
        </option>
      </optgroup>
    </select>
    <p v-if="hint" class="text-xs text-gray-400">{{ hint }}</p>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, onMounted } from 'vue'
import { channelList, channelTypeNames, isIngestType, type Channel } from '../api/channel'

const props = defineProps<{
  modelValue?: number
  label?: string
  hint?: string
  filterType?: string
}>()

defineEmits<{
  'update:modelValue': [value: number]
}>()

const channels = ref<Channel[]>([])

const typeNameMap = channelTypeNames

const groupedChannels = computed(() => {
  // 接入通道（prometheus/zeus/agent）仅接收推送，不能作为主动发送目标
  const filtered = channels.value.filter(c =>
    !isIngestType(c.type) && (!props.filterType || c.type === props.filterType)
  )

  const groups: Record<string, Channel[]> = {}
  for (const ch of filtered) {
    if (!groups[ch.type]) groups[ch.type] = []
    groups[ch.type].push(ch)
  }
  return Object.entries(groups).map(([type, chs]) => ({
    type,
    typeName: typeNameMap[type] || type,
    channels: chs,
  }))
})

onMounted(async () => {
  try {
    const resp = await channelList()
    channels.value = resp.list || []
  } catch { /* ignore */ }
})
</script>
