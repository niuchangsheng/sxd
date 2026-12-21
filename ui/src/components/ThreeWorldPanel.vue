<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import Icon from '@/components/Icon.vue'
import type { ThreeWorldYamlConfig } from '@/lib/routineYaml'
import { activeNodeId, getClientForNode } from '@/stores/nodes'
import { pushToast } from '@/stores/toast'
import type {
  RoleInfo,
  ThreeWorldElementKey,
  ThreeWorldPriorityMode,
  ThreeWorldSnapshot,
  ThreeWorldTown,
} from '@/types/api'

const props = defineProps<{
  roles: RoleInfo[]
  focusedRoleId: string
  scopeLabel: string
  yamlConfig: ThreeWorldYamlConfig
  savingYaml: boolean
}>()

const emit = defineEmits<{
  'update:yamlConfig': [val: ThreeWorldYamlConfig]
  'save-yaml': []
  refresh: []
}>()

const selectedRoleId = ref('')
const loading = ref(false)
const loadError = ref('')
const snap = ref<ThreeWorldSnapshot | null>(null)
const submitting = ref(false)
const manualDraft = ref<number[]>([])
const showCatalog = ref(false)

const ELEMENT_OPTIONS: Array<{ value: ThreeWorldElementKey; label: string }> = [
  { value: '', label: '无偏向（容量大优先）' },
  { value: 'jin', label: '金元素优先' },
  { value: 'mu', label: '木元素优先' },
  { value: 'shui', label: '水元素优先' },
  { value: 'huo', label: '火元素优先' },
  { value: 'tu', label: '土元素优先' },
]

const MODE_OPTIONS: Array<{ value: ThreeWorldPriorityMode; label: string; desc: string }> = [
  {
    value: 'max_elements',
    label: '自动按五行总和重排（推荐）',
    desc: '每次调度及次日 00:05 新区域解锁后自动选出五行总和最高的 3 座已解锁城镇并同步',
  },
  {
    value: 'manual',
    label: '手动固定 3 优先级',
    desc: '按下方保存的 3 座城镇顺位自动同步，不随新区域解锁自动改写',
  },
  {
    value: 'off',
    label: '仅沿用游戏内配置',
    desc: '不改动游戏服务端当前已保存的 3 优先级，仅执行自动进房与结算',
  },
]

watch(
  [() => props.focusedRoleId, () => props.roles.map((r) => r.role_id).join(',')],
  () => {
    if (props.focusedRoleId && props.roles.some((r) => r.role_id === props.focusedRoleId)) {
      selectedRoleId.value = props.focusedRoleId
    } else if (!selectedRoleId.value || !props.roles.some((r) => r.role_id === selectedRoleId.value)) {
      selectedRoleId.value = props.roles[0]?.role_id || ''
    }
  },
  { immediate: true },
)

function syncManualDraftFromSnapshot(s: ThreeWorldSnapshot | null) {
  if (!s) {
    manualDraft.value = []
    return
  }
  const cur = (s.current_priorities || []).filter((id) => id > 0)
  manualDraft.value = cur.slice(0, 3)
}

async function fetchSnapshot() {
  if (!selectedRoleId.value) return
  loading.value = true
  loadError.value = ''
  try {
    const res = await getClientForNode(activeNodeId.value).getRoleThreeWorld(
      selectedRoleId.value,
      props.yamlConfig.preferElement,
    )
    snap.value = res
    syncManualDraftFromSnapshot(res)
  } catch (err) {
    loadError.value = err instanceof Error ? err.message : '加载三界修炼实时状态失败'
    snap.value = null
  } finally {
    loading.value = false
  }
}

watch(
  [() => selectedRoleId.value, () => activeNodeId.value],
  ([nextRole, nextNode], prev) => {
    if (prev && prev[0] === nextRole && prev[1] === nextNode) return
    if (!nextRole) return
    void fetchSnapshot()
  },
  { immediate: true },
)

