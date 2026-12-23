<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref, shallowRef, watch } from 'vue'
import Icon from '@/components/Icon.vue'
import RoutineDetailDrawer from '@/components/RoutineDetailDrawer.vue'
import {
  effectiveRoutineStatus,
  formatStatusBadgeText,
  getStatusMeta,
  STATUS_FILTER_OPTIONS,
} from '@/lib/routineStatus'
import {
  getCadenceMeta,
  getCategoryMeta,
  resolveRoutineCadence,
  resolveRoutineCategory,
  resolveRoutineWindowHint,
  ROUTINE_CADENCES,
  ROUTINE_CATEGORIES,
} from '@/lib/routineTaxonomy'
import { INLINE_CONFIG_ROUTINE_IDS } from '@/lib/routineYaml'
import {
  activeNode,
  activeNodeId,
  appForeground,
  getClientForNode,
  powerTier,
  refreshNode,
  routineEventSeq,
} from '@/stores/nodes'
import { pushToast } from '@/stores/toast'
import type {
  NavTab,
  RoutineCadenceId,
  RoutineCategoryId,
  RoutineRuntimeStatus,
  RoutineStatus,
} from '@/types/api'

type GroupByMode = 'category' | 'cadence'

const GROUP_BY_STORAGE_KEY = 'sxd.routines.groupBy.v1'

function loadInitialGroupBy(): GroupByMode {
  try {
    const saved = window.localStorage.getItem(GROUP_BY_STORAGE_KEY)
    if (saved === 'category' || saved === 'cadence') return saved
  } catch {
    // ignore storage errors
  }
  return 'category'
}

const props = defineProps<{
  initialRoleId?: string
}>()

const emit = defineEmits<{
  navigate: [tab: NavTab]
}>()

const selectedRoleId = ref(props.initialRoleId || '')
const groupBy = ref<GroupByMode>(loadInitialGroupBy())
const selectedCategory = ref<'all' | RoutineCategoryId>('all')
const selectedCadence = ref<'all' | RoutineCadenceId>('all')
const statusFilter = ref<'all' | RoutineRuntimeStatus>('all')
const searchText = ref('')
const persistToggle = ref(true)
const loading = ref(false)
const routines = shallowRef<RoutineStatus[]>([])
const busyMap = reactive<Record<string, boolean>>({})
const selectedRoutineId = ref<string | null>(null)

// 分组折叠状态（key 格式: `${groupBy}:${groupId}`）；默认展开工作区分组、默认折叠系统保活与沉底抽屉
const collapsedGroups = reactive<Record<string, boolean>>({
  'category:system': true,
})
const inactiveDrawerExpanded = ref(false)

let autoRefreshTimer: ReturnType<typeof setTimeout> | null = null
let eventRefreshTimer: ReturnType<typeof setTimeout> | null = null
let lastRoutinesEtag = ''

watch(
  () => props.initialRoleId,
  (val) => {
    if (val !== undefined) {
      selectedRoleId.value = val
    }
  },
)

watch(groupBy, (mode) => {
  try {
    window.localStorage.setItem(GROUP_BY_STORAGE_KEY, mode)
  } catch {
    // ignore storage errors
  }
})

const nodeRoles = computed(() => activeNode.value.roles || [])
const pausedScopeRoles = computed(() => {
  const list = selectedRoleId.value
    ? nodeRoles.value.filter((r) => r.role_id === selectedRoleId.value)
    : nodeRoles.value
  return list.filter((r) => r.state === 'Paused')
})
const resumingPaused = ref(false)

async function handleResumePausedRoles() {
  if (pausedScopeRoles.value.length === 0) return
  resumingPaused.value = true
  try {
    const cli = getClientForNode(activeNodeId.value)
    if (selectedRoleId.value) {
      await cli.resumeRole(selectedRoleId.value)
      pushToast(`已恢复 ${roleShortLabel(selectedRoleId.value)} 挂机，正在重新上线...`, 'ok', 3500)
    } else {
      const res = await cli.resumeAllRoles()
      pushToast(`已恢复当前节点 ${res.count} 个角色挂机，正在重新上线...`, 'ok', 3500)
    }
    await refreshNode(activeNodeId.value)
    window.setTimeout(() => {
      void refreshNode(activeNodeId.value)
      void loadRoutines(true)
    }, 2500)
  } catch (err) {
    pushToast(err instanceof Error ? err.message : '恢复挂机失败', 'danger')
  } finally {
    resumingPaused.value = false
  }
}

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
  if (!silent) {
    loading.value = true
    lastRoutinesEtag = ''
  }
  try {
    const cli = getClientForNode(activeNodeId.value)
    const res = await cli.getRoutinesConditional(selectedRoleId.value, silent ? lastRoutinesEtag : '')
    if (res.etag) {
      lastRoutinesEtag = res.etag
    }
    if (res.notModified) {
      return
    }
    routines.value = res.data || []
  } catch (err) {
    if (!silent) {
      pushToast(err instanceof Error ? err.message : '加载玩法列表失败', 'danger')
    }
  } finally {
    if (!silent) loading.value = false
  }
}

function clearAutoRefreshTimer() {
  if (autoRefreshTimer) {
    clearTimeout(autoRefreshTimer)
    autoRefreshTimer = null
  }
}

function scheduleNextRoutineRefresh() {
  clearAutoRefreshTimer()
  const tier = powerTier.value
  // 后台与极致省电模式下不启用静默定时拉取（仍支持手动刷新与操作后即时同步）
  if (tier === 'background' || tier === 'eco') return
  const delayMs = tier === 'idle' ? 180_000 : 60_000
  autoRefreshTimer = setTimeout(async () => {
    autoRefreshTimer = null
    if (!appForeground.value || (typeof document !== 'undefined' && document.hidden)) return
    if (selectedRoutineId.value === null) {
      await loadRoutines(true)
    }
    scheduleNextRoutineRefresh()
  }, delayMs)
}

