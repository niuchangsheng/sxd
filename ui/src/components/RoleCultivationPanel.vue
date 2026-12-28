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
  CultivationAttrPill,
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

const expandedItemsMap = reactive<Record<string, boolean>>({})
const expandedPillHints = reactive<Record<string, boolean>>({})

function pillHasExtraHint(pill: CultivationAttrPill): boolean {
  const hint = (pill.hint || '').trim()
  if (!hint) return false
  if (hint === (pill.text || '').trim() || hint === (pill.sub_text || '').trim()) return false
  return true
}

function togglePillHint(key: string, pill: CultivationAttrPill) {
  if (!pillHasExtraHint(pill)) return
  expandedPillHints[key] = !expandedPillHints[key]
}

function scrollToModule(key: string) {
  const el = document.getElementById(`cult-card-${key}`)
  if (el) {
    el.scrollIntoView({ behavior: 'smooth', block: 'start' })
  }
}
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

const QUALITY_BORDER_MODULES = new Set([
  'equipment',
  'seal_soul',
  'orange_equipment',
  'sant_weapon',
  'role_magic_weapon',
  'fate',
])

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

// 封灵属性 7 色阶 & 橙装精魄色阶配色，其余模块保持中性统一风格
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

function isCompactModule(m: CultivationModuleCard): boolean {
  return !(m.sub_sections && m.sub_sections.length > 0) && !(m.items && m.items.length > 0)
}

interface ModuleGroupSection {
  id: string
  label: string
  dot: string
  total: number
  richModules: CultivationModuleCard[]
  compactModules: CultivationModuleCard[]
}

const groupedActiveModules = computed<ModuleGroupSection[]>(() => {
  const defs = props.mode === 'cultivation' ? CULT_GROUPS : TEAM_GROUPS
  const knownIds = new Set<string>(defs.map((d) => d.id))
  const rawGroups: Array<{ id: string; label: string; dot: string; modules: CultivationModuleCard[] }> = defs
    .map((g) => ({
      ...g,
      modules: activeModules.value.filter((m) => m.group === g.id),
    }))
    .filter((g) => g.modules.length > 0)
  const fallback = activeModules.value.filter((m) => !knownIds.has(m.group))
  if (fallback.length > 0) {
    rawGroups.push({
      id: 'other',
      label: props.mode === 'team' ? '其他全队系统' : '其他养成',
      dot: 'var(--accent)',
      modules: fallback,
    })
  }
  return rawGroups.map((g) => ({
    id: g.id,
    label: g.label,
    dot: g.dot,
    total: g.modules.length,
    richModules: g.modules.filter((m) => !isCompactModule(m)),
    compactModules: g.modules.filter((m) => isCompactModule(m)),
  }))
})

function compactRowGridClass(n: number): string {
  if (n <= 1) return 'grid-cols-1'
  if (n === 2) return 'grid-cols-1 md:grid-cols-2'
  return 'grid-cols-1 md:grid-cols-2 xl:grid-cols-3'
}

function metricGridClass(n: number, compact = false): string {
  if (compact) {
    if (n <= 1) return 'grid-cols-1'
    if (n === 2) return 'grid-cols-2'
    if (n === 3) return 'grid-cols-3'
    return 'grid-cols-2'
  }
  if (n <= 1) return 'grid-cols-1'
  if (n === 2) return 'grid-cols-2'
  if (n === 3) return 'grid-cols-1 sm:grid-cols-3'
  if (n === 4) return 'grid-cols-2 md:grid-cols-4'
  if (n === 5) return 'grid-cols-2 sm:grid-cols-3 lg:grid-cols-5'
  return 'grid-cols-2 sm:grid-cols-3 lg:grid-cols-6'
}

