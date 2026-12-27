<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import Icon from '@/components/Icon.vue'
import { ApiError } from '@/lib/api'
import {
  formatCacheRemaining,
  formatShortTimestamp,
  readCachedRoleCultivation,
  readCachedRoleTeamSystems,
  writeCachedRoleCultivation,
  writeCachedRoleTeamSystems,
} from '@/lib/inspectorCache'
import { getClientForNode } from '@/stores/nodes'
import { pushToast } from '@/stores/toast'
import type {
  CultivationItem,
  CultivationModuleCard,
  RoleCultivationSnapshot,
  RolePartnerSummary,
  RoleTeamSystemsSnapshot,
} from '@/types/api'

const props = defineProps<{
  mode: 'cultivation' | 'team'
  nodeId: string
  roleId: string
  playerRoleId: number
  partners: RolePartnerSummary[]
}>()

const emit = defineEmits<{
  'select-partner': [partner: RolePartnerSummary]
}>()

const loading = ref(false)
const loadError = ref('')
const cultSnap = ref<RoleCultivationSnapshot | null>(null)
const teamSnap = ref<RoleTeamSystemsSnapshot | null>(null)
const cacheStatus = ref<{
  source: 'local' | 'server_cache' | 'live'
  cachedAt: number
  expiresAt: number
  staleFallback: boolean
} | null>(null)

const selectedGroup = ref<string>('all')
const searchText = ref('')
const expandedItemsMap = reactive<Record<string, boolean>>({})
const unopenedExpanded = ref(false)

const CULT_GROUPS = [
  { id: 'equip', label: '装备与器物', dot: '#D97706' },
  { id: 'inner', label: '内修与灵宝', dot: '#2563EB' },
  { id: 'advanced', label: '进阶与元神', dot: '#9333EA' },
  { id: 'main_exclusive', label: '主角专属', dot: '#0D9488' },
] as const

const TEAM_GROUPS = [
  { id: 'team_shared', label: '全队共享养成', dot: '#0D9488' },
  { id: 'team_assign', label: '队伍穿戴分配', dot: '#D97706' },
] as const

const activePartners = computed<RolePartnerSummary[]>(() => {
  if (cultSnap.value?.partners && cultSnap.value.partners.length > 0) {
    return cultSnap.value.partners
  }
  return props.partners || []
})

const allModules = computed<CultivationModuleCard[]>(() => {
  if (props.mode === 'cultivation') {
    return cultSnap.value?.modules || []
  }
  return teamSnap.value?.modules || []
})

const activeModules = computed(() => allModules.value.filter((m) => m.status === 'ok'))
const unopenedModules = computed(() => allModules.value.filter((m) => m.status !== 'ok'))

const availableGroups = computed(() => {
  const defs = props.mode === 'cultivation' ? CULT_GROUPS : TEAM_GROUPS
  return defs.filter((g) => activeModules.value.some((m) => m.group === g.id))
})

function matchesSearch(m: CultivationModuleCard, q: string): boolean {
  if (!q) return true
  if (m.name.toLowerCase().includes(q) || m.summary.toLowerCase().includes(q) || (m.badge || '').toLowerCase().includes(q)) {
    return true
  }
  if ((m.metrics || []).some((mt) => mt.label.toLowerCase().includes(q) || mt.value.toLowerCase().includes(q))) {
    return true
  }
  if (
    (m.sub_sections || []).some(
      (sec) =>
        sec.title.toLowerCase().includes(q) ||
        (sec.summary || '').toLowerCase().includes(q) ||
        (sec.pills || []).some((p) => p.text.toLowerCase().includes(q)),
    )
  ) {
    return true
  }
  if (
    (m.items || []).some(
      (it) =>
        it.title.toLowerCase().includes(q) ||
        (it.detail || '').toLowerCase().includes(q) ||
        (it.base_attrs || []).some((a) => a.toLowerCase().includes(q)) ||
        (it.attr_pills || []).some((p) => p.text.toLowerCase().includes(q)),
    )
  ) {
    return true
  }
  return false
}

