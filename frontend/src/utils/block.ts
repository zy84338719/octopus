export type BlockType = 'heading' | 'text' | 'divider' | 'conditional' | 'list'

export interface MessageBlock {
  id: string
  type: BlockType
  content: string
  level?: number
  condition?: string
  trueContent?: string
  falseContent?: string
  items?: string[]
}

let _id = 0
export function genId(): string { return 'b' + (++_id) + '_' + Math.random().toString(36).slice(2, 6) }

export function createBlock(type: BlockType, defaults?: Partial<MessageBlock>): MessageBlock {
  return { id: genId(), type, content: '', level: 2, items: [], condition: '', trueContent: '', falseContent: '', ...defaults }
}

export function blocksToTemplate(blocks: MessageBlock[]): string {
  return blocks.map(b => {
    switch (b.type) {
      case 'heading':
        return `${'#'.repeat(b.level || 2)} ${b.content}`
      case 'text':
        return b.content
      case 'divider':
        return '---'
      case 'conditional': {
        const lines: string[] = []
        lines.push(`{{ if ${b.condition || ".level"}}`)
        if (b.trueContent) lines.push(b.trueContent)
        if (b.falseContent) { lines.push('{{ else }}'); lines.push(b.falseContent) }
        lines.push('{{ end }}')
        return lines.join('\n')
      }
      case 'list':
        return (b.items || []).map(item => `- ${item}`).join('\n')
      default:
        return b.content
    }
  }).join('\n\n')
}

const HEADING_RE = /^(#{1,6})\s+(.+)$/
const DIVIDER_RE = /^---+$/
const COND_IF_RE = /^\{\{\s*if\s+(.+?)\s*\}\}$/
const COND_IF_INLINE_RE = /^\{\{\s*if\s+(.+?)\s*\}\}(.+)$/
const COND_ELSE_RE = /^\{\{\s*else\s*\}\}$/
const COND_ELSE_INLINE_RE = /^\{\{\s*else\s*\}\}(.+)$/
const COND_END_RE = /^\{\{\s*end\s*\}\}$/
const LIST_ITEM_RE = /^[-*]\s+(.+)$/

export function templateToBlocks(template: string): MessageBlock[] {
  if (!template || !template.trim()) return []
  const lines = template.split('\n')
  const blocks: MessageBlock[] = []
  let i = 0
  while (i < lines.length) {
    const line = lines[i].trim()
    if (!line) { i++; continue }
    const headingMatch = line.match(HEADING_RE)
    if (headingMatch) {
      blocks.push(createBlock('heading', { level: headingMatch[1].length, content: headingMatch[2] }))
      i++; continue
    }
    if (DIVIDER_RE.test(line)) {
      blocks.push(createBlock('divider'))
      i++; continue
    }
    const condIfMatch = line.match(COND_IF_RE)
    const condIfInlineMatch = !condIfMatch ? line.match(COND_IF_INLINE_RE) : null
    if (condIfMatch || condIfInlineMatch) {
      const condition = condIfMatch ? condIfMatch[1] : condIfInlineMatch![1]
      const block = createBlock('conditional', { condition, trueContent: condIfInlineMatch ? condIfInlineMatch[2] : '' })
      i++
      while (i < lines.length) {
        const inner = lines[i].trim()
        if (COND_END_RE.test(inner)) { i++; break }
        const elseInline = inner.match(COND_ELSE_INLINE_RE)
        if (elseInline) { block.falseContent = (block.falseContent || '') + (block.falseContent ? '\n' : '') + (elseInline[1] || ''); i++; continue }
        if (COND_ELSE_RE.test(inner)) { block.falseContent = block.falseContent || ''; i++; continue }
        if (block.falseContent !== undefined && block.falseContent !== '') {
          block.falseContent += '\n' + inner
        } else if (block.falseContent === '') {
          block.falseContent += inner
        } else {
          block.trueContent += (block.trueContent ? '\n' : '') + inner
        }
        i++
      }
      blocks.push(block)
      continue
    }
    const listItems: string[] = []
    while (i < lines.length && LIST_ITEM_RE.test(lines[i].trim())) {
      listItems.push(lines[i].trim().replace(/^[-*]\s+/, ''))
      i++
    }
    if (listItems.length > 0) {
      blocks.push(createBlock('list', { items: listItems }))
      continue
    }
    const textLines: string[] = []
    while (i < lines.length && lines[i].trim() && !HEADING_RE.test(lines[i].trim()) && !DIVIDER_RE.test(lines[i].trim()) && !COND_IF_RE.test(lines[i].trim())) {
      textLines.push(lines[i])
      i++
    }
    if (textLines.length > 0) {
      blocks.push(createBlock('text', { content: textLines.join('\n') }))
    }
  }
  return blocks
}

export const DEFAULT_VARIABLES = ['service_name', 'level', 'message', 'title', 'content', 'time', 'hostname', 'env', 'status']

export function extractVariables(text: string): string[] {
  const re = /\{\{\s*\.(\w+)\s*\}\}/g
  const vars = new Set<string>()
  let m: RegExpExecArray | null
  while ((m = re.exec(text)) !== null) vars.add(m[1])
  return Array.from(vars)
}
