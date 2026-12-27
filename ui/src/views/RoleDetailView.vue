<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import Icon from '@/components/Icon.vue'
import RoleComparePanel from '@/components/RoleComparePanel.vue'
import RoleCultivationPanel from '@/components/RoleCultivationPanel.vue'
import { ApiError } from '@/lib/api'
import { formatCoins, formatNumber } from '@/lib/format'
import {
  formatCacheRemaining,
  formatShortTimestamp,
  readCachedRoleDetail,
  writeCachedRoleDetail,
} from '@/lib/inspectorCache'
import { activeNode, activeNodeId, getClientForNode } from '@/stores/nodes'
import { pushToast } from '@/stores/toast'
import type { RoleAttrCategoryGroup, RoleAttrItem, RoleDetailSnapshot, RolePartnerSummary } from '@/types/api'

const props = defineProps<{
  initialRoleId?: string
}>()

const viewMode = ref<'detail' | 'cultivation' | 'team' | 'compare'>('detail')
const selectedRoleId = ref('')
const selectedPlayerRoleId = ref<number>(0)
const loading = ref(false)
const savingQuickSnap = ref(false)
const loadError = ref('')
const detail = ref<RoleDetailSnapshot | null>(null)
const cacheStatus = ref<{
  source: 'local' | 'server_cache' | 'live'
  cachedAt: number
  expiresAt: number
  staleFallback: boolean
} | null>(null)

const searchText = ref('')
const hideZeroOptional = ref(false)
const showBreakdown = ref(true)
const expandedAttrId = ref<number | null>(null)

const availableRoles = computed(() => activeNode.value.roles || [])

function pickDefaultRoleId(): string {
  const roles = availableRoles.value
  if (props.initialRoleId && roles.some((r) => r.role_id === props.initialRoleId)) {
    return props.initialRoleId
  }
  const active = roles.find((r) => r.state === 'Active')
  return active?.role_id || roles[0]?.role_id || ''
}

function formatStatDisplay(text: string, addType: number): string {
  if (!text) return '0'
  if (addType === 2 || text.endsWith('%')) return text
  const sign = text.startsWith('+') ? '+' : text.startsWith('-') ? '-' : ''
  const raw = sign ? text.slice(1) : text
  const n = Number(raw)
  if (Number.isFinite(n)) {
    return `${sign}${formatNumber(n)}`
  }
  return text
}

function deployLabel(state: string, isMain: boolean): string {
  if (isMain) return '主角'
  if (state === 'active') return '上阵'
  if (state === 'replace') return '替补'
  return '闲置'
}

function deployBadgeStyle(state: string, isMain: boolean): Record<string, string> {
  if (isMain) {
    return { background: 'var(--accent-soft)', borderColor: 'var(--accent-border)', color: 'var(--accent)' }
  }
  if (state === 'active') {
    return { background: 'var(--ok-soft)', borderColor: 'var(--ok-border)', color: 'var(--ok)' }
  }
  if (state === 'replace') {
    return { background: 'var(--warn-soft)', borderColor: 'var(--warn-border)', color: 'var(--warn)' }
  }
  return { background: 'var(--bg-subtle)', borderColor: 'var(--border)', color: 'var(--text-muted)' }
}

function categoryTone(catId: number): string {
  switch (catId) {
    case 1:
      return 'var(--accent)'
    case 2:
      return '#DC2626'
    case 3:
      return '#2563EB'
    case 4:
      return '#D97706'
    case 5:
      return '#9333EA'
    default:
      return '#0D9488'
  }
}

const expPercent = computed(() => {
  const d = detail.value
  if (!d || d.exp_max <= 0) return 100
  return Math.min(100, Math.round((d.exp / d.exp_max) * 100))
})

const filteredCategories = computed<RoleAttrCategoryGroup[]>(() => {
  if (!detail.value) return []
  const q = searchText.value.trim().toLowerCase()
  return detail.value.categories
    .map((cat) => {
      const attrs = (cat.attrs || []).filter((item) => {
        if (hideZeroOptional.value && cat.id >= 5 && item.total_val === 0 && item.base_val === 0) {
          return false
        }
        if (q) {
          const hitName = item.name.toLowerCase().includes(q)
          const hitShort = (item.short_name || '').toLowerCase().includes(q)
          const hitDesc = (item.desc || '').toLowerCase().includes(q)
          const hitCat = cat.name.toLowerCase().includes(q)
          return hitName || hitShort || hitDesc || hitCat
        }
        return true
      })
      return { ...cat, attrs }
    })
    .filter((cat) => cat.attrs.length > 0)
})

const coreCategories = computed(() => filteredCategories.value.filter((c) => c.id <= 4))
const extendedCategories = computed(() => filteredCategories.value.filter((c) => c.id >= 5))

const totalAttrCount = computed(() => {
  if (!detail.value) return 0
  return detail.value.categories.reduce((acc, c) => acc + (c.attrs?.length || 0), 0)
})

