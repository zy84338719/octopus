<template>
  <div class="space-y-3">
    <p class="text-xs text-gray-400 dark:text-gray-500">
      按声明顺序取<b>第一条命中</b>的规则执行；全部不命中时回退上方配置的默认扇出（目标通道 + 级别过滤）。
      不配置即保持默认行为。
    </p>

    <!-- 规则卡片 -->
    <div v-for="(rule, ri) in rules" :key="ri"
      class="border border-gray-200 dark:border-gray-600 rounded-lg p-3 space-y-3 bg-gray-50/50 dark:bg-gray-700/30">
      <div class="flex items-center gap-2">
        <span class="text-xs font-semibold text-gray-500 dark:text-gray-400">规则 {{ ri + 1 }}</span>
        <input :value="rule.name" @input="setRuleField(ri, 'name', ($event.target as HTMLInputElement).value)"
          placeholder="规则名称（可选）" class="input-base flex-1 h-8 text-sm" />
        <button @click="moveRule(ri, -1)" :disabled="ri === 0"
          class="text-xs px-2 py-1 rounded bg-gray-100 dark:bg-gray-700 text-gray-500 disabled:opacity-30 hover:bg-gray-200">↑</button>
        <button @click="moveRule(ri, 1)" :disabled="ri === rules.length - 1"
          class="text-xs px-2 py-1 rounded bg-gray-100 dark:bg-gray-700 text-gray-500 disabled:opacity-30 hover:bg-gray-200">↓</button>
        <button @click="removeRule(ri)"
          class="text-xs px-2 py-1 rounded bg-red-50 text-red-500 hover:bg-red-100 dark:bg-red-900/30 dark:text-red-400">删除</button>
      </div>

      <!-- 匹配条件 -->
      <div class="space-y-2">
        <div class="text-xs font-medium text-gray-600 dark:text-gray-300">匹配条件（留空 = 全部命中）</div>
        <div class="grid grid-cols-2 gap-2">
          <select :value="rule.match?.source || ''"
            @change="setMatchField(ri, 'source', ($event.target as HTMLSelectElement).value)" class="input-base h-8 text-sm">
            <option value="">任意来源</option>
            <option v-for="s in ['prometheus', 'grafana', 'zeus', 'agent']" :key="s" :value="s">{{ s }}</option>
          </select>
          <select :value="rule.match?.status || ''"
            @change="setMatchField(ri, 'status', ($event.target as HTMLSelectElement).value)" class="input-base h-8 text-sm">
            <option value="">firing + resolved</option>
            <option value="firing">仅 firing</option>
            <option value="resolved">仅 resolved</option>
          </select>
        </div>
        <div class="flex flex-wrap gap-1.5 items-center">
          <span class="text-xs text-gray-400">级别:</span>
          <label v-for="sev in ['critical', 'warning', 'info']" :key="sev"
            class="flex items-center gap-1 px-2 py-0.5 rounded-full border text-xs cursor-pointer"
            :class="matchSeverities(ri).includes(sev)
              ? 'border-blue-500 bg-blue-50 text-blue-700 dark:bg-blue-900/30 dark:text-blue-300'
              : 'border-gray-200 text-gray-500 hover:border-gray-300 dark:border-gray-600'">
            <input type="checkbox" class="hidden" :checked="matchSeverities(ri).includes(sev)"
              @change="toggleMatchSeverity(ri, sev)" />
            {{ sev }}
          </label>
        </div>
        <div class="grid grid-cols-2 gap-2">
          <input :value="rule.match?.agent || ''" @input="setMatchField(ri, 'agent', ($event.target as HTMLInputElement).value)"
            placeholder="agent 标识（如 zcode，可选）" class="input-base h-8 text-sm" />
          <input :value="rule.match?.event || ''" @input="setMatchField(ri, 'event', ($event.target as HTMLInputElement).value)"
            placeholder="事件（如 permission_request，可选）" class="input-base h-8 text-sm" />
        </div>
        <!-- 标签匹配 -->
        <div class="space-y-1">
          <div v-for="(kv, ki) in matchLabelRows(ri)" :key="ki" class="flex gap-2 items-center">
            <input :value="kv.key" @change="setMatchLabel(ri, ki, 'key', ($event.target as HTMLInputElement).value)"
              placeholder="标签名（如 env）" class="input-base h-8 text-sm flex-1" />
            <input :value="kv.value" @change="setMatchLabel(ri, ki, 'value', ($event.target as HTMLInputElement).value)"
              placeholder="标签值（精确相等）" class="input-base h-8 text-sm flex-1" />
            <button @click="removeMatchLabel(ri, ki)"
              class="text-xs px-2 py-1 rounded bg-gray-100 dark:bg-gray-700 text-gray-400 hover:bg-gray-200">×</button>
          </div>
          <button @click="addMatchLabel(ri)"
            class="text-xs px-2 py-1 rounded bg-gray-100 dark:bg-gray-700 text-gray-500 hover:bg-gray-200">+ 标签条件</button>
        </div>
        <input :value="rule.match?.expr || ''" @input="setMatchField(ri, 'expr', ($event.target as HTMLInputElement).value)"
          placeholder='条件表达式，如 severity == "critical" && env == "prod"（可选）' class="input-base h-8 text-sm font-mono" />
      </div>

      <!-- 动作 -->
      <div class="space-y-2">
        <div class="text-xs font-medium text-gray-600 dark:text-gray-300">
          动作（按顺序执行，命中即投递；至少配置一个目标通道或订阅人）
        </div>
        <div v-for="(act, ai) in ruleActions(ri)" :key="ai"
          class="border border-gray-200 dark:border-gray-600 rounded p-2 space-y-2 bg-white dark:bg-gray-800">
          <div class="flex items-center justify-between">
            <span class="text-xs text-gray-400">动作 {{ ai + 1 }}</span>
            <button @click="removeAction(ri, ai)"
              class="text-xs px-2 py-0.5 rounded bg-red-50 text-red-500 hover:bg-red-100 dark:bg-red-900/30 dark:text-red-400">移除</button>
          </div>
          <div class="border border-gray-200 dark:border-gray-600 rounded p-1.5 max-h-32 overflow-y-auto">
            <label v-for="ch in channelOptions" :key="ch.id"
              class="flex items-center gap-2 px-1.5 py-0.5 rounded hover:bg-gray-50 dark:hover:bg-gray-700 cursor-pointer text-xs text-gray-700 dark:text-gray-300">
              <input type="checkbox" :checked="actionChannels(ri, ai).includes(ch.id)"
                @change="toggleActionChannel(ri, ai, ch.id)" />
              {{ ch.name }}
              <span class="text-gray-400">{{ ch.type }}</span>
            </label>
            <div v-if="channelOptions.length === 0" class="text-xs text-gray-400 px-1.5 py-1">暂无可用投递通道</div>
          </div>
          <div class="grid grid-cols-2 gap-2">
            <select :value="ruleActions(ri)[ai]?.template_id || ''"
              @change="setActionField(ri, ai, 'template_id', ($event.target as HTMLSelectElement).value ? Number(($event.target as HTMLSelectElement).value) : 0)"
              class="input-base h-8 text-sm">
              <option value="">默认模板</option>
              <option v-for="t in templateOptions" :key="t.id" :value="t.id">{{ t.name }}</option>
            </select>
            <input :value="(ruleActions(ri)[ai]?.subscribers || []).join(',')"
              @change="setActionSubscribers(ri, ai, ($event.target as HTMLInputElement).value)"
              placeholder="订阅人（逗号分隔 userId，可选）" class="input-base h-8 text-sm" />
          </div>
          <input :value="ruleActions(ri)[ai]?.if || ''"
            @change="setActionField(ri, ai, 'if', ($event.target as HTMLInputElement).value)"
            placeholder='动作条件表达式，如 severity == "critical"（可选）' class="input-base h-8 text-sm font-mono" />
        </div>
        <button @click="addAction(ri)"
          class="text-xs px-2 py-1 rounded bg-blue-50 text-blue-600 hover:bg-blue-100 dark:bg-blue-900/30 dark:text-blue-400">+ 添加动作</button>
      </div>

      <!-- 去重 + 升级 -->
      <div class="grid grid-cols-1 md:grid-cols-2 gap-3">
        <div class="space-y-1">
          <div class="text-xs font-medium text-gray-600 dark:text-gray-300">去重窗口（可选）</div>
          <div class="grid grid-cols-2 gap-2">
            <input :value="(rule.dedup?.group_by || []).join(',')"
              @change="setDedupGroupBy(ri, ($event.target as HTMLInputElement).value)" placeholder="指纹变量，如 alertname,instance"
              class="input-base h-8 text-sm" />
            <input type="number" min="0" :value="rule.dedup?.window_seconds || ''"
              @change="setDedupWindow(ri, Number(($event.target as HTMLInputElement).value || 0))"
              placeholder="窗口秒数" class="input-base h-8 text-sm" />
          </div>
        </div>
        <div class="space-y-1">
          <div class="text-xs font-medium text-gray-600 dark:text-gray-300">升级重发（可选：未恢复时向升级通道重发）</div>
          <div class="grid grid-cols-2 gap-2">
            <input type="number" min="0" :value="rule.escalate?.after_minutes || ''"
              @change="setEscalateField(ri, 'after_minutes', Number(($event.target as HTMLInputElement).value || 0))"
              placeholder="N 分钟未恢复" class="input-base h-8 text-sm" />
            <input type="number" min="0" :value="rule.escalate?.max_repeats || ''"
              @change="setEscalateField(ri, 'max_repeats', Number(($event.target as HTMLInputElement).value || 0))"
              placeholder="最多重发次数（默认 3）" class="input-base h-8 text-sm" />
          </div>
          <div class="border border-gray-200 dark:border-gray-600 rounded p-1.5 max-h-28 overflow-y-auto">
            <label v-for="ch in channelOptions" :key="ch.id"
              class="flex items-center gap-2 px-1.5 py-0.5 rounded hover:bg-gray-50 dark:hover:bg-gray-700 cursor-pointer text-xs text-gray-700 dark:text-gray-300">
              <input type="checkbox" :checked="escalateChannels(ri).includes(ch.id)"
                @change="toggleEscalateChannel(ri, ch.id)" />
              {{ ch.name }}
            </label>
          </div>
        </div>
      </div>
    </div>

    <button @click="addRule"
      class="text-sm px-3 py-1.5 rounded-lg bg-blue-50 text-blue-600 hover:bg-blue-100 dark:bg-blue-900/30 dark:text-blue-400">
      + 添加路由规则
    </button>
  </div>
