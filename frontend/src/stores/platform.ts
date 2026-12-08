import { defineStore } from 'pinia'
import { ref } from 'vue'
import { platformList } from '../api/platform'

interface PlatformInfo {
  name: string
  msgTypeOptions: string[]
  payloadTemplates: Record<string, string>
}

export const usePlatformStore = defineStore('platform', () => {
  const platformMap = ref<Record<string, string>>({})
  const platformInfoMap = ref<Record<string, PlatformInfo>>({})
  let loaded = false

  async function loadPlatforms() {
    if (loaded) return
    try {
      const resp = await platformList()
      const arr = resp.list || []
      arr.forEach((p: { type: number; name: string; config_schema?: string; configSchema?: string; payload_templates?: string; payloadTemplates?: string }) => {
        const key = String(p.type)
        platformMap.value[key] = p.name
        const schemaStr = p.config_schema || p.configSchema || ''
        let msgTypeOptions: string[] = []
        if (schemaStr) {
          try {
            const schema = JSON.parse(schemaStr)
            const mtField = (schema.fields || []).find((f: { key: string }) => f.key === 'msg_type')
            if (mtField && mtField.options) {
              msgTypeOptions = mtField.options
            }
          } catch { /* ignore */ }
        }
        let payloadTemplates: Record<string, string> = {}
        const ptStr = p.payload_templates || p.payloadTemplates || ''
        if (ptStr) {
          try { payloadTemplates = JSON.parse(ptStr) } catch { /* ignore */ }
        }
        platformInfoMap.value[key] = { name: p.name, msgTypeOptions, payloadTemplates }
      })
      loaded = true
    } catch (e) {
      console.error('Failed to load platforms', e)
    }
  }

  function getPlatformName(type: string | number): string {
    const key = String(type)
    return platformMap.value[key] || `类型${type}`
  }

  function getMsgTypeOptions(platformType: string | number): string[] {
    const key = String(platformType)
    return platformInfoMap.value[key]?.msgTypeOptions || []
  }

  function getPayloadTemplates(platformType: string | number): Record<string, string> {
    const key = String(platformType)
    return platformInfoMap.value[key]?.payloadTemplates || {}
  }

  function invalidate() { loaded = false; platformMap.value = {}; platformInfoMap.value = {} }

  return { platformMap, platformInfoMap, loadPlatforms, getPlatformName, getMsgTypeOptions, getPayloadTemplates, invalidate }
})
