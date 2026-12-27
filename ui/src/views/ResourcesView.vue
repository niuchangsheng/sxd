<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import Icon from '@/components/Icon.vue'
import { ApiError } from '@/lib/api'
import { formatCoins, formatNumber } from '@/lib/format'
import {
  formatCacheRemaining,
  formatShortTimestamp,
  readCachedRoleResources,
  writeCachedRoleResources,
} from '@/lib/inspectorCache'
import { activeNode, activeNodeId, getClientForNode } from '@/stores/nodes'
import { pushToast } from '@/stores/toast'
import type { RoleResourceItem, RoleResourcesSnapshot } from '@/types/api'

const props = defineProps<{
  initialRoleId?: string
}>()

const selectedRoleId = ref('')
const loading = ref(false)
const loadError = ref('')
const snapshot = ref<RoleResourcesSnapshot | null>(null)
const cacheStatus = ref<{
  source: 'local' | 'server_cache' | 'live'
  cachedAt: number
  expiresAt: number
  staleFallback: boolean
} | null>(null)

const activeCategory = ref<0 | 1 | 2 | 3>(0)
const onlyOwned = ref(false)
const hideLocked = ref(false)
const sortMode = ref<'official' | 'quantity'>('official')
const searchText = ref('')
const expandedItemId = ref<number | null>(null)

const availableRoles = computed(() => activeNode.value.roles || [])

function pickDefaultRoleId(): string {
  const roles = availableRoles.value
  if (props.initialRoleId && roles.some((r) => r.role_id === props.initialRoleId)) {
    return props.initialRoleId
  }
  const active = roles.find((r) => r.state === 'Active')
  return active?.role_id || roles[0]?.role_id || ''
}

function qualityAccent(q: number): { bar: string; label: string; color: string } {
  switch (q) {
    case 5:
      return { bar: '#D97706', label: '传说', color: '#B45309' }
    case 4:
      return { bar: '#9333EA', label: '史诗', color: '#7E22CE' }
    case 3:
      return { bar: '#2563EB', label: '精良', color: '#1D4ED8' }
    case 2:
      return { bar: '#16A34A', label: '优秀', color: '#15803D' }
    default:
      return { bar: 'var(--border-strong)', label: '普通', color: 'var(--text-muted)' }
  }
}

const categoryTabs = computed(() => {
  const s = snapshot.value
  const cats = s?.categories || [
    { type: 1, name: '基础常用资源', total_count: 0, open_count: 0, owned_count: 0 },
    { type: 2, name: '进阶珍稀资源', total_count: 0, open_count: 0, owned_count: 0 },
    { type: 3, name: '幻兽宝石', total_count: 0, open_count: 0, owned_count: 0 },
  ]
  return [
    {
      type: 0 as const,
      name: '全部资源',
      total_count: s?.total_count || 0,
      owned_count: s?.owned_count || 0,
    },
    ...cats.map((c) => ({
      type: c.type as 1 | 2 | 3,
      name: c.name,
      total_count: c.total_count,
      owned_count: c.owned_count,
    })),
  ]
})

const filteredItems = computed<RoleResourceItem[]>(() => {
  if (!snapshot.value) return []
  const q = searchText.value.trim().toLowerCase()
  const list = (snapshot.value.items || []).filter((it) => {
    if (activeCategory.value !== 0 && it.type !== activeCategory.value) return false
    if (onlyOwned.value && it.quantity <= 0) return false
    if (hideLocked.value && !it.is_fun_open) return false
    if (q) {
      const hitName = it.name.toLowerCase().includes(q)
      const hitId = String(it.item_id).includes(q)
      const hitHint = (it.unlock_hint || '').toLowerCase().includes(q)
      const hitDesc = (it.description || '').toLowerCase().includes(q)
      const hitCat = it.category_name.toLowerCase().includes(q)
      if (!hitName && !hitId && !hitHint && !hitDesc && !hitCat) return false
    }
    return true
  })

  if (sortMode.value === 'quantity') {
    return [...list].sort((a, b) => {
      if (a.quantity !== b.quantity) return b.quantity - a.quantity
      if (a.is_fun_open !== b.is_fun_open) return a.is_fun_open ? -1 : 1
      return a.sort - b.sort
    })
  }
  return list
})

