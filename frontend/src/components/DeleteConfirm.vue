<template>
  <div class="fixed inset-0 bg-black/45 z-50 flex items-center justify-center" role="alertdialog" aria-modal="true" aria-label="确认删除" @click.self="$emit('close')">
    <div class="bg-white dark:bg-gray-800 rounded-2xl shadow-2xl w-full max-w-sm mx-4 p-7 flex flex-col items-center gap-5">
      <div class="w-14 h-14 bg-red-100 dark:bg-red-900/40 rounded-full flex items-center justify-center">
        <svg class="w-7 h-7 text-red-500" fill="none" viewBox="0 0 24 24" stroke="currentColor"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M12 9v2m0 4h.01m-6.938 4h13.856c1.54 0 2.502-1.667 1.732-2.5L13.732 4.5c-.77-.833-2.694-.833-3.464 0L3.34 16.5c-.77.833.192 2.5 1.732 2.5z"/></svg>
      </div>
      <div class="flex flex-col items-center gap-2">
        <h3 class="text-lg font-semibold text-gray-800 dark:text-gray-100">确认删除</h3>
        <p class="text-sm text-gray-500 dark:text-gray-400 text-center leading-relaxed">
          <slot>确定要删除此项目吗？此操作不可撤销。</slot>
        </p>
      </div>
      <div class="flex gap-3 w-full justify-center">
        <button @click="$emit('close')" class="px-5 py-2.5 text-sm border border-gray-200 dark:border-gray-600 rounded-lg hover:bg-gray-50 dark:hover:bg-gray-700 text-gray-600 dark:text-gray-300 transition">
          取消
        </button>
        <button @click="onConfirm" :disabled="deleting" class="px-5 py-2.5 text-sm bg-red-500 hover:bg-red-600 text-white rounded-lg flex items-center gap-2 transition disabled:opacity-60">
          <span v-if="deleting" class="spinner"></span>
          <svg v-else class="w-4 h-4" fill="none" viewBox="0 0 24 24" stroke="currentColor"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M19 7l-.867 12.142A2 2 0 0116.138 21H7.862a2 2 0 01-1.995-1.858L5 7m5 4v6m4-6v6m1-10V4a1 1 0 00-1-1h-4a1 1 0 00-1 1v3M4 7h16"/></svg>
          确认删除
        </button>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref } from 'vue'

const emit = defineEmits<{ (e: 'close'): void; (e: 'confirm'): void }>()

const deleting = ref(false)

function onConfirm() {
  if (deleting.value) return
  deleting.value = true
  emit('confirm')
  setTimeout(() => { deleting.value = false }, 1500)
}
</script>
