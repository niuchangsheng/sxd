<script setup lang="ts">
import { computed, nextTick, onMounted, ref, watch } from 'vue'
import Icon from '@/components/Icon.vue'
import {
  activeNode,
  activeNodeId,
  liveLogs,
  loadInitialLogs,
  logsPaused,
} from '@/stores/nodes'
import { pushToast } from '@/stores/toast'

const props = defineProps<{
  initialRoleId?: string
}>()

const roleFilter = ref(props.initialRoleId || '')
const levelFilter = ref<'ALL' | 'INFO' | 'WARN' | 'ERROR'>('ALL')
const keyword = ref('')
const autoScroll = ref(true)
const visibleLimit = ref(300)
const logContainer = ref<HTMLElement | null>(null)
let scrollScheduled = false

const quickKeywords = ['元宝', '商店', '药园', '宗师', '断线', '重连', 'Cookie']

watch(
  () => props.initialRoleId,
  (val) => {
    if (val !== undefined) {
      roleFilter.value = val
    }
  },
)

onMounted(() => {
  if (liveLogs.value.length === 0) {
    void loadInitialLogs(activeNodeId.value)
  }
})

const levelOrder: Record<string, number> = {
  DEBUG: 0,
  INFO: 1,
  WARN: 2,
  ERROR: 3,
}

const filteredLogs = computed(() => {
  const minOrd = levelFilter.value === 'ALL' ? -1 : levelOrder[levelFilter.value] ?? 0
  const kw = keyword.value.trim().toLowerCase()
  const role = roleFilter.value

  return liveLogs.value.filter((entry) => {
    if (role && entry.role_id !== role) return false
    const ord = levelOrder[entry.level?.toUpperCase() || 'INFO'] ?? 1
    if (ord < minOrd) return false
    if (kw) {
      const attrsStr = entry.attrs ? Object.entries(entry.attrs).map(([k, v]) => `${k}=${v}`).join(' ') : ''
      const hay = `${entry.time} ${entry.level} ${entry.role_id || ''} ${entry.message} ${attrsStr}`.toLowerCase()
      if (!hay.includes(kw)) return false
    }
    return true
  })
})

const visibleLogs = computed(() => {
  const all = filteredLogs.value
  if (all.length <= visibleLimit.value) return all
  return all.slice(all.length - visibleLimit.value)
})

const hiddenOlderCount = computed(() => Math.max(0, filteredLogs.value.length - visibleLogs.value.length))

watch([roleFilter, levelFilter, keyword], () => {
  visibleLimit.value = 300
})

watch(
  () => [filteredLogs.value.length, filteredLogs.value[filteredLogs.value.length - 1]?._seq],
  async () => {
    if (!autoScroll.value || !logContainer.value || scrollScheduled) return
    scrollScheduled = true
    await nextTick()
    scrollScheduled = false
    if (autoScroll.value && logContainer.value) {
      logContainer.value.scrollTop = logContainer.value.scrollHeight
    }
  },
)

function exportLogs() {
  const lines = filteredLogs.value.map((e) => {
    const ts = e.timestamp || e.time
    const role = e.role_id ? ` [${e.role_id}]` : ''
    const attrs = e.attrs
      ? ' ' + Object.entries(e.attrs).map(([k, v]) => `${k}=${v}`).join(' ')
      : ''
    return `${ts} ${e.level}${role} ${e.message}${attrs}`
  })
  const blob = new Blob([lines.join('\n') + '\n'], { type: 'text/plain;charset=utf-8' })
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  const nodeName = activeNode.value.health?.node_name || activeNode.value.profile.label || 'sxd'
  a.download = `${nodeName}-logs-redacted.txt`
  a.click()
  URL.revokeObjectURL(url)
  pushToast(`已导出 ${lines.length} 条脱敏日志`, 'ok')
}
</script>