const townById = computed(() => {
  const m = new Map<number, ThreeWorldTown>()
  for (const t of snap.value?.catalog || []) m.set(t.town_id, t)
  for (const t of snap.value?.towns || []) m.set(t.town_id, t)
  return m
})

function townName(id: number): string {
  if (!id || id <= 0) return '未设置'
  return townById.value.get(id)?.name || `城镇#${id}`
}

function townSum(id: number): number {
  return townById.value.get(id)?.element_sum || 0
}

function townElementsText(id: number): string {
  return townById.value.get(id)?.elements_text || ''
}

const unlockedCount = computed(() => (snap.value?.towns || []).filter((t) => t.is_unlock).length)

function elementYield(t: ThreeWorldTown, elem: ThreeWorldElementKey): number {
  switch (elem) {
    case 'jin':
      return t.jin
    case 'mu':
      return t.mu
    case 'shui':
      return t.shui
    case 'huo':
      return t.huo
    case 'tu':
      return t.tu
    default:
      return 0
  }
}

const preferElementLabel = computed(
  () => ELEMENT_OPTIONS.find((o) => o.value === props.yamlConfig.preferElement)?.label || '无偏向（容量大优先）',
)

// 前端即时按「已解锁优先 → 五行总和降序 → 偏向元素降序 → 容量降序 → town_id 升序」重排，
// 切换偏向元素下拉框时无需等待网络请求即可实时预览 Top 3 与 #4/#5 兜底顺位。
const liveRankedTowns = computed<ThreeWorldTown[]>(() => {
  const list = [...(snap.value?.towns || [])]
  const elem = props.yamlConfig.preferElement
  list.sort((a, b) => {
    if (a.is_unlock !== b.is_unlock) return a.is_unlock ? -1 : 1
    if (a.element_sum !== b.element_sum) return b.element_sum - a.element_sum
    if (elem) {
      const diff = elementYield(b, elem) - elementYield(a, elem)
      if (diff !== 0) return diff
    }
    if (a.capacity !== b.capacity) return b.capacity - a.capacity
    return a.town_id - b.town_id
  })
  return list
})

const liveRecommendedPriorities = computed<number[]>(() => {
  const top = liveRankedTowns.value.slice(0, 3).map((t) => t.town_id)
  return [top[0] || 0, top[1] || 0, top[2] || 0]
})

const liveFallbackTowns = computed<ThreeWorldTown[]>(() => {
  const topSet = new Set(liveRecommendedPriorities.value.filter((id) => id > 0))
  return liveRankedTowns.value.filter((t) => t.is_unlock && !topSet.has(t.town_id))
})

const isCurrentOutdated = computed(() => {
  if (!snap.value || !snap.value.open || snap.value.towns.length === 0) return false
  const cur = snap.value.current_priorities || []
  const rec = liveRecommendedPriorities.value
  for (let i = 0; i < 3; i++) {
    if ((cur[i] || 0) !== (rec[i] || 0)) return true
  }
  return false
})

function draftRank(townId: number): number {
  const idx = manualDraft.value.indexOf(townId)
  return idx >= 0 ? idx + 1 : 0
}

function toggleManualTown(townId: number) {
  const next = [...manualDraft.value]
  const idx = next.indexOf(townId)
  if (idx >= 0) {
    next.splice(idx, 1)
  } else {
    if (next.length >= 3) {
      pushToast('自动修炼最多配置 3 个优先级，请先取消一个已选项', 'warn')
      return
    }
    next.push(townId)
  }
  manualDraft.value = next
}

function moveManualTown(index: number, delta: -1 | 1) {
  const target = index + delta
  if (target < 0 || target >= manualDraft.value.length) return
  const next = [...manualDraft.value]
  const [item] = next.splice(index, 1)
  next.splice(target, 0, item)
  manualDraft.value = next
}

function useRecommendedInDraft() {
  const rec = liveRecommendedPriorities.value.filter((id) => id > 0)
  manualDraft.value = rec.slice(0, 3)
}