// 封灵属性 7 色阶配色（白 / 绿 / 蓝 / 紫 / 金 / 橙 / 红），兼顾深浅双主题可读性
function attrPillPalette(color?: string): { bg: string; border: string; text: string; dot: string } {
  switch (color) {
    case 'white':
      return {
        bg: 'rgba(148, 163, 184, 0.10)',
        border: 'rgba(148, 163, 184, 0.40)',
        text: 'var(--text-primary)',
        dot: '#e2e8f0',
      }
    case 'green':
      return {
        bg: 'rgba(34, 197, 94, 0.12)',
        border: 'rgba(34, 197, 94, 0.42)',
        text: '#22c55e',
        dot: '#22c55e',
      }
    case 'blue':
      return {
        bg: 'rgba(14, 165, 233, 0.12)',
        border: 'rgba(14, 165, 233, 0.42)',
        text: '#0ea5e9',
        dot: '#0ea5e9',
      }
    case 'purple':
      return {
        bg: 'rgba(168, 85, 247, 0.13)',
        border: 'rgba(168, 85, 247, 0.45)',
        text: '#a855f7',
        dot: '#a855f7',
      }
    case 'gold':
      return {
        bg: 'rgba(234, 179, 8, 0.14)',
        border: 'rgba(234, 179, 8, 0.48)',
        text: '#eab308',
        dot: '#eab308',
      }
    case 'orange':
      return {
        bg: 'rgba(249, 115, 22, 0.15)',
        border: 'rgba(249, 115, 22, 0.52)',
        text: '#f97316',
        dot: '#f97316',
      }
    case 'red':
      return {
        bg: 'rgba(239, 68, 68, 0.15)',
        border: 'rgba(239, 68, 68, 0.50)',
        text: '#ef4444',
        dot: '#ef4444',
      }
    case 'muted':
      return {
        bg: 'var(--bg-subtle)',
        border: 'var(--border)',
        text: 'var(--text-muted)',
        dot: 'var(--text-muted)',
      }
    default:
      return {
        bg: 'var(--bg-surface)',
        border: 'var(--border)',
        text: 'var(--text-primary)',
        dot: 'var(--text-muted)',
      }
  }
}

function attrPillStyle(color?: string) {
  const p = attrPillPalette(color)
  return {
    background: p.bg,
    borderColor: p.border,
    color: p.text,
  }
}

const filteredActiveModules = computed(() => {
  const q = searchText.value.trim().toLowerCase()
  return activeModules.value.filter((m) => {
    if (selectedGroup.value !== 'all' && m.group !== selectedGroup.value) {
      return false
    }
    return matchesSearch(m, q)
  })
})

const groupedActiveModules = computed(() => {
  const defs = props.mode === 'cultivation' ? CULT_GROUPS : TEAM_GROUPS
  const knownIds = new Set<string>(defs.map((d) => d.id))
  const out: Array<{ id: string; label: string; dot: string; modules: CultivationModuleCard[] }> = defs
    .map((g) => ({
      ...g,
      modules: filteredActiveModules.value.filter((m) => m.group === g.id),
    }))
    .filter((g) => g.modules.length > 0)
  const fallback = filteredActiveModules.value.filter((m) => !knownIds.has(m.group))
  if (fallback.length > 0) {
    out.push({
      id: 'other',
      label: props.mode === 'team' ? '其他全队系统' : '其他养成',
      dot: 'var(--accent)',
      modules: fallback,
    })
  }
  return out
})

const cacheBadgeLabel = computed(() => {
  const cs = cacheStatus.value
  if (!cs) return ''
  if (cs.staleFallback) return `离线缓存已过期 · ${formatShortTimestamp(cs.cachedAt)}`
  const rem = formatCacheRemaining(cs.expiresAt)
  if (cs.source === 'live') return `实时同步 · 缓存剩 ${rem}`
  return `缓存于 ${formatShortTimestamp(cs.cachedAt)} · 剩 ${rem}`
})

function toneStyle(tone?: string): Record<string, string> {
  switch (tone) {
    case 'ok':
      return { background: 'var(--ok-soft)', borderColor: 'var(--ok-border)', color: 'var(--ok)' }
    case 'accent':
      return { background: 'var(--accent-soft)', borderColor: 'var(--accent-border)', color: 'var(--accent)' }
    case 'warn':
      return { background: 'var(--warn-soft)', borderColor: 'var(--warn-border)', color: 'var(--warn)' }
    default:
      return { background: 'var(--bg-subtle)', borderColor: 'var(--border)', color: 'var(--text-secondary)' }
  }
}

