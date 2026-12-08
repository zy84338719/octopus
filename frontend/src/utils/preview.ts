const VAR_RE = /\{\{\s*\.(\w+)(?:\s*\|\s*(\w+))?\s*\}\}/g
const IF_RE = /\{\{\s*if\s+(.+?)\s*\}\}/g
const ELSE_RE = /\{\{\s*else\s*\}\}/g
const END_RE = /\{\{\s*end\s*\}\}/g

const SAMPLE_VALUES: Record<string, string> = {
  content: '这是消息内容的预览文本，支持多行显示。',
  title: '消息通知',
  level: 'P1',
  hostname: 'web-server-01',
  service_name: 'user-service',
  message: '服务响应超时，请检查网络配置。',
  time: new Date().toLocaleString('zh-CN'),
  count: '3',
  item_1: '事项一：系统巡检完成',
  item_2: '事项二：日志清理完成',
  item_3: '事项三：备份已归档',
}

function applyPipe(value: string, pipe: string): string {
  if (pipe === 'json') {
    return JSON.stringify(value).slice(1, -1)
  }
  return value
}

export function renderGoTemplate(tmpl: string, vars?: Record<string, string>): string {
  const data = { ...SAMPLE_VALUES, ...(vars || {}) }

  let result = tmpl

  // Handle {{ if .var }} ... {{ else }} ... {{ end }}
  result = processConditionals(result, data)

  // Handle remaining simple variables
  result = result.replace(VAR_RE, (_match, key: string, pipe: string) => {
    const val = data[key] ?? `[.${key}]`
    return pipe ? applyPipe(val, pipe) : val
  })

  return result
}

function processConditionals(tmpl: string, data: Record<string, string>): string {
  // Simple approach: process one level of if/else/end
  let result = ''
  let i = 0
  const len = tmpl.length

  while (i < len) {
    const ifMatch = matchAt(tmpl, i, IF_RE)
    if (ifMatch) {
      const condition = ifMatch.condition.trim()
      const bodyStart = ifMatch.endIndex
      const blockEnd = findEnd(tmpl, bodyStart)

      const body = tmpl.slice(bodyStart, blockEnd.startElse ?? blockEnd.startEnd)
      const elseBody = blockEnd.startElse != null
        ? tmpl.slice(blockEnd.startElse + '{{ else }}'.length, blockEnd.startEnd)
        : ''

      const conditionResult = evalCondition(condition, data)
      result += conditionResult ? body : elseBody
      i = blockEnd.startEnd + '{{ end }}'.length
      continue
    }

    result += tmpl[i]
    i++
  }

  return result
}

function matchAt(str: string, offset: number, re: RegExp): { condition: string; endIndex: number } | null {
  const rest = str.slice(offset)
  const m = rest.match(re)
  if (!m || m.index !== 0) return null
  return { condition: m[1], endIndex: offset + m[0].length }
}

interface BlockEnd { startElse: number | null; startEnd: number }

function findEnd(str: string, from: number): BlockEnd {
  let depth = 1
  let startElse: number | null = null
  let i = from
  while (i < str.length && depth > 0) {
    const rest = str.slice(i)
    if (/^\{\{\s*if\s/.test(rest)) {
      depth++
      i += (rest.match(/^\{\{\s*if\s.+?\}\}/)?.[0].length ?? 1)
      continue
    }
    if (/^\{\{\s*end\s*\}\}/.test(rest)) {
      depth--
      if (depth === 0) return { startElse, startEnd: i }
      i += '{{ end }}'.length
      continue
    }
    if (depth === 1 && /^\{\{\s*else\s*\}\}/.test(rest)) {
      startElse = i
      i += '{{ else }}'.length
      continue
    }
    i++
  }
  return { startElse: null, startEnd: str.length }
}

function evalCondition(cond: string, data: Record<string, string>): boolean {
  // .var == 'value' or .var
  const eqMatch = cond.match(/^\.(\w+)\s*==\s*['"](.+?)['"]$/)
  if (eqMatch) {
    return data[eqMatch[1]] === eqMatch[2]
  }
  const neqMatch = cond.match(/^\.(\w+)\s*!=\s*['"](.+?)['"]$/)
  if (neqMatch) {
    return data[neqMatch[1]] !== neqMatch[2]
  }
  const varMatch = cond.match(/^\.(\w+)$/)
  if (varMatch) {
    return !!data[varMatch[1]]
  }
  return false
}

export function renderPayloadPreview(
  payloadTemplate: string,
  content: string,
  msgType: string,
): string {
  let tmpl = payloadTemplate
  // Find the right msgType template key (try exact, then text)
  // The payload_template itself is the full template like: {"msgType":"text","msgData":{...}}
  const data: Record<string, string> = {
    content,
    title: '消息通知',
    level: 'P1',
    hostname: 'web-server-01',
    service_name: 'user-service',
    message: '这是一条预览消息',
    time: new Date().toLocaleString('zh-CN'),
  }

  return renderGoTemplate(tmpl, data)
}

export { SAMPLE_VALUES }