watch([activeNodeId, selectedRoleId], () => {
  lastRoutinesEtag = ''
  void loadRoutines()
})

watch(selectedRoutineId, (id, prev) => {
  // 关闭详情抽屉后立即静默同步一次最新状态（携带 ETag，无变化走 304）
  if (id === null && prev !== null) {
    void loadRoutines(true)
  }
})

watch(powerTier, (next, prev) => {
  scheduleNextRoutineRefresh()
  if ((prev === 'background' || prev === 'idle') && next === 'active' && selectedRoutineId.value === null) {
    void loadRoutines(true)
  }
})

watch(routineEventSeq, () => {
  if (!appForeground.value || selectedRoutineId.value !== null) return
  if (eventRefreshTimer) return
  eventRefreshTimer = setTimeout(() => {
    eventRefreshTimer = null
    if (appForeground.value && selectedRoutineId.value === null) {
      void loadRoutines(true)
    }
  }, 800)
})

onMounted(() => {
  if (
    selectedRoleId.value &&
    !nodeRoles.value.some((r) => r.role_id === selectedRoleId.value)
  ) {
    selectedRoleId.value = ''
  }
  void loadRoutines()
  scheduleNextRoutineRefresh()
})

onBeforeUnmount(() => {
  clearAutoRefreshTimer()
  if (eventRefreshTimer) {
    clearTimeout(eventRefreshTimer)
    eventRefreshTimer = null
  }
})

function isInactiveSemantic(st: RoutineRuntimeStatus): boolean {
  return st === 'not_open' || st === 'ended'
}

// ── 顶部「今日调度概览条」统计（仅统计当前角色实际有效且已启用的玩法） ──
const cadenceOverview = computed(() => {
  const stats = {
    daily: { done: 0, active: 0, running: 0, attention: 0 },
    loop: { running: 0, active: 0, attention: 0 },
    weekly: { done: 0, active: 0, attention: 0 },
    window: { open: 0, waiting: 0, done: 0, active: 0 },
  }
  for (const r of routines.value) {
    const st = effectiveRoutineStatus(r)
    if (isInactiveSemantic(st) || st === 'disabled') continue
    const cad = resolveRoutineCadence(r)
    if (cad === 'daily') {
      stats.daily.active++
      if (st === 'completed') stats.daily.done++
      else if (st === 'running') stats.daily.running++
      else if (st === 'waiting_resource' || st === 'quarantined') stats.daily.attention++
    } else if (cad === 'loop') {
      stats.loop.active++
      if (st === 'running') stats.loop.running++
      if (st === 'waiting_resource' || st === 'quarantined') stats.loop.attention++
    } else if (cad === 'weekly') {
      stats.weekly.active++
      if (st === 'completed') stats.weekly.done++
      else if (st === 'waiting_resource' || st === 'quarantined') stats.weekly.attention++
    } else if (cad === 'window') {
      stats.window.active++
      if (st === 'completed') stats.window.done++
      else if (st === 'running' || st === 'waiting_next') stats.window.open++
      else stats.window.waiting++
    }
  }
  return stats
})

function jumpToCadenceOverview(cadence: RoutineCadenceId) {
  groupBy.value = 'cadence'
  selectedCadence.value = selectedCadence.value === cadence ? 'all' : cadence
  statusFilter.value = 'all'
  collapsedGroups[`cadence:${cadence}`] = false
}

// ── 8 态实时计数 ──
const statusCounts = computed(() => {
  const counts: Record<string, number> = { all: routines.value.length }
  for (const r of routines.value) {
    const st = effectiveRoutineStatus(r)
    counts[st] = (counts[st] || 0) + 1
  }
  return counts
})

// 是否将「未开放 / 已终结」自动沉底折叠：
// 当用户未显式筛选「未开放/已终结」且未输入搜索关键词时，自动沉底以保持主视图清爽。
const splitInactiveToDrawer = computed(() => {
  if (searchText.value.trim() !== '') return false
  if (statusFilter.value !== 'all') return false
  return true
})

// ── 基础过滤（不含顶部单个分组 chip 筛选，用来算每个分组 chip 上的准确数量） ──
const searchAndStatusMatched = computed(() => {
  const kw = searchText.value.trim().toLowerCase()
  return routines.value.filter((r) => {
    const st = effectiveRoutineStatus(r)
    if (statusFilter.value !== 'all' && st !== statusFilter.value) return false
    if (kw) {
      const catMeta = getCategoryMeta(resolveRoutineCategory(r))
      const cadMeta = getCadenceMeta(resolveRoutineCadence(r))
      const hint = resolveRoutineWindowHint(r)
      const hay =
        `${r.name} ${r.id} ${r.description} ${catMeta.label} ${cadMeta.label} ${hint} ${r.reason || ''} ${r.progress?.summary || ''}`.toLowerCase()
      if (!hay.includes(kw)) return false
    }
    return true
  })
})

// 主视区候选 & 沉底「未开放 / 已终结」抽屉列表
const activeRoutinesPool = computed(() => {
  if (!splitInactiveToDrawer.value) return searchAndStatusMatched.value
  return searchAndStatusMatched.value.filter((r) => !isInactiveSemantic(effectiveRoutineStatus(r)))
})