function qualityAccent(q?: number): string {
  if (!q || q <= 1) return 'var(--border-strong)'
  if (q === 2) return '#10B981' // 绿
  if (q === 3) return '#3B82F6' // 蓝
  if (q === 4) return '#A855F7' // 紫
  if (q === 5) return '#F59E0B' // 橙/金
  if (q >= 6 && q <= 8) return '#EF4444' // 红 / 天命
  return '#EC4899' // 天道 / 极品
}

function deployLabel(state: string, isMain: boolean): string {
  if (isMain) return '主角'
  if (state === 'active') return '上阵'
  if (state === 'replace') return '替补'
  return '闲置'
}

function deployBadgeStyle(state: string, isMain: boolean): Record<string, string> {
  if (isMain) return toneStyle('accent')
  if (state === 'active') return toneStyle('ok')
  if (state === 'replace') return toneStyle('warn')
  return toneStyle('muted')
}

function visibleItems(m: CultivationModuleCard): CultivationItem[] {
  const list = m.items || []
  if (expandedItemsMap[m.key] || list.length <= 6) return list
  return list.slice(0, 6)
}

function scrollToModule(key: string) {
  const el = document.getElementById(`cult-card-${key}`)
  if (el) {
    el.scrollIntoView({ behavior: 'smooth', block: 'center' })
  }
}

async function fetchData(forceRefresh = false) {
  const roleId = props.roleId
  const nodeId = props.nodeId
  if (!roleId || !nodeId) {
    cultSnap.value = null
    teamSnap.value = null
    cacheStatus.value = null
    return
  }

  if (props.mode === 'cultivation') {
    const cached = readCachedRoleCultivation(nodeId, roleId, props.playerRoleId)
    if (!forceRefresh && cached && !cached.expired) {
      cultSnap.value = cached.data
      cacheStatus.value = { source: 'local', cachedAt: cached.cachedAt, expiresAt: cached.expiresAt, staleFallback: false }
      loadError.value = ''
      return
    }
    if (!forceRefresh && cached && cached.expired) {
      cultSnap.value = cached.data
      cacheStatus.value = { source: 'local', cachedAt: cached.cachedAt, expiresAt: cached.expiresAt, staleFallback: true }
    } else if (!forceRefresh) {
      cultSnap.value = null
    }
  } else {
    const cached = readCachedRoleTeamSystems(nodeId, roleId)
    if (!forceRefresh && cached && !cached.expired) {
      teamSnap.value = cached.data
      cacheStatus.value = { source: 'local', cachedAt: cached.cachedAt, expiresAt: cached.expiresAt, staleFallback: false }
      loadError.value = ''
      return
    }
    if (!forceRefresh && cached && cached.expired) {
      teamSnap.value = cached.data
      cacheStatus.value = { source: 'local', cachedAt: cached.cachedAt, expiresAt: cached.expiresAt, staleFallback: true }
    } else if (!forceRefresh) {
      teamSnap.value = null
    }
  }

  loading.value = true
  loadError.value = ''
  try {
    const client = getClientForNode(nodeId)
    if (props.mode === 'cultivation') {
      const snap = await client.getRoleCultivation(roleId, props.playerRoleId > 0 ? props.playerRoleId : undefined, forceRefresh)
      cultSnap.value = snap
      const timing = writeCachedRoleCultivation(nodeId, roleId, props.playerRoleId, snap)
      cacheStatus.value = {
        source: snap.from_cache ? 'server_cache' : 'live',
        cachedAt: timing.cachedAt,
        expiresAt: timing.expiresAt,
        staleFallback: false,
      }
      if (forceRefresh) {
        pushToast(`已刷新「${snap.partner_name}」全量养成状态（缓存 1 天）`, 'ok', 2800)
      }
    } else {
      const snap = await client.getRoleTeamSystems(roleId, forceRefresh)
      teamSnap.value = snap
      const timing = writeCachedRoleTeamSystems(nodeId, roleId, snap)
      cacheStatus.value = {
        source: snap.from_cache ? 'server_cache' : 'live',
        cachedAt: timing.cachedAt,
        expiresAt: timing.expiresAt,
        staleFallback: false,
      }
      if (forceRefresh) {
        pushToast(`已刷新「${snap.character_name}」全队共享系统（缓存 1 天）`, 'ok', 2800)
      }
    }
  } catch (err) {
    const msg = err instanceof ApiError || err instanceof Error ? err.message : '拉取养成状态失败'
    const hasStale = props.mode === 'cultivation' ? Boolean(cultSnap.value) : Boolean(teamSnap.value)
    loadError.value = hasStale ? `${msg}（当前展示上次缓存快照）` : msg
  } finally {
    loading.value = false
  }
}

