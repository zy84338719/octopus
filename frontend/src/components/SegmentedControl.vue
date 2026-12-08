<template>
  <div class="flex gap-0 rounded-lg overflow-hidden border border-gray-200 dark:border-gray-600 inline-flex">
    <button
      v-for="opt in options"
      :key="opt.value"
      type="button"
      @click="$emit('update:modelValue', opt.value)"
      :class="[
        'px-4 py-2 text-sm font-medium transition-colors flex items-center gap-1.5',
        modelValue === opt.value
          ? 'bg-blue-600 text-white'
          : 'bg-white dark:bg-gray-800 text-gray-600 dark:text-gray-400 hover:bg-gray-50 dark:hover:bg-gray-700',
      ]"
    >
      <span v-if="opt.icon" v-html="opt.icon" class="w-3 h-3" />
      {{ opt.label }}
    </button>
  </div>
</template>

<script setup lang="ts">
export interface SegmentedOption {
  label: string
  value: string | number
  icon?: string
}

defineProps<{ options: SegmentedOption[]; modelValue: string | number }>()
defineEmits<{ (e: 'update:modelValue', val: string | number): void }>()
</script>