</template>

<script setup lang="ts">
// 路由规则编辑器：绑定通道 config JSON 的 routing_rules 字段（P1）。
// 与 ChannelConfigForm 同模式：整体解析 config，仅改 routing_rules 键后整体回写，
// 未在 UI 暴露的字段（enrich/silence 等）原样保留。
import { ref, computed, watch, onMounted } from 'vue'
import { channelList, isIngestType, type Channel } from '../api/channel'
import { templateList, type MsgTemplate } from '../api/template'

interface RuleMatch {
  source?: string
  severity?: string[]
  status?: string
  labels?: Record<string, string>
  agent?: string
  event?: string
  priority?: string
  expr?: string
}
interface RuleAction {
  if?: string
  channels?: number[]
  subscribers?: string[]
  template_id?: number
}
interface RoutingRule {
  name?: string
  match?: RuleMatch
  actions: RuleAction[]
  dedup?: { group_by?: string[]; window_seconds?: number }
  silence?: unknown[]
  enrich?: Record<string, Record<string, string>>
  escalate?: { after_minutes: number; channels: number[]; max_repeats?: number }
}

const props = defineProps<{ modelValue?: string }>()
const emit = defineEmits<{ 'update:modelValue': [value: string] }>()

const configObj = ref<Record<string, unknown>>({})
const channelOptions = ref<Channel[]>([])
const templateOptions = ref<MsgTemplate[]>([])

