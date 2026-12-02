<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { toast } from 'vue-sonner'

import { listDatasets } from '@/api/api'
import { del, get, http, patch, post } from '@/api/client'
import type { DatasetInfo, DatasetPermission } from '@/api/types'
import { Button, Card, Field, Input, PageHeader } from '@/components/ui'
import { getCurrentUser, type SessionUser } from '@/lib/auth'

const users = ref<SessionUser[]>([])
const datasets = ref<DatasetInfo[]>([])
const editingId = ref('')
const grants = ref<Record<string, DatasetPermission[]>>({})
const saving = ref(false)
const deletingId = ref('')
const columns: { key: DatasetPermission; label: string }[] = [
  { key: 'view', label: '查看' },
  { key: 'edit_comments', label: '编辑评论' },
  { key: 'manage_problems', label: '处理问题' },
  { key: 'append_import', label: '追加导入' },
  { key: 'run_analysis', label: '运行分析' },
  { key: 'manage_alerts', label: '管理告警' },
  { key: 'generate_reports', label: '生成报告' },
]
const loading = ref(false)
const username = ref('')
const displayName = ref('')
const password = ref('')
const role = ref<'member' | 'admin'>('member')
const isAdmin = getCurrentUser()?.role === 'admin'

const reload = async () => {
  try {
    users.value = (await get<{ users: SessionUser[] }>('/users')).users
    if (isAdmin) datasets.value = await listDatasets()
  } catch (error) {
    toast.error(error instanceof Error ? error.message : '加载成员失败')
  }
}
onMounted(reload)

const edit = async (user: SessionUser) => {
  if (editingId.value === user.id) {
    editingId.value = ''
    return
  }
  try {
    grants.value = (
      await get<{ grants: Record<string, DatasetPermission[]> }>(
        `/users/${user.id}/dataset-permissions`,
      )
    ).grants
    editingId.value = user.id
  } catch (error) {
    toast.error(error instanceof Error ? error.message : '读取权限失败')
  }
}
const checked = (id: string, permission: DatasetPermission) =>
  grants.value[id]?.includes(permission) ?? false
const change = (id: string, permission: DatasetPermission, enabled: boolean) => {
  const current = new Set(grants.value[id] ?? [])
  if (enabled) {
    current.add(permission)
    current.add('view')
  } else if (permission === 'view') current.clear()
  else current.delete(permission)
  grants.value = { ...grants.value, [id]: [...current] }
}
const save = async () => {
  saving.value = true
  try {
    await http.put(`/users/${editingId.value}/dataset-permissions`, {
      grants: Object.entries(grants.value)
        .filter(([, permissions]) => permissions.length)
        .map(([datasetId, permissions]) => ({ datasetId, permissions })),
    })
    editingId.value = ''
    toast.success('权限已保存并立即生效')
  } catch (error) {
    toast.error(error instanceof Error ? error.message : '保存权限失败')
  } finally {
    saving.value = false
  }
}

const create = async () => {
  loading.value = true
  try {
    await post('/users', {
      username: username.value.trim(),
      displayName: displayName.value.trim(),
      password: password.value,
      role: role.value,
    })
    username.value = ''
    displayName.value = ''
    password.value = ''
    await reload()
    toast.success('成员已创建')
  } catch (error) {
    toast.error(error instanceof Error ? error.message : '创建失败')
  } finally {
    loading.value = false
  }
}

const toggle = async (user: SessionUser) => {
  try {
    await patch(`/users/${user.id}`, { displayName: user.displayName, active: !user.active })
    await reload()
  } catch (error) {
    toast.error(error instanceof Error ? error.message : '更新失败')
  }
}

const removeUser = async (user: SessionUser) => {
  if (deletingId.value || user.id === getCurrentUser()?.id) return
  if (!window.confirm(`确认删除成员“${user.displayName}”（${user.username}）？删除后无法恢复，该成员将无法登录，评论和处理历史保留，负责的问题将取消指派。`)) return
  deletingId.value = user.id
  try {
    await del(`/users/${user.id}`)
    users.value = users.value.filter(row => row.id !== user.id)
    if (editingId.value === user.id) { editingId.value = ''; grants.value = {} }
    toast.success('成员已删除')
  } catch (error) {
    toast.error(error instanceof Error ? error.message : '删除成员失败')
  } finally {
    deletingId.value = ''
  }
}
</script>

