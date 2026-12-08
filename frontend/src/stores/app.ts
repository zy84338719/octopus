import { defineStore } from 'pinia'
import { ref } from 'vue'

export interface ToastItem {
  id: number
  msg: string
  type: 'success' | 'error'
}

export const useAppStore = defineStore('app', () => {
  const toasts = ref<ToastItem[]>([])
  let nextId = 0

  function showToast(msg: string, type: 'success' | 'error' = 'success') {
    const id = ++nextId
    toasts.value.push({ id, msg, type })
    setTimeout(() => { toasts.value = toasts.value.filter(t => t.id !== id) }, 3000)
  }

  return { toasts, showToast }
})

export function useToast() {
  const store = useAppStore()
  return {
    success: (msg: string) => store.showToast(msg, 'success'),
    error: (msg: string) => store.showToast(msg, 'error'),
  }
}