const nonZeroAttrCount = computed(() => {
  if (!detail.value) return 0
  return detail.value.categories.reduce(
    (acc, c) => acc + (c.attrs || []).filter((a) => a.total_val !== 0).length,
    0,
  )
})

function toggleAttrDesc(attr: RoleAttrItem) {
  expandedAttrId.value = expandedAttrId.value === attr.attr_id ? null : attr.attr_id
}

const cacheBadgeLabel = computed(() => {
  const cs = cacheStatus.value
  if (!cs) return ''
  const rem = formatCacheRemaining(cs.expiresAt)
  if (cs.staleFallback) return `缓存已过期（${formatShortTimestamp(cs.cachedAt)}）`
  if (cs.source === 'local') return `本地缓存 · ${rem}`
  if (cs.source === 'server_cache') return `节点缓存 · ${rem}`
  return `实时同步 · 1天有效`
})

const cacheBadgeTitle = computed(() => {
  const cs = cacheStatus.value
  if (!cs) return ''
  return `缓存时间：${formatShortTimestamp(cs.cachedAt)}\n过期时间：${formatShortTimestamp(cs.expiresAt)}\n默认缓存 1 天，点击右侧「实时刷新」可立即从游戏服拉取最新数据`
})

async function fetchDetail(playerRoleId = 0, forceRefresh = false) {
  const roleId = selectedRoleId.value
  const nodeId = activeNodeId.value
  if (!roleId) {
    detail.value = null
    cacheStatus.value = null
    loadError.value = ''
    return
  }

  const cached = readCachedRoleDetail(nodeId, roleId, playerRoleId)
  if (!forceRefresh && cached && !cached.expired) {
    detail.value = cached.data
    selectedPlayerRoleId.value = cached.data.selected_player_role_id
    cacheStatus.value = {
      source: 'local',
      cachedAt: cached.cachedAt,
      expiresAt: cached.expiresAt,
      staleFallback: false,
    }
    loadError.value = ''
    return
  }

  if (!forceRefresh && cached && cached.expired) {
    detail.value = cached.data
    selectedPlayerRoleId.value = cached.data.selected_player_role_id
    cacheStatus.value = {
      source: 'local',
      cachedAt: cached.cachedAt,
      expiresAt: cached.expiresAt,
      staleFallback: true,
    }
  } else if (!forceRefresh) {
    detail.value = null
    cacheStatus.value = null
  }

  loading.value = true
  loadError.value = ''
  try {
    const client = getClientForNode(nodeId)
    const snap = await client.getRoleDetail(
      roleId,
      playerRoleId > 0 ? playerRoleId : undefined,
      forceRefresh,
    )
    detail.value = snap
    selectedPlayerRoleId.value = snap.selected_player_role_id
    const timing = writeCachedRoleDetail(nodeId, roleId, playerRoleId, snap)
    cacheStatus.value = {
      source: snap.from_cache ? 'server_cache' : 'live',
      cachedAt: timing.cachedAt,
      expiresAt: timing.expiresAt,
      staleFallback: false,
    }
    if (forceRefresh) {
      pushToast(`已从游戏服实时刷新「${snap.partner_name}」详细属性（缓存 1 天）`, 'ok', 2800)
    }
  } catch (err) {
    const msg =
      err instanceof ApiError
        ? err.message
        : err instanceof Error
          ? err.message
          : '拉取角色详细属性失败'
    loadError.value = detail.value ? `${msg}（当前展示上次缓存快照）` : msg
  } finally {
    loading.value = false
  }
}

function handleSelectRole(roleId: string) {
  if (roleId === selectedRoleId.value && detail.value) return
  selectedRoleId.value = roleId
  selectedPlayerRoleId.value = 0
  expandedAttrId.value = null
  void fetchDetail(0, false)
}

function handleSelectPartner(partner: RolePartnerSummary) {
  if (partner.player_role_id === selectedPlayerRoleId.value && detail.value) return
  selectedPlayerRoleId.value = partner.player_role_id
  expandedAttrId.value = null
  void fetchDetail(partner.player_role_id, false)
}

async function handleQuickSaveSnapshot() {
  if (!selectedRoleId.value) return
  savingQuickSnap.value = true
  try {
    const rec = await getClientForNode(activeNodeId.value).createRoleDetailSnapshot(
      selectedRoleId.value,
      {
        player_role_id: selectedPlayerRoleId.value,
        refresh: false,
      },
    )
    pushToast(`已存档属性快照「${rec.label}」，可随时切到「属性对比」查看变化`, 'ok', 3200)
  } catch (err) {
    pushToast(err instanceof Error ? err.message : '保存属性快照失败', 'danger')
  } finally {
    savingQuickSnap.value = false
  }
}