async function syncAutoRecommended() {
  if (!selectedRoleId.value) return
  submitting.value = true
  try {
    const res = await getClientForNode(activeNodeId.value).setRoleThreeWorldAutoPractice(
      selectedRoleId.value,
      {
        mode: 'auto',
        prefer_element: props.yamlConfig.preferElement,
        trigger_now: true,
      },
    )
    if (res.snapshot) {
      snap.value = res.snapshot
      syncManualDraftFromSnapshot(res.snapshot)
    }
    pushToast(res.message || '已按五行总和自动同步 3 优先级', 'ok', 4500)
    emit('refresh')
  } catch (err) {
    pushToast(err instanceof Error ? err.message : '自动同步优先级失败', 'danger', 5000)
  } finally {
    submitting.value = false
  }
}

async function syncManualToGame() {
  if (!selectedRoleId.value) return
  submitting.value = true
  try {
    const res = await getClientForNode(activeNodeId.value).setRoleThreeWorldAutoPractice(
      selectedRoleId.value,
      {
        mode: 'manual',
        prefer_element: props.yamlConfig.preferElement,
        town_ids: manualDraft.value.slice(0, 3),
        trigger_now: true,
      },
    )
    if (res.snapshot) {
      snap.value = res.snapshot
      syncManualDraftFromSnapshot(res.snapshot)
    }
    pushToast(res.message || '已将手动 3 优先级同步到游戏服务端', 'ok', 4500)
    emit('refresh')
  } catch (err) {
    pushToast(err instanceof Error ? err.message : '同步手动优先级失败', 'danger', 5000)
  } finally {
    submitting.value = false
  }
}

function updateYamlField<K extends keyof ThreeWorldYamlConfig>(
  key: K,
  val: ThreeWorldYamlConfig[K],
) {
  emit('update:yamlConfig', {
    ...props.yamlConfig,
    [key]: val,
  })
}

function fillDraftToYamlManual() {
  emit('update:yamlConfig', {
    ...props.yamlConfig,
    autoPriorityMode: 'manual',
    manualTowns: [...manualDraft.value.slice(0, 3)],
  })
  pushToast('已将上方 3 优先级填入 YAML 手动清单（点击下方保存策略写入文件）', 'ok')
}

function elementBadges(t: ThreeWorldTown): Array<{ label: string; color: string }> {
  const list: Array<{ label: string; color: string }> = []
  if (t.jin > 0) list.push({ label: `金${t.jin}`, color: '#ca8a04' })
  if (t.mu > 0) list.push({ label: `木${t.mu}`, color: '#16a34a' })
  if (t.shui > 0) list.push({ label: `水${t.shui}`, color: '#2563eb' })
  if (t.huo > 0) list.push({ label: `火${t.huo}`, color: '#dc2626' })
  if (t.tu > 0) list.push({ label: `土${t.tu}`, color: '#b45309' })
  return list
}
</script>