watch(() => props.modelValue, (val) => {
  if (val === undefined) return
  try { configObj.value = JSON.parse(val) } catch { /* ignore */ }
}, { immediate: true })

const rules = computed<RoutingRule[]>(() => {
  const v = configObj.value.routing_rules
  return Array.isArray(v) ? (v as RoutingRule[]) : []
})

function emitConfig() {
  emit('update:modelValue', JSON.stringify(configObj.value))
}

function commit(rs: RoutingRule[]) {
  if (rs.length === 0) delete configObj.value.routing_rules
  else configObj.value.routing_rules = rs
  emitConfig()
}

// ---- 规则级 ----
function setRuleField(ri: number, key: 'name', value: string) {
  const rs = [...rules.value]
  rs[ri] = { ...rs[ri], [key]: value || undefined }
  commit(rs)
}
function addRule() {
  commit([...rules.value, { name: '', match: {}, actions: [{ channels: [] }] }])
}
function removeRule(ri: number) {
  commit(rules.value.filter((_, i) => i !== ri))
}
function moveRule(ri: number, delta: number) {
  const rs = [...rules.value]
  const j = ri + delta
  if (j < 0 || j >= rs.length) return
  ;[rs[ri], rs[j]] = [rs[j], rs[ri]]
  commit(rs)
}

