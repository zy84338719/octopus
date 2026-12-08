import { ref, computed, type Ref } from 'vue'

export function usePagination<T>(fetchFn: (page: number, pageSize: number) => Promise<{ list: T[]; total: number }>, pageSize = 10) {
  const items: Ref<T[]> = ref([])
  const total = ref(0)
  const page = ref(1)
  const loading = ref(false)

  async function load() {
    loading.value = true
    try {
      const data = await fetchFn(page.value, pageSize)
      items.value = data.list || []
      total.value = data.total || 0
    } finally {
      loading.value = false
    }
  }

  function prevPage() { if (page.value > 1) { page.value--; load() } }
  function nextPage() { if (page.value * pageSize < total.value) { page.value++; load() } }

  const totalPages = computed(() => Math.ceil(total.value / pageSize))

  return { items, total, page, pageSize, totalPages, loading, load, prevPage, nextPage }
}
