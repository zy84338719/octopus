<template>
  <div>
    <h2 class="text-lg font-semibold text-gray-700 dark:text-gray-200 mb-4">内容源预览</h2>
    <div v-if="loading" class="text-center py-10 text-gray-400 dark:text-gray-500"><span class="spinner mr-2"></span>加载中...</div>
    <div v-else>
      <div v-for="(group, cat) in groupedSources" :key="cat" class="mb-6">
        <h3 class="text-sm font-semibold text-gray-500 dark:text-gray-400 uppercase mb-3 tracking-wider">{{ cat }}</h3>
        <div class="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-3 gap-4">
          <div v-for="src in group" :key="src.type"
            class="bg-white dark:bg-gray-800 rounded-xl shadow p-4 cursor-pointer hover:shadow-md hover:border-blue-300 dark:hover:border-blue-700 border border-transparent transition-all"
            @click="doPreview(src)">
            <div class="flex items-center justify-between mb-2">
              <span class="font-semibold text-gray-800 dark:text-gray-200 text-sm">{{ src.name }}</span>
              <span class="text-xs bg-blue-50 dark:bg-blue-900/40 text-blue-500 dark:text-blue-300 px-2 py-0.5 rounded">{{ src.type }}</span>
            </div>
            <p class="text-xs text-gray-500 dark:text-gray-400 mb-3">{{ src.description }}</p>
            <button class="text-xs text-blue-500 hover:text-blue-700 font-medium">预览数据 →</button>
          </div>
        </div>
      </div>
    </div>

    <!-- 预览抽屉 -->
    <div v-if="previewResult !== null" class="fixed inset-y-0 right-0 w-full sm:w-2/5 bg-white dark:bg-gray-800 shadow-2xl z-40 flex flex-col">
      <div class="flex items-center justify-between px-5 py-4 border-b dark:border-gray-700 bg-gray-50 dark:bg-gray-700">
        <h3 class="font-semibold text-gray-800 dark:text-gray-100">{{ previewSrc?.name }} — 实时预览</h3>
        <button @click="previewResult = null" class="text-gray-400 hover:text-gray-700 dark:hover:text-gray-200 text-lg font-bold">✕</button>
      </div>
      <div class="flex-1 overflow-auto p-5">
        <div v-if="previewLoading" class="text-center py-10 text-gray-400 dark:text-gray-500"><span class="spinner mr-2"></span>请求中...</div>
        <pre v-else class="text-xs bg-gray-50 dark:bg-gray-900 rounded-lg p-4 overflow-auto whitespace-pre-wrap text-gray-700 dark:text-gray-300 border border-gray-200 dark:border-gray-700">{{ JSON.stringify(previewResult, null, 2) }}</pre>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, onMounted } from 'vue'
import { contentSources, contentPreview, type ContentSource } from '../api/content'
import { useToast } from '../stores/app'

const toast = useToast()
const sources = ref<ContentSource[]>([])
const loading = ref(false)
const previewResult = ref<unknown>(null)
const previewLoading = ref(false)
const previewSrc = ref<ContentSource | null>(null)

const groupedSources = computed(() => {
  const groups: Record<string, ContentSource[]> = {}
  for (const src of sources.value) {
    const cat = src.category || '其他'
    if (!groups[cat]) groups[cat] = []
    groups[cat].push(src)
  }
  return groups
})

async function load() {
  loading.value = true
  try {
    const data = await contentSources()
    sources.value = data.list || []
  } catch (e: unknown) { toast.error((e as Error).message) } finally { loading.value = false }
}

async function doPreview(src: ContentSource) {
  previewSrc.value = src
  previewResult.value = {}
  previewLoading.value = true
  try {
    previewResult.value = await contentPreview(src.type, JSON.stringify(src.configFields || {}))
  } catch (e: unknown) {
    previewResult.value = { error: (e as Error).message }
  } finally { previewLoading.value = false }
}

onMounted(load)
</script>