// ---- match ----
function setMatchField(ri: number, key: keyof RuleMatch, value: string) {
  const rs = [...rules.value]
  const match = { ...(rs[ri].match || {}), [key]: value || undefined }
  rs[ri] = { ...rs[ri], match }
  commit(rs)
}
function matchSeverities(ri: number): string[] {
  return rules.value[ri].match?.severity || []
}
function toggleMatchSeverity(ri: number, sev: string) {
  const cur = matchSeverities(ri)
  const next = cur.includes(sev) ? cur.filter(s => s !== sev) : [...cur, sev]
  const rs = [...rules.value]
  rs[ri] = { ...rs[ri], match: { ...(rs[ri].match || {}), severity: next.length ? next : undefined } }
  commit(rs)
}
function matchLabelRows(ri: number): { key: string; value: string }[] {
  const labels = rules.value[ri].match?.labels || {}
  return Object.entries(labels).map(([key, value]) => ({ key, value }))
}
function setMatchLabel(ri: number, ki: number, part: 'key' | 'value', value: string) {
  const rows = matchLabelRows(ri)
  rows[ki] = { ...rows[ki], [part]: value }
  const labels: Record<string, string> = {}
  for (const r of rows) if (r.key) labels[r.key] = r.value
  const rs = [...rules.value]
  rs[ri] = { ...rs[ri], match: { ...(rs[ri].match || {}), labels: Object.keys(labels).length ? labels : undefined } }
  commit(rs)
}
function addMatchLabel(ri: number) {
  const labels = { ...(rules.value[ri].match?.labels || {}), '': '' }
  const rs = [...rules.value]
  rs[ri] = { ...rs[ri], match: { ...(rs[ri].match || {}), labels } }
  commit(rs)
}
function removeMatchLabel(ri: number, ki: number) {
  const rows = matchLabelRows(ri).filter((_, i) => i !== ki)
  const labels: Record<string, string> = {}
  for (const r of rows) if (r.key) labels[r.key] = r.value
  const rs = [...rules.value]
  rs[ri] = { ...rs[ri], match: { ...(rs[ri].match || {}), labels: Object.keys(labels).length ? labels : undefined } }
  commit(rs)
}

