<template>
  <div class="fixed inset-0 bg-black/45 z-50 flex items-center justify-center" role="dialog" aria-modal="true" :aria-label="title" @click.self="$emit('close')">
    <div
      class="bg-white dark:bg-gray-800 rounded-2xl shadow-2xl mx-4 max-h-[90vh] overflow-y-auto flex flex-col"
      :class="widthClass"
    >
      <div v-if="title" class="flex items-center justify-between px-6 py-5 border-b dark:border-gray-700">
        <div class="flex flex-col gap-1.5">
          <h3 class="font-semibold text-gray-800 dark:text-gray-100 text-lg">{{ title }}</h3>
          <slot name="steps" />
        </div>
        <button @click="$emit('close')" aria-label="关闭" class="text-gray-400 hover:text-gray-700 dark:hover:text-gray-200 p-1 rounded-lg hover:bg-gray-100 dark:hover:bg-gray-700 transition">
          <svg class="w-5 h-5" fill="none" viewBox="0 0 24 24" stroke="currentColor"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M6 18L18 6M6 6l12 12"/></svg>
        </button>
      </div>

      <div class="flex-1 overflow-y-auto">
        <slot />
      </div>

      <div v-if="hasFooter" class="px-6 py-4 border-t dark:border-gray-700 flex items-center justify-between shrink-0">
        <slot name="footer-left">
          <span v-if="stepText" class="text-xs text-gray-400">{{ stepText }}</span>
        </slot>
        <div class="flex items-center gap-2">
          <slot name="footer" />
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, useSlots, onMounted, onUnmounted } from 'vue'

const props = withDefaults(defineProps<{
  title?: string
  width?: 'sm' | 'md' | 'lg' | 'xl'
  stepText?: string
}>(), {
  width: 'md',
})

const emit = defineEmits<{ (e: 'close'): void }>()

const slots = useSlots()

const hasFooter = computed(() => !!slots.footer || !!slots['footer-left'] || !!props.stepText)

const widthClass = computed(() => ({
  sm: 'w-full max-w-lg',
  md: 'w-full max-w-2xl',
  lg: 'w-full max-w-4xl',
  xl: 'w-full max-w-5xl',
}[props.width]))

function onKeydown(e: KeyboardEvent) { if (e.key === 'Escape') emit('close') }

onMounted(() => { document.body.style.overflow = 'hidden'; document.addEventListener('keydown', onKeydown) })
onUnmounted(() => { document.body.style.overflow = ''; document.removeEventListener('keydown', onKeydown) })
</script>