<template>
  <div class="flex flex-col gap-3.5">
    <!-- 过滤工具栏 -->
    <section class="surface-panel p-3.5 flex flex-col gap-3">
      <div class="flex flex-col md:flex-row items-stretch md:items-center gap-2.5">
        <select v-model="roleFilter" class="field-input md:!w-48">
          <option value="">全部角色</option>
          <option v-for="r in activeNode.roles" :key="r.role_id" :value="r.role_id">
            {{ r.role_id }}
          </option>
        </select>

        <div class="inline-flex rounded-lg border p-0.5 shrink-0" style="background: var(--bg-subtle); border-color: var(--border)">
          <button
            v-for="lv in ['ALL', 'INFO', 'WARN', 'ERROR']"
            :key="lv"
            type="button"
            class="min-h-[32px] px-2.5 rounded-md text-[12px] font-mono-num font-medium cursor-pointer"
            :style="
              levelFilter === lv
                ? { background: 'var(--bg-surface)', color: 'var(--text-primary)' }
                : { background: 'transparent', color: 'var(--text-secondary)' }
            "
            @click="levelFilter = lv as typeof levelFilter"
          >
            {{ lv }}
          </button>
        </div>

        <div class="relative flex-1">
          <Icon
            name="search"
            :size="15"
            class="absolute left-3 top-1/2 -translate-y-1/2 pointer-events-none"
            style="color: var(--text-muted)"
          />
          <input
            v-model="keyword"
            type="search"
            class="field-input !pl-9"
            placeholder="过滤关键字（支持日志正文与附加字段）"
          />
        </div>

        <div class="flex items-center gap-1.5 shrink-0">
          <button
            type="button"
            class="btn-secondary !min-h-[36px]"
            @click="logsPaused = !logsPaused"
          >
            <Icon :name="logsPaused ? 'play' : 'pause'" :size="13" />
            <span>{{ logsPaused ? '继续推送' : '暂停流' }}</span>
          </button>
          <button type="button" class="btn-secondary !min-h-[36px]" @click="void loadInitialLogs(activeNodeId)">
            <Icon name="refresh" :size="13" />
          </button>
          <button type="button" class="btn-primary !min-h-[36px]" @click="exportLogs">
            <Icon name="download" :size="13" />
            <span class="hidden sm:inline">导出脱敏日志</span>
          </button>
        </div>
      </div>

      <!-- 快捷关键词 & 流状态 -->
      <div class="flex flex-wrap items-center justify-between gap-2 text-[12px]">
        <div class="flex flex-wrap items-center gap-1.5">
          <span style="color: var(--text-muted)">快捷筛选：</span>
          <button
            v-for="tag in quickKeywords"
            :key="tag"
            type="button"
            class="px-2 py-0.5 rounded border cursor-pointer"
            :style="
              keyword === tag
                ? { background: 'var(--accent-soft)', borderColor: 'var(--accent-border)', color: 'var(--accent)' }
                : { background: 'var(--bg-elevated)', borderColor: 'var(--border)', color: 'var(--text-secondary)' }
            "
            @click="keyword = keyword === tag ? '' : tag"
          >
            {{ tag }}
          </button>
        </div>

        <div class="flex items-center gap-3 font-mono-num" style="color: var(--text-muted)">
          <label class="inline-flex items-center gap-1.5 cursor-pointer select-none">
            <input v-model="autoScroll" type="checkbox" class="accent-[var(--accent)]" />
            <span>跟随底部</span>
          </label>
          <span>{{ filteredLogs.length }} / {{ liveLogs.length }} 条</span>
          <span
            class="inline-flex items-center gap-1"
            :style="{ color: activeNode.sseConnected ? 'var(--ok)' : 'var(--text-muted)' }"
          >
            <span class="w-1.5 h-1.5 rounded-full" :style="{ background: activeNode.sseConnected ? 'var(--ok)' : 'var(--border-strong)' }" />
            {{ activeNode.sseConnected ? 'SSE 实时流' : '轮询模式' }}
          </span>
        </div>
      </div>
    </section>

    <!-- 日志流视口 -->
    <section
      ref="logContainer"
      class="surface-panel p-2.5 h-[62vh] min-h-[360px] overflow-y-auto font-mono-num text-[12px] leading-relaxed"
    >
      <div v-if="filteredLogs.length === 0" class="py-12 text-center" style="color: var(--text-muted)">
        暂无匹配日志条目
      </div>
      <div v-else class="flex flex-col gap-0.5">
        <div
          v-if="hiddenOlderCount > 0"
          class="px-2 py-1.5 mb-1 rounded border flex items-center justify-between gap-2 text-[11.5px]"
          style="background: var(--bg-subtle); border-color: var(--border); color: var(--text-secondary)"
        >
          <span>为降低前台渲染能耗，当前仅渲染最新 {{ visibleLogs.length }} 条（已折叠更早 {{ hiddenOlderCount }} 条）</span>
          <button
            type="button"
            class="font-medium underline cursor-pointer shrink-0"
            style="color: var(--accent)"
            @click="visibleLimit += 300"
          >
            展开 +300 条
          </button>
        </div>
        <div
          v-for="(entry, idx) in visibleLogs"
          :key="entry._seq ?? `${entry.timestamp || entry.time}-${idx}`"
          class="cv-log-row px-2 py-1 rounded flex flex-wrap sm:flex-nowrap items-baseline gap-x-2 gap-y-0.5 hover:bg-[var(--bg-elevated)]"
          :style="
            entry.level === 'ERROR'
              ? { background: 'var(--danger-soft)' }
              : entry.level === 'WARN'
                ? { background: 'var(--warn-soft)' }
                : {}
          "
        >
          <span class="shrink-0 text-[11px]" style="color: var(--text-muted)">{{ entry.time }}</span>
          <span
            class="shrink-0 w-11 text-[11px] font-semibold"
            :style="{
              color:
                entry.level === 'ERROR'
                  ? 'var(--danger)'
                  : entry.level === 'WARN'
                    ? 'var(--warn)'
                    : 'var(--accent)',
            }"
          >
            {{ entry.level }}
          </span>
          <span
            v-if="entry.role_id"
            class="shrink-0 text-[11px] px-1.5 py-0 rounded"
            style="background: var(--bg-subtle); color: var(--text-secondary)"
          >
            {{ entry.role_id }}
          </span>
          <span class="break-all" style="color: var(--text-primary)">
            {{ entry.message }}
            <span
              v-if="entry.attrs && Object.keys(entry.attrs).length > 0"
              class="inline-flex flex-wrap gap-x-2 ml-2 text-[11px]"
              style="color: var(--text-muted)"
            >
              <span v-for="(v, k) in entry.attrs" :key="k">{{ k }}={{ v }}</span>
            </span>
          </span>
        </div>
      </div>
    </section>
  </div>
</template>