// ---- actions ----
function ruleActions(ri: number): RuleAction[] {
  return rules.value[ri].actions || []
}
function setActions(ri: number, actions: RuleAction[]) {
  const rs = [...rules.value]
  rs[ri] = { ...rs[ri], actions }
  commit(rs)
}
function addAction(ri: number) {
  setActions(ri, [...ruleActions(ri), { channels: [] }])
}
function removeAction(ri: number, ai: number) {
  setActions(ri, ruleActions(ri).filter((_, i) => i !== ai))
}
function setActionField(ri: number, ai: number, key: 'if' | 'template_id', value: string | number) {
  const actions = [...ruleActions(ri)]
  actions[ai] = { ...actions[ai], [key]: value === '' || value === 0 ? undefined : value }
  setActions(ri, actions)
}
function actionChannels(ri: number, ai: number): number[] {
  return ruleActions(ri)[ai]?.channels || []
}
function toggleActionChannel(ri: number, ai: number, id: number) {
  const cur = actionChannels(ri, ai)
  const next = cur.includes(id) ? cur.filter(c => c !== id) : [...cur, id]
  const actions = [...ruleActions(ri)]
  actions[ai] = { ...actions[ai], channels: next.length ? next : undefined }
  setActions(ri, actions)
}
function setActionSubscribers(ri: number, ai: number, csv: string) {
  const subs = csv.split(',').map(s => s.trim()).filter(Boolean)
  const actions = [...ruleActions(ri)]
  actions[ai] = { ...actions[ai], subscribers: subs.length ? subs : undefined }
  setActions(ri, actions)
}

// ---- dedup ----
function setDedupGroupBy(ri: number, csv: string) {
  const groupBy = csv.split(',').map(s => s.trim()).filter(Boolean)
  const dedup = groupBy.length || (rules.value[ri].dedup?.window_seconds || 0) > 0
    ? { ...(rules.value[ri].dedup || {}), group_by: groupBy.length ? groupBy : undefined }
    : undefined
  const rs = [...rules.value]
  rs[ri] = { ...rs[ri], dedup }
  commit(rs)
}
function setDedupWindow(ri: number, seconds: number) {
  const groupBy = rules.value[ri].dedup?.group_by
  const dedup = seconds > 0 || (groupBy && groupBy.length)
    ? { group_by: groupBy, window_seconds: seconds }
    : undefined
  const rs = [...rules.value]
  rs[ri] = { ...rs[ri], dedup }
  commit(rs)
}

// ---- escalate ----
function setEscalateField(ri: number, key: 'after_minutes' | 'max_repeats', value: number) {
  const esc = { ...(rules.value[ri].escalate || { after_minutes: 0, channels: [] }), [key]: value }
  const meaningful = esc.after_minutes > 0 && (esc.channels || []).length > 0
  const rs = [...rules.value]
  rs[ri] = { ...rs[ri], escalate: meaningful ? esc : undefined }
  commit(rs)
}
function escalateChannels(ri: number): number[] {
  return rules.value[ri].escalate?.channels || []
}
function toggleEscalateChannel(ri: number, id: number) {
  const cur = escalateChannels(ri)
  const next = cur.includes(id) ? cur.filter(c => c !== id) : [...cur, id]
  const esc = { ...(rules.value[ri].escalate || { after_minutes: 0, max_repeats: 0 }), channels: next }
  const meaningful = esc.after_minutes > 0 && next.length > 0
  const rs = [...rules.value]
  rs[ri] = { ...rs[ri], escalate: meaningful ? esc : undefined }
  commit(rs)
}

onMounted(async () => {
  try {
    const [chResp, tplResp] = await Promise.all([
      channelList({ pageSize: 200 }),
      templateList(),
    ])
    channelOptions.value = (chResp.list || []).filter(c => !isIngestType(c.type))
    templateOptions.value = tplResp.list || []
  } catch { /* ignore */ }
})
</script>
