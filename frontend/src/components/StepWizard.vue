<template>
  <div class="flex items-center gap-2" role="list" aria-label="步骤进度">
    <template v-for="(step, i) in steps" :key="i">
      <div class="flex items-center gap-2" role="listitem" :aria-current="i === current ? 'step' : undefined">
        <div
          :class="[
            'w-6 h-6 rounded-full flex items-center justify-center text-xs font-semibold transition-colors',
            statusClass(i),
          ]"
          :aria-label="i < current ? `${step} 已完成` : i === current ? `当前步骤：${step}` : step"
        >
          <svg v-if="i < current" class="w-3.5 h-3.5 text-white" fill="none" viewBox="0 0 24 24" stroke="currentColor"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="3" d="M5 13l4 4L19 7"/></svg>
          <span v-else>{{ i + 1 }}</span>
        </div>
        <span
          :class="[
            'text-xs font-medium transition-colors',
            i < current ? 'text-green-600 dark:text-green-400' : i === current ? 'text-blue-600 dark:text-blue-400' : 'text-gray-400',
          ]"
        >{{ step }}</span>
      </div>
      <div v-if="i < steps.length - 1" :class="['w-6 h-0.5 rounded', i < current ? 'bg-green-500' : i === current ? 'bg-blue-600' : 'bg-gray-200 dark:bg-gray-600']" aria-hidden="true" />
    </template>
  </div>
</template>

<script setup lang="ts">
const props = defineProps<{
  steps: string[]
  current: number
}>()

function statusClass(i: number) {
  if (i < props.current) return 'bg-green-500 text-white'
  if (i === props.current) return 'bg-blue-600 text-white'
  return 'border border-gray-300 dark:border-gray-600 text-gray-400 bg-white dark:bg-gray-800'
}
</script>
