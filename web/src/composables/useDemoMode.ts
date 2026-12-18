import { ref, watch } from 'vue'

import { readStorage, writeStorage } from '@/lib/storage'

const storageKey = 'insight-demo-mode'
const enabled = ref(readStorage(storageKey) === 'true')

watch(enabled, (value) => writeStorage(storageKey, String(value)), { flush: 'sync' })

export function useDemoMode() {
  return enabled
}
