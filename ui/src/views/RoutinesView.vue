<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import Icon from '@/components/Icon.vue'
import RoutineDetailDrawer from '@/components/RoutineDetailDrawer.vue'
import { domainLabel, ROUTINE_DOMAINS } from '@/lib/format'
import {
  effectiveRoutineStatus,
  formatStatusBadgeText,
  getStatusMeta,
  STATUS_FILTER_OPTIONS,
} from '@/lib/routineStatus'
import { activeNode, activeNodeId, getClientForNode } from '@/stores/nodes'
import { pushToast } from '@/stores/toast'
import type { NavTab, RoutineRuntimeStatus, RoutineStatus } from '@/types/api'

const props = defineProps<{
  initialRoleId?: string
}>()

const emit = defineEmits<{
  navigate: [tab: NavTab]
}>()

const selectedRoleId = ref(props.initialRoleId || '')
const selectedDomain = ref('all')
const statusFilter = ref<'all' | RoutineRuntimeStatus>('all')
const hideInactiveSemantic = ref(false)
const searchText = ref('')
const persistToggle = ref(true)
const loading = ref(false)
const routines = ref<RoutineStatus[]>([])
const busyMap = reactive<Record<string, boolean>>({})
const selectedRoutineId = ref<string | null>(null)

let autoRefreshTimer: ReturnType<typeof setInterval> | null = null

watch(
  () => props.initialRoleId,
  (val) => {
    if (val !== undefined) {
      selectedRoleId.value = val
    }
  },
)

const nodeRoles = computed(() => activeNode.value.roles || [])

function roleShortLabel(roleId: string): string {
  const found = nodeRoles.value.find((r) => r.role_id === roleId)
  if (!found) return roleId
  const name = found.character_name || found.role_name
  return found.server_id ? `${name} · ${found.server_id}` : name
}

const activeDrawerRoutine = computed<RoutineStatus | null>(() => {
  if (!selectedRoutineId.value) return null
  return routines.value.find((r) => r.id === selectedRoutineId.value) || null
})

async function loadRoutines(silent = false) {
  if (activeNode.value.status === 'unauthorized') return
  if (!silent) loading.value = true
  try {
    routines.value = await getClientForNode(activeNodeId.value).getRoutines(selectedRoleId.value)
  } catch (err) {
    if (!silent) {
      pushToast(err instanceof Error ? err.message : '加载玩法列表失败', 'danger')
    }
  } finally {
    if (!silent) loading.value = false
  }
}

watch([activeNodeId, selectedRoleId], () => {
  void loadRoutines()
})

onMounted(() => {
  if (
    selectedRoleId.value &&
    !nodeRoles.value.some((r) => r.role_id === selectedRoleId.value)
  ) {
    selectedRoleId.value = ''
  }
  void loadRoutines()
  autoRefreshTimer = setInterval(() => {
    if (typeof document !== 'undefined' && document.hidden) return
    void loadRoutines(true)
  }, 12000)
})

onBeforeUnmount(() => {
  if (autoRefreshTimer) {
    clearInterval(autoRefreshTimer)
    autoRefreshTimer = null
  }
})

const statusCounts = computed(() => {
  const counts: Record<string, number> = { all: routines.value.length }
  for (const r of routines.value) {
    const st = effectiveRoutineStatus(r)
    counts[st] = (counts[st] || 0) + 1
  }
  return counts
})

const notOpenOrEndedCount = computed(
  () => (statusCounts.value.not_open || 0) + (statusCounts.value.ended || 0),
)

const domainCounts = computed(() => {
  const counts: Record<string, { enabled: number; total: number }> = {
    all: { enabled: 0, total: routines.value.length },
  }
  for (const r of routines.value) {
    if (!counts[r.domain]) counts[r.domain] = { enabled: 0, total: 0 }
    counts[r.domain].total++
    if (r.enabled) {
      counts[r.domain].enabled++
      counts.all.enabled++
    }
  }
  return counts
})