const inactiveDrawerItems = computed(() => {
  if (!splitInactiveToDrawer.value) return []
  return searchAndStatusMatched.value.filter((r) => {
    const st = effectiveRoutineStatus(r)
    if (!isInactiveSemantic(st)) return false
    if (groupBy.value === 'category' && selectedCategory.value !== 'all') {
      return resolveRoutineCategory(r) === selectedCategory.value
    }
    if (groupBy.value === 'cadence' && selectedCadence.value !== 'all') {
      return resolveRoutineCadence(r) === selectedCadence.value
    }
    return true
  })
})

const inactiveDrawerCounts = computed(() => {
  let notOpen = 0
  let ended = 0
  for (const r of inactiveDrawerItems.value) {
    const st = effectiveRoutineStatus(r)
    if (st === 'not_open') notOpen++
    else if (st === 'ended') ended++
  }
  return { total: inactiveDrawerItems.value.length, notOpen, ended }
})

// 分组筛选条计数（基于当前活跃主视区池）
const categoryFilterCounts = computed(() => {
  const counts: Record<string, { total: number; done: number }> = {
    all: { total: activeRoutinesPool.value.length, done: 0 },
  }
  for (const r of activeRoutinesPool.value) {
    const cat = resolveRoutineCategory(r)
    const st = effectiveRoutineStatus(r)
    if (!counts[cat]) counts[cat] = { total: 0, done: 0 }
    counts[cat].total++
    if (st === 'completed') {
      counts[cat].done++
      counts.all.done++
    }
  }
  return counts
})

const cadenceFilterCounts = computed(() => {
  const counts: Record<string, { total: number; done: number }> = {
    all: { total: activeRoutinesPool.value.length, done: 0 },
  }
  for (const r of activeRoutinesPool.value) {
    const cad = resolveRoutineCadence(r)
    const st = effectiveRoutineStatus(r)
    if (!counts[cad]) counts[cad] = { total: 0, done: 0 }
    counts[cad].total++
    if (st === 'completed') {
      counts[cad].done++
      counts.all.done++
    }
  }
  return counts
})

function statusSortOrder(st: RoutineRuntimeStatus): number {
  switch (st) {
    case 'running':
      return 0
    case 'quarantined':
      return 1
    case 'waiting_resource':
      return 2
    case 'waiting_next':
      return 3
    case 'cooling':
      return 4
    case 'queued':
      return 5
    case 'completed':
      return 6
    case 'disabled':
      return 7
    case 'not_open':
      return 8
    case 'ended':
      return 9
    default:
      return 10
  }
}

interface RoutineGroupBucket {
  id: string
  key: string
  label: string
  subtitle: string
  isSystem?: boolean
  accentDot?: string
  items: RoutineStatus[]
  enabledCount: number
  doneCount: number
  activeWorkCount: number
  runningCount: number
  attentionCount: number
  allCompleted: boolean
  progressPct: number
}

const groupedBuckets = computed<RoutineGroupBucket[]>(() => {
  const map = new Map<string, RoutineStatus[]>()

  for (const r of activeRoutinesPool.value) {
    const cat = resolveRoutineCategory(r)
    const cad = resolveRoutineCadence(r)
    if (groupBy.value === 'category' && selectedCategory.value !== 'all' && cat !== selectedCategory.value) {
      continue
    }
    if (groupBy.value === 'cadence' && selectedCadence.value !== 'all' && cad !== selectedCadence.value) {
      continue
    }
    const bucketId = groupBy.value === 'category' ? cat : cad
    const list = map.get(bucketId)
    if (list) list.push(r)
    else map.set(bucketId, [r])
  }

  const orderedDefs =
    groupBy.value === 'category'
      ? ROUTINE_CATEGORIES.map((c) => ({
          id: c.id,
          label: c.label,
          subtitle: c.subtitle,
          isSystem: c.isSystem,
          accentDot: undefined as string | undefined,
        }))
      : ROUTINE_CADENCES.map((c) => ({
          id: c.id,
          label: c.label,
          subtitle: c.subtitle,
          isSystem: false,
          accentDot: c.dot,
        }))

  const buckets: RoutineGroupBucket[] = []
  for (const def of orderedDefs) {
    const rawItems = map.get(def.id)
    if (!rawItems || rawItems.length === 0) continue

    const items = [...rawItems].sort((a, b) => {
      const diff = statusSortOrder(effectiveRoutineStatus(a)) - statusSortOrder(effectiveRoutineStatus(b))
      if (diff !== 0) return diff
      return a.name.localeCompare(b.name, 'zh-CN')
    })

    let enabledCount = 0
    let doneCount = 0
    let activeWorkCount = 0
    let runningCount = 0
    let attentionCount = 0

    for (const item of items) {
      const st = effectiveRoutineStatus(item)
      if (item.enabled) enabledCount++
      if (!isInactiveSemantic(st) && st !== 'disabled') {
        activeWorkCount++
        if (st === 'completed') doneCount++
        if (st === 'running') runningCount++
        if (st === 'waiting_resource' || st === 'quarantined') attentionCount++
      }
    }

    const allCompleted = activeWorkCount > 0 && doneCount === activeWorkCount && runningCount === 0 && attentionCount === 0
    const progressPct = activeWorkCount > 0 ? Math.round((doneCount / activeWorkCount) * 100) : 0

    buckets.push({
      id: def.id,
      key: `${groupBy.value}:${def.id}`,
      label: def.label,
      subtitle: def.subtitle,
      isSystem: def.isSystem,
      accentDot: def.accentDot,
      items,
      enabledCount,
      doneCount,
      activeWorkCount,
      runningCount,
      attentionCount,
      allCompleted,
      progressPct,
    })
  }

  return buckets
})