function subSectionPillGridClass(pills?: CultivationAttrPill[], moduleKey?: string, secTitle?: string): string {
  if (moduleKey === 'armor_refine_team' && secTitle === '初始神甲') {
    return 'grid-cols-2 sm:grid-cols-3 lg:grid-cols-6'
  }
  if (moduleKey === 'tian_shu' || moduleKey === 'gongfa') {
    return 'grid-cols-2 lg:grid-cols-4'
  }
  if (moduleKey === 'tactics') {
    if (secTitle && secTitle.includes('一手至五手')) {
      return 'grid-cols-1 sm:grid-cols-2 lg:grid-cols-5'
    }
    return 'grid-cols-2 lg:grid-cols-4'
  }
  if (moduleKey === 'awake_system') {
    if (secTitle === '主角觉醒 · 觉醒') {
      return 'grid-cols-1 sm:grid-cols-2 lg:grid-cols-5'
    }
    return 'grid-cols-1 md:grid-cols-3'
  }
  if (moduleKey === 'partner_soul') {
    if (secTitle === '附灵轮盘 · 一阶轮盘') {
      return 'grid-cols-1 sm:grid-cols-2 lg:grid-cols-5'
    }
    const n = (pills || []).length
    return n <= 3 ? 'grid-cols-1 md:grid-cols-3' : 'grid-cols-1 sm:grid-cols-2 lg:grid-cols-5'
  }
  if (moduleKey === 'amagic_equip') {
    if (secTitle === '属性总览') {
      return 'grid-cols-1 sm:grid-cols-2 lg:grid-cols-4'
    }
  }
  if (moduleKey === 'eudemons') {
    if (secTitle === '寒水经脉' || secTitle === '赤炎经脉' || secTitle === '苍翠经脉') {
      return 'grid-cols-1 sm:grid-cols-2 lg:grid-cols-4'
    }
    if (secTitle === '灵枢宝位') {
      return 'grid-cols-1 sm:grid-cols-2 lg:grid-cols-5'
    }
    if (secTitle === '幻兽绝技') {
      return 'grid-cols-1 md:grid-cols-3'
    }
    if (secTitle === '幻兽被动') {
      const n = (pills || []).length
      return n <= 3 ? 'grid-cols-1 md:grid-cols-3' : 'grid-cols-1 sm:grid-cols-2 lg:grid-cols-4'
    }
    if (secTitle === '属性总览') {
      return 'grid-cols-1 sm:grid-cols-2 lg:grid-cols-4'
    }
    if (secTitle === '灵枢共鸣') {
      return 'grid-cols-1 md:grid-cols-2 lg:grid-cols-3'
    }
  }
  const list = pills || []
  const n = list.length
  if (n <= 1) return 'grid-cols-1'
  const maxLen = Math.max(...list.map((p) => (p.text || '').length))
  if (maxLen > 38) return 'grid-cols-1'
  if (maxLen > 18) {
    if (n === 2) return 'grid-cols-1 md:grid-cols-2'
    if (n === 3) return 'grid-cols-1 md:grid-cols-3'
    if (n === 4) return 'grid-cols-1 md:grid-cols-2'
    return 'grid-cols-1 md:grid-cols-2 xl:grid-cols-3'
  }
  if (n === 2) return 'grid-cols-2'
  if (n === 3) return 'grid-cols-1 sm:grid-cols-3'
  if (n === 4) return 'grid-cols-2 lg:grid-cols-4'
  if (n === 5) return 'grid-cols-2 sm:grid-cols-3 lg:grid-cols-5'
  if (n === 6 || n === 9) return 'grid-cols-2 sm:grid-cols-3'
  if (n === 7 || n === 8 || n === 12) return 'grid-cols-2 lg:grid-cols-4'
  return 'grid-cols-2 sm:grid-cols-3 lg:grid-cols-4 xl:grid-cols-5'
}