<template>
  <div class="space-y-6">
    <PageHeader title="成员管理" description="管理员按评论集分配处理权限；更改保存后立即生效。" />
    <Card v-if="!isAdmin" class="p-6 text-sm text-ink-400">仅管理员可以管理成员。</Card>
    <template v-else>
      <Card class="p-5">
        <h2 class="mb-4 text-base font-semibold text-ink-100">添加成员</h2>
        <form class="grid gap-4 md:grid-cols-4" @submit.prevent="create">
          <Field label="登录名"
            ><Input v-model="username" required placeholder="英文、数字、下划线"
          /></Field>
          <Field label="显示名称"
            ><Input v-model="displayName" required placeholder="成员姓名"
          /></Field>
          <Field label="初始密码"
            ><Input
              v-model="password"
              required
              type="password"
              autocomplete="new-password"
              placeholder="至少 12 字节"
          /></Field>
          <Field label="角色"
            ><select
              v-model="role"
              class="w-full rounded-lg border border-ink-700 bg-ink-900 px-3 py-2 text-sm text-ink-100"
            >
              <option value="member">处理人员</option>
              <option value="admin">管理员</option>
            </select></Field
          >
          <Button variant="primary" class="md:col-span-4 md:w-fit" :disabled="loading">{{
            loading ? '创建中…' : '创建账号'
          }}</Button>
        </form>
      </Card>
      <Card class="overflow-hidden">
        <div class="border-b border-ink-800 px-5 py-4 text-base font-semibold text-ink-100">
          成员列表
        </div>
        <div
          v-for="user in users"
          :key="user.id"
          class="border-b border-ink-800/70 px-5 py-4 last:border-0"
        >
          <div class="flex flex-wrap items-center justify-between gap-4">
            <div>
              <div class="text-sm font-medium text-ink-100">
                {{ user.displayName }} <span class="text-ink-500">({{ user.username }})</span>
              </div>
              <div class="mt-1 text-xs text-ink-400">
                {{ user.role === 'admin' ? '管理员 · 全部权限' : '处理人员' }} ·
                {{ user.active ? '启用' : '已停用' }}
              </div>
            </div>
            <div class="flex flex-wrap gap-2">
              <Button v-if="user.role === 'member'" variant="outline" :disabled="!!deletingId" @click="edit(user)">{{
                editingId === user.id ? '收起权限' : '配置权限'
              }}</Button
              ><Button
                variant="outline"
                :disabled="user.id === getCurrentUser()?.id || !!deletingId"
                @click="toggle(user)"
                >{{ user.active ? '停用' : '启用' }}</Button
              >
              <Button
                variant="danger"
                :disabled="user.id === getCurrentUser()?.id || !!deletingId"
                @click="removeUser(user)"
              >{{ deletingId === user.id ? '删除中…' : '删除成员' }}</Button>
            </div>
          </div>
          <div
            v-if="editingId === user.id"
            class="mt-5 overflow-x-auto rounded-lg border border-ink-800"
          >
            <table class="min-w-[760px] w-full text-left text-xs">
              <thead>
                <tr class="bg-ink-900 text-ink-300">
                  <th class="p-3">评论集</th>
                  <th v-for="column in columns" :key="column.key" class="p-3 whitespace-nowrap">
                    {{ column.label }}
                  </th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="dataset in datasets" :key="dataset.id" class="border-t border-ink-800">
                  <td class="p-3 font-medium">{{ dataset.name }}</td>
                  <td v-for="column in columns" :key="column.key" class="p-3">
                    <input
                      type="checkbox"
                      :checked="checked(dataset.id, column.key)"
                      :aria-label="`${dataset.name} ${column.label}`"
                      @change="
                        change(dataset.id, column.key, ($event.target as HTMLInputElement).checked)
                      "
                    />
                  </td>
                </tr>
              </tbody>
            </table>
            <div v-if="!datasets.length" class="p-4 text-ink-400">暂无评论集</div>
            <div class="border-t border-ink-800 p-3">
              <Button variant="primary" :disabled="saving || !!deletingId" @click="save">{{
                saving ? '保存中…' : '保存权限'
              }}</Button>
            </div>
          </div>
        </div>
      </Card>
    </template>
  </div>
</template>