watch(
  () => [props.mode, props.nodeId, props.roleId, props.playerRoleId],
  () => {
    selectedGroup.value = 'all'
    void fetchData(false)
  },
  { immediate: true },
)
</script>

<template>
  <div class="flex flex-col gap-3.5">
    <!-- 顶部操作与缓存状态条 -->
    <section class="surface-panel p-3.5 flex flex-col gap-3">
      <div class="flex flex-wrap items-center justify-between gap-2.5">
        <div class="flex flex-wrap items-center gap-2 min-w-0">
          <span class="font-semibold text-[14px]" style="color: var(--text-primary)">
            {{
              mode === 'cultivation'
                ? `${cultSnap?.partner_name || '当前角色'} · 全量养成状态`
                : `${teamSnap?.character_name || roleId} · 全队共享养成`
            }}
          </span>
          <span
            v-if="allModules.length > 0"
            class="font-mono-num text-[11px] px-2 py-0.5 rounded-full border"
            :style="toneStyle('ok')"
          >
            已激活 {{ activeModules.length }} / {{ allModules.length }} 项
          </span>
          <span
            v-if="mode === 'cultivation' && cultSnap?.is_main_role"
            class="text-[11px] px-2 py-0.5 rounded-full border"
            :style="toneStyle('accent')"
          >
            含主角专属模块
          </span>
        </div>

        <div class="flex flex-wrap items-center gap-2 shrink-0">
          <span
            v-if="cacheBadgeLabel"
            class="font-mono-num text-[11px] px-2 py-1 rounded-md border"
            :style="
              cacheStatus?.staleFallback
                ? toneStyle('warn')
                : cacheStatus?.source === 'live'
                  ? toneStyle('ok')
                  : toneStyle('muted')
            "
          >
            {{ cacheBadgeLabel }}
          </span>
          <button
            type="button"
            class="btn-primary !min-h-[34px] !px-3 !text-[12.5px]"
            :disabled="loading || !roleId"
            title="强制从游戏服实时拉取全部养成状态并更新 1 天缓存（100% 只读）"
            @click="void fetchData(true)"
          >
            <Icon name="refresh" :size="14" :class="{ 'animate-spin': loading }" />
            <span>{{ loading ? '拉取中...' : '实时刷新' }}</span>
          </button>
        </div>
      </div>

      <!-- 角色养成模式：主角与伙伴切换条 -->
      <div
        v-if="mode === 'cultivation' && activePartners.length > 1"
        class="pt-2.5 border-t flex flex-col gap-2"
        style="border-color: var(--border)"
      >
        <div class="flex items-center justify-between gap-2 text-[11.5px]">
          <span class="font-medium" style="color: var(--text-secondary)">
            主角与伙伴切换（共 {{ activePartners.length }} 位）
          </span>
          <span style="color: var(--text-muted)">点击任意角色查看其装备、橙装、五行、血脉、金丹、命格与渡劫</span>
        </div>
        <div class="flex flex-wrap gap-1.5">
          <button
            v-for="p in activePartners"
            :key="p.player_role_id"
            type="button"
            class="min-h-[30px] px-2.5 py-1 rounded-lg border text-[12px] font-medium cursor-pointer inline-flex items-center gap-1.5 transition-colors"
            :style="
              (cultSnap ? p.player_role_id === cultSnap.selected_player_role_id : (playerRoleId === 0 ? p.is_main : p.player_role_id === playerRoleId))
                ? { background: 'var(--accent-soft)', borderColor: 'var(--accent)', color: 'var(--accent)' }
                : { background: 'var(--bg-elevated)', borderColor: 'var(--border)', color: 'var(--text-secondary)' }
            "
            @click="emit('select-partner', p)"
          >
            <span
              class="text-[10px] px-1.5 py-0.2 rounded border"
              :style="deployBadgeStyle(p.deploy_state, p.is_main)"
            >
              {{ deployLabel(p.deploy_state, p.is_main) }}
            </span>
            <span>{{ p.name }}</span>
            <span class="font-mono-num text-[11px] opacity-70">Lv.{{ p.level }}</span>
          </button>
        </div>
      </div>

      <!-- 摘要快跳条（一眼总览所有已激活模块的阶位/数量，点击直达） -->
      <div
        v-if="activeModules.length > 0"
        class="pt-2.5 border-t flex flex-wrap gap-1.5"
        style="border-color: var(--border)"
      >
        <button
          v-for="m in activeModules"
          :key="`jump-${m.key}`"
          type="button"
          class="px-2.5 py-1 rounded-md border text-[11.5px] cursor-pointer inline-flex items-center gap-1.5 hover:opacity-90 transition-opacity"
          style="background: var(--bg-subtle); border-color: var(--border); color: var(--text-primary)"
          @click="scrollToModule(m.key)"
        >
          <span class="opacity-80">{{ m.name }}</span>
          <span class="font-mono-num font-semibold" style="color: var(--accent)">{{ m.badge || '已激活' }}</span>
        </button>
      </div>

      <!-- 分组筛选 + 搜索框 -->
      <div
        v-if="allModules.length > 0"
        class="pt-2.5 border-t flex flex-col sm:flex-row sm:items-center justify-between gap-2"
        style="border-color: var(--border)"
      >
        <div v-if="availableGroups.length > 0" class="flex flex-wrap items-center gap-1.5">
          <button
            type="button"
            class="min-h-[30px] px-2.5 rounded-md border text-[12px] font-medium cursor-pointer"
            :style="selectedGroup === 'all' ? toneStyle('accent') : toneStyle('muted')"
            @click="selectedGroup = 'all'"
          >
            全部 ({{ activeModules.length }})
          </button>
          <button
            v-for="g in availableGroups"
            :key="g.id"
            type="button"
            class="min-h-[30px] px-2.5 rounded-md border text-[12px] font-medium cursor-pointer inline-flex items-center gap-1.5"
            :style="selectedGroup === g.id ? toneStyle('accent') : toneStyle('muted')"
            @click="selectedGroup = g.id"
          >
            <span class="w-1.5 h-1.5 rounded-full" :style="{ background: g.dot }" />
            <span>{{ g.label }}</span>
          </button>
        </div>

        <div class="relative flex-1 sm:max-w-[280px]">
          <Icon
            name="search"
            :size="14"
            class="absolute left-2.5 top-1/2 -translate-y-1/2 pointer-events-none"
            style="color: var(--text-muted)"
          />
          <input
            v-model="searchText"
            type="text"
            class="field-input !min-h-[32px] !pl-8 !text-[12px] w-full"
            placeholder="搜索五行、血脉、金丹、橙装、命格..."
          />
        </div>
      </div>

      <!-- 一键速览定位胶囊条（点击直达对应养成卡片） -->
      <div
        v-if="activeModules.length > 0"
        class="pt-2 border-t flex flex-wrap items-center gap-1.5"
        style="border-color: var(--border)"
      >
        <button
          v-for="m in activeModules"
          :key="`quick-${m.key}`"
          type="button"
          class="px-2 py-0.5 rounded-md border text-[11px] cursor-pointer inline-flex items-center gap-1 transition-colors hover:opacity-90"
          style="background: var(--bg-subtle); border-color: var(--border); color: var(--text-secondary)"
          @click="scrollToModule(m.key)"
        >
          <span style="color: var(--text-primary)">{{ m.name }}</span>
          <span v-if="m.badge" class="font-mono-num" style="color: var(--accent)">{{ m.badge }}</span>
        </button>
      </div>
    </section>

    <!-- 错误提示 -->
    <div
      v-if="loadError"
      class="p-3.5 rounded-xl border flex flex-wrap items-center justify-between gap-3"
      style="background: var(--danger-soft); border-color: var(--danger-border); color: var(--danger)"
    >
      <div class="flex items-center gap-2 text-[12.5px] font-medium">
        <Icon name="alert" :size="15" />
        <span>{{ loadError }}</span>
      </div>
      <button type="button" class="btn-secondary !min-h-[30px] !text-[12px]" @click="void fetchData(true)">
        重试
      </button>
    </div>

    <!-- 首次拉取占位 -->
    <div
      v-if="loading && allModules.length === 0"
      class="surface-panel p-10 flex flex-col items-center justify-center gap-2.5 text-center"
    >
      <Icon name="refresh" :size="22" class="animate-spin" style="color: var(--accent)" />
      <p class="text-[13px] font-medium" style="color: var(--text-secondary)">
        {{
          mode === 'cultivation'
            ? '正在只读拉取装备、橙装、五行、血脉、金丹、命格、渡劫、丹药等全量养成数据...'
            : '正在只读拉取龙珠、法宝、坐骑、奇术、兵法、功法、幻兽、灵结之渊等全队系统...'
        }}
      </p>
      <p class="text-[11.5px]" style="color: var(--text-muted)">
        首次实时拉取需数秒，完成后将自动本地缓存 1 天，后续切换秒开
      </p>
    </div>

    <!-- 分组模块卡片网格 -->
    <template v-for="grp in groupedActiveModules" :key="grp.id">
      <div class="flex flex-col gap-2.5">
        <div class="flex items-center gap-2 px-1">
          <span class="w-2 h-2 rounded-full" :style="{ background: grp.dot }" />
          <h3 class="text-[13.5px] font-semibold" style="color: var(--text-primary)">{{ grp.label }}</h3>
          <span class="font-mono-num text-[11px]" style="color: var(--text-muted)">{{ grp.modules.length }} 项</span>
        </div>

        <div class="grid grid-cols-1 xl:grid-cols-2 gap-3">
          <article
            v-for="m in grp.modules"
            :id="`cult-card-${m.key}`"
            :key="m.key"
            class="surface-panel p-4 flex flex-col gap-3"
          >
            <!-- 卡片头部 -->
            <div class="flex items-start justify-between gap-2">
              <div class="min-w-0">
                <div class="flex flex-wrap items-center gap-2">
                  <h4 class="font-semibold text-[14px]" style="color: var(--text-primary)">{{ m.name }}</h4>
                  <span
                    v-if="m.badge"
                    class="font-mono-num text-[11px] font-semibold px-2 py-0.5 rounded-full border"
                    :style="toneStyle('accent')"
                  >
                    {{ m.badge }}
                  </span>
                </div>
                <p class="mt-1 text-[12px] leading-relaxed" style="color: var(--text-secondary)">
                  {{ m.summary }}
                </p>
              </div>
            </div>

            <!-- 指标瓷砖 -->
            <div
              v-if="m.metrics && m.metrics.length > 0"
              class="grid grid-cols-2 sm:grid-cols-3 gap-2"
            >
              <div
                v-for="(mt, idx) in m.metrics"
                :key="`${m.key}-mt-${idx}`"
                class="rounded-lg border px-2.5 py-2"
                style="background: var(--bg-subtle); border-color: var(--border)"
              >
                <div class="text-[10.5px] truncate" style="color: var(--text-muted)">{{ mt.label }}</div>
                <div
                  class="mt-0.5 font-mono-num text-[13px] font-semibold truncate"
                  :style="{
                    color:
                      mt.tone === 'accent'
                        ? 'var(--accent)'
                        : mt.tone === 'ok'
                          ? 'var(--ok)'
                          : mt.tone === 'warn'
                            ? 'var(--warn)'
                            : 'var(--text-primary)',
                  }"
                  :title="mt.value"
                >
                  {{ mt.value }}
                </div>
              </div>
            </div>

            <!-- 结构化子区（如封灵共鸣、已激活精魄状态） -->
            <div v-if="m.sub_sections && m.sub_sections.length > 0" class="flex flex-col gap-2">
              <div
                v-for="(sec, sIdx) in m.sub_sections"
                :key="`${m.key}-sec-${sIdx}`"
                class="rounded-lg border px-3 py-2.5 space-y-1.5"
                style="background: var(--bg-subtle); border-color: var(--border)"
              >
                <div class="flex flex-wrap items-center justify-between gap-2">
                  <div class="flex items-center gap-2 min-w-0">
                    <span class="text-[12px] font-semibold" style="color: var(--text-primary)">{{ sec.title }}</span>
                    <span
                      v-if="sec.summary"
                      class="text-[11px] truncate hidden sm:inline"
                      style="color: var(--text-muted)"
                      :title="sec.summary"
                    >
                      {{ sec.summary }}
                    </span>
                  </div>
                  <span
                    v-if="sec.badge"
                    class="font-mono-num text-[11px] font-medium px-2 py-0.5 rounded border shrink-0"
                    :style="toneStyle('accent')"
                  >
                    {{ sec.badge }}
                  </span>
                </div>
                <div v-if="sec.pills && sec.pills.length > 0" class="flex flex-wrap gap-1.5">
                  <span
                    v-for="(pill, pIdx) in sec.pills"
                    :key="`${m.key}-sec-${sIdx}-p-${pIdx}`"
                    class="inline-flex items-center gap-1.5 font-mono-num text-[11px] font-medium px-2 py-0.5 rounded-md border"
                    :style="attrPillStyle(pill.color)"
                    :title="pill.hint || (pill.color && pill.color !== 'muted' && pill.color_label ? `${pill.color_label}色${pill.is_max ? ' · 满' : ''}` : undefined)"
                  >
                    <span
                      v-if="pill.color && pill.color !== 'muted'"
                      class="w-1.5 h-1.5 rounded-full shrink-0"
                      :style="{ background: attrPillPalette(pill.color).dot }"
                    />
                    <span>{{ pill.text }}</span>
                    <span
                      v-if="pill.is_max"
                      class="text-[9.5px] px-1 rounded font-semibold"
                      :style="{ background: pill.color && pill.color !== 'muted' ? 'rgba(255,255,255,0.14)' : 'var(--bg-subtle)' }"
                    >
                      满
                    </span>
                  </span>
                </div>
              </div>
            </div>

            <!-- 明细条目列表 -->
            <div v-if="m.items && m.items.length > 0" class="flex flex-col gap-1.5">
              <div
                v-for="(it, idx) in visibleItems(m)"
                :key="`${m.key}-it-${idx}`"
                class="rounded-lg border px-3 py-2 flex items-start justify-between gap-2.5"
                :style="{
                  background: 'var(--bg-elevated)',
                  borderColor: 'var(--border)',
                  borderLeftWidth: it.quality && it.quality >= 2 ? '3px' : '1px',
                  borderLeftColor: it.quality && it.quality >= 2 ? qualityAccent(it.quality) : 'var(--border)',
                }"
              >
                <div class="min-w-0 flex-1">
                  <div class="flex flex-wrap items-center gap-1.5">
                    <span class="text-[12.5px] font-medium" style="color: var(--text-primary)">{{ it.title }}</span>
                    <span
                      v-if="it.subtitle"
                      class="text-[11px] px-1.5 py-0.2 rounded"
                      style="background: var(--bg-subtle); color: var(--text-muted)"
                    >
                      {{ it.subtitle }}
                    </span>
                  </div>
                  <!-- 装备自身基础属性（与精魄/洗练属性分层展示） -->
                  <div v-if="it.base_attrs && it.base_attrs.length > 0" class="mt-1.5 flex flex-wrap items-center gap-1.5">
                    <span
                      v-if="it.base_attrs_label"
                      class="text-[10.5px] font-medium shrink-0"
                      style="color: var(--text-muted)"
                    >
                      {{ it.base_attrs_label }}
                    </span>
                    <span
                      v-for="(ba, bIdx) in it.base_attrs"
                      :key="`${m.key}-it-${idx}-ba-${bIdx}`"
                      class="font-mono-num text-[11px] px-2 py-0.5 rounded-md border"
                      style="background: var(--bg-surface); border-color: var(--border); color: var(--text-primary)"
                    >
                      {{ ba }}
                    </span>
                  </div>

                  <!-- 带色阶的精魄 / 封灵属性 -->
                  <div
                    v-if="(it.attr_pills && it.attr_pills.length > 0) || it.attr_pills_empty_hint"
                    class="mt-1.5 flex flex-wrap items-center gap-1.5"
                  >
                    <span
                      v-if="it.attr_pills_label"
                      class="text-[10.5px] font-medium shrink-0"
                      style="color: var(--text-muted)"
                    >
                      {{ it.attr_pills_label }}
                    </span>
                    <template v-if="it.attr_pills && it.attr_pills.length > 0">
                      <span
                        v-for="(pill, aIdx) in it.attr_pills"
                        :key="`${m.key}-it-${idx}-ap-${aIdx}`"
                        class="inline-flex items-center gap-1.5 font-mono-num text-[11px] font-medium px-2 py-0.5 rounded-md border"
                        :style="attrPillStyle(pill.color)"
                        :title="pill.hint || (pill.color && pill.color !== 'muted' && pill.color_label ? `${pill.color_label}色属性${pill.is_max ? '（满值）' : ''}` : undefined)"
                      >
                        <span
                          v-if="pill.color && pill.color !== 'muted'"
                          class="w-1.5 h-1.5 rounded-full shrink-0"
                          :style="{ background: attrPillPalette(pill.color).dot }"
                        />
                        <span
                          v-if="pill.color_label"
                          class="text-[10px] font-semibold opacity-90"
                        >
                          {{ pill.color_label }}
                        </span>
                        <span>{{ pill.text }}</span>
                        <span
                          v-if="pill.is_max"
                          class="text-[9.5px] px-1 rounded font-semibold"
                          :style="{ background: pill.color && pill.color !== 'muted' ? 'rgba(255,255,255,0.14)' : 'var(--bg-subtle)' }"
                        >
                          满
                        </span>
                      </span>
                    </template>
                    <span
                      v-else-if="it.attr_pills_empty_hint"
                      class="text-[11px] px-2 py-0.5 rounded-md border"
                      style="background: var(--bg-subtle); border-color: var(--border); color: var(--text-muted)"
                    >
                      {{ it.attr_pills_empty_hint }}
                    </span>
                  </div>

                  <div
                    v-else-if="!(it.base_attrs && it.base_attrs.length > 0) && it.attrs && it.attrs.length > 0"
                    class="mt-1.5 flex flex-wrap gap-1.5"
                  >
                    <span
                      v-for="(attr, aIdx) in it.attrs"
                      :key="`${m.key}-it-${idx}-a-${aIdx}`"
                      class="font-mono-num text-[11px] px-2 py-0.5 rounded-md border"
                      style="background: var(--bg-surface); border-color: var(--border); color: var(--text-primary)"
                    >
                      {{ attr }}
                    </span>
                  </div>
                  <p
                    v-else-if="!(it.base_attrs && it.base_attrs.length > 0) && it.detail"
                    class="mt-0.5 text-[11.5px] leading-snug break-words"
                    style="color: var(--text-secondary)"
                  >
                    {{ it.detail }}
                  </p>
                </div>
                <span
                  v-if="it.badge"
                  class="font-mono-num text-[11px] font-medium px-2 py-0.5 rounded border shrink-0"
                  :style="toneStyle(it.tone || 'muted')"
                >
                  {{ it.badge }}
                </span>
              </div>

              <button
                v-if="m.items.length > 6"
                type="button"
                class="self-start text-[11.5px] font-medium px-2 py-1 rounded cursor-pointer hover:underline"
                style="color: var(--accent)"
                @click="expandedItemsMap[m.key] = !expandedItemsMap[m.key]"
              >
                {{ expandedItemsMap[m.key] ? '收起多余条目' : `展开全部 ${m.items.length} 条明细` }}
              </button>
            </div>
          </article>
        </div>
      </div>
    </template>

    <!-- 底部沉底抽屉：未开放 / 暂无数据模块 -->
    <section
      v-if="unopenedModules.length > 0"
      class="surface-panel overflow-hidden"
      style="border-style: dashed"
    >
      <button
        type="button"
        class="w-full px-4 py-3 flex items-center justify-between gap-3 text-left cursor-pointer hover:bg-[var(--bg-subtle)] transition-colors"
        @click="unopenedExpanded = !unopenedExpanded"
      >
        <div class="flex items-center gap-2 text-[13px] font-medium" style="color: var(--text-secondary)">
          <Icon
            name="chevron-down"
            :size="14"
            class="transition-transform"
            :class="{ '-rotate-90': !unopenedExpanded }"
          />
          <span>暂未开放 / 暂无数据（{{ unopenedModules.length }} 项）</span>
        </div>
        <span class="text-[11.5px]" style="color: var(--text-muted)">
          {{ unopenedExpanded ? '点击收起' : '展开查看' }}
        </span>
      </button>

      <div
        v-if="unopenedExpanded"
        class="p-3.5 pt-1 border-t grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-2"
        style="border-color: var(--border)"
      >
        <div
          v-for="m in unopenedModules"
          :key="`unopen-${m.key}`"
          class="rounded-lg border px-3 py-2 opacity-75"
          style="background: var(--bg-subtle); border-color: var(--border)"
        >
          <div class="flex items-center justify-between gap-2">
            <span class="text-[12.5px] font-medium" style="color: var(--text-primary)">{{ m.name }}</span>
            <span class="text-[10.5px] px-1.5 py-0.5 rounded" style="background: var(--bg-surface); color: var(--text-muted)">
              {{ m.badge || '未开放' }}
            </span>
          </div>
          <p class="mt-0.5 text-[11px]" style="color: var(--text-muted)">{{ m.note || m.summary }}</p>
        </div>
      </div>
    </section>
  </div>
</template>