const completedGroupCount = computed(() =>
  groupedBuckets.value.filter((b) => b.allCompleted).length,
)

const allVisibleCollapsed = computed(() =>
  groupedBuckets.value.length > 0 && groupedBuckets.value.every((b) => Boolean(collapsedGroups[b.key])),
)

function isGroupCollapsed(key: string): boolean {
  return Boolean(collapsedGroups[key])
}

function toggleGroupCollapsed(key: string) {
  collapsedGroups[key] = !collapsedGroups[key]
}

function collapseCompletedGroups() {
  let count = 0
  for (const b of groupedBuckets.value) {
    if (b.allCompleted) {
      collapsedGroups[b.key] = true
      count++
    }
  }
  if (count > 0) {
    pushToast(`已收起 ${count} 个已全完成的分组`, 'info')
  }
}

function toggleAllGroups() {
  const next = !allVisibleCollapsed.value
  for (const b of groupedBuckets.value) {
    collapsedGroups[b.key] = next
  }
}

function shouldShowWindowHint(r: RoutineStatus): boolean {
  const hint = resolveRoutineWindowHint(r)
  return hint !== '' && hint !== '次日 00:05 重置'
}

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
      r.status = next ? 'queued' : 'disabled'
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
  <div class="flex flex-col gap-3.5">
    <!-- 停止挂机提醒条（当前视图包含已停止挂机的角色时展示，支持一键恢复） -->
    <div
      v-if="pausedScopeRoles.length > 0"
      class="rounded-xl border px-3.5 py-2.5 flex flex-col sm:flex-row sm:items-center justify-between gap-2.5"
      style="background: var(--warn-soft); border-color: var(--warn-border)"
    >
      <div class="flex items-start gap-2 min-w-0 text-[12.5px]" style="color: var(--text-primary)">
        <Icon name="pause" :size="15" class="shrink-0 mt-0.5" style="color: var(--warn)" />
        <span>
          <strong class="font-semibold">
            {{
              pausedScopeRoles.length === 1
                ? `${roleShortLabel(pausedScopeRoles[0].role_id)} 已停止挂机`
                : `当前有 ${pausedScopeRoles.length} 个角色已停止挂机`
            }}
          </strong>
          · 调度器已暂停执行并断开游戏连接，现在可以安全手动上号游玩。
        </span>
      </div>
      <button
        type="button"
        class="btn-primary !min-h-[32px] !px-3 !text-[12px] shrink-0 self-start sm:self-auto"
        :disabled="resumingPaused"
        @click="void handleResumePausedRoles()"
      >
        <Icon name="play" :size="12" />
        <span>{{ resumingPaused ? '恢复中...' : '恢复挂机' }}</span>
      </button>
    </div>

    <!-- 1. 顶部「今日调度概览条」：4 种刷新节奏核心数字，点击可直达对应周期分组 -->
    <section class="grid grid-cols-2 lg:grid-cols-4 gap-2.5">
      <!-- 每日一次 -->
      <button
        type="button"
        class="surface-panel p-3 text-left transition-colors cursor-pointer hover:border-[var(--accent-border)]"
        :style="
          groupBy === 'cadence' && selectedCadence === 'daily'
            ? { borderColor: 'var(--ok-border)', background: 'var(--ok-soft)' }
            : undefined
        "
        @click="jumpToCadenceOverview('daily')"
      >
        <div class="flex items-center justify-between gap-2">
          <span class="text-[12px] font-medium" style="color: var(--text-secondary)">每日一次</span>
          <span class="w-2 h-2 rounded-full" style="background: var(--ok)" />
        </div>
        <div class="mt-1 flex items-baseline gap-1.5">
          <span class="font-mono-num text-[18px] font-bold" style="color: var(--text-primary)">
            {{ cadenceOverview.daily.done }}/{{ cadenceOverview.daily.active }}
          </span>
          <span class="text-[11px]" style="color: var(--text-muted)">已完成</span>
        </div>
        <div class="mt-2 h-1 rounded-full overflow-hidden" style="background: var(--bg-subtle)">
          <div
            class="h-full rounded-full transition-[width]"
            :style="{
              width: `${cadenceOverview.daily.active > 0 ? Math.round((cadenceOverview.daily.done / cadenceOverview.daily.active) * 100) : 0}%`,
              background: 'var(--ok)',
            }"
          />
        </div>
      </button>

      <!-- 循环收菜 -->
      <button
        type="button"
        class="surface-panel p-3 text-left transition-colors cursor-pointer hover:border-[var(--accent-border)]"
        :style="
          groupBy === 'cadence' && selectedCadence === 'loop'
            ? { borderColor: 'var(--info-border)', background: 'var(--info-soft)' }
            : undefined
        "
        @click="jumpToCadenceOverview('loop')"
      >
        <div class="flex items-center justify-between gap-2">
          <span class="text-[12px] font-medium" style="color: var(--text-secondary)">循环收菜</span>
          <span
            class="w-2 h-2 rounded-full"
            style="background: var(--info)"
          />
        </div>
        <div class="mt-1 flex items-baseline gap-1.5">
          <span class="font-mono-num text-[18px] font-bold" style="color: var(--text-primary)">
            {{ cadenceOverview.loop.active }}
          </span>
          <span class="text-[11px]" style="color: var(--text-muted)">
            {{ cadenceOverview.loop.running > 0 ? `${cadenceOverview.loop.running} 执行中` : '项持续挂机' }}
          </span>
        </div>
        <div class="mt-1.5 text-[11px] truncate" style="color: var(--text-muted)">
          {{ cadenceOverview.loop.attention > 0 ? `${cadenceOverview.loop.attention} 项待资源/关注` : '成熟/定时自动收菜' }}
        </div>
      </button>

      <!-- 每周一次 -->
      <button
        type="button"
        class="surface-panel p-3 text-left transition-colors cursor-pointer hover:border-[var(--accent-border)]"
        :style="
          groupBy === 'cadence' && selectedCadence === 'weekly'
            ? { borderColor: 'var(--accent-border)', background: 'var(--accent-soft)' }
            : undefined
        "
        @click="jumpToCadenceOverview('weekly')"
      >
        <div class="flex items-center justify-between gap-2">
          <span class="text-[12px] font-medium" style="color: var(--text-secondary)">每周一次</span>
          <span class="w-2 h-2 rounded-full" style="background: var(--accent)" />
        </div>
        <div class="mt-1 flex items-baseline gap-1.5">
          <span class="font-mono-num text-[18px] font-bold" style="color: var(--text-primary)">
            {{ cadenceOverview.weekly.done }}/{{ cadenceOverview.weekly.active }}
          </span>
          <span class="text-[11px]" style="color: var(--text-muted)">本周完成</span>
        </div>
        <div class="mt-1.5 text-[11px] truncate" style="color: var(--text-muted)">
          周一重置 · 每周核对一次
        </div>
      </button>

      <!-- 限时窗口 -->
      <button
        type="button"
        class="surface-panel p-3 text-left transition-colors cursor-pointer hover:border-[var(--accent-border)]"
        :style="
          groupBy === 'cadence' && selectedCadence === 'window'
            ? { borderColor: 'var(--warn-border)', background: 'var(--warn-soft)' }
            : undefined
        "
        @click="jumpToCadenceOverview('window')"
      >
        <div class="flex items-center justify-between gap-2">
          <span class="text-[12px] font-medium" style="color: var(--text-secondary)">限时窗口</span>
          <span class="w-2 h-2 rounded-full" style="background: var(--warn)" />
        </div>
        <div class="mt-1 flex items-baseline gap-1.5">
          <span class="font-mono-num text-[18px] font-bold" style="color: var(--text-primary)">
            {{ cadenceOverview.window.open }}
          </span>
          <span class="text-[11px]" style="color: var(--text-muted)">
            开放 · {{ cadenceOverview.window.waiting }} 待开启
          </span>
        </div>
        <div class="mt-1.5 text-[11px] truncate" style="color: var(--text-muted)">
          {{ cadenceOverview.window.done > 0 ? `本期已完成 ${cadenceOverview.window.done} 项` : '周末 / 定时 / 活动周' }}
        </div>
      </button>
    </section>

    <!-- 2. 主控工具栏：角色切换 + 双视图切换 + 搜索/折叠操作 + 状态筛选 + 动态大区/周期筛选 -->
    <section class="surface-panel p-3.5 flex flex-col gap-3">
      <!-- Row 1: 角色选择 + 批量预设 -->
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

      <!-- Row 2: 视图切换（按游戏入口 ⇄ 按刷新周期） + 搜索 + 折叠操作 + 刷新 -->
      <div class="flex flex-col md:flex-row items-stretch md:items-center gap-2.5">
        <!-- 双视图切换胶囊 -->
        <div
          class="inline-flex p-0.5 rounded-lg border shrink-0 self-start"
          style="background: var(--bg-subtle); border-color: var(--border)"
          role="tablist"
          aria-label="玩法分组视图切换"
        >
          <button
            type="button"
            role="tab"
            :aria-selected="groupBy === 'category'"
            class="min-h-[32px] px-3 rounded-md text-[12.5px] font-medium cursor-pointer transition-colors inline-flex items-center gap-1.5"
            :style="
              groupBy === 'category'
                ? { background: 'var(--bg-surface)', color: 'var(--text-primary)' }
                : { color: 'var(--text-secondary)' }
            "
            @click="groupBy = 'category'"
          >
            <Icon name="layers" :size="13" />
            <span>按游戏入口</span>
          </button>
          <button
            type="button"
            role="tab"
            :aria-selected="groupBy === 'cadence'"
            class="min-h-[32px] px-3 rounded-md text-[12.5px] font-medium cursor-pointer transition-colors inline-flex items-center gap-1.5"
            :style="
              groupBy === 'cadence'
                ? { background: 'var(--bg-surface)', color: 'var(--text-primary)' }
                : { color: 'var(--text-secondary)' }
            "
            @click="groupBy = 'cadence'"
          >
            <Icon name="zap" :size="13" />
            <span>按刷新周期</span>
          </button>
        </div>

        <!-- 搜索框 -->
        <div class="relative flex-1 min-w-0">
          <Icon
            name="search"
            :size="15"
            class="absolute left-3 top-1/2 -translate-y-1/2 pointer-events-none"
            style="color: var(--text-muted)"
          />
          <input
            v-model="searchText"
            type="search"
            class="field-input !pl-9 !min-h-[36px]"
            placeholder="搜索玩法名称、ID、游戏入口、周期或进度说明"
          />
        </div>

        <!-- 分组折叠控制 + 刷新 -->
        <div class="flex items-center gap-1.5 shrink-0">
          <button
            v-if="completedGroupCount > 0"
            type="button"
            class="btn-secondary !min-h-[36px] !px-2.5 !text-[12px] whitespace-nowrap"
            title="一键收起已全部完成的分组"
            @click="collapseCompletedGroups()"
          >
            <Icon name="check" :size="13" />
            <span>收起已完结组 ({{ completedGroupCount }})</span>
          </button>
          <button
            v-if="groupedBuckets.length > 1"
            type="button"
            class="btn-secondary !min-h-[36px] !px-2.5 !text-[12px] whitespace-nowrap"
            @click="toggleAllGroups()"
          >
            {{ allVisibleCollapsed ? '展开全部' : '收起全部' }}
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

      <!-- Row 3: 8 态运行状态筛选条 -->
      <div class="flex items-center gap-1.5 overflow-x-auto pb-0.5">
        <button
          v-for="opt in STATUS_FILTER_OPTIONS"
          v-show="opt.id === 'all' || (statusCounts[opt.id] || 0) > 0 || statusFilter === opt.id"
          :key="opt.id"
          type="button"
          class="min-h-[30px] px-2.5 rounded-lg border text-[12px] font-medium whitespace-nowrap cursor-pointer inline-flex items-center gap-1.5"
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
            :style="{ background: getStatusMeta(opt.id).dot }"
          />
          <span>{{ opt.label }}</span>
          <span class="font-mono-num text-[11px] opacity-75">{{ statusCounts[opt.id] || 0 }}</span>
        </button>
      </div>

      <!-- Row 4: 动态大区 / 周期快捷筛选条 -->
      <div class="flex items-center gap-1.5 overflow-x-auto pt-1.5 border-t" style="border-color: var(--border)">
        <template v-if="groupBy === 'category'">
          <button
            type="button"
            class="min-h-[28px] px-2.5 rounded-md border text-[12px] whitespace-nowrap cursor-pointer inline-flex items-center gap-1.5"
            :style="
              selectedCategory === 'all'
                ? { background: 'var(--bg-subtle)', borderColor: 'var(--border-strong)', color: 'var(--text-primary)', fontWeight: 600 }
                : { background: 'transparent', borderColor: 'transparent', color: 'var(--text-secondary)' }
            "
            @click="selectedCategory = 'all'"
          >
            <span>全部入口</span>
            <span class="font-mono-num text-[11px]" style="color: var(--text-muted)">
              {{ categoryFilterCounts.all?.total ?? 0 }}
            </span>
          </button>
          <button
            v-for="cat in ROUTINE_CATEGORIES"
            v-show="(categoryFilterCounts[cat.id]?.total ?? 0) > 0 || selectedCategory === cat.id"
            :key="cat.id"
            type="button"
            class="min-h-[28px] px-2.5 rounded-md border text-[12px] whitespace-nowrap cursor-pointer inline-flex items-center gap-1.5"
            :style="
              selectedCategory === cat.id
                ? { background: 'var(--bg-subtle)', borderColor: 'var(--border-strong)', color: 'var(--text-primary)', fontWeight: 600 }
                : { background: 'transparent', borderColor: 'transparent', color: 'var(--text-secondary)' }
            "
            @click="selectedCategory = cat.id"
          >
            <span>{{ cat.shortLabel }}</span>
            <span class="font-mono-num text-[11px]" style="color: var(--text-muted)">
              {{ categoryFilterCounts[cat.id]?.total ?? 0 }}
            </span>
          </button>
        </template>

        <template v-else>
          <button
            type="button"
            class="min-h-[28px] px-2.5 rounded-md border text-[12px] whitespace-nowrap cursor-pointer inline-flex items-center gap-1.5"
            :style="
              selectedCadence === 'all'
                ? { background: 'var(--bg-subtle)', borderColor: 'var(--border-strong)', color: 'var(--text-primary)', fontWeight: 600 }
                : { background: 'transparent', borderColor: 'transparent', color: 'var(--text-secondary)' }
            "
            @click="selectedCadence = 'all'"
          >
            <span>全部周期</span>
            <span class="font-mono-num text-[11px]" style="color: var(--text-muted)">
              {{ cadenceFilterCounts.all?.total ?? 0 }}
            </span>
          </button>
          <button
            v-for="cad in ROUTINE_CADENCES"
            v-show="(cadenceFilterCounts[cad.id]?.total ?? 0) > 0 || selectedCadence === cad.id"
            :key="cad.id"
            type="button"
            class="min-h-[28px] px-2.5 rounded-md border text-[12px] whitespace-nowrap cursor-pointer inline-flex items-center gap-1.5"
            :style="
              selectedCadence === cad.id
                ? { background: 'var(--bg-subtle)', borderColor: 'var(--border-strong)', color: 'var(--text-primary)', fontWeight: 600 }
                : { background: 'transparent', borderColor: 'transparent', color: 'var(--text-secondary)' }
            "
            @click="selectedCadence = cad.id"
          >
            <span class="w-1.5 h-1.5 rounded-full" :style="{ background: cad.dot }" />
            <span>{{ cad.label }}</span>
            <span class="font-mono-num text-[11px]" style="color: var(--text-muted)">
              {{ cadenceFilterCounts[cad.id]?.total ?? 0 }}
            </span>
          </button>
        </template>
      </div>
    </section>

    <!-- 3. 主视区：可折叠分组手风琴清单 -->
    <section v-if="groupedBuckets.length === 0 && inactiveDrawerItems.length === 0" class="surface-panel p-8 text-center text-[13px]" style="color: var(--text-muted)">
      {{ loading ? '正在加载玩法状态与进度...' : '当前筛选条件下没有匹配的玩法' }}
    </section>

    <div v-else class="flex flex-col gap-3">
      <section
        v-for="group in groupedBuckets"
        :key="group.key"
        class="surface-panel overflow-hidden"
        :class="{ 'opacity-85': group.isSystem }"
      >
        <!-- 分组折叠标题栏（带组级完成汇总与轻量进度条） -->
        <button
          type="button"
          class="w-full px-4 py-3 flex items-center justify-between gap-3 text-left cursor-pointer transition-colors hover:bg-[var(--bg-subtle)] relative"
          :aria-expanded="!isGroupCollapsed(group.key)"
          @click="toggleGroupCollapsed(group.key)"
        >
          <div class="flex items-center gap-2.5 min-w-0">
            <Icon
              name="chevron-down"
              :size="15"
              class="shrink-0 transition-transform duration-150"
              :class="{ '-rotate-90': isGroupCollapsed(group.key) }"
              style="color: var(--text-muted)"
            />
            <span
              v-if="group.accentDot"
              class="w-2 h-2 rounded-full shrink-0"
              :style="{ background: group.accentDot }"
            />
            <span class="font-semibold text-[14px] truncate" style="color: var(--text-primary)">
              {{ group.label }}
            </span>
            <span
              class="hidden md:inline text-[12px] truncate"
              style="color: var(--text-muted)"
            >
              {{ group.subtitle }}
            </span>
          </div>

          <div class="flex items-center gap-1.5 shrink-0 flex-wrap justify-end">
            <span
              v-if="group.runningCount > 0"
              class="inline-flex items-center gap-1 text-[11px] font-medium px-2 py-0.5 rounded-full border"
              style="background: var(--ok-soft); border-color: var(--ok-border); color: var(--ok)"
            >
              <span class="w-1.5 h-1.5 rounded-full" style="background: var(--ok)" />
              <span>{{ group.runningCount }} 执行中</span>
            </span>
            <span
              v-if="group.attentionCount > 0"
              class="text-[11px] font-medium px-2 py-0.5 rounded-full border"
              style="background: var(--warn-soft); border-color: var(--warn-border); color: var(--warn)"
            >
              {{ group.attentionCount }} 待关注
            </span>
            <span
              v-if="group.allCompleted"
              class="inline-flex items-center gap-1 font-mono-num text-[11px] font-medium px-2 py-0.5 rounded-full border"
              style="background: var(--ok-soft); border-color: var(--ok-border); color: var(--ok)"
            >
              <Icon name="check" :size="11" />
              <span>{{ group.doneCount }}/{{ group.activeWorkCount }} 已完成</span>
            </span>
            <span
              v-else-if="group.activeWorkCount > 0"
              class="font-mono-num text-[11px] px-2 py-0.5 rounded-full border"
              style="background: var(--bg-subtle); border-color: var(--border); color: var(--text-secondary)"
            >
              {{ group.doneCount }}/{{ group.activeWorkCount }} 已完成
            </span>
            <span
              class="font-mono-num text-[11px] px-1.5 py-0.5 rounded"
              style="color: var(--text-muted)"
            >
              {{ group.items.length }} 项
            </span>
          </div>

          <!-- 极简底部进度细线 -->
          <span
            v-if="group.activeWorkCount > 0 && !group.isSystem"
            class="absolute left-0 right-0 bottom-0 h-[2px]"
            style="background: var(--border)"
          >
            <span
              class="block h-full transition-[width]"
              :style="{
                width: `${group.progressPct}%`,
                background: group.allCompleted ? 'var(--ok)' : 'var(--accent)',
              }"
            />
          </span>
        </button>

        <!-- 分组内例程列表（折叠时用 v-if 彻底卸载 DOM，显著降低前台布局与内存开销） -->
        <div
          v-if="!isGroupCollapsed(group.key)"
          class="divide-y border-t"
          style="border-color: var(--border)"
        >
          <div
            v-for="item in group.items"
            :key="item.id"
            class="cv-routine-row px-4 py-3 flex flex-col sm:flex-row sm:items-center justify-between gap-3 transition-opacity"
            :class="{ 'opacity-70': getStatusMeta(effectiveRoutineStatus(item)).muted }"
            style="border-color: var(--border)"
          >
            <!-- 左侧信息区（点击打开详情与配置抽屉） -->
            <div
              class="min-w-0 flex-1 cursor-pointer group"
              @click="selectedRoutineId = item.id"
            >
              <div class="flex flex-wrap items-center gap-1.5">
                <span
                  class="font-semibold text-[14px] group-hover:underline"
                  style="color: var(--text-primary)"
                >
                  {{ item.name }}
                </span>
                <span
                  class="font-mono-num text-[11px] px-1.5 py-0.5 rounded"
                  style="background: var(--bg-subtle); color: var(--text-muted)"
                >
                  {{ item.id }}
                </span>

                <!-- 正交维度徽章：按入口分组时突出周期；按周期分组时突出游戏入口 -->
                <span
                  v-if="groupBy === 'category'"
                  class="text-[11px] font-medium px-1.5 py-0.5 rounded border"
                  :style="{
                    background: getCadenceMeta(resolveRoutineCadence(item)).bg,
                    borderColor: getCadenceMeta(resolveRoutineCadence(item)).border,
                    color: getCadenceMeta(resolveRoutineCadence(item)).color,
                  }"
                >
                  {{ getCadenceMeta(resolveRoutineCadence(item)).label }}
                </span>
                <span
                  v-else
                  class="text-[11px] px-1.5 py-0.5 rounded border"
                  style="border-color: var(--border); color: var(--text-secondary)"
                >
                  {{ getCategoryMeta(resolveRoutineCategory(item)).shortLabel }}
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
                    :style="{ background: getStatusMeta(effectiveRoutineStatus(item)).dot }"
                  />
                  <span>{{ formatStatusBadgeText(item) }}</span>
                </span>

                <span
                  v-if="shouldShowWindowHint(item)"
                  class="text-[11px]"
                  style="color: var(--text-muted)"
                >
                  {{ resolveRoutineWindowHint(item) }}
                </span>

                <span
                  v-if="item.progress?.items && item.progress.items.length > 0"
                  class="font-mono-num text-[11px] px-1.5 py-0.5 rounded border"
                  style="background: var(--accent-soft); border-color: var(--accent-border); color: var(--accent)"
                >
                  {{ item.progress.items.length }} 项明细
                </span>

                <span
                  v-if="INLINE_CONFIG_ROUTINE_IDS.has(item.id)"
                  class="text-[10.5px] font-medium px-1.5 py-0.5 rounded border"
                  style="background: var(--bg-subtle); border-color: var(--border-strong); color: var(--text-secondary)"
                >
                  可配策略
                </span>
              </div>

              <!-- 1 行实时进度摘要或玩法简介 -->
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
              <p
                v-else
                class="mt-1 text-[12px] leading-relaxed flex flex-wrap items-center gap-x-2 gap-y-0.5"
                style="color: var(--text-secondary)"
              >
                <span>{{ item.description }}</span>
                <span
                  v-if="item.last_run_at"
                  class="font-mono-num text-[11px]"
                  style="color: var(--text-muted)"
                >
                  · 上次 {{ item.last_run_at }}
                </span>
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

      <!-- 4. 底部「未开放 / 已终结」默认折叠抽屉（消除未解锁高等级功能的视觉噪音） -->
      <section
        v-if="splitInactiveToDrawer && inactiveDrawerCounts.total > 0"
        class="surface-panel overflow-hidden"
        style="border-style: dashed"
      >
        <button
          type="button"
          class="w-full px-4 py-3 flex items-center justify-between gap-3 text-left cursor-pointer hover:bg-[var(--bg-subtle)] transition-colors"
          :aria-expanded="inactiveDrawerExpanded"
          @click="inactiveDrawerExpanded = !inactiveDrawerExpanded"
        >
          <div class="flex items-center gap-2.5 min-w-0">
            <Icon
              name="chevron-down"
              :size="15"
              class="shrink-0 transition-transform duration-150"
              :class="{ '-rotate-90': !inactiveDrawerExpanded }"
              style="color: var(--text-muted)"
            />
            <span class="font-semibold text-[13.5px]" style="color: var(--text-secondary)">
              未开放 / 已终结（{{ inactiveDrawerCounts.total }} 项）
            </span>
            <span class="hidden sm:inline text-[12px]" style="color: var(--text-muted)">
              默认沉底折叠 · 未开放 {{ inactiveDrawerCounts.notOpen }} · 已终结 {{ inactiveDrawerCounts.ended }}
            </span>
          </div>
          <span class="text-[12px] shrink-0" style="color: var(--text-muted)">
            {{ inactiveDrawerExpanded ? '点击收起' : '展开查看' }}
          </span>
        </button>

        <div
          v-if="inactiveDrawerExpanded"
          class="divide-y border-t"
          style="border-color: var(--border)"
        >
          <div
            v-for="item in inactiveDrawerItems"
            :key="item.id"
            class="cv-routine-row px-4 py-2.5 flex flex-col sm:flex-row sm:items-center justify-between gap-2.5 opacity-80"
            style="border-color: var(--border)"
          >
            <div class="min-w-0 flex-1 cursor-pointer group" @click="selectedRoutineId = item.id">
              <div class="flex flex-wrap items-center gap-1.5">
                <span class="font-medium text-[13.5px] group-hover:underline" style="color: var(--text-primary)">
                  {{ item.name }}
                </span>
                <span class="font-mono-num text-[11px] px-1.5 py-0.5 rounded" style="background: var(--bg-subtle); color: var(--text-muted)">
                  {{ item.id }}
                </span>
                <span class="text-[11px] px-1.5 py-0.5 rounded border" style="border-color: var(--border); color: var(--text-muted)">
                  {{ getCategoryMeta(resolveRoutineCategory(item)).shortLabel }} · {{ getCadenceMeta(resolveRoutineCadence(item)).shortLabel }}
                </span>
                <span
                  class="inline-flex items-center gap-1 text-[11px] font-medium px-2 py-0.5 rounded-full border"
                  :style="{
                    background: getStatusMeta(effectiveRoutineStatus(item)).bg,
                    borderColor: getStatusMeta(effectiveRoutineStatus(item)).border,
                    color: getStatusMeta(effectiveRoutineStatus(item)).color,
                  }"
                >
                  <span>{{ formatStatusBadgeText(item) }}</span>
                </span>
              </div>
              <div class="mt-1 text-[12px]" style="color: var(--text-muted)">
                {{ item.progress?.summary || item.reason || item.description }}
              </div>
            </div>

            <div class="flex items-center justify-end gap-2 shrink-0">
              <button
                type="button"
                class="btn-secondary !min-h-[30px] !px-2.5 !text-[12px]"
                @click="selectedRoutineId = item.id"
              >
                详情
              </button>
              <button
                type="button"
                role="switch"
                :aria-checked="item.enabled"
                :aria-label="`切换 ${item.name}`"
                :disabled="Boolean(busyMap[`toggle:${item.id}`])"
                class="relative inline-flex items-center w-10 h-5.5 rounded-full border transition-colors cursor-pointer shrink-0"
                :style="
                  item.enabled
                    ? { background: 'var(--accent)', borderColor: 'var(--accent)' }
                    : { background: 'var(--bg-subtle)', borderColor: 'var(--border-strong)' }
                "
                @click="handleToggle(item)"
              >
                <span
                  class="inline-block w-3.5 h-3.5 rounded-full bg-white transition-transform"
                  :class="item.enabled ? 'translate-x-5' : 'translate-x-0.5'"
                />
              </button>
            </div>
          </div>
        </div>
      </section>
    </div>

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
