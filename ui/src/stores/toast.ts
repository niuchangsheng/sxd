import { ref } from 'vue'

export interface ToastItem {
  id: number
  tone: 'ok' | 'warn' | 'danger' | 'info'
  message: string
}

let nextToastId = 1
export const toasts = ref<ToastItem[]>([])

export function pushToast(
  message: string,
  tone: ToastItem['tone'] = 'info',
  durationMs = 3400,
) {
  const id = nextToastId++
  toasts.value.push({ id, tone, message })
  if (toasts.value.length > 4) {
    toasts.value.shift()
  }
  window.setTimeout(() => {
    dismissToast(id)
  }, durationMs)
}

export function dismissToast(id: number) {
  toasts.value = toasts.value.filter((t) => t.id !== id)
}