const filteredRoutines = computed(() => {
  const kw = searchText.value.trim().toLowerCase()
  return routines.value.filter((r) => {
    const st = effectiveRoutineStatus(r)
    if (selectedDomain.value !== 'all' && r.domain !== selectedDomain.value) return false
    if (statusFilter.value !== 'all') {
      if (st !== statusFilter.value) return false
    } else if (hideInactiveSemantic.value && (st === 'not_open' || st === 'ended')) {
      return false
    }
    if (kw) {
      const hay = `${r.name} ${r.id} ${r.description} ${r.reason || ''} ${r.progress?.summary || ''}`.toLowerCase()
      if (!hay.includes(kw)) return false
    }
    return true
  })
})

async function handleToggle(r: RoutineStatus, overrideRoleId?: string) {
  const targetRoleId = overrideRoleId !== undefined ? overrideRoleId : selectedRoleId.value
  const currentEnabled =
    targetRoleId && r.roles
      ? (r.roles.find((rr) => rr.role_id === targetRoleId)?.enabled ?? r.enabled)
      : r.enabled
  const next = !currentEnabled
  busyMap[`toggle:${r.id}`] = true
  try {
    await getClientForNode(activeNodeId.value).toggleRoutine(
      targetRoleId,
      r.id,
      next,
      persistToggle.value,
    )
    if (!targetRoleId || targetRoleId === selectedRoleId.value) {
      r.enabled = next
      r.state = next ? 'Active' : 'Disabled'
      r.status = next ? 'ready' : 'disabled'
    }
    pushToast(
      `${r.name} 已${next ? '开启' : '关闭'}${persistToggle.value ? '并写入配置' : '（仅内存生效）'}`,
      'ok',
    )
    void loadRoutines(true)
  } catch (err) {
    pushToast(err instanceof Error ? err.message : '切换玩法开关失败', 'danger')
  } finally {
    busyMap[`toggle:${r.id}`] = false
  }
}

async function handleTrigger(r: RoutineStatus, overrideRoleId?: string) {
  const explicitRole = overrideRoleId !== undefined ? overrideRoleId : selectedRoleId.value
  const targetRole = explicitRole || (nodeRoles.value.length === 1 ? nodeRoles.value[0].role_id : '')
  if (!targetRole) {
    pushToast('请先选择具体角色后再手动触发单次执行', 'warn')
    return
  }
  busyMap[`trigger:${r.id}`] = true
  try {
    await getClientForNode(activeNodeId.value).triggerRoutine(targetRole, r.id)
    pushToast(`已立即触发 [${roleShortLabel(targetRole)}] ${r.name}`, 'ok')
    setTimeout(() => void loadRoutines(true), 800)
  } catch (err) {
    pushToast(err instanceof Error ? err.message : '手动触发失败', 'danger')
  } finally {
    busyMap[`trigger:${r.id}`] = false
  }
}

async function handlePreset(preset: 'recommended' | 'all' | 'none') {
  const label = preset === 'recommended' ? '推荐预设' : preset === 'all' ? '全部开启' : '全部暂停'
  loading.value = true
  try {
    await getClientForNode(activeNodeId.value).applyPreset(selectedRoleId.value, preset)
    pushToast(`已应用「${label}」`, 'ok')
    await loadRoutines()
  } catch (err) {
    pushToast(err instanceof Error ? err.message : '应用预设失败', 'danger')
  } finally {
    loading.value = false
  }
}
</script>

