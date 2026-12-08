<template>
  <div class="json-viewer">
    <div class="flex items-center gap-2 mb-1" v-if="collapsible">
      <button @click="collapsed = !collapsed" class="text-xs text-blue-500 dark:text-blue-400 hover:text-blue-700 dark:hover:text-blue-300 flex items-center gap-1">
        <svg class="w-3 h-3 transition-transform" :class="collapsed ? '' : 'rotate-90'" fill="none" viewBox="0 0 24 24" stroke="currentColor"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M9 5l7 7-7 7"/></svg>
        <span class="font-medium">{{ collapsed ? '展开 JSON' : '收起 JSON' }}</span>
        <span class="text-gray-400 dark:text-gray-500 text-[10px]">({{ size }} bytes)</span>
      </button>
      <button @click="copyJson" class="text-[10px] text-gray-400 hover:text-blue-500 dark:hover:text-blue-400 transition ml-auto">{{ copied ? '已复制' : '复制' }}</button>
    </div>
    <pre v-if="!collapsed || !collapsible" class="json-pre"><code><template v-for="(token, i) in tokens" :key="i"><span :class="tokenClass(token)">{{ token.value }}</span></template></code></pre>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, watch } from 'vue'

interface Token {
  type: 'key' | 'string' | 'number' | 'boolean' | 'null' | 'punctuation' | 'whitespace'
  value: string
}

const props = withDefaults(defineProps<{
  data: string
  collapsible?: boolean
  defaultCollapsed?: boolean
}>(), {
  collapsible: false,
  defaultCollapsed: false,
})

const collapsed = ref(props.defaultCollapsed)
const copied = ref(false)

const size = computed(() => {
  try { return new Blob([props.data]).size } catch { return props.data.length }
})

const tokens = computed<Token[]>(() => {
  if (!props.data) return []
  let raw: string
  try {
    raw = JSON.stringify(JSON.parse(props.data), null, 2)
  } catch {
    raw = props.data
  }
  return tokenize(raw)
})

function tokenize(json: string): Token[] {
  const result: Token[] = []
  const len = json.length
  let i = 0

  while (i < len) {
    const ch = json[i]

    if (ch === ' ' || ch === '\n' || ch === '\r' || ch === '\t') {
      let end = i + 1
      while (end < len && /\s/.test(json[end])) end++
      result.push({ type: 'whitespace', value: json.slice(i, end) })
      i = end
      continue
    }

    if (ch === '"') {
      let end = i + 1
      while (end < len) {
        if (json[end] === '\\') { end += 2; continue }
        if (json[end] === '"') { end++; break }
        end++
      }
      const str = json.slice(i, end)
      const isKey = end < len && /^\s*:/.test(json.slice(end))
      result.push({ type: isKey ? 'key' : 'string', value: str })
      i = end
      continue
    }

    if (ch === ':' || ch === ',' || ch === '{' || ch === '}' || ch === '[' || ch === ']') {
      result.push({ type: 'punctuation', value: ch })
      i++
      continue
    }

    if (ch === '-' || (ch >= '0' && ch <= '9')) {
      let end = i + 1
      while (end < len && /[0-9eE.+\-]/.test(json[end])) end++
      result.push({ type: 'number', value: json.slice(i, end) })
      i = end
      continue
    }

    if (json.slice(i, i + 4) === 'true') {
      result.push({ type: 'boolean', value: 'true' })
      i += 4
      continue
    }
    if (json.slice(i, i + 5) === 'false') {
      result.push({ type: 'boolean', value: 'false' })
      i += 5
      continue
    }
    if (json.slice(i, i + 4) === 'null') {
      result.push({ type: 'null', value: 'null' })
      i += 4
      continue
    }

    result.push({ type: 'whitespace', value: ch })
    i++
  }

  return result
}

function tokenClass(token: Token): string {
  const map: Record<Token['type'], string> = {
    key: 'json-key',
    string: 'json-string',
    number: 'json-number',
    boolean: 'json-boolean',
    null: 'json-null',
    punctuation: 'json-punct',
    whitespace: '',
  }
  return map[token.type]
}

function copyJson() {
  try {
    const formatted = JSON.stringify(JSON.parse(props.data), null, 2)
    navigator.clipboard.writeText(formatted)
  } catch {
    navigator.clipboard.writeText(props.data)
  }
  copied.value = true
  setTimeout(() => { copied.value = false }, 1500)
}
</script>

<style>
.json-viewer { font-size: 12px; }
.json-pre {
  background: #f8fafc;
  border: 1px solid #e2e8f0;
  border-radius: 8px;
  padding: 12px;
  overflow: auto;
  max-height: 320px;
  margin: 0;
  line-height: 1.6;
  font-family: 'SF Mono', 'Fira Code', 'JetBrains Mono', Consolas, monospace;
  white-space: pre-wrap;
  word-break: break-all;
}
:where(.dark) .json-pre {
  background: #1e293b;
  border-color: #334155;
}
.json-key { color: #7c3aed; font-weight: 500; }
.json-string { color: #059669; }
.json-number { color: #2563eb; }
.json-boolean { color: #d97706; }
.json-null { color: #9ca3af; font-style: italic; }
.json-punct { color: #64748b; }
:where(.dark) .json-key { color: #a78bfa; }
:where(.dark) .json-string { color: #34d399; }
:where(.dark) .json-number { color: #60a5fa; }
:where(.dark) .json-boolean { color: #fbbf24; }
:where(.dark) .json-null { color: #6b7280; }
:where(.dark) .json-punct { color: #94a3b8; }
</style>
