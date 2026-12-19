<script setup lang="ts">
import { useQueryClient } from '@tanstack/vue-query'
import { ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'

import { queryKeys } from '@/api/queryKeys'
import { deleteWiki, type WikiPage } from '@/api/wiki'
import ConfirmationDialog from '@/components/ConfirmationDialog.vue'
import { Button } from '@/components/ui'
import { getCurrentUser } from '@/lib/auth'
import { errMsg } from '@/lib/errors'

const props = defineProps<{ page: WikiPage }>()
const isAdmin = getCurrentUser()?.role === 'admin'
const router = useRouter()
const route = useRoute()
const client = useQueryClient()
const confirming = ref(false)
const deleting = ref(false)
const error = ref('')

async function removePage() {
  if (!isAdmin || deleting.value) return
  const { id, slug, status, problem_card_id: cardId } = props.page
  const path = route.fullPath
  confirming.value = false
  deleting.value = true
  error.value = ''
  try {
    await deleteWiki(id)
    await client.invalidateQueries({ queryKey: queryKeys.wikiListAll() })
    if (route.fullPath === path) await router.push({ name: 'wiki', query: { status } })
    client.removeQueries({ queryKey: queryKeys.wikiReview(id), exact: true })
    client.removeQueries({ queryKey: queryKeys.wikiDetail(slug), exact: true })
    client.removeQueries({ queryKey: queryKeys.wikiSuggestions(id), exact: true })
    await client.invalidateQueries({ queryKey: queryKeys.wikiCard(cardId) })
  } catch (cause) {
    error.value = errMsg(cause)
  } finally {
    deleting.value = false
  }
}
</script>

<template>
  <template v-if="isAdmin">
    <Button size="sm" variant="danger" :disabled="deleting" @click="confirming = true">
      删除 Wiki
    </Button>
    <p v-if="error" role="alert" class="text-sm text-red-400">{{ error }}</p>
    <ConfirmationDialog
      v-if="confirming"
      title="删除 Wiki"
      message="此操作会永久删除该知识页、关联和时间线。来源问题卡片会保留。"
      confirm-label="确认删除"
      danger
      :on-confirm="removePage"
      :on-cancel="() => { confirming = false }"
    />
  </template>
</template>