<template>
  <div class="flex flex-col gap-3.5">
    <!-- 顶栏：角色切换 + 实时状态徽章 + 刷新按钮 -->
    <div class="flex flex-wrap items-center justify-between gap-2">
      <div class="flex flex-wrap items-center gap-1.5">
        <span class="text-[13px] font-semibold" style="color: var(--text-primary)">
          三界修炼 · 自动修炼 3 优先级 (Mod 529/531)
        </span>
        <span
          v-if="snap"
          class="text-[11px] font-medium px-2 py-0.5 rounded-full border"
          :style="
            !snap.function_open || !snap.open
              ? { background: 'var(--bg-subtle)', borderColor: 'var(--border)', color: 'var(--text-muted)' }
              : { background: 'var(--ok-soft)', borderColor: 'var(--ok-border)', color: 'var(--ok)' }
          "
        >
          {{ snap.status_text }}{{ snap.field_id > 0 ? ` · 战区#${snap.field_id}` : '' }}
        </span>
      </div>

      <div class="flex items-center gap-1.5">
        <select
          v-if="roles.length > 1"
          v-model="selectedRoleId"
          class="field-input !min-h-[30px] !py-0.5 !px-2 text-[12px]"
        >
          <option v-for="r in roles" :key="r.role_id" :value="r.role_id">
            {{ r.character_name || r.role_name }} ({{ r.server_id }})
          </option>
        </select>
        <button
          type="button"
          class="btn-secondary !min-h-[30px] !px-2.5 !text-[12px]"
          :disabled="loading"
          @click="void fetchSnapshot()"
        >
          <Icon name="refresh" :size="12" />
          <span>{{ loading ? '拉取中...' : '刷新实时区域' }}</span>
        </button>
      </div>
    </div>

    <!-- 加载/错误/未开放 -->
    <div v-if="loading && !snap" class="text-[12px] py-3" style="color: var(--text-muted)">
      正在连接三界跨服读取本季刷出城镇、实时解锁状态与自动修炼 3 优先级...
    </div>
    <div
      v-else-if="loadError"
      class="px-3 py-2 rounded-lg border text-[12px]"
      style="background: var(--danger-soft); border-color: var(--danger-border); color: var(--danger)"
    >
      {{ loadError }}
    </div>
    <div
      v-else-if="snap && (!snap.function_open || !snap.open)"
      class="px-3 py-2.5 rounded-lg border text-[12px] flex flex-col gap-1"
      style="background: var(--bg-elevated); border-color: var(--border); color: var(--text-secondary)"
    >
      <div>
        当前状态：<strong>{{ snap.status_text }}</strong>
        <span v-if="snap.next_time_text"> · 预计节点：{{ snap.next_time_text }}</span>
      </div>
      <div class="text-[11.5px]" style="color: var(--text-muted)">
        开放后挂机引擎将自动连接三界跨服读取每日解锁区域，并按下方策略动态重排五行总数和最高的 Top 3 优先级。
      </div>
    </div>

    <!-- 实时开放区主体 -->
    <template v-else-if="snap && snap.open">
      <!-- 当前修炼位置 & 进度概览 -->
      <div class="grid grid-cols-2 sm:grid-cols-4 gap-2 text-[11.5px]">
        <div class="rounded-lg border px-2.5 py-1.5" style="background: var(--bg-elevated); border-color: var(--border)">
          <div style="color: var(--text-muted)">当前修炼位置</div>
          <div class="font-semibold mt-0.5 truncate" style="color: var(--text-primary)">
            {{ snap.current_town_name || '暂未进房' }}{{ snap.current_room_id > 0 ? ` #${snap.current_room_id}` : '' }}
          </div>
        </div>
        <div class="rounded-lg border px-2.5 py-1.5" style="background: var(--bg-elevated); border-color: var(--border)">
          <div style="color: var(--text-muted)">已解锁区域</div>
          <div class="font-mono-num font-semibold mt-0.5" style="color: var(--text-primary)">
            {{ unlockedCount }} / {{ snap.towns.length }} 座
          </div>
        </div>
        <div class="rounded-lg border px-2.5 py-1.5" style="background: var(--bg-elevated); border-color: var(--border)">
          <div style="color: var(--text-muted)">炼化 / 周限</div>
          <div class="font-mono-num font-semibold mt-0.5" style="color: var(--text-primary)">
            {{ snap.refine_times }}/{{ snap.refine_max || '—' }} · 周 {{ snap.week_num }}/{{ snap.week_max || '—' }}
          </div>
        </div>
        <div class="rounded-lg border px-2.5 py-1.5" style="background: var(--bg-elevated); border-color: var(--border)">
          <div style="color: var(--text-muted)">{{ snap.next_refine_text ? '下次炼化' : '赛季节点' }}</div>
          <div class="font-mono-num font-semibold mt-0.5 truncate" style="color: var(--text-primary)">
            {{ snap.next_refine_text || snap.next_time_text || '—' }}
          </div>
        </div>
      </div>

      <!-- 服务端当前 3 优先级 vs 五行总和最优推荐 Top 3 -->
      <div
        class="p-3 rounded-lg border flex flex-col gap-2.5"
        style="background: var(--bg-elevated); border-color: var(--border)"
      >
        <div class="flex flex-wrap items-center justify-between gap-2">
          <div class="flex flex-wrap items-center gap-1.5">
            <span class="text-[12.5px] font-semibold" style="color: var(--text-primary)">
              五行总数和最优 Top 3 对比
            </span>
            <span
              v-if="isCurrentOutdated"
              class="text-[10.5px] font-medium px-2 py-0.5 rounded-full border"
              style="background: var(--warn-soft); border-color: var(--warn-border); color: var(--warn)"
            >
              有更高产组合可更新
            </span>
            <span
              v-else-if="snap.towns.length > 0"
              class="text-[10.5px] font-medium px-2 py-0.5 rounded-full border"
              style="background: var(--ok-soft); border-color: var(--ok-border); color: var(--ok)"
            >
              已是最优配置
            </span>
          </div>

          <button
            type="button"
            class="btn-primary !min-h-[30px] !px-2.5 !text-[12px]"
            :disabled="submitting || snap.towns.length === 0"
            @click="void syncAutoRecommended()"
          >
            <Icon name="check" :size="12" />
            <span>{{ submitting ? '同步中...' : '按五行总和一键重排并同步' }}</span>
          </button>
        </div>

        <div class="grid grid-cols-1 sm:grid-cols-2 gap-2 text-[11.5px]">
          <div class="p-2.5 rounded-lg border" style="background: var(--bg-surface); border-color: var(--border)">
            <div class="font-medium mb-1.5" style="color: var(--text-muted)">游戏服务端当前保存</div>
            <div class="flex flex-col gap-1">
              <div v-for="idx in [0, 1, 2]" :key="`cur-${idx}`" class="flex items-center justify-between gap-2">
                <span class="font-medium" style="color: var(--text-primary)">
                  #{{ idx + 1 }} {{ townName(snap.current_priorities[idx] || 0) }}
                </span>
                <span class="font-mono-num text-[11px]" style="color: var(--text-secondary)">
                  {{ snap.current_priorities[idx] ? townElementsText(snap.current_priorities[idx]) : '—' }}
                </span>
              </div>
            </div>
          </div>

          <div
            class="p-2.5 rounded-lg border"
            style="background: var(--accent-soft); border-color: var(--accent-border)"
          >
            <div class="font-medium mb-1.5" style="color: var(--accent)">
              实时推荐（总和最高 · {{ preferElementLabel }}）
            </div>
            <div class="flex flex-col gap-1">
              <div v-for="idx in [0, 1, 2]" :key="`rec-${idx}`" class="flex items-center justify-between gap-2">
                <span class="font-semibold" style="color: var(--text-primary)">
                  #{{ idx + 1 }} {{ townName(liveRecommendedPriorities[idx] || 0) }}
                </span>
                <span class="font-mono-num text-[11px]" style="color: var(--accent)">
                  {{ liveRecommendedPriorities[idx] ? townElementsText(liveRecommendedPriorities[idx]) : '—' }}
                </span>
              </div>
            </div>
          </div>
        </div>

        <div
          v-if="yamlConfig.fallbackWhenFull && liveFallbackTowns.length > 0"
          class="text-[11px] px-2.5 py-1.5 rounded-md border"
          style="background: var(--bg-surface); border-color: var(--border); color: var(--text-secondary)"
        >
          三档均满房时自动顺延：
          <span class="font-medium" style="color: var(--text-primary)">
            {{
              liveFallbackTowns
                .slice(0, 3)
                .map((t, i) => `#${i + 4} ${t.name}(总${t.element_sum})`)
                .join(' → ')
            }}{{ liveFallbackTowns.length > 3 ? ` 等共 ${liveFallbackTowns.length} 座已解锁区域` : '' }}
          </span>
        </div>
      </div>

      <!-- 手动点选队列 + 本季全部刷出区域网格 -->
      <div v-if="snap.towns.length > 0" class="flex flex-col gap-2">
        <div class="flex flex-wrap items-center justify-between gap-2">
          <span class="text-[12px] font-semibold" style="color: var(--text-primary)">
            本季刷出区域（点击卡片可自定义 1~3 顺位，按五行总数和降序）
          </span>
          <div class="flex items-center gap-1.5">
            <button
              type="button"
              class="btn-ghost !text-[11.5px] !px-2"
              @click="useRecommendedInDraft"
            >
              载入推荐 Top 3
            </button>
            <button
              type="button"
              class="btn-ghost !text-[11.5px] !px-2"
              @click="fillDraftToYamlManual"
            >
              填入 YAML 手动列表
            </button>
          </div>
        </div>

        <!-- 已选顺位条（支持上下调序与立即同步） -->
        <div
          class="p-2.5 rounded-lg border flex flex-col gap-2"
          style="background: var(--bg-surface); border-color: var(--border-strong)"
        >
          <div v-if="manualDraft.length > 0" class="flex flex-wrap items-center gap-1.5">
            <div
              v-for="(tid, idx) in manualDraft"
              :key="`draft-${tid}`"
              class="inline-flex items-center gap-1 px-2 py-1 rounded-md border text-[11.5px]"
              style="background: var(--accent-soft); border-color: var(--accent-border)"
            >
              <span class="font-mono-num font-bold" style="color: var(--accent)">#{{ idx + 1 }}</span>
              <span class="font-semibold" style="color: var(--text-primary)">{{ townName(tid) }}</span>
              <span class="font-mono-num text-[10.5px]" style="color: var(--text-secondary)">总{{ townSum(tid) }}</span>
              <button
                type="button"
                class="px-0.5 text-[11px] cursor-pointer disabled:opacity-30"
                :disabled="idx === 0"
                title="前移"
                @click="moveManualTown(idx, -1)"
              >
                ←
              </button>
              <button
                type="button"
                class="px-0.5 text-[11px] cursor-pointer disabled:opacity-30"
                :disabled="idx === manualDraft.length - 1"
                title="后移"
                @click="moveManualTown(idx, 1)"
              >
                →
              </button>
              <button
                type="button"
                class="px-0.5 text-[11px] cursor-pointer"
                title="移除"
                @click="toggleManualTown(tid)"
              >
                ×
              </button>
            </div>
          </div>
          <div v-else class="text-[11.5px]" style="color: var(--text-muted)">
            点击下方任意区域卡片可按顺序加入 #1 / #2 / #3 优先级。
          </div>

          <div class="flex flex-wrap items-center justify-between gap-2">
            <span class="text-[11px]" style="color: var(--text-muted)">
              0 元宝红线：仅同步自动修炼优先级与免费进房，绝不加速。
            </span>
            <button
              type="button"
              class="btn-secondary !min-h-[30px] !px-2.5 !text-[12px]"
              :disabled="submitting"
              @click="void syncManualToGame()"
            >
              {{ submitting ? '提交中...' : '同步以上手动顺位到游戏' }}
            </button>
          </div>
        </div>

        <!-- 城镇网格 -->
        <div class="grid grid-cols-1 sm:grid-cols-2 gap-1.5 max-h-72 overflow-y-auto pr-0.5">
          <button
            v-for="t in liveRankedTowns"
            :key="`tw-${t.town_id}`"
            type="button"
            class="text-left px-2.5 py-2 rounded-lg border cursor-pointer transition-colors flex flex-col gap-1"
            :class="{ 'opacity-65': !t.is_unlock }"
            :style="
              draftRank(t.town_id) > 0
                ? { background: 'var(--accent-soft)', borderColor: 'var(--accent-border)' }
                : { background: 'var(--bg-surface)', borderColor: 'var(--border)' }
            "
            @click="toggleManualTown(t.town_id)"
          >
            <div class="flex items-center justify-between gap-1.5">
              <div class="flex items-center gap-1.5 min-w-0">
                <span class="text-[12.5px] font-semibold truncate" style="color: var(--text-primary)">
                  {{ t.name }}
                </span>
                <span
                  class="text-[10px] px-1.5 py-0.5 rounded shrink-0"
                  style="background: var(--bg-subtle); color: var(--text-secondary)"
                >
                  {{ t.tier_name }}
                </span>
                <span
                  class="text-[10px] px-1.5 py-0.5 rounded shrink-0"
                  :style="
                    t.is_unlock
                      ? { background: 'var(--ok-soft)', color: 'var(--ok)' }
                      : { background: 'var(--bg-subtle)', color: 'var(--text-muted)' }
                  "
                >
                  {{ t.is_unlock ? '已解锁' : '未解锁' }}
                </span>
              </div>
              <div class="flex items-center gap-1 shrink-0">
                <span
                  v-if="draftRank(t.town_id) > 0"
                  class="font-mono-num text-[10.5px] font-bold px-1.5 py-0.5 rounded"
                  style="background: var(--accent); color: var(--accent-fg)"
                >
                  已选 #{{ draftRank(t.town_id) }}
                </span>
                <span
                  v-else-if="t.seq > 0"
                  class="font-mono-num text-[10px] px-1.5 py-0.5 rounded border"
                  style="border-color: var(--ok-border); color: var(--ok)"
                >
                  现 #{{ t.seq }}
                </span>
                <span
                  class="font-mono-num text-[11px] font-bold px-1.5 py-0.5 rounded"
                  style="background: var(--bg-elevated); color: var(--text-primary)"
                >
                  总{{ t.element_sum }}
                </span>
              </div>
            </div>

            <div class="flex items-center justify-between gap-2 text-[10.5px]">
              <div class="flex flex-wrap items-center gap-1">
                <span
                  v-for="eb in elementBadges(t)"
                  :key="`${t.town_id}-${eb.label}`"
                  class="font-mono-num font-medium px-1 py-0.2 rounded"
                  :style="{ background: 'var(--bg-elevated)', color: eb.color }"
                >
                  {{ eb.label }}
                </span>
              </div>
              <span class="font-mono-num shrink-0" style="color: var(--text-muted)">
                {{ t.room_num }}×{{ t.room_limit }}人 · #{{ t.town_id }}
              </span>
            </div>
          </button>
        </div>
      </div>
    </template>

    <!-- YAML 自动重排与满房兜底持久化策略（支持全局与单区服覆盖） -->
    <div class="rounded-lg border p-3 flex flex-col gap-3" style="background: var(--bg-elevated); border-color: var(--border)">
      <div class="flex flex-wrap items-center justify-between gap-2">
        <div>
          <div class="text-[12.5px] font-semibold" style="color: var(--text-primary)">
            后台自动调度策略（{{ scopeLabel }}）
            <span v-if="yamlConfig.inherited" class="font-normal text-[11px] ml-1" style="color: var(--text-muted)">
              （当前继承全局）
            </span>
          </div>
          <div class="text-[11px] mt-0.5" style="color: var(--text-muted)">
            保存后写入 YAML 并立即热重载；推荐保持「自动按五行总和重排」，每天新区域解锁后无需人工干预。
          </div>
        </div>
      </div>

      <!-- 3 档模式选择 -->
      <div class="grid grid-cols-1 gap-1.5">
        <button
          v-for="m in MODE_OPTIONS"
          :key="m.value"
          type="button"
          class="text-left px-3 py-2 rounded-lg border cursor-pointer transition-colors"
          :style="
            yamlConfig.autoPriorityMode === m.value
              ? { background: 'var(--accent-soft)', borderColor: 'var(--accent-border)' }
              : { background: 'var(--bg-surface)', borderColor: 'var(--border)' }
          "
          @click="updateYamlField('autoPriorityMode', m.value)"
        >
          <div
            class="text-[12px] font-semibold"
            :style="{ color: yamlConfig.autoPriorityMode === m.value ? 'var(--accent)' : 'var(--text-primary)' }"
          >
            {{ m.label }}
          </div>
          <div class="text-[11px] mt-0.5" style="color: var(--text-muted)">
            {{ m.desc }}
          </div>
        </button>
      </div>

      <!-- 同总和偏向元素 + 满房兜底 -->
      <div class="grid grid-cols-1 sm:grid-cols-2 gap-2.5 items-center">
        <label class="flex flex-col gap-1 text-[11.5px]" style="color: var(--text-secondary)">
          <span>五行总和相同时的偏向元素（可选）</span>
          <select
            :value="yamlConfig.preferElement"
            class="field-input !min-h-[34px] !py-1 !px-2 text-[12px]"
            @change="updateYamlField('preferElement', ($event.target as HTMLSelectElement).value as ThreeWorldElementKey)"
          >
            <option v-for="opt in ELEMENT_OPTIONS" :key="opt.value || 'none'" :value="opt.value">
              {{ opt.label }}
            </option>
          </select>
        </label>

        <label class="flex items-center justify-between gap-2.5 px-2.5 py-2 rounded-lg border cursor-pointer" style="background: var(--bg-surface); border-color: var(--border)">
          <div>
            <div class="text-[12px] font-medium" style="color: var(--text-primary)">3 档满房时顺延兜底</div>
            <div class="text-[10.5px]" style="color: var(--text-muted)">避免优先区满房导致角色空转</div>
          </div>
          <input
            type="checkbox"
            :checked="yamlConfig.fallbackWhenFull"
            class="accent-[var(--accent)] w-4 h-4 shrink-0"
            @change="updateYamlField('fallbackWhenFull', ($event.target as HTMLInputElement).checked)"
          />
        </label>
      </div>

      <!-- Manual 模式城镇 ID 摘要 -->
      <div
        v-if="yamlConfig.autoPriorityMode === 'manual'"
        class="px-2.5 py-2 rounded-lg border text-[11.5px] flex flex-wrap items-center justify-between gap-2"
        style="background: var(--bg-surface); border-color: var(--border)"
      >
        <span style="color: var(--text-secondary)">
          手动固定顺位：
          <strong style="color: var(--text-primary)">
            {{
              yamlConfig.manualTowns.length > 0
                ? yamlConfig.manualTowns.map((id, i) => `#${i + 1} ${townName(id)}(#${id})`).join(' > ')
                : '尚未选择（可在上方点选后点击「填入 YAML 手动列表」）'
            }}
          </strong>
        </span>
      </div>

      <div class="flex flex-wrap items-center justify-between gap-2 pt-0.5">
        <button
          v-if="snap && snap.catalog.length > 0"
          type="button"
          class="btn-ghost !text-[11.5px] !px-2"
          @click="showCatalog = !showCatalog"
        >
          {{ showCatalog ? '收起全部 28 城五行对照表' : '查看全部 28 城五行产出对照表' }}
        </button>
        <button
          type="button"
          class="btn-primary !min-h-[34px] !text-[12px] ml-auto"
          :disabled="savingYaml"
          @click="emit('save-yaml')"
        >
          {{ savingYaml ? '保存中...' : '校验并保存三界策略' }}
        </button>
      </div>

      <!-- 全部 28 座官方城镇五行产出速查表（按总和倒序） -->
      <div
        v-if="showCatalog && snap && snap.catalog.length > 0"
        class="rounded-lg border divide-y max-h-56 overflow-y-auto text-[11.5px]"
        style="background: var(--bg-surface); border-color: var(--border)"
      >
        <div
          v-for="c in snap.catalog"
          :key="`cat-${c.town_id}`"
          class="px-2.5 py-1.5 flex items-center justify-between gap-2"
          style="border-color: var(--border)"
        >
          <div class="flex items-center gap-1.5 min-w-0">
            <span class="font-semibold" style="color: var(--text-primary)">{{ c.name }}</span>
            <span class="font-mono-num text-[10.5px]" style="color: var(--text-muted)">#{{ c.town_id }} · {{ c.tier_name }}</span>
          </div>
          <div class="flex items-center gap-2 shrink-0 font-mono-num">
            <span style="color: var(--text-secondary)">{{ c.elements_text }}</span>
            <span class="text-[10.5px]" style="color: var(--text-muted)">{{ c.room_num }}×{{ c.room_limit }}</span>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>