function itemGridClass(m: CultivationModuleCard): string {
  const n = visibleItems(m).length
  if (n <= 1) return 'grid-cols-1'
  if (n === 2) return 'grid-cols-1 md:grid-cols-2'
  if (m.key === 'link_fate') {
    return 'grid-cols-1'
  }
  if (m.key === 'dragonball') {
    return 'grid-cols-1 sm:grid-cols-2 lg:grid-cols-4'
  }
  if (m.key === 'seal_soul' || m.key === 'orange_equipment') {
    return 'grid-cols-1 lg:grid-cols-2'
  }
  if (m.key === 'armor_refine_team') {
    return 'grid-cols-1 sm:grid-cols-2 lg:grid-cols-4'
  }
  if (m.key === 'role_magic_weapon') {
    return 'grid-cols-1 md:grid-cols-2 xl:grid-cols-4'
  }
  if (
    m.key === 'five_elements_plate' ||
    m.key === 'juyuan_assign' ||
    m.key === 'golden_dan_assign' ||
    m.key === 'soul_abyss' ||
    m.key === 'horse_skill'
  ) {
    return 'grid-cols-1 sm:grid-cols-2 lg:grid-cols-5'
  }
  if (
    m.key === 'artifact' ||
    m.key === 'bloodline_assign' ||
    m.key === 'magic_weapon'
  ) {
    return 'grid-cols-1 sm:grid-cols-2 md:grid-cols-3 lg:grid-cols-6'
  }
  if (n === 3) {
    return 'grid-cols-1 lg:grid-cols-3'
  }
  return 'grid-cols-1 md:grid-cols-2 xl:grid-cols-3'
}

function itemBaseAttrGridClass(attrs?: string[], moduleKey?: string): string {
  if (moduleKey === 'bloodline' || moduleKey === 'five_elements_plate' || moduleKey === 'juyuan_assign' || moduleKey === 'horse_skill' || moduleKey === 'artifact') return 'grid-cols-1'
  if (moduleKey === 'link_fate') return 'grid-cols-2 sm:grid-cols-3 lg:grid-cols-5'
  const list = attrs || []
  const n = list.length
  if (n <= 1) return 'grid-cols-1'
  const maxLen = Math.max(...list.map((a) => a.length))
  if (maxLen > 24) return 'grid-cols-1'
  if (n === 3 && maxLen <= 14) return 'grid-cols-3'
  return 'grid-cols-2'
}

function itemPillGridClass(pills?: CultivationAttrPill[], moduleKey?: string): string {
  if (moduleKey === 'horse_skill') return 'grid-cols-1'
  if (moduleKey === 'link_fate') return 'grid-cols-1 sm:grid-cols-2 lg:grid-cols-5'
  const list = pills || []
  const n = list.length
  if (n <= 1) return 'grid-cols-1'
  const maxLen = Math.max(...list.map((p) => (p.text || '').length + (p.color_label ? p.color_label.length + 1 : 0)))
  if (maxLen > 26) return 'grid-cols-1'
  if (n === 3 && maxLen <= 14) return 'grid-cols-3'
  return 'grid-cols-2'
}

const cacheBadgeLabel = computed(() => {
  const cs = cacheStatus.value
  if (!cs) return ''
  if (cs.staleFallback) return `离线缓存已过期 · ${formatShortTimestamp(cs.cachedAt)}`
  const rem = formatCacheRemaining(cs.expiresAt)
  if (cs.source === 'live') return `实时同步 · 缓存${rem}`
  return `缓存于 ${formatShortTimestamp(cs.cachedAt)} · ${rem}`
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
  if (expandedItemsMap[m.key] || list.length <= 9) return list
  return list.slice(0, 9)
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
        pushToast(`已刷新「${snap.partner_name}」角色养成（缓存 1 天）`, 'ok', 2800)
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
        pushToast(`已刷新「${snap.character_name}」全队系统（缓存 1 天）`, 'ok', 2800)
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
    void fetchData(false)
  },
  { immediate: true },
)
</script>