watch(
  () => [activeNodeId.value, props.initialRoleId, availableRoles.value.map((r) => r.role_id).join(',')],
  () => {
    const roles = availableRoles.value
    if (roles.length === 0) {
      selectedRoleId.value = ''
      detail.value = null
      cacheStatus.value = null
      return
    }
    const desired =
      props.initialRoleId && roles.some((r) => r.role_id === props.initialRoleId)
        ? props.initialRoleId
        : roles.some((r) => r.role_id === selectedRoleId.value)
          ? selectedRoleId.value
          : pickDefaultRoleId()
    if (desired && desired !== selectedRoleId.value) {
      selectedRoleId.value = desired
      selectedPlayerRoleId.value = 0
      void fetchDetail(0, false)
    } else if (desired && !detail.value && !loading.value) {
      void fetchDetail(selectedPlayerRoleId.value, false)
    }
  },
  { immediate: true },
)
</script>

<template>
  <div class="flex flex-col gap-4">
    <!-- 顶部视图模式切换（单人详情 ⇄ 属性对比） -->
    <section class="surface-panel p-3 flex flex-col gap-2.5">
      <div class="flex flex-col sm:flex-row sm:items-center justify-between gap-2">
        <div
          class="grid grid-cols-4 sm:inline-flex rounded-lg border p-0.5 w-full sm:w-auto sm:self-start"
          style="background: var(--bg-subtle); border-color: var(--border)"
        >
          <button
            type="button"
            class="min-h-[32px] px-1.5 sm:px-3 rounded-md text-[11.5px] sm:text-[12.5px] font-medium cursor-pointer inline-flex items-center justify-center gap-1 sm:gap-1.5 transition-colors"
            :style="
              viewMode === 'detail'
                ? { background: 'var(--bg-surface)', color: 'var(--accent)' }
                : { background: 'transparent', color: 'var(--text-secondary)' }
            "
            @click="viewMode = 'detail'"
          >
            <Icon name="hero" :size="13" class="hidden sm:inline" />
            <span class="truncate">详细属性</span>
          </button>
          <button
            type="button"
            class="min-h-[32px] px-1.5 sm:px-3 rounded-md text-[11.5px] sm:text-[12.5px] font-medium cursor-pointer inline-flex items-center justify-center gap-1 sm:gap-1.5 transition-colors"
            :style="
              viewMode === 'cultivation'
                ? { background: 'var(--bg-surface)', color: 'var(--accent)' }
                : { background: 'transparent', color: 'var(--text-secondary)' }
            "
            @click="viewMode = 'cultivation'"
          >
            <Icon name="sparkles" :size="13" class="hidden sm:inline" />
            <span class="truncate">角色养成</span>
          </button>
          <button
            type="button"
            class="min-h-[32px] px-1.5 sm:px-3 rounded-md text-[11.5px] sm:text-[12.5px] font-medium cursor-pointer inline-flex items-center justify-center gap-1 sm:gap-1.5 transition-colors"
            :style="
              viewMode === 'team'
                ? { background: 'var(--bg-surface)', color: 'var(--accent)' }
                : { background: 'transparent', color: 'var(--text-secondary)' }
            "
            @click="viewMode = 'team'"
          >
            <Icon name="layers" :size="13" class="hidden sm:inline" />
            <span class="truncate">全队系统</span>
          </button>
          <button
            type="button"
            class="min-h-[32px] px-1.5 sm:px-3 rounded-md text-[11.5px] sm:text-[12.5px] font-medium cursor-pointer inline-flex items-center justify-center gap-1 sm:gap-1.5 transition-colors"
            :style="
              viewMode === 'compare'
                ? { background: 'var(--bg-surface)', color: 'var(--accent)' }
                : { background: 'transparent', color: 'var(--text-secondary)' }
            "
            @click="viewMode = 'compare'"
          >
            <Icon name="compare" :size="13" class="hidden sm:inline" />
            <span class="truncate">属性对比</span>
          </button>
        </div>

        <div v-if="viewMode === 'detail'" class="flex flex-wrap items-center gap-2 shrink-0">
          <span
            v-if="cacheBadgeLabel"
            class="font-mono-num text-[11px] px-2 py-1 rounded-md border"
            :style="
              cacheStatus?.staleFallback
                ? { background: 'var(--warn-soft)', borderColor: 'var(--warn-border)', color: 'var(--warn)' }
                : cacheStatus?.source === 'live'
                  ? { background: 'var(--ok-soft)', borderColor: 'var(--ok-border)', color: 'var(--ok)' }
                  : { background: 'var(--bg-subtle)', borderColor: 'var(--border)', color: 'var(--text-secondary)' }
            "
            :title="cacheBadgeTitle"
          >
            {{ cacheBadgeLabel }}
          </span>
          <button
            type="button"
            class="btn-secondary !min-h-[34px] !px-2.5 !text-[12px]"
            :disabled="savingQuickSnap || !detail || !selectedRoleId"
            title="将当前展示的属性存为历史快照，便于后续在「属性对比」中追踪成长变化"
            @click="void handleQuickSaveSnapshot()"
          >
            <Icon name="clock" :size="13" />
            <span>{{ savingQuickSnap ? '存档中...' : '存快照' }}</span>
          </button>
          <button
            type="button"
            class="btn-primary !min-h-[34px] !px-3 !text-[12.5px]"
            :disabled="loading || !selectedRoleId"
            title="强制从游戏主服重新拉取最新数据并更新 1 天本地缓存"
            @click="void fetchDetail(selectedPlayerRoleId, true)"
          >
            <Icon name="refresh" :size="14" :class="{ 'animate-spin': loading }" />
            <span>{{ loading ? '拉取中...' : '实时刷新' }}</span>
          </button>
        </div>
      </div>

      <!-- 托管角色切换条（详细属性 / 角色养成 / 全队系统共用） -->
      <div
        v-if="viewMode !== 'compare'"
        class="flex flex-wrap items-center gap-2 min-w-0 pt-2.5 border-t"
        style="border-color: var(--border)"
      >
        <span class="text-[12px] font-medium shrink-0" style="color: var(--text-muted)">托管角色</span>
        <div v-if="availableRoles.length > 0" class="flex flex-wrap items-center gap-1.5">
          <button
            v-for="r in availableRoles"
            :key="r.role_id"
            type="button"
            class="min-h-[32px] px-2.5 py-1 rounded-lg border text-[12.5px] font-medium cursor-pointer inline-flex items-center gap-1.5 transition-colors"
            :style="
              r.role_id === selectedRoleId
                ? { background: 'var(--accent-soft)', borderColor: 'var(--accent)', color: 'var(--accent)' }
                : { background: 'var(--bg-elevated)', borderColor: 'var(--border)', color: 'var(--text-secondary)' }
            "
            @click="handleSelectRole(r.role_id)"
          >
            <span
              class="w-1.5 h-1.5 rounded-full shrink-0"
              :style="{ background: r.state === 'Active' ? 'var(--ok)' : 'var(--warn)' }"
            />
            <span class="truncate max-w-[160px]">{{ r.character_name || r.role_name }}</span>
            <span class="font-mono-num text-[11px] opacity-75">{{ r.server_id }}</span>
          </button>
        </div>
        <span v-else class="text-[12px]" style="color: var(--text-muted)">当前节点暂无角色</span>
      </div>
    </section>

    <!-- 属性对比模式 -->
    <RoleComparePanel
      v-if="viewMode === 'compare'"
      :initial-node-id="activeNodeId"
      :initial-role-id="selectedRoleId"
    />

    <!-- 角色养成 / 全队系统模式 -->
    <RoleCultivationPanel
      v-else-if="viewMode === 'cultivation' || viewMode === 'team'"
      :mode="viewMode"
      :node-id="activeNodeId"
      :role-id="selectedRoleId"
      :player-role-id="selectedPlayerRoleId"
      :partners="detail?.partners || []"
      @select-partner="handleSelectPartner"
    />

    <!-- 单人详情模式 -->
    <template v-else>

    <!-- 错误提示 -->
    <div
      v-if="loadError"
      class="p-4 rounded-xl border flex flex-wrap items-center justify-between gap-3"
      style="background: var(--danger-soft); border-color: var(--danger-border); color: var(--danger)"
    >
      <div class="flex items-center gap-2 text-[13px] font-medium">
        <Icon name="alert" :size="16" />
        <span>{{ loadError }}</span>
      </div>
      <button type="button" class="btn-secondary !min-h-[32px] !text-[12px]" @click="void fetchDetail(selectedPlayerRoleId, true)">
        重试
      </button>
    </div>

    <!-- 首次加载占位 -->
    <div
      v-if="loading && !detail"
      class="surface-panel p-10 flex flex-col items-center justify-center gap-2.5 text-center"
    >
      <Icon name="refresh" :size="22" class="animate-spin" style="color: var(--accent)" />
      <p class="text-[13px] font-medium" style="color: var(--text-secondary)">
        正在实时向游戏主服拉取详细属性（Mod 5/2 + 5/20）...
      </p>
    </div>

    <template v-if="detail">
      <!-- 伙伴/主角切换栏（默认主角，支持查看全部伙伴） -->
      <section v-if="detail.partners && detail.partners.length > 1" class="surface-panel p-2.5 sm:p-3 flex flex-col gap-2">
        <div class="flex items-center justify-between gap-2">
          <span class="text-[12px] font-semibold" style="color: var(--text-secondary)">
            主角与伙伴切换（共 {{ detail.partners.length }} 位）
          </span>
          <span class="hidden sm:inline text-[11px]" style="color: var(--text-muted)">点击任意角色可查看其完整绝技、神通与 6 大属性组</span>
        </div>
        <div class="flex flex-nowrap overflow-x-auto sm:flex-wrap gap-1.5 pb-0.5">
          <button
            v-for="p in detail.partners"
            :key="p.player_role_id"
            type="button"
            class="shrink-0 px-2.5 py-1 rounded-lg border text-[12px] cursor-pointer inline-flex items-center gap-1.5 transition-colors"
            :style="
              p.player_role_id === detail.selected_player_role_id
                ? { background: 'var(--accent-soft)', borderColor: 'var(--accent)', color: 'var(--accent)', fontWeight: '600' }
                : { background: 'var(--bg-elevated)', borderColor: 'var(--border)', color: 'var(--text-primary)' }
            "
            @click="handleSelectPartner(p)"
          >
            <span>{{ p.name || `角色#${p.player_role_id}` }}</span>
            <span class="font-mono-num text-[11px] opacity-75">Lv.{{ p.level }}</span>
            <span
              class="text-[10px] px-1.5 py-0.5 rounded border leading-none"
              :style="deployBadgeStyle(p.deploy_state, p.is_main)"
            >
              {{ deployLabel(p.deploy_state, p.is_main) }}
            </span>
          </button>
        </div>
      </section>

      <!-- 角色档案与三围核心横幅 -->
      <section class="surface-panel p-3 sm:p-3.5 flex flex-col gap-3">
        <div class="flex flex-wrap items-start justify-between gap-3">
          <div class="min-w-0 flex-1">
            <div class="flex flex-wrap items-center gap-2">
              <span
                class="w-9 h-9 rounded-xl border flex items-center justify-center shrink-0"
                style="background: var(--accent-soft); border-color: var(--accent-border); color: var(--accent)"
              >
                <Icon name="hero" :size="18" />
              </span>
              <h2 class="text-[18px] font-bold tracking-tight" style="color: var(--text-primary)">
                {{ detail.partner_name }}
              </h2>
              <span
                class="text-[11.5px] font-medium px-2 py-0.5 rounded-full border"
                style="background: var(--accent-soft); border-color: var(--accent-border); color: var(--accent)"
              >
                {{ detail.job_name }}
              </span>
              <span
                class="font-mono-num text-[11.5px] font-medium px-2 py-0.5 rounded-full border"
                style="background: var(--bg-subtle); border-color: var(--border); color: var(--text-primary)"
              >
                Lv.{{ detail.level }}
              </span>
              <span
                v-if="detail.is_main_role && detail.vip > 0"
                class="font-mono-num text-[11.5px] font-medium px-2 py-0.5 rounded-full border"
                style="background: var(--warn-soft); border-color: var(--warn-border); color: var(--warn)"
              >
                VIP{{ detail.vip }}
              </span>
              <span
                v-if="detail.is_main_role && detail.immortal_realm_name"
                class="text-[11.5px] font-medium px-2 py-0.5 rounded-full border"
                style="background: var(--ok-soft); border-color: var(--ok-border); color: var(--ok)"
              >
                {{ detail.immortal_realm_name }}
              </span>
              <span
                v-if="detail.artifact_level > 0"
                class="font-mono-num text-[11.5px] font-medium px-2 py-0.5 rounded-full border"
                style="background: var(--bg-subtle); border-color: var(--border-strong); color: var(--text-secondary)"
              >
                神器 {{ detail.artifact_stage }}阶 · Lv.{{ detail.artifact_level }}
              </span>
            </div>

            <div class="mt-2 flex flex-wrap items-center gap-x-4 gap-y-1 text-[12px]" style="color: var(--text-secondary)">
              <span v-if="detail.faction_name">仙盟：<strong style="color: var(--text-primary)">{{ detail.faction_name }}</strong></span>
              <span v-if="detail.sport_ranking > 0">
                竞技排名：<strong class="font-mono-num" style="color: var(--text-primary)">#{{ detail.sport_ranking }}</strong>
              </span>
              <span v-if="detail.fame > 0">
                声望：<strong class="font-mono-num" style="color: var(--text-primary)">{{ formatNumber(detail.fame) }}</strong>
              </span>
              <span v-if="detail.flower_count > 0">
                鲜花：<strong class="font-mono-num" style="color: var(--text-primary)">{{ formatNumber(detail.flower_count) }}</strong>
              </span>
              <span class="font-mono-num" style="color: var(--text-muted)">
                UID {{ detail.player_id }} · RoleID {{ detail.selected_player_role_id }}
              </span>
            </div>
          </div>

          <!-- 经验条 -->
          <div
            v-if="detail.exp_max > 0"
            class="w-full sm:w-56 p-2.5 rounded-lg border shrink-0"
            style="background: var(--bg-elevated); border-color: var(--border)"
          >
            <div class="flex items-center justify-between text-[11px]" style="color: var(--text-muted)">
              <span>当前经验</span>
              <span class="font-mono-num">{{ expPercent }}%</span>
            </div>
            <div class="mt-1.5 h-1.5 rounded-full overflow-hidden" style="background: var(--bg-subtle)">
              <div class="h-full rounded-full" :style="{ width: `${expPercent}%`, background: 'var(--accent)' }" />
            </div>
            <div class="mt-1 font-mono-num text-[11px] truncate" style="color: var(--text-secondary)">
              {{ formatCoins(detail.exp) }} / {{ formatCoins(detail.exp_max) }}
            </div>
          </div>
        </div>

        <!-- 三围 + 命力 4 格（紧凑水平排版） -->
        <div class="grid grid-cols-2 sm:grid-cols-4 gap-2">
          <div class="px-2.5 py-2 rounded-lg border flex items-baseline justify-between gap-2 min-w-0" style="background: var(--bg-elevated); border-color: var(--border)">
            <span class="text-[11.5px] shrink-0" style="color: var(--text-muted)">武力</span>
            <span class="font-mono-num text-[15px] font-bold truncate" style="color: var(--text-primary)">
              {{ formatNumber(detail.wuli) }}
            </span>
          </div>
          <div class="px-2.5 py-2 rounded-lg border flex items-baseline justify-between gap-2 min-w-0" style="background: var(--bg-elevated); border-color: var(--border)">
            <span class="text-[11.5px] shrink-0" style="color: var(--text-muted)">绝技</span>
            <span class="font-mono-num text-[15px] font-bold truncate" style="color: var(--text-primary)">
              {{ formatNumber(detail.jueji) }}
            </span>
          </div>
          <div class="px-2.5 py-2 rounded-lg border flex items-baseline justify-between gap-2 min-w-0" style="background: var(--bg-elevated); border-color: var(--border)">
            <span class="text-[11.5px] shrink-0" style="color: var(--text-muted)">法术</span>
            <span class="font-mono-num text-[15px] font-bold truncate" style="color: var(--text-primary)">
              {{ formatNumber(detail.fashu) }}
            </span>
          </div>
          <div class="px-2.5 py-2 rounded-lg border flex items-baseline justify-between gap-2 min-w-0" style="background: var(--bg-elevated); border-color: var(--border)">
            <span class="text-[11.5px] shrink-0" style="color: var(--text-muted)">命力</span>
            <span class="font-mono-num text-[15px] font-bold truncate" style="color: var(--accent)">
              {{ formatNumber(detail.fate_power) }}
            </span>
          </div>
        </div>
      </section>

      <!-- 绝技与神通核心展示区（紧凑双栏） -->
      <section class="grid grid-cols-1 lg:grid-cols-2 gap-3">
        <!-- 当前绝技 -->
        <div class="surface-panel p-3 flex flex-col gap-2">
          <div class="flex items-center justify-between gap-2">
            <div class="flex items-center gap-2">
              <span
                class="w-7 h-7 rounded-lg flex items-center justify-center border"
                style="background: var(--warn-soft); border-color: var(--warn-border); color: var(--warn)"
              >
                <Icon name="zap" :size="15" />
              </span>
              <h3 class="text-[14px] font-semibold" style="color: var(--text-primary)">绝技</h3>
            </div>
            <span v-if="detail.stunt" class="font-mono-num text-[11px]" style="color: var(--text-muted)">
              #{{ detail.stunt.id }}
            </span>
          </div>

          <div
            v-if="detail.stunt"
            class="p-2.5 rounded-lg border flex flex-col gap-1"
            style="background: var(--bg-elevated); border-color: var(--border)"
          >
            <div class="text-[15px] font-bold" style="color: var(--text-primary)">
              {{ detail.stunt.name }}
            </div>
            <p class="text-[12.5px] leading-relaxed whitespace-pre-line" style="color: var(--text-secondary)">
              {{ detail.stunt.description || '暂无官方绝技说明' }}
            </p>
          </div>
          <div
            v-else
            class="p-3.5 rounded-lg border text-[12.5px]"
            style="background: var(--bg-elevated); border-color: var(--border); color: var(--text-muted)"
          >
            当前未读取到已装备绝技信息
          </div>
        </div>

        <!-- 已佩戴神通 -->
        <div class="surface-panel p-3 flex flex-col gap-2">
          <div class="flex items-center justify-between gap-2">
            <div class="flex items-center gap-2">
              <span
                class="w-7 h-7 rounded-lg flex items-center justify-center border"
                style="background: var(--accent-soft); border-color: var(--accent-border); color: var(--accent)"
              >
                <Icon name="sparkles" :size="15" />
              </span>
              <h3 class="text-[14px] font-semibold" style="color: var(--text-primary)">神通</h3>
            </div>
            <span class="font-mono-num text-[11.5px]" style="color: var(--text-muted)">
              已佩戴 {{ detail.supernaturals?.length || 0 }} 项
            </span>
          </div>

          <div v-if="detail.supernaturals && detail.supernaturals.length > 0" class="flex flex-col gap-2">
            <div
              v-for="sn in detail.supernaturals"
              :key="sn.id"
              class="p-2.5 rounded-lg border flex flex-col gap-1"
              style="background: var(--bg-elevated); border-color: var(--border)"
            >
              <div class="flex items-center justify-between gap-2">
                <div class="flex items-center gap-2">
                  <span class="text-[13.5px] font-semibold" style="color: var(--text-primary)">{{ sn.name }}</span>
                  <span
                    v-if="sn.level && sn.level > 0 && !sn.name.includes('级')"
                    class="font-mono-num text-[10.5px] px-1.5 py-0.5 rounded border"
                    style="background: var(--accent-soft); border-color: var(--accent-border); color: var(--accent)"
                  >
                    {{ sn.level }}级
                  </span>
                </div>
                <span class="font-mono-num text-[11px]" style="color: var(--text-muted)">#{{ sn.id }}</span>
              </div>
              <p class="text-[12px] leading-relaxed" style="color: var(--text-secondary)">
                {{ sn.description || '暂无官方神通效果说明' }}
              </p>
            </div>
          </div>
          <div
            v-else
            class="p-3.5 rounded-lg border text-[12.5px]"
            style="background: var(--bg-elevated); border-color: var(--border); color: var(--text-muted)"
          >
            当前未佩戴神通（或神通系统尚未开启）
          </div>
        </div>
      </section>

      <!-- 详细属性筛选与展示选项条 -->
      <section class="surface-panel p-3.5 flex flex-wrap items-center justify-between gap-2.5">
        <div class="flex items-center gap-2 flex-1 min-w-[200px] max-w-sm">
          <div class="relative flex-1">
            <Icon
              name="search"
              :size="14"
              class="absolute left-2.5 top-1/2 -translate-y-1/2 pointer-events-none"
              style="color: var(--text-muted)"
            />
            <input
              v-model="searchText"
              type="text"
              class="field-input !pl-8 !min-h-[34px] !text-[12.5px]"
              placeholder="搜索属性名称或官方说明（如 暴击 / 神甲 / 封印）..."
            />
          </div>
        </div>

        <div class="flex flex-wrap items-center gap-2 text-[12px]">
          <span class="font-mono-num px-2 py-1 rounded border" style="background: var(--bg-subtle); border-color: var(--border); color: var(--text-secondary)">
            有效属性 {{ nonZeroAttrCount }} / {{ totalAttrCount }}
          </span>
          <button
            type="button"
            class="min-h-[32px] px-2.5 rounded-lg border cursor-pointer font-medium"
            :style="
              showBreakdown
                ? { background: 'var(--accent-soft)', borderColor: 'var(--accent-border)', color: 'var(--accent)' }
                : { background: 'var(--bg-elevated)', borderColor: 'var(--border)', color: 'var(--text-secondary)' }
            "
            @click="showBreakdown = !showBreakdown"
          >
            基础 + 加成拆解
          </button>
          <button
            type="button"
            class="min-h-[32px] px-2.5 rounded-lg border cursor-pointer font-medium"
            :style="
              hideZeroOptional
                ? { background: 'var(--accent-soft)', borderColor: 'var(--accent-border)', color: 'var(--accent)' }
                : { background: 'var(--bg-elevated)', borderColor: 'var(--border)', color: 'var(--text-secondary)' }
            "
            @click="hideZeroOptional = !hideZeroOptional"
          >
            隐藏为 0 的特殊/额外属性
          </button>
        </div>
      </section>

      <!-- 核心 4 大属性分组（基础满宽 4 列；攻击/防御/成圣 3 列齐平，高密度横排数值条） -->
      <section class="grid grid-cols-1 lg:grid-cols-3 gap-3">
        <div
          v-for="cat in coreCategories"
          :key="cat.id"
          class="surface-panel p-3 flex flex-col gap-2"
          :class="cat.id === 1 ? 'lg:col-span-3' : ''"
        >
          <div class="flex items-center justify-between gap-2 pb-1.5 border-b" style="border-color: var(--border)">
            <div class="flex items-center gap-2">
              <span class="w-1.5 h-3.5 rounded-full" :style="{ background: categoryTone(cat.id) }" />
              <h3 class="text-[13.5px] font-semibold" style="color: var(--text-primary)">{{ cat.name }}</h3>
            </div>
            <span class="font-mono-num text-[11px]" style="color: var(--text-muted)">{{ cat.attrs.length }} 项</span>
          </div>

          <div
            class="grid gap-1.5"
            :class="cat.id === 1 ? 'grid-cols-1 sm:grid-cols-2 lg:grid-cols-4' : 'grid-cols-1 sm:grid-cols-2 lg:grid-cols-1 xl:grid-cols-2'"
          >
            <button
              v-for="attr in cat.attrs"
              :key="attr.attr_id"
              type="button"
              class="text-left px-2.5 py-1.5 rounded-md border transition-colors cursor-pointer flex flex-col gap-0.5 min-w-0"
              :style="
                expandedAttrId === attr.attr_id
                  ? { background: 'var(--accent-soft)', borderColor: 'var(--accent)' }
                  : { background: 'var(--bg-elevated)', borderColor: 'var(--border)' }
              "
              :title="attr.desc || attr.name"
              @click="toggleAttrDesc(attr)"
            >
              <div class="flex items-baseline justify-between gap-2 min-w-0">
                <span class="text-[12px] font-medium truncate" style="color: var(--text-secondary)">
                  {{ attr.name }}
                </span>
                <span
                  class="font-mono-num text-[13.5px] font-bold shrink-0"
                  :style="{ color: attr.total_val !== 0 ? 'var(--text-primary)' : 'var(--text-muted)' }"
                >
                  {{ formatStatDisplay(attr.total_text, attr.add_type) }}
                </span>
              </div>

              <div
                v-if="showBreakdown"
                class="font-mono-num text-[10.5px] flex items-center justify-between gap-1.5"
                style="color: var(--text-muted)"
              >
                <span class="truncate">基础 {{ formatStatDisplay(attr.base_text, attr.add_type) }}</span>
                <span
                  v-if="attr.extra_val !== 0"
                  class="font-medium shrink-0"
                  :style="{ color: attr.extra_val > 0 ? 'var(--ok)' : 'var(--danger)' }"
                >
                  {{ formatStatDisplay(attr.extra_text, attr.add_type) }}
                </span>
              </div>

              <p
                v-if="expandedAttrId === attr.attr_id && attr.desc"
                class="mt-1 pt-1 border-t text-[11px] leading-relaxed"
                style="border-color: var(--border); color: var(--text-secondary)"
              >
                {{ attr.desc }}
              </p>
            </button>
          </div>
        </div>
      </section>

      <!-- 扩展 2 大属性分组（特殊属性 / 额外属性，紧凑高密度 5 列） -->
      <section class="flex flex-col gap-3">
        <div
          v-for="cat in extendedCategories"
          :key="cat.id"
          class="surface-panel p-3 flex flex-col gap-2"
        >
          <div class="flex items-center justify-between gap-2 pb-1.5 border-b" style="border-color: var(--border)">
            <div class="flex items-center gap-2">
              <span class="w-1.5 h-3.5 rounded-full" :style="{ background: categoryTone(cat.id) }" />
              <h3 class="text-[13.5px] font-semibold" style="color: var(--text-primary)">{{ cat.name }}</h3>
            </div>
            <span class="font-mono-num text-[11px]" style="color: var(--text-muted)">{{ cat.attrs.length }} 项</span>
          </div>

          <div class="grid grid-cols-1 sm:grid-cols-2 md:grid-cols-3 lg:grid-cols-4 xl:grid-cols-5 gap-1.5">
            <button
              v-for="attr in cat.attrs"
              :key="attr.attr_id"
              type="button"
              class="text-left px-2.5 py-1.5 rounded-md border transition-colors cursor-pointer flex flex-col gap-0.5 min-w-0"
              :style="
                expandedAttrId === attr.attr_id
                  ? { background: 'var(--accent-soft)', borderColor: 'var(--accent)' }
                  : attr.total_val !== 0
                    ? { background: 'var(--bg-elevated)', borderColor: 'var(--border-strong)' }
                    : { background: 'var(--bg-elevated)', borderColor: 'var(--border)', opacity: '0.74' }
              "
              :title="attr.desc || attr.name"
              @click="toggleAttrDesc(attr)"
            >
              <div class="flex items-baseline justify-between gap-2 min-w-0">
                <span class="text-[12px] font-medium truncate" style="color: var(--text-secondary)">
                  {{ attr.name }}
                </span>
                <span
                  class="font-mono-num text-[13px] font-semibold shrink-0"
                  :style="{ color: attr.total_val !== 0 ? 'var(--text-primary)' : 'var(--text-muted)' }"
                >
                  {{ formatStatDisplay(attr.total_text, attr.add_type) }}
                </span>
              </div>

              <div
                v-if="showBreakdown && (attr.base_val !== 0 || attr.extra_val !== 0)"
                class="font-mono-num text-[10px] flex items-center justify-between gap-1.5"
                style="color: var(--text-muted)"
              >
                <span class="truncate">基础 {{ formatStatDisplay(attr.base_text, attr.add_type) }}</span>
                <span
                  v-if="attr.extra_val !== 0"
                  class="shrink-0"
                  :style="{ color: attr.extra_val > 0 ? 'var(--ok)' : 'var(--danger)' }"
                >
                  {{ formatStatDisplay(attr.extra_text, attr.add_type) }}
                </span>
              </div>

              <p
                v-if="expandedAttrId === attr.attr_id && attr.desc"
                class="mt-1 pt-1 border-t text-[11px] leading-relaxed"
                style="border-color: var(--border); color: var(--text-secondary)"
              >
                {{ attr.desc }}
              </p>
            </button>
          </div>
        </div>
      </section>

      <div
        v-if="filteredCategories.length === 0"
        class="surface-panel p-8 text-center text-[13px]"
        style="color: var(--text-muted)"
      >
        没有匹配「{{ searchText }}」的属性项，请调整搜索词或筛选条件。
      </div>
    </template>
    </template>
  </div>
</template>
