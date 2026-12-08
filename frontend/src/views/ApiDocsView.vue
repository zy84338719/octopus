<template>
  <div class="space-y-4">
    <div class="flex items-center justify-between">
      <h2 class="text-lg font-semibold text-gray-800 dark:text-gray-200">API 文档</h2>
      <a href="/openapi.yaml" target="_blank" rel="noopener"
        class="text-xs px-3 py-1.5 bg-blue-50 text-blue-600 rounded hover:bg-blue-100 dark:bg-blue-900/30 dark:text-blue-400">
        下载 OpenAPI YAML
      </a>
    </div>
    <p class="text-xs text-gray-400 dark:text-gray-500">
      由 <code>idl/octopus.thrift</code> 生成（<code>python3 script/gen_swagger.py</code>，产物
      <code>swagger/openapi.yaml</code>）。管理类接口需 <code>Authorization: Bearer &lt;JWT&gt;</code>；
      标注「免 JWT」的接入接口以 URL 中的 token 为凭证。在下方文档中可直接 Try it out 调试。
    </p>
    <div class="bg-white rounded-xl shadow overflow-hidden">
      <iframe src="/swagger/index.html?url=/openapi.yaml" class="w-full border-0" :style="{ height: iframeH + 'px' }"
        title="Swagger UI" />
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, onMounted, onBeforeUnmount } from 'vue'

// Swagger UI 由后端 /swagger/*any 托管（hertz-contrib），页面内嵌展示
const iframeH = ref(Math.max(600, window.innerHeight - 260))
const onResize = () => { iframeH.value = Math.max(600, window.innerHeight - 260) }
onMounted(() => window.addEventListener('resize', onResize))
onBeforeUnmount(() => window.removeEventListener('resize', onResize))
</script>