<template>
  <div class="flex flex-col gap-4">
    <!-- 角色选择 + 批量预设工具栏 -->
    <section class="surface-panel p-3.5 flex flex-col gap-3">
      <div class="flex flex-wrap items-center justify-between gap-2.5">
        <div class="flex flex-wrap items-center gap-1.5">
          <button
            type="button"
            class="min-h-[34px] px-3 rounded-lg border text-[13px] font-medium cursor-pointer"
            :style="
              selectedRoleId === ''
                ? { background: 'var(--accent)', borderColor: 'var(--accent)', color: 'var(--accent-fg)' }
                : { background: 'var(--bg-surface)', borderColor: 'var(--border-strong)', color: 'var(--text-primary)' }
            "
            @click="selectedRoleId = ''"
          >
            全部角色 ({{ nodeRoles.length }})
          </button>
          <button
            v-for="r in nodeRoles"
            :key="r.role_id"
            type="button"
            class="min-h-[34px] px-3 rounded-lg border text-[13px] font-medium cursor-pointer"
            :style="
              selectedRoleId === r.role_id
                ? { background: 'var(--accent)', borderColor: 'var(--accent)', color: 'var(--accent-fg)' }
                : { background: 'var(--bg-surface)', borderColor: 'var(--border-strong)', color: 'var(--text-primary)' }
            "
            @click="selectedRoleId = r.role_id"
          >
            {{ roleShortLabel(r.role_id) }}
          </button>
        </div>

        <div class="flex flex-wrap items-center gap-2">
          <label class="inline-flex items-center gap-1.5 text-[12px] cursor-pointer select-none" style="color: var(--text-secondary)">
            <input v-model="persistToggle" type="checkbox" class="accent-[var(--accent)] w-4 h-4" />
            <span>开关同步写 YAML</span>
          </label>
          <div class="flex items-center gap-1.5">
            <button type="button" class="btn-secondary !min-h-[32px] !text-[12px]" @click="handlePreset('recommended')">
              推荐预设
            </button>
            <button type="button" class="btn-secondary !min-h-[32px] !text-[12px]" @click="handlePreset('all')">
              全开
            </button>
            <button type="button" class="btn-secondary !min-h-[32px] !text-[12px]" @click="handlePreset('none')">
              全关
            </button>
          </div>
        </div>
      </div>

      <!-- 搜索 + 隐藏未开放/已终结 + 刷新 -->
      <div class="flex flex-col sm:flex-row items-stretch sm:items-center gap-2.5">
        <div class="relative flex-1">
          <Icon
            name="search"
            :size="15"
            class="absolute left-3 top-1/2 -translate-y-1/2 pointer-events-none"
            style="color: var(--text-muted)"
          />
          <input
            v-model="searchText"
            type="search"
            class="field-input !pl-9"
            placeholder="搜索玩法名称、ID、进度或卡点说明"
          />
        </div>

        <div class="flex items-center gap-2 shrink-0">
          <button
            v-if="notOpenOrEndedCount > 0 && statusFilter === 'all'"
            type="button"
            class="min-h-[36px] px-3 rounded-lg border text-[12px] font-medium whitespace-nowrap cursor-pointer"
            :style="
              hideInactiveSemantic
                ? { background: 'var(--accent-soft)', borderColor: 'var(--accent-border)', color: 'var(--accent)' }
                : { background: 'var(--bg-surface)', borderColor: 'var(--border)', color: 'var(--text-secondary)' }
            "
            @click="hideInactiveSemantic = !hideInactiveSemantic"
          >
            {{ hideInactiveSemantic ? `已隐藏未开放/已终结 (${notOpenOrEndedCount})` : `折叠未开放/已终结 (${notOpenOrEndedCount})` }}
          </button>
          <button
            type="button"
            class="btn-secondary !min-h-[36px] !px-2.5"
            :disabled="loading"
            title="立即刷新状态与进度"
            @click="void loadRoutines()"
          >
            <Icon name="refresh" :size="14" :class="{ 'animate-spin': loading }" />
          </button>
        </div>
      </div>

      <!-- 8 态运行状态筛选条（带实时计数） -->
      <div class="flex items-center gap-1.5 overflow-x-auto pb-0.5">
        <button
          v-for="opt in STATUS_FILTER_OPTIONS"
          v-show="opt.id === 'all' || (statusCounts[opt.id] || 0) > 0 || statusFilter === opt.id"
          :key="opt.id"
          type="button"
          class="min-h-[32px] px-2.5 rounded-lg border text-[12px] font-medium whitespace-nowrap cursor-pointer inline-flex items-center gap-1.5"
          :style="
            statusFilter === opt.id
              ? { background: 'var(--accent-soft)', borderColor: 'var(--accent-border)', color: 'var(--accent)' }
              : { background: 'var(--bg-surface)', borderColor: 'var(--border)', color: 'var(--text-secondary)' }
          "
          @click="statusFilter = opt.id"
        >
          <span
            v-if="opt.id !== 'all'"
            class="w-1.5 h-1.5 rounded-full"
            :class="{ 'animate-pulse': opt.id === 'running' }"
            :style="{ background: getStatusMeta(opt.id).dot }"
          />
          <span>{{ opt.label }}</span>
          <span class="font-mono-num text-[11px] opacity-75">{{ statusCounts[opt.id] || 0 }}</span>
        </button>
      </div>

      <!-- 7 大业务域页签 -->
      <div class="flex items-center gap-1.5 overflow-x-auto pt-0.5 border-t" style="border-color: var(--border)">
        <button
          v-for="dom in ROUTINE_DOMAINS"
          :key="dom.id"
          type="button"
          class="min-h-[30px] px-2.5 rounded-md border text-[12px] whitespace-nowrap cursor-pointer inline-flex items-center gap-1.5 mt-1"
          :style="
            selectedDomain === dom.id
              ? { background: 'var(--bg-subtle)', borderColor: 'var(--border-strong)', color: 'var(--text-primary)', fontWeight: 600 }
              : { background: 'transparent', borderColor: 'transparent', color: 'var(--text-secondary)' }
          "
          @click="selectedDomain = dom.id"
        >
          <span>{{ dom.label }}</span>
          <span class="font-mono-num text-[11px]" style="color: var(--text-muted)">
            {{ domainCounts[dom.id]?.enabled ?? 0 }}/{{ domainCounts[dom.id]?.total ?? 0 }}
          </span>
        </button>
      </div>
    </section>

    <!-- 玩法清单 -->
    <section class="surface-panel overflow-hidden">
      <div v-if="filteredRoutines.length === 0" class="p-8 text-center text-[13px]" style="color: var(--text-muted)">
        {{ loading ? '正在加载玩法状态与进度...' : '当前筛选条件下没有匹配的玩法' }}
      </div>

      <div v-else class="divide-y" style="border-color: var(--border)">
        <div
          v-for="item in filteredRoutines"
          :key="item.id"
          class="px-4 py-3 flex flex-col sm:flex-row sm:items-center justify-between gap-3 transition-opacity"
          :class="{ 'opacity-70': getStatusMeta(effectiveRoutineStatus(item)).muted }"
          style="border-color: var(--border)"
        >
          <!-- 左侧信息区（点击打开详情与配置抽屉） -->
          <div
            class="min-w-0 flex-1 cursor-pointer group"
            @click="selectedRoutineId = item.id"
          >
            <div class="flex flex-wrap items-center gap-2">
              <span
                class="font-semibold text-[14px] group-hover:underline"
                style="color: var(--text-primary)"
              >
                {{ item.name }}
              </span>
              <span
                class="font-mono-num text-[11px] px-1.5 py-0.5 rounded"
                style="background: var(--bg-subtle); color: var(--text-secondary)"
              >
                {{ item.id }}
              </span>
              <span
                class="text-[11px] px-1.5 py-0.5 rounded border"
                style="border-color: var(--border); color: var(--text-muted)"
              >
                {{ domainLabel(item.domain) }} · {{ item.schedule }}
              </span>

              <!-- 8 态语义状态徽章 -->
              <span
                class="inline-flex items-center gap-1.5 text-[11px] font-medium px-2 py-0.5 rounded-full border"
                :style="{
                  background: getStatusMeta(effectiveRoutineStatus(item)).bg,
                  borderColor: getStatusMeta(effectiveRoutineStatus(item)).border,
                  color: getStatusMeta(effectiveRoutineStatus(item)).color,
                }"
              >
                <span
                  class="w-1.5 h-1.5 rounded-full"
                  :class="{ 'animate-pulse': effectiveRoutineStatus(item) === 'running' }"
                  :style="{ background: getStatusMeta(effectiveRoutineStatus(item)).dot }"
                />
                <span>{{ formatStatusBadgeText(item) }}</span>
              </span>

              <span
                v-if="item.progress?.items && item.progress.items.length > 0"
                class="font-mono-num text-[11px] px-1.5 py-0.5 rounded border"
                style="background: var(--accent-soft); border-color: var(--accent-border); color: var(--accent)"
              >
                {{ item.progress.items.length }} 项进度明细
              </span>
            </div>

            <!-- 1 行实时进度摘要或运行原因 -->
            <div
              v-if="item.progress?.summary || item.reason"
              class="mt-1.5 text-[12.5px] leading-snug flex flex-wrap items-center gap-x-2 gap-y-0.5"
              style="color: var(--text-primary)"
            >
              <span>{{ item.progress?.summary || item.reason }}</span>
              <span
                v-if="item.last_run_at"
                class="font-mono-num text-[11px]"
                style="color: var(--text-muted)"
              >
                · 上次 {{ item.last_run_at }}
              </span>
            </div>
            <p v-else class="mt-1 text-[12px] leading-relaxed" style="color: var(--text-secondary)">
              {{ item.description }}
            </p>

            <!-- 聚合视图下的每角色实时 8 态胶囊 -->
            <div v-if="!selectedRoleId && item.roles && item.roles.length > 1" class="mt-1.5 flex flex-wrap gap-1.5">
              <span
                v-for="rr in item.roles"
                :key="rr.role_id"
                class="inline-flex items-center gap-1 text-[11px] px-2 py-0.5 rounded border"
                :style="{
                  background: getStatusMeta(effectiveRoutineStatus(rr)).bg,
                  borderColor: getStatusMeta(effectiveRoutineStatus(rr)).border,
                  color: getStatusMeta(effectiveRoutineStatus(rr)).color,
                }"
              >
                <span class="font-medium">{{ roleShortLabel(rr.role_id) }}:</span>
                <span>{{ formatStatusBadgeText(rr) }}</span>
              </span>
            </div>
          </div>

          <!-- 右侧操作区：详情与配置 + 立即执行 + 开关 -->
          <div class="flex items-center justify-end gap-2 shrink-0">
            <button
              type="button"
              class="btn-secondary !min-h-[34px] !px-2.5 !text-[12px]"
              @click="selectedRoutineId = item.id"
            >
              <Icon name="config" :size="12" />
              <span>详情/配置</span>
            </button>

            <button
              type="button"
              class="btn-secondary !min-h-[34px] !px-2.5 !text-[12px]"
              :disabled="!item.enabled || Boolean(busyMap[`trigger:${item.id}`])"
              :title="selectedRoleId ? `立即在 ${roleShortLabel(selectedRoleId)} 上跑一次` : '请先选中单一角色'"
              @click="handleTrigger(item)"
            >
              <Icon name="play" :size="12" />
              <span class="hidden md:inline">跑一次</span>
            </button>

            <button
              type="button"
              role="switch"
              :aria-checked="item.enabled"
              :aria-label="`切换 ${item.name}`"
              :disabled="Boolean(busyMap[`toggle:${item.id}`])"
              class="relative inline-flex items-center w-11 h-6 rounded-full border transition-colors cursor-pointer shrink-0"
              :style="
                item.enabled
                  ? { background: 'var(--accent)', borderColor: 'var(--accent)' }
                  : { background: 'var(--bg-subtle)', borderColor: 'var(--border-strong)' }
              "
              @click="handleToggle(item)"
            >
              <span
                class="inline-block w-4 h-4 rounded-full bg-white transition-transform"
                :class="item.enabled ? 'translate-x-5.5' : 'translate-x-0.5'"
              />
            </button>
          </div>
        </div>
      </div>
    </section>

    <!-- 玩法详情与专属配置抽屉 -->
    <RoutineDetailDrawer
      :routine="activeDrawerRoutine"
      :roles="nodeRoles"
      :selected-role-id="selectedRoleId"
      :persist-toggle="persistToggle"
      @close="selectedRoutineId = null"
      @refresh="void loadRoutines()"
      @toggle="(r, rid) => handleToggle(r, rid)"
      @trigger="(r, rid) => handleTrigger(r, rid)"
      @update:persist-toggle="(v) => (persistToggle = v)"
      @navigate="(tab) => emit('navigate', tab)"
    />
  </div>
</template>
