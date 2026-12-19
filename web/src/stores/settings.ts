import { defineStore } from 'pinia'

import { getCurrentUser } from '@/lib/auth'

/**
 * 📘 stores/settings.ts —— 取代旧 store/settings.ts（zustand + persist）
 *
 * 保存 AI 服务配置（baseUrl / apiKey / model / temperature）：
 * - Pinia 的 state + action 直接对应 zustand 的 state + setter，无额外样板代码；
 * - persist 把 state 写入 localStorage（key: insight-ai-settings），刷新页面不丢；
 * - 分析任务期间后端加密暂存 apiKey，任务结束后删除；流式报告仅在请求期间使用。
 */
export interface AiConfig {
  baseUrl: string
  apiKey: string
  model: string
  temperature: number
}

/** 默认值（与旧 store 逐字一致） */
export const DEFAULT_AI_CONFIG: AiConfig = {
  baseUrl: 'https://api.openai.com/v1',
  apiKey: '',
  model: 'gpt-4o-mini',
  temperature: 0.2,
}

export const useSettingsStore = defineStore('settings', {
  state: () => ({ ...DEFAULT_AI_CONFIG, embeddingModel: '' }),
  actions: {
    switchAccount(id: string | null) {
      const key = id ? `insight-ai-settings:${id}` : ''
      let saved: Partial<AiConfig & { embeddingModel: string }> = {}
      if (key) {
        try {
          saved = JSON.parse(localStorage.getItem(key) ?? '{}')
        } catch {
          /* invalid saved configuration */
        }
      }
      this.$patch({ ...DEFAULT_AI_CONFIG, embeddingModel: '', ...saved })
    },
    /** 局部更新（对应旧的 zustand update(partial)） */
    update(partial: Partial<AiConfig & { embeddingModel: string }>) {
      Object.assign(this, partial)
      const id = getCurrentUser()?.id
      if (id) localStorage.setItem(`insight-ai-settings:${id}`, JSON.stringify(this.$state))
    },
  },
})