<template>
  <div class="flex flex-col gap-4">
    <!-- 顶部操作与角色切换条 -->
    <section class="surface-panel p-3 flex flex-col gap-2.5">
      <div class="flex flex-wrap items-center justify-between gap-2.5">
        <span class="font-semibold text-[14px]" style="color: var(--text-primary)">
          {{
            mode === 'cultivation'
              ? `${cultSnap?.partner_name || '当前角色'} · 角色养成`
              : `${teamSnap?.character_name || roleId} · 全队系统`
          }}
        </span>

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
            class="btn-primary !min-h-[32px] !px-3 !text-[12px]"
            :disabled="loading || !roleId"
            title="强制从游戏服实时拉取全部养成状态并更新 1 天缓存（100% 只读）"
            @click="void fetchData(true)"
          >
            <Icon name="refresh" :size="14" :class="{ 'animate-spin': loading }" />
            <span>{{ loading ? '拉取中...' : '实时刷新' }}</span>
          </button>
        </div>
      </div>

      <!-- 角色养成模式：主角与伙伴切换条（手机端单行横滑，桌面端自动折行） -->
      <div
        v-if="mode === 'cultivation' && activePartners.length > 1"
        class="pt-2 border-t flex flex-nowrap overflow-x-auto sm:flex-wrap items-center gap-1.5 pb-0.5"
        style="border-color: var(--border)"
      >
        <button
          v-for="p in activePartners"
          :key="p.player_role_id"
          type="button"
          class="shrink-0 min-h-[30px] px-2.5 py-1 rounded-lg border text-[12px] font-medium cursor-pointer inline-flex items-center gap-1.5 transition-colors"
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

      <!-- 快捷模块跳转目录（手机端单行横滑，桌面端紧凑铺展） -->
      <div
        v-if="activeModules.length >= 4"
        class="pt-2 border-t flex flex-nowrap overflow-x-auto sm:flex-wrap items-center gap-1.5 pb-0.5"
        style="border-color: var(--border)"
      >
        <span class="text-[11px] font-medium shrink-0 mr-0.5" style="color: var(--text-muted)">直达</span>
        <button
          v-for="mod in activeModules"
          :key="`jump-${mod.key}`"
          type="button"
          class="shrink-0 min-h-[26px] px-2 py-0.5 rounded-md border text-[11.5px] font-medium cursor-pointer transition-colors hover:bg-[var(--bg-subtle)]"
          style="background: var(--bg-elevated); border-color: var(--border); color: var(--text-secondary)"
          @click="scrollToModule(mod.key)"
        >
          {{ mod.name }}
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

    <!-- 分组模块区域：明细型模块全宽铺展（零留白），概览型模块紧凑并排对齐 -->
    <template v-for="grp in groupedActiveModules" :key="grp.id">
      <section class="flex flex-col gap-3">
        <div class="flex items-center gap-2 px-0.5">
          <span class="w-2 h-2 rounded-full shrink-0" :style="{ background: grp.dot }" />
          <h3 class="text-[13.5px] font-semibold tracking-tight" style="color: var(--text-primary)">
            {{ grp.label }}
          </h3>
          <span class="font-mono-num text-[11px]" style="color: var(--text-muted)">{{ grp.total }} 项</span>
        </div>

        <!-- 1. 全宽明细型模块卡片（独立占满整行，内部严格按列对齐，绝不出现拉伸大空白） -->
        <article
          v-for="m in grp.richModules"
          :id="`cult-card-${m.key}`"
          :key="m.key"
          class="surface-panel p-3 sm:p-3.5 flex flex-col gap-2.5 scroll-mt-20"
        >
          <!-- 卡片标题行 -->
          <div class="flex flex-wrap items-center justify-between gap-2 pb-2.5 border-b" style="border-color: var(--border)">
            <div class="flex flex-wrap items-center gap-2 min-w-0">
              <h4 class="font-semibold text-[14.5px] tracking-tight" style="color: var(--text-primary)">{{ m.name }}</h4>
              <span
                v-if="m.badge"
                class="font-mono-num text-[11px] font-semibold px-2 py-0.5 rounded-md border"
                :style="toneStyle('accent')"
              >
                {{ m.badge }}
              </span>
            </div>
            <p
              v-if="m.summary"
              class="text-[12px] leading-snug"
              style="color: var(--text-muted)"
            >
              {{ m.summary }}
            </p>
          </div>

          <!-- 顶栏指标瓷砖（按数量自适应精确列数，零孤格） -->
          <div
            v-if="m.metrics && m.metrics.length > 0"
            class="grid gap-2"
            :class="metricGridClass(m.metrics.length, false)"
          >
            <div
              v-for="(mt, idx) in m.metrics"
              :key="`${m.key}-mt-${idx}`"
              class="rounded-lg border px-3 py-2 flex flex-col justify-center"
              style="background: var(--bg-subtle); border-color: var(--border)"
              :title="mt.hint || mt.value"
            >
              <div class="text-[11px] truncate" style="color: var(--text-muted)">{{ mt.label }}</div>
              <div
                class="mt-0.5 font-mono-num text-[13.5px] font-semibold truncate"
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
              >
                {{ mt.value }}
              </div>
            </div>
          </div>

          <!-- 结构化子区（统一对齐网格，按内容长度自动分列；tiles 模式与顶栏指标同款横向对齐） -->
          <div v-if="m.sub_sections && m.sub_sections.length > 0" class="flex flex-col gap-2.5">
            <template v-for="(sec, sIdx) in m.sub_sections" :key="`${m.key}-sec-${sIdx}`">
              <div
                v-if="sec.layout === 'tiles' && sec.pills && sec.pills.length > 0"
                class="grid gap-2"
                :class="metricGridClass(sec.pills.length, false)"
              >
                <div
                  v-for="(pill, pIdx) in sec.pills"
                  :key="`${m.key}-sec-${sIdx}-tile-${pIdx}`"
                  class="rounded-lg border px-3 py-2 flex flex-col justify-center min-w-0"
                  style="background: var(--bg-subtle); border-color: var(--border)"
                  :title="pill.hint || pill.text"
                >
                  <div
                    class="font-mono-num text-[13px] font-semibold leading-snug truncate"
                    style="color: var(--text-primary)"
                  >
                    {{ pill.text }}
                  </div>
                  <div
                    v-if="pill.sub_text"
                    class="mt-0.5 font-mono-num text-[11.5px] leading-snug break-words"
                    style="color: var(--text-secondary)"
                  >
                    {{ pill.sub_text }}
                  </div>
                </div>
              </div>

              <div
                v-else
                class="rounded-lg border px-3 py-2.5 flex flex-col gap-2"
                style="background: var(--bg-subtle); border-color: var(--border)"
              >
                <div class="flex flex-wrap items-center justify-between gap-2">
                  <div class="flex flex-wrap items-baseline gap-x-2.5 gap-y-0.5 min-w-0">
                    <span class="text-[12px] font-semibold shrink-0" style="color: var(--text-primary)">{{ sec.title }}</span>
                    <span
                      v-if="sec.summary"
                      class="text-[11.5px] leading-snug"
                      style="color: var(--text-secondary)"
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

                <div
                  v-if="sec.pills && sec.pills.length > 0"
                  class="grid gap-1.5"
                  :class="subSectionPillGridClass(sec.pills, m.key, sec.title)"
                >
                  <div
                    v-for="(pill, pIdx) in sec.pills"
                    :key="`${m.key}-sec-${sIdx}-p-${pIdx}`"
                    class="flex justify-between gap-1.5 font-mono-num text-[11.5px] font-medium px-2.5 py-1.5 rounded-md border min-w-0 transition-colors"
                    :class="[pill.sub_text || expandedPillHints[`${m.key}-${sIdx}-${pIdx}`] ? 'items-start' : 'items-center', pillHasExtraHint(pill) ? 'cursor-pointer' : '']"
                    :style="
                      pill.highlight
                        ? {
                            background: 'color-mix(in srgb, var(--accent) 13%, var(--bg-surface))',
                            borderColor: 'var(--accent)',
                            borderLeftWidth: '3px',
                            boxShadow: '0 0 0 1px color-mix(in srgb, var(--accent) 20%, transparent)',
                            color: 'var(--text-primary)',
                          }
                        : attrPillStyle(pill.color)
                    "
                    :title="pill.hint || (pill.color && pill.color !== 'muted' && pill.color_label ? `${pill.color_label}色${pill.is_max ? ' · 满' : ''}` : undefined)"
                    @click="togglePillHint(`${m.key}-${sIdx}-${pIdx}`, pill)"
                  >
                    <div class="flex gap-1.5 min-w-0 flex-1" :class="pill.sub_text || expandedPillHints[`${m.key}-${sIdx}-${pIdx}`] ? 'items-start' : 'items-center'">
                      <span
                        v-if="pill.highlight"
                        class="w-2 h-2 rounded-full shrink-0"
                        :class="pill.sub_text || expandedPillHints[`${m.key}-${sIdx}-${pIdx}`] ? 'mt-1' : ''"
                        style="background: var(--accent)"
                      />
                      <span
                        v-else-if="pill.color && pill.color !== 'muted'"
                        class="w-1.5 h-1.5 rounded-full shrink-0"
                        :class="pill.sub_text || expandedPillHints[`${m.key}-${sIdx}-${pIdx}`] ? 'mt-1' : ''"
                        :style="{ background: attrPillPalette(pill.color).dot }"
                      />
                      <div class="flex flex-col min-w-0 flex-1">
                        <span
                          class="leading-snug break-words"
                          :class="pill.highlight ? 'font-bold' : ''"
                          :style="pill.highlight ? { color: 'var(--accent)' } : undefined"
                        >
                          {{ pill.text }}
                        </span>
                        <span
                          v-if="pill.sub_text"
                          class="text-[11px] font-normal leading-snug break-words whitespace-pre-line mt-0.5"
                          :style="{ color: pill.highlight ? 'var(--text-primary)' : 'var(--text-muted)' }"
                        >
                          {{ pill.sub_text }}
                        </span>
                        <span
                          v-if="expandedPillHints[`${m.key}-${sIdx}-${pIdx}`] && pill.hint"
                          class="text-[11px] font-normal leading-relaxed break-words whitespace-pre-line mt-1 pt-1 border-t"
                          style="border-color: var(--border); color: var(--text-secondary)"
                        >
                          {{ pill.hint }}
                        </span>
                      </div>
                    </div>
                    <span
                      v-if="pill.badge"
                      class="text-[10px] px-1.5 py-0.5 rounded font-semibold shrink-0"
                      :style="
                        pill.highlight
                          ? { background: 'var(--accent)', color: '#ffffff' }
                          : { background: 'var(--bg-subtle)', color: 'var(--text-secondary)' }
                      "
                    >
                      {{ pill.badge }}
                    </span>
                    <span
                      v-else-if="pill.is_max"
                      class="text-[9.5px] px-1 py-0.2 rounded font-semibold shrink-0"
                      :style="{ background: pill.color && pill.color !== 'muted' ? 'rgba(255,255,255,0.14)' : 'var(--bg-subtle)' }"
                    >
                      满
                    </span>
                  </div>
                </div>
              </div>
            </template>
          </div>

          <!-- 明细条目网格（按模块类型自动 2 列 / 3 列整齐铺展） -->
          <div v-if="m.items && m.items.length > 0" class="flex flex-col gap-2">
            <div class="grid gap-2.5" :class="itemGridClass(m)">
              <div
                v-for="(it, idx) in visibleItems(m)"
                :key="`${m.key}-it-${idx}`"
                class="rounded-lg border p-3 flex flex-col gap-2 min-w-0"
                :style="{
                  background: 'var(--bg-elevated)',
                  borderColor: 'var(--border)',
                  borderLeftWidth: QUALITY_BORDER_MODULES.has(m.key) && it.quality && it.quality >= 2 ? '3px' : '1px',
                  borderLeftColor: QUALITY_BORDER_MODULES.has(m.key) && it.quality && it.quality >= 2 ? qualityAccent(it.quality) : 'var(--border)',
                }"
              >
                <!-- 条目头部 -->
                <div class="flex items-start justify-between gap-2">
                  <div class="flex flex-wrap items-center gap-1.5 min-w-0">
                    <span class="text-[13px] font-semibold leading-tight" style="color: var(--text-primary)">{{ it.title }}</span>
                    <span
                      v-if="it.subtitle"
                      class="text-[11px] px-1.5 py-0.2 rounded"
                      style="background: var(--bg-subtle); color: var(--text-muted)"
                    >
                      {{ it.subtitle }}
                    </span>
                  </div>
                  <span
                    v-if="it.badge"
                    class="font-mono-num text-[11px] font-medium px-2 py-0.5 rounded border shrink-0"
                    :style="toneStyle(it.tone || 'muted')"
                  >
                    {{ it.badge }}
                  </span>
                </div>

                <!-- 说明文案（如法宝技能说明、总成长率汇总等） -->
                <p
                  v-if="it.detail"
                  class="text-[11.5px] leading-relaxed break-words whitespace-pre-line"
                  style="color: var(--text-secondary)"
                >
                  {{ it.detail }}
                </p>

                <!-- 装备/养成基础属性（严格网格对齐） -->
                <div v-if="it.base_attrs && it.base_attrs.length > 0" class="flex flex-col gap-1">
                  <span
                    v-if="it.base_attrs_label"
                    class="text-[10.5px] font-medium"
                    style="color: var(--text-muted)"
                  >
                    {{ it.base_attrs_label }}
                  </span>
                  <div class="grid gap-1.5" :class="itemBaseAttrGridClass(it.base_attrs, m.key)">
                    <span
                      v-for="(ba, bIdx) in it.base_attrs"
                      :key="`${m.key}-it-${idx}-ba-${bIdx}`"
                      class="font-mono-num text-[11px] px-2 py-1 rounded-md border truncate"
                      style="background: var(--bg-surface); border-color: var(--border); color: var(--text-primary)"
                      :title="ba"
                    >
                      {{ ba }}
                    </span>
                  </div>
                </div>

                <!-- 精魄 / 封灵 / 嵌灵 / 灌魔 / 潜能 等结构化属性（严格网格对齐） -->
                <div
                  v-if="(it.attr_pills && it.attr_pills.length > 0) || it.attr_pills_empty_hint"
                  class="flex flex-col gap-1"
                >
                  <span
                    v-if="it.attr_pills_label"
                    class="text-[10.5px] font-medium"
                    style="color: var(--text-muted)"
                  >
                    {{ it.attr_pills_label }}
                  </span>
                  <div
                    v-if="it.attr_pills && it.attr_pills.length > 0"
                    class="grid gap-1.5"
                    :class="itemPillGridClass(it.attr_pills, m.key)"
                  >
                    <div
                      v-for="(pill, aIdx) in it.attr_pills"
                      :key="`${m.key}-it-${idx}-ap-${aIdx}`"
                      class="flex justify-between gap-1 font-mono-num text-[11px] font-medium px-2 py-1 rounded-md border min-w-0"
                      :class="pill.sub_text ? 'items-start py-1.5' : 'items-center'"
                      :style="attrPillStyle(pill.color)"
                      :title="pill.hint || (pill.color && pill.color !== 'muted' && pill.color_label ? `${pill.color_label}色属性${pill.is_max ? '（满值）' : ''}` : pill.text)"
                    >
                      <div class="flex items-start gap-1.5 min-w-0">
                        <span
                          v-if="pill.color && pill.color !== 'muted'"
                          class="w-1.5 h-1.5 rounded-full shrink-0 mt-1"
                          :style="{ background: attrPillPalette(pill.color).dot }"
                        />
                        <span
                          v-if="pill.color_label"
                          class="text-[10px] font-semibold opacity-85 shrink-0"
                        >
                          {{ pill.color_label }}
                        </span>
                        <div v-if="pill.sub_text" class="flex flex-col min-w-0">
                          <span class="leading-snug break-words">{{ pill.text }}</span>
                          <span
                            class="text-[10.5px] font-normal leading-snug break-words whitespace-pre-line mt-0.5"
                            style="color: var(--text-muted)"
                          >
                            {{ pill.sub_text }}
                          </span>
                        </div>
                        <span v-else class="truncate">{{ pill.text }}</span>
                      </div>
                      <span
                        v-if="pill.is_max"
                        class="text-[9.5px] px-1 rounded font-semibold shrink-0"
                        :style="{ background: pill.color && pill.color !== 'muted' ? 'rgba(255,255,255,0.14)' : 'var(--bg-subtle)' }"
                      >
                        满
                      </span>
                    </div>
                  </div>
                  <span
                    v-else-if="it.attr_pills_empty_hint"
                    class="text-[11px] px-2.5 py-1 rounded-md border self-start"
                    style="background: var(--bg-subtle); border-color: var(--border); color: var(--text-muted)"
                  >
                    {{ it.attr_pills_empty_hint }}
                  </span>
                </div>

                <!-- 兼容无分层时的纯属性列表 -->
                <div
                  v-else-if="!(it.base_attrs && it.base_attrs.length > 0) && it.attrs && it.attrs.length > 0"
                  class="grid grid-cols-2 gap-1.5"
                >
                  <span
                    v-for="(attr, aIdx) in it.attrs"
                    :key="`${m.key}-it-${idx}-a-${aIdx}`"
                    class="font-mono-num text-[11px] px-2 py-1 rounded-md border truncate"
                    style="background: var(--bg-surface); border-color: var(--border); color: var(--text-primary)"
                    :title="attr"
                  >
                    {{ attr }}
                  </span>
                </div>
              </div>
            </div>

            <button
              v-if="m.items.length > 9"
              type="button"
              class="self-start text-[12px] font-medium px-2.5 py-1 rounded-md border cursor-pointer transition-colors hover:bg-[var(--bg-subtle)]"
              style="border-color: var(--border); color: var(--accent)"
              @click="expandedItemsMap[m.key] = !expandedItemsMap[m.key]"
            >
              {{ expandedItemsMap[m.key] ? '收起部分条目' : `展开全部 ${m.items.length} 条明细` }}
            </button>
          </div>
        </article>

        <!-- 2. 紧凑概览型模块条（无子区与明细的轻量卡片，同高并排，零多余留白） -->
        <div
          v-if="grp.compactModules.length > 0"
          class="grid gap-3"
          :class="compactRowGridClass(grp.compactModules.length)"
        >
          <article
            v-for="m in grp.compactModules"
            :id="`cult-card-${m.key}`"
            :key="m.key"
            class="surface-panel p-3 sm:p-3.5 flex flex-col gap-2.5 scroll-mt-20"
          >
            <div class="flex items-center justify-between gap-2">
              <h4 class="font-semibold text-[14px] tracking-tight" style="color: var(--text-primary)">{{ m.name }}</h4>
              <span
                v-if="m.badge"
                class="font-mono-num text-[11px] font-semibold px-2 py-0.5 rounded-md border shrink-0"
                :style="toneStyle('accent')"
              >
                {{ m.badge }}
              </span>
            </div>

            <p
              v-if="m.summary"
              class="text-[12px] leading-snug"
              style="color: var(--text-secondary)"
            >
              {{ m.summary }}
            </p>

            <div
              v-if="m.metrics && m.metrics.length > 0"
              class="grid gap-2"
              :class="metricGridClass(m.metrics.length, grp.compactModules.length > 1)"
            >
              <div
                v-for="(mt, idx) in m.metrics"
                :key="`${m.key}-cmt-${idx}`"
                class="rounded-lg border px-2.5 py-2 flex flex-col justify-center"
                style="background: var(--bg-subtle); border-color: var(--border)"
                :title="mt.hint || mt.value"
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
                >
                  {{ mt.value }}
                </div>
              </div>
            </div>
          </article>
        </div>
      </section>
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