function toggleExpand(item: RoleResourceItem) {
  expandedItemId.value = expandedItemId.value === item.item_id ? null : item.item_id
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

async function fetchResources(forceRefresh = false) {
  const roleId = selectedRoleId.value
  const nodeId = activeNodeId.value
  if (!roleId) {
    snapshot.value = null
    cacheStatus.value = null
    loadError.value = ''
    return
  }

  const cached = readCachedRoleResources(nodeId, roleId)
  if (!forceRefresh && cached && !cached.expired) {
    snapshot.value = cached.data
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
    snapshot.value = cached.data
    cacheStatus.value = {
      source: 'local',
      cachedAt: cached.cachedAt,
      expiresAt: cached.expiresAt,
      staleFallback: true,
    }
  } else if (!forceRefresh) {
    snapshot.value = null
    cacheStatus.value = null
  }

  loading.value = true
  loadError.value = ''
  try {
    const client = getClientForNode(nodeId)
    const snap = await client.getRoleResources(roleId, forceRefresh)
    snapshot.value = snap
    const timing = writeCachedRoleResources(nodeId, roleId, snap)
    cacheStatus.value = {
      source: snap.from_cache ? 'server_cache' : 'live',
      cachedAt: timing.cachedAt,
      expiresAt: timing.expiresAt,
      staleFallback: false,
    }
    if (forceRefresh) {
      pushToast(`已从游戏服实时刷新资源总览（缓存 1 天）`, 'ok', 2800)
    }
  } catch (err) {
    const msg =
      err instanceof ApiError
        ? err.message
        : err instanceof Error
          ? err.message
          : '拉取资源总览失败'
    loadError.value = snapshot.value ? `${msg}（当前展示上次缓存快照）` : msg
  } finally {
    loading.value = false
  }
}

function handleSelectRole(roleId: string) {
  if (roleId === selectedRoleId.value && snapshot.value) return
  selectedRoleId.value = roleId
  expandedItemId.value = null
  void fetchResources(false)
}

watch(
  () => [activeNodeId.value, props.initialRoleId, availableRoles.value.map((r) => r.role_id).join(',')],
  () => {
    const roles = availableRoles.value
    if (roles.length === 0) {
      selectedRoleId.value = ''
      snapshot.value = null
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
      void fetchResources(false)
    } else if (desired && !snapshot.value && !loading.value) {
      void fetchResources(false)
    }
  },
  { immediate: true },
)
</script>

<template>
  <div class="flex flex-col gap-4">
    <!-- 顶部角色选择与刷新控制条 -->
    <section class="surface-panel p-3.5 flex flex-wrap items-center justify-between gap-3">
      <div class="flex flex-wrap items-center gap-2 min-w-0">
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

      <div class="flex flex-wrap items-center gap-2 shrink-0">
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
          class="btn-primary !min-h-[34px] !px-3 !text-[12.5px]"
          :disabled="loading || !selectedRoleId"
          title="强制从游戏主服重新拉取最新数据并更新 1 天本地缓存"
          @click="void fetchResources(true)"
        >
          <Icon name="refresh" :size="14" :class="{ 'animate-spin': loading }" />
          <span>{{ loading ? '拉取中...' : '实时刷新' }}</span>
        </button>
      </div>
    </section>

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
      <button type="button" class="btn-secondary !min-h-[32px] !text-[12px]" @click="void fetchResources(true)">
        重试
      </button>
    </div>

    <!-- 首次加载占位 -->
    <div
      v-if="loading && !snapshot"
      class="surface-panel p-10 flex flex-col items-center justify-center gap-2.5 text-center"
    >
      <Icon name="refresh" :size="22" class="animate-spin" style="color: var(--accent)" />
      <p class="text-[13px] font-medium" style="color: var(--text-secondary)">
        正在实时向游戏主服拉取资源总览（Mod 556/1）...
      </p>
    </div>

    <template v-if="snapshot">
      <!-- 顶部基础货币与总览统计条（紧凑单排） -->
      <section class="grid grid-cols-2 sm:grid-cols-3 lg:grid-cols-5 gap-2">
        <div class="surface-panel px-3 py-2 min-w-0 flex items-baseline justify-between gap-2">
          <span class="text-[11.5px] shrink-0" style="color: var(--text-muted)">铜钱</span>
          <span
            class="font-mono-num text-[15px] font-bold truncate"
            style="color: var(--text-primary)"
            :title="formatNumber(snapshot.wallet.coins)"
          >
            {{ formatCoins(snapshot.wallet.coins) }}
          </span>
        </div>

        <div class="surface-panel px-3 py-2 min-w-0 flex items-baseline justify-between gap-2">
          <span class="text-[11.5px] shrink-0" style="color: var(--text-muted)">元宝</span>
          <span class="font-mono-num text-[15px] font-bold truncate" style="color: var(--text-primary)" title="严守 0 元宝红线">
            {{ formatNumber(snapshot.wallet.ingots) }}
          </span>
        </div>

        <div class="surface-panel px-3 py-2 min-w-0 flex items-baseline justify-between gap-2">
          <span class="text-[11.5px] shrink-0" style="color: var(--text-muted)">体力</span>
          <span class="font-mono-num text-[15px] font-bold truncate" style="color: var(--text-primary)">
            {{ snapshot.wallet.stamina }}/{{ snapshot.wallet.max_stamina || 300 }}
            <span v-if="snapshot.wallet.extra_stamina > 0" class="text-[11.5px]" style="color: var(--accent)">
              +{{ snapshot.wallet.extra_stamina }}
            </span>
          </span>
        </div>

        <div class="surface-panel px-3 py-2 min-w-0 flex items-baseline justify-between gap-2">
          <span class="text-[11.5px] shrink-0" style="color: var(--text-muted)">已开放</span>
          <span class="font-mono-num text-[15px] font-bold" style="color: var(--ok)">
            {{ snapshot.open_count }}<span class="text-[11px] font-normal" style="color: var(--text-muted)">/{{ snapshot.total_count }}</span>
          </span>
        </div>

        <div class="surface-panel px-3 py-2 min-w-0 col-span-2 sm:col-span-1 flex items-baseline justify-between gap-2">
          <span class="text-[11.5px] shrink-0" style="color: var(--text-muted)">有库存</span>
          <span class="font-mono-num text-[15px] font-bold" style="color: var(--accent)">
            {{ snapshot.owned_count }}<span class="text-[11px] font-normal ml-0.5" style="color: var(--text-muted)">种</span>
          </span>
        </div>
      </section>

      <!-- 官方 3 大资源分类页签 + 快捷筛选与搜索 -->
      <section class="surface-panel p-3 flex flex-col gap-2.5">
        <div class="flex flex-nowrap overflow-x-auto sm:flex-wrap items-center gap-1.5 pb-0.5">
          <button
            v-for="tab in categoryTabs"
            :key="tab.type"
            type="button"
            class="shrink-0 min-h-[32px] px-2.5 py-1 rounded-lg border text-[12px] font-medium cursor-pointer inline-flex items-center gap-1.5 transition-colors"
            :style="
              activeCategory === tab.type
                ? { background: 'var(--accent-soft)', borderColor: 'var(--accent)', color: 'var(--accent)' }
                : { background: 'var(--bg-elevated)', borderColor: 'var(--border)', color: 'var(--text-secondary)' }
            "
            @click="activeCategory = tab.type"
          >
            <span>{{ tab.name }}</span>
            <span class="font-mono-num text-[11px] opacity-80">
              {{ tab.owned_count }}/{{ tab.total_count }}
            </span>
          </button>
        </div>

        <div class="flex flex-wrap items-center justify-between gap-2.5 pt-2 border-t" style="border-color: var(--border)">
          <div class="relative flex-1 min-w-[200px] max-w-md">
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
              placeholder="搜索资源名称、道具 ID、用途或开启条件（如 黄玉牌 / 仙令 / 龙纹）..."
            />
          </div>

          <div class="flex flex-wrap items-center gap-1.5 text-[12px]">
            <button
              type="button"
              class="min-h-[32px] px-2.5 rounded-lg border cursor-pointer font-medium"
              :style="
                onlyOwned
                  ? { background: 'var(--accent-soft)', borderColor: 'var(--accent-border)', color: 'var(--accent)' }
                  : { background: 'var(--bg-elevated)', borderColor: 'var(--border)', color: 'var(--text-secondary)' }
              "
              @click="onlyOwned = !onlyOwned"
            >
              仅看已有库存 (&gt;0)
            </button>
            <button
              type="button"
              class="min-h-[32px] px-2.5 rounded-lg border cursor-pointer font-medium"
              :style="
                hideLocked
                  ? { background: 'var(--accent-soft)', borderColor: 'var(--accent-border)', color: 'var(--accent)' }
                  : { background: 'var(--bg-elevated)', borderColor: 'var(--border)', color: 'var(--text-secondary)' }
              "
              @click="hideLocked = !hideLocked"
            >
              隐藏未开放
            </button>
            <button
              type="button"
              class="min-h-[32px] px-2.5 rounded-lg border cursor-pointer font-medium"
              :style="
                sortMode === 'quantity'
                  ? { background: 'var(--accent-soft)', borderColor: 'var(--accent-border)', color: 'var(--accent)' }
                  : { background: 'var(--bg-elevated)', borderColor: 'var(--border)', color: 'var(--text-secondary)' }
              "
              @click="sortMode = sortMode === 'official' ? 'quantity' : 'official'"
            >
              {{ sortMode === 'official' ? '排序：官方顺序' : '排序：库存降序' }}
            </button>
            <span class="font-mono-num text-[11.5px] px-1.5" style="color: var(--text-muted)">
              显示 {{ filteredItems.length }} 项
            </span>
          </div>
        </div>
      </section>

      <!-- 资源卡片网格（高密度紧凑条目，点击展开编号与完整说明） -->
      <section
        v-if="filteredItems.length > 0"
        class="grid grid-cols-1 sm:grid-cols-2 md:grid-cols-3 lg:grid-cols-4 xl:grid-cols-5 gap-2"
      >
        <button
          v-for="item in filteredItems"
          :key="item.item_id"
          type="button"
          class="text-left px-2.5 py-2 rounded-lg border transition-colors cursor-pointer flex flex-col gap-1 min-w-0 relative overflow-hidden"
          :style="
            expandedItemId === item.item_id
              ? {
                  background: 'var(--accent-soft)',
                  borderColor: 'var(--accent)',
                  borderLeftWidth: '3px',
                  borderLeftColor: qualityAccent(item.quality).bar,
                }
              : {
                  background: 'var(--bg-surface)',
                  borderColor: item.quantity > 0 ? 'var(--border-strong)' : 'var(--border)',
                  borderLeftWidth: '3px',
                  borderLeftColor: qualityAccent(item.quality).bar,
                  opacity: item.is_fun_open ? '1' : '0.72',
                }
          "
          :title="item.description || item.unlock_hint || item.name"
          @click="toggleExpand(item)"
        >
          <div class="flex items-center justify-between gap-2 min-w-0">
            <div class="min-w-0 flex-1 flex items-center gap-1.5">
              <span class="text-[12.5px] font-semibold truncate" style="color: var(--text-primary)">
                {{ item.name }}
              </span>
              <span
                v-if="!item.is_fun_open"
                class="shrink-0 text-[9.5px] px-1 py-0.5 rounded border leading-none"
                style="background: var(--warn-soft); border-color: var(--warn-border); color: var(--warn)"
              >
                未开放
              </span>
            </div>
            <span
              class="font-mono-num text-[14px] font-bold leading-tight shrink-0"
              :style="{ color: item.quantity > 0 ? 'var(--text-primary)' : 'var(--text-muted)' }"
            >
              {{ formatNumber(item.quantity) }}
            </span>
          </div>

          <div
            v-if="!item.is_fun_open && item.unlock_hint"
            class="text-[10.5px] leading-snug truncate"
            style="color: var(--warn)"
          >
            {{ item.unlock_hint }}
          </div>

          <div
            v-if="expandedItemId === item.item_id"
            class="pt-1.5 mt-0.5 border-t flex flex-col gap-1 text-[11px] leading-relaxed"
            style="border-color: var(--border); color: var(--text-secondary)"
          >
            <div class="flex items-center gap-1.5 text-[10.5px]" style="color: var(--text-muted)">
              <span class="font-mono-num">#{{ item.item_id }}</span>
              <span>·</span>
              <span>{{ item.category_name }}</span>
              <span>·</span>
              <span>{{ item.is_fun_open ? '已开放' : '未开放' }}</span>
            </div>
            <p v-if="item.description">{{ item.description }}</p>
            <p v-if="item.is_fun_open && item.unlock_hint" style="color: var(--text-muted)">
              系统说明：{{ item.unlock_hint }}
            </p>
            <p v-if="!item.description && !item.unlock_hint" style="color: var(--text-muted)">
              暂无更多说明
            </p>
          </div>
        </button>
      </section>

      <div
        v-else
        class="surface-panel p-8 text-center text-[13px]"
        style="color: var(--text-muted)"
      >
        当前筛选条件下暂无资源条目，请尝试清空搜索词或切换「全部资源」。
      </div>
    </template>
  </div>
</template>
