<script setup lang="ts">
import { onBeforeUnmount, onMounted, useTemplateRef } from 'vue'

import { Button } from '@/components/ui'

defineProps<{ title: string; message: string; confirmLabel: string; danger?: boolean; onConfirm: () => void; onCancel: () => void }>()
const dialog = useTemplateRef<HTMLDialogElement>('dialog')
const opener = document.activeElement instanceof HTMLElement ? document.activeElement : null
let previousOverflow = ''
onMounted(() => {
  previousOverflow = document.body.style.overflow
  document.body.style.overflow = 'hidden'
  dialog.value?.showModal()
})
onBeforeUnmount(() => {
  dialog.value?.close()
  document.body.style.overflow = previousOverflow
  if (opener?.isConnected) opener.focus()
})
function trapFocus(event: KeyboardEvent) {
  const buttons = Array.from(dialog.value?.querySelectorAll<HTMLButtonElement>('button') ?? [])
  const index = buttons.findIndex(button => button === document.activeElement)
  if (index < 0 || (event.shiftKey && index === 0) || (!event.shiftKey && index === buttons.length - 1)) {
    event.preventDefault()
    buttons[event.shiftKey ? buttons.length - 1 : 0]?.focus()
  }
}
</script>

<template>
  <Teleport to="body">
    <dialog ref="dialog" aria-labelledby="confirmation-title" aria-describedby="confirmation-message" class="m-auto max-h-[85dvh] w-[90vw] max-w-lg overflow-y-auto rounded-xl border border-ink-700 bg-ink-900 p-6 text-ink-100 backdrop:bg-black/60" @cancel.prevent="onCancel" @keydown.tab="trapFocus">
      <h2 id="confirmation-title" class="text-lg font-semibold">{{ title }}</h2>
      <p id="confirmation-message" class="mt-4 whitespace-pre-line text-sm leading-6 text-ink-300">{{ message }}</p>
      <div class="mt-6 flex justify-end gap-3">
        <Button autofocus @click="onCancel">取消</Button>
        <Button :variant="danger ? 'danger' : 'primary'" @click="onConfirm">{{ confirmLabel }}</Button>
      </div>
    </dialog>
  </Teleport>
</template>
