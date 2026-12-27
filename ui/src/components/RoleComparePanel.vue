<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import Icon from '@/components/Icon.vue'
import { ApiError } from '@/lib/api'
import { formatCoins, formatNumber } from '@/lib/format'
import {
  formatShortTimestamp,
  readCachedRoleDetail,
  writeCachedRoleDetail,
} from '@/lib/inspectorCache'
import {
  buildRoleComparison,
  type AttrCategoryCompareGroup,
  type AttrCompareRow,
  type CompareValueDelta,
} from '@/lib/roleCompare'
import {
  activeNodeId,
  aggregatedRoles,
  getClientForNode,
  orderedNodes,
  type AggregatedRole,
} from '@/stores/nodes'
import { pushToast } from '@/stores/toast'
import type { RoleDetailHistoryRecord, RoleDetailSnapshot } from '@/types/api'

type CompareMode = 'roles' | 'history'

const props = defineProps<{
  initialNodeId?: string
  initialRoleId?: string
}>()

// 跨节点所有已接入角色（key = `${nodeId}::${role_id}`）
function makeRoleKey(nodeId: string, roleId: string): string {
  return `${nodeId}::${roleId}`
}

function splitRoleKey(key: string): { nodeId: string; roleId: string } | null {
  const idx = key.indexOf('::')
  if (idx <= 0) return null
  return { nodeId: key.slice(0, idx), roleId: key.slice(idx + 2) }
}

function roleOptionLabel(r: AggregatedRole): string {
  const name = r.character_name || r.role_name
  const showNode = orderedNodes.value.length > 1
  const prefix = showNode ? `[${r.nodeLabel}] ` : ''
  return `${prefix}${name} · ${r.server_id}`
}

const allRoles = computed(() => aggregatedRoles.value)

// 对比模式：多角色时默认横向对比，单角色时默认历史快照对比
const compareMode = ref<CompareMode>(allRoles.value.length >= 2 ? 'roles' : 'history')

// ============ 模式 A：多角色横向对比状态 ============
const leftRoleKey = ref('')
const rightRoleKey = ref('')
const leftPartnerId = ref<number>(0)
const rightPartnerId = ref<number>(0)
const leftDetail = ref<RoleDetailSnapshot | null>(null)
const rightDetail = ref<RoleDetailSnapshot | null>(null)
const loadingLeft = ref(false)
const loadingRight = ref(false)
const errorLeft = ref('')
const errorRight = ref('')

// ============ 模式 B：历史快照成长对比状态 ============
const historyRoleKey = ref('')
const historyCurrentDetail = ref<RoleDetailSnapshot | null>(null)
const historyRecords = ref<RoleDetailHistoryRecord[]>([])
const historyBaselineId = ref<string>('') // 基准（旧快照）
const historyTargetId = ref<string>('__current__') // 对比目标（默认当前实时/最新属性，也可任选另一条快照）
const loadingHistory = ref(false)
const historyError = ref('')
const snapshotLabelInput = ref('')
const savingSnapshot = ref(false)
const deletingSnapId = ref('')
const showSnapshotManager = ref(false)

// ============ 通用展示过滤选项 ============
const searchText = ref('')
const onlyChanged = ref(false)
const hideBothZero = ref(true)
const sortByDelta = ref(false)
const expandedAttrId = ref<number | null>(null)

// 切换模式时自动调整「仅看有差异」的舒适默认：历史成长对比默认突出变动项，横向对比默认看全量
watch(compareMode, (m) => {
  expandedAttrId.value = null
  onlyChanged.value = m === 'history'
})

// 通用带 24h 本地缓存的拉取函数（支持跨节点）
async function loadRoleDetailSnapshot(
  nodeId: string,
  roleId: string,
  playerRoleId = 0,
  forceRefresh = false,
): Promise<RoleDetailSnapshot> {
  if (!forceRefresh) {
    const cached = readCachedRoleDetail(nodeId, roleId, playerRoleId)
    if (cached && !cached.expired) {
      return cached.data
    }
  }
  const snap = await getClientForNode(nodeId).getRoleDetail(
    roleId,
    playerRoleId > 0 ? playerRoleId : undefined,
    forceRefresh,
  )
  writeCachedRoleDetail(nodeId, roleId, playerRoleId, snap)
  return snap
}

async function fetchSide(side: 'left' | 'right', forceRefresh = false) {
  const key = side === 'left' ? leftRoleKey.value : rightRoleKey.value
  const prid = side === 'left' ? leftPartnerId.value : rightPartnerId.value
  const parsed = splitRoleKey(key)
  if (!parsed) {
    if (side === 'left') {
      leftDetail.value = null
      errorLeft.value = ''
    } else {
      rightDetail.value = null
      errorRight.value = ''
    }
    return
  }

  if (side === 'left') {
    loadingLeft.value = true
    errorLeft.value = ''
  } else {
    loadingRight.value = true
    errorRight.value = ''
  }

  try {
    const snap = await loadRoleDetailSnapshot(parsed.nodeId, parsed.roleId, prid, forceRefresh)
    if (side === 'left') {
      leftDetail.value = snap
      leftPartnerId.value = snap.selected_player_role_id
    } else {
      rightDetail.value = snap
      rightPartnerId.value = snap.selected_player_role_id
    }
  } catch (err) {
    const msg =
      err instanceof ApiError
        ? err.message
        : err instanceof Error
          ? err.message
          : '读取角色详细属性失败'
    if (side === 'left') {
      errorLeft.value = msg
    } else {
      errorRight.value = msg
    }
  } finally {
    if (side === 'left') loadingLeft.value = false
    else loadingRight.value = false
  }
}

async function refreshBothSides() {
  await Promise.all([fetchSide('left', true), fetchSide('right', true)])
  if (!errorLeft.value && !errorRight.value) {
    pushToast('已从游戏服实时刷新双方最新属性', 'ok', 2800)
  }
}

function swapSides() {
  const tmpKey = leftRoleKey.value
  const tmpPrid = leftPartnerId.value
  const tmpDetail = leftDetail.value
  const tmpErr = errorLeft.value

  leftRoleKey.value = rightRoleKey.value
  leftPartnerId.value = rightPartnerId.value
  leftDetail.value = rightDetail.value
  errorLeft.value = errorRight.value

  rightRoleKey.value = tmpKey
  rightPartnerId.value = tmpPrid
  rightDetail.value = tmpDetail
  errorRight.value = tmpErr
}

function onSelectSideRole(side: 'left' | 'right', newKey: string) {
  if (side === 'left') {
    leftRoleKey.value = newKey
    leftPartnerId.value = 0
  } else {
    rightRoleKey.value = newKey
    rightPartnerId.value = 0
  }
  void fetchSide(side, false)
}

function onSelectSidePartner(side: 'left' | 'right', prid: number) {
  if (side === 'left') {
    leftPartnerId.value = prid
  } else {
    rightPartnerId.value = prid
  }
  void fetchSide(side, false)
}

// ============ 历史快照对比加载与操作 ============
async function loadHistoryContext(forceRefreshCurrent = false) {
  const parsed = splitRoleKey(historyRoleKey.value)
  if (!parsed) {
    historyCurrentDetail.value = null
    historyRecords.value = []
    historyError.value = ''
    return
  }

  loadingHistory.value = true
  historyError.value = ''
  try {
    const cli = getClientForNode(parsed.nodeId)
    // 先加载当前详情（若缓存命中直接秒出；服务端也会顺便补齐当日自动快照）
    try {
      historyCurrentDetail.value = await loadRoleDetailSnapshot(
        parsed.nodeId,
        parsed.roleId,
        0,
        forceRefreshCurrent,
      )
    } catch (err) {
      historyError.value =
        err instanceof Error ? `读取最新属性失败：${err.message}` : '读取最新属性失败'
    }

    const list = await cli.getRoleDetailSnapshots(parsed.roleId)
    historyRecords.value = list

    // 默认选中一个合理的对比基准：
    // 若存在多条且第一条与当前完全同时间，优先选上一条；否则选最新的一条历史快照
    if (list.length > 0) {
      const stillValid = list.some((r) => r.id === historyBaselineId.value)
      if (!stillValid) {
        historyBaselineId.value = list.length >= 2 ? list[1].id : list[0].id
      }
    } else {
      historyBaselineId.value = ''
    }
    if (
      historyTargetId.value !== '__current__' &&
      !list.some((r) => r.id === historyTargetId.value)
    ) {
      historyTargetId.value = '__current__'
    }

    if (forceRefreshCurrent && !historyError.value) {
      pushToast('已实时刷新最新属性并同步快照列表', 'ok', 2800)
    }
  } catch (err) {
    historyError.value =
      err instanceof ApiError
        ? err.message
        : err instanceof Error
          ? err.message
          : '加载历史快照列表失败'
  } finally {
    loadingHistory.value = false
  }
}

async function handleSaveSnapshot(forceRefresh: boolean) {
  const parsed = splitRoleKey(historyRoleKey.value)
  if (!parsed) return
  savingSnapshot.value = true
  try {
    const cli = getClientForNode(parsed.nodeId)
    const rec = await cli.createRoleDetailSnapshot(parsed.roleId, {
      label: snapshotLabelInput.value.trim(),
      player_role_id: 0,
      refresh: forceRefresh,
    })
    snapshotLabelInput.value = ''
    if (rec.snapshot) {
      writeCachedRoleDetail(parsed.nodeId, parsed.roleId, 0, rec.snapshot)
      historyCurrentDetail.value = rec.snapshot
    }
    pushToast(`已保存属性快照「${rec.label}」`, 'ok', 3000)
    await loadHistoryContext(false)
    // 如果之前还没有基准快照，刚存好的这份自动成为基准
    if (!historyBaselineId.value) {
      historyBaselineId.value = rec.id
    }
  } catch (err) {
    pushToast(err instanceof Error ? err.message : '保存快照失败', 'danger')
  } finally {
    savingSnapshot.value = false
  }
}

async function handleDeleteSnapshot(snapId: string) {
  const parsed = splitRoleKey(historyRoleKey.value)
  if (!parsed) return
  deletingSnapId.value = snapId
  try {
    await getClientForNode(parsed.nodeId).deleteRoleDetailSnapshot(parsed.roleId, snapId)
    pushToast('已删除该历史快照', 'ok', 2200)
    await loadHistoryContext(false)
  } catch (err) {
    pushToast(err instanceof Error ? err.message : '删除快照失败', 'danger')
  } finally {
    deletingSnapId.value = ''
  }
}

// ============ 初始化默认角色选择 ============
watch(
  () => [
    allRoles.value.map((r) => makeRoleKey(r.nodeId, r.role_id)).join(','),
    props.initialNodeId,
    props.initialRoleId,
  ],
  () => {
    const roles = allRoles.value
    if (roles.length === 0) return

    const preferredNode = props.initialNodeId || activeNodeId.value
    const preferredKey =
      props.initialRoleId &&
      roles.some((r) => r.nodeId === preferredNode && r.role_id === props.initialRoleId)
        ? makeRoleKey(preferredNode, props.initialRoleId)
        : makeRoleKey(roles[0].nodeId, roles[0].role_id)

    if (!leftRoleKey.value || !roles.some((r) => makeRoleKey(r.nodeId, r.role_id) === leftRoleKey.value)) {
      leftRoleKey.value = preferredKey
      leftPartnerId.value = 0
      void fetchSide('left', false)
    }
    if (!rightRoleKey.value || !roles.some((r) => makeRoleKey(r.nodeId, r.role_id) === rightRoleKey.value)) {
      const other =
        roles.find((r) => makeRoleKey(r.nodeId, r.role_id) !== leftRoleKey.value && r.state === 'Active') ||
        roles.find((r) => makeRoleKey(r.nodeId, r.role_id) !== leftRoleKey.value) ||
        roles[0]
      rightRoleKey.value = makeRoleKey(other.nodeId, other.role_id)
      rightPartnerId.value = 0
      void fetchSide('right', false)
    }
    if (!historyRoleKey.value || !roles.some((r) => makeRoleKey(r.nodeId, r.role_id) === historyRoleKey.value)) {
      historyRoleKey.value = preferredKey
      if (compareMode.value === 'history') {
        void loadHistoryContext(false)
      }
    }
  },
  { immediate: true },
)

watch(compareMode, (m) => {
  if (m === 'history' && historyRoleKey.value) {
    void loadHistoryContext(false)
  } else if (m === 'roles') {
    if (leftRoleKey.value && !leftDetail.value && !loadingLeft.value) void fetchSide('left', false)
    if (rightRoleKey.value && !rightDetail.value && !loadingRight.value) void fetchSide('right', false)
  }
})

// ============ 统一派生当前对比双方 (A = left/新, B = right/旧) ============
const activeLeftSnap = computed<RoleDetailSnapshot | null>(() => {
  if (compareMode.value === 'roles') return leftDetail.value
  if (historyTargetId.value === '__current__') return historyCurrentDetail.value
  return historyRecords.value.find((r) => r.id === historyTargetId.value)?.snapshot || null
})

const activeRightSnap = computed<RoleDetailSnapshot | null>(() => {
  if (compareMode.value === 'roles') return rightDetail.value
  return historyRecords.value.find((r) => r.id === historyBaselineId.value)?.snapshot || null
})

const leftHeaderTitle = computed(() => {
  if (compareMode.value === 'roles') {
    const r = allRoles.value.find((x) => makeRoleKey(x.nodeId, x.role_id) === leftRoleKey.value)
    const name = leftDetail.value?.partner_name || r?.character_name || r?.role_name || '角色 A'
    return r ? `${name} (${r.server_id})` : name
  }
  if (historyTargetId.value === '__current__') {
    return '当前最新属性'
  }
  return historyRecords.value.find((r) => r.id === historyTargetId.value)?.label || '目标快照'
})

const rightHeaderTitle = computed(() => {
  if (compareMode.value === 'roles') {
    const r = allRoles.value.find((x) => makeRoleKey(x.nodeId, x.role_id) === rightRoleKey.value)
    const name = rightDetail.value?.partner_name || r?.character_name || r?.role_name || '角色 B'
    return r ? `${name} (${r.server_id})` : name
  }
  return historyRecords.value.find((r) => r.id === historyBaselineId.value)?.label || '历史基准'
})

const leftSubMeta = computed(() => {
  const s = activeLeftSnap.value
  if (!s) return ''
  const ts = s.cached_at || s.synced_at
  const t = ts ? formatShortTimestamp(Date.parse(ts)) : ''
  return t ? `${s.job_name} · Lv.${s.level} · ${t}` : `${s.job_name} · Lv.${s.level}`
})

const rightSubMeta = computed(() => {
  const s = activeRightSnap.value
  if (!s) return ''
  if (compareMode.value === 'history') {
    const rec = historyRecords.value.find((r) => r.id === historyBaselineId.value)
    const t = rec?.captured_at ? formatShortTimestamp(Date.parse(rec.captured_at)) : ''
    return t ? `${s.job_name} · Lv.${s.level} · ${t}` : `${s.job_name} · Lv.${s.level}`
  }
  const ts = s.cached_at || s.synced_at
  const t = ts ? formatShortTimestamp(Date.parse(ts)) : ''
  return t ? `${s.job_name} · Lv.${s.level} · ${t}` : `${s.job_name} · Lv.${s.level}`
})

function resolveCombatPower(snap: RoleDetailSnapshot | null, roleKey: string): number {
  if (!snap) return 0
  if (snap.combat_power && snap.combat_power > 0) return snap.combat_power
  if (!snap.is_main_role || compareMode.value !== 'roles') return 0
  const parsed = splitRoleKey(roleKey)
  if (!parsed) return 0
  const live = aggregatedRoles.value.find(
    (r) => r.nodeId === parsed.nodeId && r.role_id === parsed.roleId,
  )
  return live?.assets?.combat_power || 0
}

const comparison = computed(() => {
  if (!activeLeftSnap.value || !activeRightSnap.value) return null
  const leftCp = resolveCombatPower(activeLeftSnap.value, leftRoleKey.value)
  const rightCp = resolveCombatPower(activeRightSnap.value, rightRoleKey.value)
  const leftSnap = leftCp > 0 && !activeLeftSnap.value.combat_power
    ? { ...activeLeftSnap.value, combat_power: leftCp }
    : activeLeftSnap.value
  const rightSnap = rightCp > 0 && !activeRightSnap.value.combat_power
    ? { ...activeRightSnap.value, combat_power: rightCp }
    : activeRightSnap.value
  return buildRoleComparison(leftSnap, rightSnap)
})

interface UnifiedOverviewRow {
  key: string
  name: string
  leftDisplay: string
  rightDisplay: string
  leftTitle?: string
  rightTitle?: string
  badgeText: string
  pctText?: string
  tone: 'up' | 'down' | 'warn' | 'same'
  changed: boolean
  detail?: string
}

const expandedOverviewKey = ref<string | null>(null)

const filteredOverviewRows = computed<UnifiedOverviewRow[]>(() => {
  if (!comparison.value || !activeLeftSnap.value || !activeRightSnap.value) return []
  const rows: UnifiedOverviewRow[] = []
  for (const stat of comparison.value.coreStats) {
    const isPower = stat.key === 'combat_power'
    const fmt = (v: number) => (isPower ? (v > 0 ? formatCoins(v) : '—') : formatNumber(v))
    const fmtDelta = () => {
      if (!isPower) return stat.delta.text
      if (stat.delta.sign === 'same') return '0'
      const prefix = stat.delta.sign === 'up' ? '+' : '-'
      return `${prefix}${formatCoins(Math.abs(stat.delta.delta))}`
    }
    rows.push({
      key: `core-${stat.key}`,
      name: stat.label,
      leftDisplay: fmt(stat.leftVal),
      rightDisplay: fmt(stat.rightVal),
      leftTitle: formatNumber(stat.leftVal),
      rightTitle: formatNumber(stat.rightVal),
      badgeText: fmtDelta(),
      pctText: stat.delta.pctText,
      tone: stat.delta.sign,
      changed: stat.delta.sign !== 'same',
    })
  }

  // 当前绝技（技能）
  const leftStunt = activeLeftSnap.value.stunt
  const rightStunt = activeRightSnap.value.stunt
  const stuntDetails: string[] = []
  if (leftStunt?.description) stuntDetails.push(`${leftHeaderTitle.value}：${leftStunt.description}`)
  if (rightStunt?.description && rightStunt.description !== leftStunt?.description) {
    stuntDetails.push(`${rightHeaderTitle.value}：${rightStunt.description}`)
  }
  rows.push({
    key: 'core-stunt',
    name: '当前绝技',
    leftDisplay: leftStunt?.name || '未读取',
    rightDisplay: rightStunt?.name || '未读取',
    badgeText: comparison.value.stuntSame ? '一致' : '有差异',
    tone: comparison.value.stuntSame ? 'same' : 'warn',
    changed: !comparison.value.stuntSame,
    detail: stuntDetails.join('\n'),
  })

  // 神通对比（统一表格行）
  if (comparison.value.supernaturals.length === 0) {
    rows.push({
      key: 'core-sn-none',
      name: '神通',
      leftDisplay: '未佩戴',
      rightDisplay: '未佩戴',
      badgeText: '一致',
      tone: 'same',
      changed: false,
    })
  } else {
    for (const sn of comparison.value.supernaturals) {
      const fmtSn = (info?: { name: string; level?: number }) => {
        if (!info) return '未佩戴'
        if (info.level && info.level > 0 && !info.name.includes('级')) return `${info.name} ${info.level}级`
        return info.name
      }
      let badgeText = '一致'
      let tone: 'up' | 'down' | 'warn' | 'same' = 'same'
      if (sn.status === 'only_left') {
        badgeText = compareMode.value === 'roles' ? '仅 A' : '新增'
        tone = 'up'
      } else if (sn.status === 'only_right') {
        badgeText = compareMode.value === 'roles' ? '仅 B' : '已卸下'
        tone = 'down'
      } else if (sn.status === 'level_changed') {
        badgeText = `${sn.levelDelta > 0 ? '+' : ''}${sn.levelDelta}级`
        tone = sn.levelDelta > 0 ? 'up' : 'down'
      }
      rows.push({
        key: `core-sn-${sn.key}`,
        name: `神通 · ${sn.name}`,
        leftDisplay: fmtSn(sn.left),
        rightDisplay: fmtSn(sn.right),
        badgeText,
        tone,
        changed: sn.status !== 'same',
        detail: sn.left?.description || sn.right?.description || '',
      })
    }
  }

  const q = searchText.value.trim().toLowerCase()
  return rows.filter((r) => {
    if (onlyChanged.value && !r.changed) return false
    if (q) {
      return (
        r.name.toLowerCase().includes(q) ||
        r.leftDisplay.toLowerCase().includes(q) ||
        r.rightDisplay.toLowerCase().includes(q) ||
        (r.detail || '').toLowerCase().includes(q)
      )
    }
    return true
  })
})

function overviewToneStyle(tone: 'up' | 'down' | 'warn' | 'same'): Record<string, string> {
  if (tone === 'up') {
    return { background: 'var(--ok-soft)', borderColor: 'var(--ok-border)', color: 'var(--ok)' }
  }
  if (tone === 'down') {
    return { background: 'var(--danger-soft)', borderColor: 'var(--danger-border)', color: 'var(--danger)' }
  }
  if (tone === 'warn') {
    return { background: 'var(--warn-soft)', borderColor: 'var(--warn-border)', color: 'var(--warn)' }
  }
  return { background: 'var(--bg-subtle)', borderColor: 'var(--border)', color: 'var(--text-muted)' }
}

const filteredCategories = computed<AttrCategoryCompareGroup[]>(() => {
  if (!comparison.value) return []
  const q = searchText.value.trim().toLowerCase()
  return comparison.value.categories
    .map((cat) => {
      let attrs = cat.attrs.filter((row) => {
        if (hideBothZero.value && row.bothZero) return false
        if (onlyChanged.value && row.delta.sign === 'same') return false
        if (q) {
          return (
            row.name.toLowerCase().includes(q) ||
            row.shortName.toLowerCase().includes(q) ||
            row.desc.toLowerCase().includes(q) ||
            cat.name.toLowerCase().includes(q)
          )
        }
        return true
      })
      if (sortByDelta.value) {
        attrs = [...attrs].sort((a, b) => {
          const score = (r: AttrCompareRow) => (r.delta.sign === 'same' ? -1 : Math.abs(r.delta.delta))
          return score(b) - score(a) || a.seq - b.seq
        })
      }
      return { ...cat, attrs }
    })
    .filter((cat) => cat.attrs.length > 0)
})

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

function deltaStyle(d: CompareValueDelta): Record<string, string> {
  if (d.sign === 'up') {
    return { background: 'var(--ok-soft)', borderColor: 'var(--ok-border)', color: 'var(--ok)' }
  }
  if (d.sign === 'down') {
    return { background: 'var(--danger-soft)', borderColor: 'var(--danger-border)', color: 'var(--danger)' }
  }
  return { background: 'var(--bg-subtle)', borderColor: 'var(--border)', color: 'var(--text-muted)' }
}

function formatSnapTime(iso: string): string {
  const ms = Date.parse(iso)
  return Number.isFinite(ms) ? formatShortTimestamp(ms) : iso
}
</script>

<template>
  <div class="flex flex-col gap-4">
    <!-- 顶部对比模式切换（横向多角色 vs 历史成长快照） -->
    <section class="surface-panel p-3.5 flex flex-col gap-3.5">
      <div class="flex flex-col sm:flex-row sm:items-center justify-between gap-2.5">
        <div
          class="inline-flex rounded-lg border p-0.5 self-start"
          style="background: var(--bg-subtle); border-color: var(--border)"
        >
          <button
            type="button"
            class="min-h-[32px] px-3 rounded-md text-[12.5px] font-medium cursor-pointer inline-flex items-center gap-1.5 transition-colors"
            :style="
              compareMode === 'roles'
                ? { background: 'var(--bg-surface)', color: 'var(--accent)' }
                : { background: 'transparent', color: 'var(--text-secondary)' }
            "
            @click="compareMode = 'roles'"
          >
            <Icon name="compare" :size="14" />
            <span>多角色横向对比</span>
          </button>
          <button
            type="button"
            class="min-h-[32px] px-3 rounded-md text-[12.5px] font-medium cursor-pointer inline-flex items-center gap-1.5 transition-colors"
            :style="
              compareMode === 'history'
                ? { background: 'var(--bg-surface)', color: 'var(--accent)' }
                : { background: 'transparent', color: 'var(--text-secondary)' }
            "
            @click="compareMode = 'history'"
          >
            <Icon name="clock" :size="14" />
            <span>历史快照成长对比</span>
          </button>
        </div>

        <span class="text-[12px]" style="color: var(--text-muted)">
          {{
            compareMode === 'roles'
              ? '支持跨节点对比任意两位主角或伙伴 · 差值 = 角色 A − 角色 B'
              : '每日自动记录首份快照 + 支持随时手动命名存档 · 差值 = 新 − 旧'
          }}
        </span>
      </div>

      <!-- 模式 A：多角色横向对比选择器 -->
      <div v-if="compareMode === 'roles'" class="flex flex-col gap-3">
        <div class="grid grid-cols-1 md:grid-cols-[1fr_auto_1fr] gap-2.5 items-end">
          <!-- 角色 A -->
          <div class="flex flex-col gap-1.5 min-w-0">
            <label class="text-[11.5px] font-semibold" style="color: var(--accent)">
              角色 A（基准 / 差值被减数）
            </label>
            <select
              :value="leftRoleKey"
              class="field-input !min-h-[36px] !text-[12.5px]"
              @change="onSelectSideRole('left', ($event.target as HTMLSelectElement).value)"
            >
              <option v-for="r in allRoles" :key="`L-${r.nodeId}-${r.role_id}`" :value="makeRoleKey(r.nodeId, r.role_id)">
                {{ roleOptionLabel(r) }}
              </option>
            </select>
            <select
              v-if="leftDetail && leftDetail.partners && leftDetail.partners.length > 1"
              :value="leftPartnerId"
              class="field-input !min-h-[32px] !text-[12px]"
              @change="onSelectSidePartner('left', Number(($event.target as HTMLSelectElement).value))"
            >
              <option
                v-for="p in leftDetail.partners"
                :key="`LP-${p.player_role_id}`"
                :value="p.player_role_id"
              >
                {{ p.is_main ? '[主角] ' : '' }}{{ p.name || `#${p.player_role_id}` }} · Lv.{{ p.level }}
              </option>
            </select>
          </div>

          <!-- 互换按钮 -->
          <div class="flex items-center justify-center gap-2 md:pb-0.5">
            <button
              type="button"
              class="btn-secondary !min-h-[36px] !px-2.5 !text-[12px]"
              title="互换角色 A 与角色 B 的对比方向"
              @click="swapSides"
            >
              <Icon name="swap" :size="14" />
              <span class="md:hidden">互换 A / B</span>
            </button>
          </div>

          <!-- 角色 B -->
          <div class="flex flex-col gap-1.5 min-w-0">
            <label class="text-[11.5px] font-semibold" style="color: var(--text-secondary)">
              角色 B（对比对象）
            </label>
            <select
              :value="rightRoleKey"
              class="field-input !min-h-[36px] !text-[12.5px]"
              @change="onSelectSideRole('right', ($event.target as HTMLSelectElement).value)"
            >
              <option v-for="r in allRoles" :key="`R-${r.nodeId}-${r.role_id}`" :value="makeRoleKey(r.nodeId, r.role_id)">
                {{ roleOptionLabel(r) }}
              </option>
            </select>
            <select
              v-if="rightDetail && rightDetail.partners && rightDetail.partners.length > 1"
              :value="rightPartnerId"
              class="field-input !min-h-[32px] !text-[12px]"
              @change="onSelectSidePartner('right', Number(($event.target as HTMLSelectElement).value))"
            >
              <option
                v-for="p in rightDetail.partners"
                :key="`RP-${p.player_role_id}`"
                :value="p.player_role_id"
              >
                {{ p.is_main ? '[主角] ' : '' }}{{ p.name || `#${p.player_role_id}` }} · Lv.{{ p.level }}
              </option>
            </select>
          </div>
        </div>

        <div class="flex flex-wrap items-center justify-between gap-2 pt-1 border-t" style="border-color: var(--border)">
          <div class="text-[12px]" style="color: var(--text-muted)">
            <span v-if="loadingLeft || loadingRight">正在加载角色属性数据...</span>
            <span v-else-if="errorLeft || errorRight" style="color: var(--danger)">
              {{ errorLeft || errorRight }}
            </span>
            <span v-else>优先读取 1 天缓存，秒开对比；点击右侧可同时从游戏服拉取最新数据。</span>
          </div>
          <button
            type="button"
            class="btn-primary !min-h-[32px] !px-3 !text-[12px]"
            :disabled="loadingLeft || loadingRight || !leftRoleKey || !rightRoleKey"
            @click="void refreshBothSides()"
          >
            <Icon name="refresh" :size="13" :class="{ 'animate-spin': loadingLeft || loadingRight }" />
            <span>实时刷新双方</span>
          </button>
        </div>
      </div>

      <!-- 模式 B：历史快照成长对比选择器 -->
      <div v-else class="flex flex-col gap-3">
        <!-- 目标角色 + 快速存快照 -->
        <div class="flex flex-col lg:flex-row lg:items-end gap-2.5">
          <div class="flex flex-col gap-1 min-w-0 lg:w-64 shrink-0">
            <label class="text-[11.5px] font-semibold" style="color: var(--text-secondary)">选择主角</label>
            <select
              :value="historyRoleKey"
              class="field-input !min-h-[36px] !text-[12.5px]"
              @change="
                historyRoleKey = ($event.target as HTMLSelectElement).value;
                historyBaselineId = '';
                historyTargetId = '__current__';
                void loadHistoryContext(false)
              "
            >
              <option v-for="r in allRoles" :key="`H-${r.nodeId}-${r.role_id}`" :value="makeRoleKey(r.nodeId, r.role_id)">
                {{ roleOptionLabel(r) }}
              </option>
            </select>
          </div>

          <div class="flex-1 flex flex-col sm:flex-row sm:items-end gap-2 min-w-0">
            <div class="flex-1 flex flex-col gap-1 min-w-0">
              <label class="text-[11.5px] font-semibold" style="color: var(--text-secondary)">
                手动存档快照（如换装前、突破前、每周留档）
              </label>
              <input
                v-model="snapshotLabelInput"
                type="text"
                maxlength="48"
                class="field-input !min-h-[36px] !text-[12.5px]"
                placeholder="快照备注（可选，留空自动按时间命名）"
              />
            </div>
            <div class="flex flex-wrap items-center gap-1.5 shrink-0">
              <button
                type="button"
                class="btn-primary !min-h-[36px] !px-3 !text-[12px]"
                :disabled="savingSnapshot || !historyRoleKey"
                title="立刻从游戏服拉取最新属性并保存为命名快照"
                @click="void handleSaveSnapshot(true)"
              >
                <Icon name="plus" :size="13" />
                <span>{{ savingSnapshot ? '存档中...' : '刷新并存快照' }}</span>
              </button>
              <button
                type="button"
                class="btn-secondary !min-h-[36px] !px-2.5 !text-[12px]"
                :disabled="savingSnapshot || !historyRoleKey"
                title="直接将当前已缓存的属性保存为快照（角色停止挂机/离线时也可用）"
                @click="void handleSaveSnapshot(false)"
              >
                <span>存当前缓存</span>
              </button>
            </div>
          </div>
        </div>

        <!-- 基准（旧）vs 目标（新）选择条 -->
        <div class="grid grid-cols-1 md:grid-cols-2 gap-2.5 pt-2 border-t" style="border-color: var(--border)">
          <div class="flex flex-col gap-1 min-w-0">
            <label class="text-[11.5px] font-semibold" style="color: var(--text-secondary)">
              历史基准（旧快照）
            </label>
            <select
              v-model="historyBaselineId"
              class="field-input !min-h-[36px] !text-[12.5px]"
              :disabled="historyRecords.length === 0"
            >
              <option v-if="historyRecords.length === 0" value="">暂无历史快照，请先点击上方存档</option>
              <option v-for="rec in historyRecords" :key="`BASE-${rec.id}`" :value="rec.id">
                [{{ rec.kind === 'manual' ? '手动' : '自动' }}] {{ rec.label }} · {{ formatSnapTime(rec.captured_at) }} · 命力 {{ formatNumber(rec.snapshot.fate_power) }}
              </option>
            </select>
          </div>

          <div class="flex flex-col gap-1 min-w-0">
            <label class="text-[11.5px] font-semibold" style="color: var(--accent)">
              对比目标（新属性 · 成长 = 新 − 旧）
            </label>
            <select v-model="historyTargetId" class="field-input !min-h-[36px] !text-[12.5px]">
              <option value="__current__">
                当前最新属性{{ historyCurrentDetail ? `（Lv.${historyCurrentDetail.level} · 命力 ${formatNumber(historyCurrentDetail.fate_power)}）` : '' }}
              </option>
              <option v-for="rec in historyRecords" :key="`TGT-${rec.id}`" :value="rec.id">
                [{{ rec.kind === 'manual' ? '手动' : '自动' }}] {{ rec.label }} · {{ formatSnapTime(rec.captured_at) }} · 命力 {{ formatNumber(rec.snapshot.fate_power) }}
              </option>
            </select>
          </div>
        </div>

        <!-- 快照管理折叠条 + 刷新 -->
        <div class="flex flex-wrap items-center justify-between gap-2 text-[12px]">
          <div class="flex items-center gap-2">
            <span class="font-mono-num" style="color: var(--text-muted)">
              已存档 {{ historyRecords.length }} 份快照
            </span>
            <button
              v-if="historyRecords.length > 0"
              type="button"
              class="btn-ghost !min-h-[28px] !px-2 !text-[12px]"
              @click="showSnapshotManager = !showSnapshotManager"
            >
              <span>{{ showSnapshotManager ? '收起快照管理' : '管理历史快照' }}</span>
              <Icon name="chevron-down" :size="13" :class="{ 'rotate-180': showSnapshotManager }" class="transition-transform" />
            </button>
          </div>

          <button
            type="button"
            class="btn-secondary !min-h-[30px] !px-2.5 !text-[12px]"
            :disabled="loadingHistory || !historyRoleKey"
            @click="void loadHistoryContext(true)"
          >
            <Icon name="refresh" :size="13" :class="{ 'animate-spin': loadingHistory }" />
            <span>实时刷新当前属性</span>
          </button>
        </div>

        <div
          v-if="historyError"
          class="px-3 py-2 rounded-lg border text-[12px]"
          style="background: var(--danger-soft); border-color: var(--danger-border); color: var(--danger)"
        >
          {{ historyError }}
        </div>

        <!-- 展开的快照管理列表 -->
        <div
          v-if="showSnapshotManager && historyRecords.length > 0"
          class="rounded-lg border divide-y"
          style="background: var(--bg-elevated); border-color: var(--border)"
        >
          <div
            v-for="rec in historyRecords"
            :key="`MGR-${rec.id}`"
            class="px-3 py-2 flex flex-col sm:flex-row sm:items-center justify-between gap-2 text-[12px]"
            style="border-color: var(--border)"
          >
            <div class="min-w-0 flex flex-wrap items-center gap-1.5">
              <span
                class="text-[10.5px] px-1.5 py-0.5 rounded border font-medium shrink-0"
                :style="
                  rec.kind === 'manual'
                    ? { background: 'var(--accent-soft)', borderColor: 'var(--accent-border)', color: 'var(--accent)' }
                    : { background: 'var(--bg-subtle)', borderColor: 'var(--border)', color: 'var(--text-secondary)' }
                "
              >
                {{ rec.kind === 'manual' ? '手动' : '自动' }}
              </span>
              <span class="font-medium truncate" style="color: var(--text-primary)">{{ rec.label }}</span>
              <span class="font-mono-num text-[11px]" style="color: var(--text-muted)">
                {{ formatSnapTime(rec.captured_at) }} · Lv.{{ rec.snapshot.level }} · 命力 {{ formatNumber(rec.snapshot.fate_power) }}
              </span>
            </div>
            <div class="flex items-center gap-1.5 shrink-0">
              <button
                type="button"
                class="btn-ghost !min-h-[26px] !px-2 !text-[11.5px]"
                @click="historyBaselineId = rec.id"
              >
                设为基准
              </button>
              <button
                type="button"
                class="btn-ghost !min-h-[26px] !px-2 !text-[11.5px]"
                @click="historyTargetId = rec.id"
              >
                设为目标
              </button>
              <button
                type="button"
                class="btn-ghost !min-h-[26px] !px-2 !text-[11.5px]"
                style="color: var(--danger)"
                :disabled="deletingSnapId === rec.id"
                @click="void handleDeleteSnapshot(rec.id)"
              >
                <Icon name="trash" :size="12" />
                <span>删除</span>
              </button>
            </div>
          </div>
        </div>
      </div>
    </section>

    <!-- 尚未凑齐对比双方时的引导占位 -->
    <section
      v-if="!comparison"
      class="surface-panel p-8 flex flex-col items-center justify-center gap-2.5 text-center"
    >
      <Icon
        :name="loadingLeft || loadingRight || loadingHistory ? 'refresh' : 'compare'"
        :size="24"
        :class="{ 'animate-spin': loadingLeft || loadingRight || loadingHistory }"
        style="color: var(--text-muted)"
      />
      <p class="text-[13.5px] font-medium" style="color: var(--text-primary)">
        {{
          loadingLeft || loadingRight || loadingHistory
            ? '正在加载对比所需的角色属性数据...'
            : compareMode === 'history'
              ? '尚无可用于对比的历史快照'
              : '请选择两位角色以开始横向属性对比'
        }}
      </p>
      <p class="text-[12px] max-w-md" style="color: var(--text-muted)">
        {{
          compareMode === 'history'
            ? '点击上方「刷新并存快照」或「存当前缓存」保存第一份基准快照，后续养成后再对比即可一目了然看到全部属性涨跌。'
            : '支持在同一节点或多个远程节点（如心动主号与 QQ 号）之间跨服并排对比所有详细属性。'
        }}
      </p>
    </section>

    <!-- ==================== 对比结果主体 ==================== -->
    <template v-else-if="comparison && activeLeftSnap && activeRightSnap">
      <!-- 1. 双方身份概览 + 胜负/涨跌总计 -->
      <section class="surface-panel p-4 flex flex-col gap-3.5">
        <div class="grid grid-cols-1 md:grid-cols-2 gap-2.5">
          <!-- 左方卡片 -->
          <div
            class="p-3 rounded-lg border flex flex-col gap-1 min-w-0"
            style="background: var(--accent-soft); border-color: var(--accent-border)"
          >
            <div class="flex items-center justify-between gap-2">
              <span class="text-[11px] font-semibold" style="color: var(--accent)">
                {{ compareMode === 'roles' ? '角色 A（基准）' : '目标（新）' }}
              </span>
              <span
                v-if="comparison.levelDelta !== 0"
                class="font-mono-num text-[11px] font-semibold px-1.5 py-0.5 rounded"
                :style="
                  comparison.levelDelta > 0
                    ? { background: 'var(--ok-soft)', color: 'var(--ok)' }
                    : { background: 'var(--danger-soft)', color: 'var(--danger)' }
                "
              >
                Lv {{ comparison.levelDelta > 0 ? `+${comparison.levelDelta}` : comparison.levelDelta }}
              </span>
            </div>
            <div class="text-[15px] font-bold truncate" style="color: var(--text-primary)">
              {{ leftHeaderTitle }}
            </div>
            <div class="text-[11.5px] font-mono-num truncate" style="color: var(--text-secondary)">
              {{ leftSubMeta }}
              <template v-if="activeLeftSnap.immortal_realm_name"> · {{ activeLeftSnap.immortal_realm_name }}</template>
              <template v-if="activeLeftSnap.artifact_level > 0">
                · 神器 {{ activeLeftSnap.artifact_stage }}阶 Lv.{{ activeLeftSnap.artifact_level }}
              </template>
            </div>
          </div>

          <!-- 右方卡片 -->
          <div
            class="p-3 rounded-lg border flex flex-col gap-1 min-w-0"
            style="background: var(--bg-elevated); border-color: var(--border)"
          >
            <div class="flex items-center justify-between gap-2">
              <span class="text-[11px] font-semibold" style="color: var(--text-secondary)">
                {{ compareMode === 'roles' ? '角色 B（对比对象）' : '基准（旧快照）' }}
              </span>
              <span
                v-if="activeRightSnap.vip > 0"
                class="font-mono-num text-[11px] px-1.5 py-0.5 rounded"
                style="background: var(--warn-soft); color: var(--warn)"
              >
                VIP{{ activeRightSnap.vip }}
              </span>
            </div>
            <div class="text-[15px] font-bold truncate" style="color: var(--text-primary)">
              {{ rightHeaderTitle }}
            </div>
            <div class="text-[11.5px] font-mono-num truncate" style="color: var(--text-secondary)">
              {{ rightSubMeta }}
              <template v-if="activeRightSnap.immortal_realm_name"> · {{ activeRightSnap.immortal_realm_name }}</template>
              <template v-if="activeRightSnap.artifact_level > 0">
                · 神器 {{ activeRightSnap.artifact_stage }}阶 Lv.{{ activeRightSnap.artifact_level }}
              </template>
            </div>
          </div>
        </div>

        <!-- 汇总计数徽章 -->
        <div class="flex flex-wrap items-center gap-2 text-[12px]">
          <span
            class="font-mono-num font-medium px-2.5 py-1 rounded-full border"
            style="background: var(--ok-soft); border-color: var(--ok-border); color: var(--ok)"
          >
            {{ compareMode === 'roles' ? 'A 领先' : '成长提升' }} {{ comparison.summary.upCount }} 项
          </span>
          <span
            class="font-mono-num font-medium px-2.5 py-1 rounded-full border"
            style="background: var(--danger-soft); border-color: var(--danger-border); color: var(--danger)"
          >
            {{ compareMode === 'roles' ? 'A 落后' : '数值下降' }} {{ comparison.summary.downCount }} 项
          </span>
          <span
            class="font-mono-num px-2.5 py-1 rounded-full border"
            style="background: var(--bg-subtle); border-color: var(--border); color: var(--text-secondary)"
          >
            持平 {{ comparison.summary.sameCount }} 项
          </span>
        </div>

      </section>

      <!-- 3. 详细属性筛选与排序条 -->
      <section class="surface-panel p-3.5 flex flex-col sm:flex-row sm:items-center justify-between gap-2.5">
        <div class="relative flex-1 max-w-sm">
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
            placeholder="搜索对比属性（如 生命 / 暴击 / 破防 / 神甲）..."
          />
        </div>

        <div class="flex flex-wrap items-center gap-1.5 text-[12px]">
          <button
            type="button"
            class="min-h-[32px] px-2.5 rounded-lg border cursor-pointer font-medium"
            :style="
              onlyChanged
                ? { background: 'var(--accent-soft)', borderColor: 'var(--accent-border)', color: 'var(--accent)' }
                : { background: 'var(--bg-elevated)', borderColor: 'var(--border)', color: 'var(--text-secondary)' }
            "
            @click="onlyChanged = !onlyChanged"
          >
            仅看有差异 ({{ comparison.summary.upCount + comparison.summary.downCount }})
          </button>
          <button
            type="button"
            class="min-h-[32px] px-2.5 rounded-lg border cursor-pointer font-medium"
            :style="
              hideBothZero
                ? { background: 'var(--accent-soft)', borderColor: 'var(--accent-border)', color: 'var(--accent)' }
                : { background: 'var(--bg-elevated)', borderColor: 'var(--border)', color: 'var(--text-secondary)' }
            "
            @click="hideBothZero = !hideBothZero"
          >
            隐藏双零项
          </button>
          <button
            type="button"
            class="min-h-[32px] px-2.5 rounded-lg border cursor-pointer font-medium"
            :style="
              sortByDelta
                ? { background: 'var(--accent-soft)', borderColor: 'var(--accent-border)', color: 'var(--accent)' }
                : { background: 'var(--bg-elevated)', borderColor: 'var(--border)', color: 'var(--text-secondary)' }
            "
            @click="sortByDelta = !sortByDelta"
          >
            按差值降序
          </button>
        </div>
      </section>

      <!-- 4. 核心总览 + 6 大属性组统一对比表格（桌面端 4 列对齐表格 + 移动端双行卡片） -->
      <div v-if="filteredOverviewRows.length === 0 && filteredCategories.length === 0" class="surface-panel p-8 text-center text-[13px]" style="color: var(--text-muted)">
        {{
          onlyChanged
            ? '当前对比双方的所有战斗属性完全一致（暂无差异项）；点击上方「仅看有差异」可查看全部属性。'
            : '没有匹配当前搜索条件的属性。'
        }}
      </div>

      <section v-else class="flex flex-col gap-3.5">
        <!-- 核心总览（战力 / 武力 / 绝技 / 法术 / 命力 / 当前绝技 / 神通，与下方属性表格式完全统一） -->
        <div
          v-if="filteredOverviewRows.length > 0"
          class="surface-panel overflow-hidden flex flex-col"
        >
          <div
            class="px-4 py-3 flex flex-wrap items-center justify-between gap-2 border-b"
            style="border-color: var(--border); background: var(--bg-subtle)"
          >
            <div class="flex items-center gap-2">
              <span class="w-1.5 h-4 rounded-full" style="background: var(--accent)" />
              <h3 class="text-[13.5px] font-semibold" style="color: var(--text-primary)">核心总览</h3>
              <span class="font-mono-num text-[11px]" style="color: var(--text-muted)">{{ filteredOverviewRows.length }} 项</span>
            </div>
            <div class="flex items-center gap-2 font-mono-num text-[11px]">
              <span v-if="filteredOverviewRows.some((r) => r.changed)" style="color: var(--accent)">
                {{ filteredOverviewRows.filter((r) => r.changed).length }} 项有差异
              </span>
              <span v-else style="color: var(--text-muted)">全部一致</span>
            </div>
          </div>

          <div
            class="hidden md:grid grid-cols-[minmax(140px,1.2fr)_1fr_1fr_minmax(150px,1.1fr)] gap-3 px-4 py-2 text-[11px] font-medium border-b"
            style="border-color: var(--border); color: var(--text-muted)"
          >
            <span>属性 / 技能</span>
            <span class="text-right truncate" style="color: var(--accent)">{{ leftHeaderTitle }}</span>
            <span class="text-right truncate">{{ rightHeaderTitle }}</span>
            <span class="text-right">{{ compareMode === 'roles' ? '差值 / 状态 (A − B)' : '变化 (新 − 旧)' }}</span>
          </div>

          <div class="divide-y" style="border-color: var(--border)">
            <div
              v-for="row in filteredOverviewRows"
              :key="row.key"
              class="transition-colors"
              :class="row.detail ? 'cursor-pointer' : ''"
              :style="expandedOverviewKey === row.key ? { background: 'var(--accent-soft)' } : undefined"
              @click="row.detail && (expandedOverviewKey = expandedOverviewKey === row.key ? null : row.key)"
            >
              <!-- 桌面端 4 列对齐行 -->
              <div class="hidden md:grid grid-cols-[minmax(140px,1.2fr)_1fr_1fr_minmax(150px,1.1fr)] gap-3 items-center px-4 py-2.5 text-[13px]">
                <div class="flex items-center gap-1.5 min-w-0">
                  <span class="font-medium truncate" style="color: var(--text-primary)">{{ row.name }}</span>
                  <Icon v-if="row.detail" name="info" :size="12" class="opacity-40 shrink-0" />
                </div>
                <div
                  class="font-mono-num text-right font-semibold truncate"
                  :style="{ color: row.tone === 'up' || row.tone === 'warn' ? 'var(--text-primary)' : 'var(--text-secondary)' }"
                  :title="row.leftTitle || row.leftDisplay"
                >
                  {{ row.leftDisplay }}
                </div>
                <div
                  class="font-mono-num text-right truncate"
                  style="color: var(--text-secondary)"
                  :title="row.rightTitle || row.rightDisplay"
                >
                  {{ row.rightDisplay }}
                </div>
                <div class="flex items-center justify-end gap-1.5">
                  <span
                    class="font-mono-num text-[12px] font-semibold px-2 py-0.5 rounded-md border"
                    :style="overviewToneStyle(row.tone)"
                  >
                    {{ row.badgeText }}
                  </span>
                  <span
                    v-if="row.pctText"
                    class="font-mono-num text-[11px]"
                    :style="{ color: row.tone === 'up' ? 'var(--ok)' : 'var(--danger)' }"
                  >
                    {{ row.pctText }}
                  </span>
                </div>
              </div>

              <!-- 移动端紧凑 2 行卡片 -->
              <div class="md:hidden px-3.5 py-2.5 flex flex-col gap-1.5">
                <div class="flex items-center justify-between gap-2">
                  <span class="text-[13px] font-semibold truncate" style="color: var(--text-primary)">
                    {{ row.name }}
                  </span>
                  <div class="flex items-center gap-1 shrink-0">
                    <span
                      class="font-mono-num text-[11.5px] font-semibold px-2 py-0.5 rounded-md border"
                      :style="overviewToneStyle(row.tone)"
                    >
                      {{ row.badgeText }}
                    </span>
                    <span
                      v-if="row.pctText"
                      class="font-mono-num text-[10.5px]"
                      :style="{ color: row.tone === 'up' ? 'var(--ok)' : 'var(--danger)' }"
                    >
                      {{ row.pctText }}
                    </span>
                  </div>
                </div>
                <div class="grid grid-cols-2 gap-2 text-[12px] font-mono-num">
                  <div class="flex items-baseline justify-between gap-1 px-2 py-1 rounded" style="background: var(--bg-elevated)">
                    <span class="text-[10.5px] truncate" style="color: var(--accent)">
                      {{ compareMode === 'roles' ? 'A' : '新' }}
                    </span>
                    <span class="font-semibold truncate" style="color: var(--text-primary)" :title="row.leftTitle || row.leftDisplay">{{ row.leftDisplay }}</span>
                  </div>
                  <div class="flex items-baseline justify-between gap-1 px-2 py-1 rounded" style="background: var(--bg-elevated)">
                    <span class="text-[10.5px] truncate" style="color: var(--text-muted)">
                      {{ compareMode === 'roles' ? 'B' : '旧' }}
                    </span>
                    <span class="truncate" style="color: var(--text-secondary)" :title="row.rightTitle || row.rightDisplay">{{ row.rightDisplay }}</span>
                  </div>
                </div>
              </div>

              <!-- 点击展开说明（绝技 / 神通说明） -->
              <div
                v-if="expandedOverviewKey === row.key && row.detail"
                class="px-4 pb-3 pt-1 text-[11.5px] leading-relaxed whitespace-pre-line"
                style="color: var(--text-secondary)"
              >
                {{ row.detail }}
              </div>
            </div>
          </div>
        </div>

        <div
          v-for="cat in filteredCategories"
          :key="`CMP-CAT-${cat.id}`"
          class="surface-panel overflow-hidden flex flex-col"
        >
          <!-- 分组头 -->
          <div
            class="px-4 py-3 flex flex-wrap items-center justify-between gap-2 border-b"
            style="border-color: var(--border); background: var(--bg-subtle)"
          >
            <div class="flex items-center gap-2">
              <span class="w-1.5 h-4 rounded-full" :style="{ background: categoryTone(cat.id) }" />
              <h3 class="text-[13.5px] font-semibold" style="color: var(--text-primary)">{{ cat.name }}</h3>
              <span class="font-mono-num text-[11px]" style="color: var(--text-muted)">{{ cat.attrs.length }} 项</span>
            </div>
            <div class="flex items-center gap-2 font-mono-num text-[11px]">
              <span v-if="cat.upCount > 0" style="color: var(--ok)">↑ {{ cat.upCount }}</span>
              <span v-if="cat.downCount > 0" style="color: var(--danger)">↓ {{ cat.downCount }}</span>
              <span v-if="cat.upCount === 0 && cat.downCount === 0" style="color: var(--text-muted)">全部持平</span>
            </div>
          </div>

          <!-- 桌面端表头 -->
          <div
            class="hidden md:grid grid-cols-[minmax(140px,1.2fr)_1fr_1fr_minmax(150px,1.1fr)] gap-3 px-4 py-2 text-[11px] font-medium border-b"
            style="border-color: var(--border); color: var(--text-muted)"
          >
            <span>属性名称</span>
            <span class="text-right truncate" style="color: var(--accent)">{{ leftHeaderTitle }}</span>
            <span class="text-right truncate">{{ rightHeaderTitle }}</span>
            <span class="text-right">{{ compareMode === 'roles' ? '差值 (A − B)' : '成长变化 (新 − 旧)' }}</span>
          </div>

          <!-- 属性行 -->
          <div class="divide-y" style="border-color: var(--border)">
            <div
              v-for="row in cat.attrs"
              :key="`CMP-ATTR-${cat.id}-${row.attrId}`"
              class="transition-colors cursor-pointer"
              :style="
                expandedAttrId === row.attrId
                  ? { background: 'var(--accent-soft)' }
                  : undefined
              "
              @click="expandedAttrId = expandedAttrId === row.attrId ? null : row.attrId"
            >
              <!-- 桌面端 4 列对齐行 -->
              <div class="hidden md:grid grid-cols-[minmax(140px,1.2fr)_1fr_1fr_minmax(150px,1.1fr)] gap-3 items-center px-4 py-2.5 text-[13px]">
                <div class="flex items-center gap-1.5 min-w-0">
                  <span class="font-medium truncate" style="color: var(--text-primary)">{{ row.name }}</span>
                  <Icon v-if="row.desc" name="info" :size="12" class="opacity-40 shrink-0" />
                </div>
                <div
                  class="font-mono-num text-right font-semibold truncate"
                  :style="{ color: row.delta.sign === 'up' ? 'var(--text-primary)' : 'var(--text-secondary)' }"
                >
                  {{ row.leftDisplay }}
                </div>
                <div class="font-mono-num text-right truncate" style="color: var(--text-secondary)">
                  {{ row.rightDisplay }}
                </div>
                <div class="flex items-center justify-end gap-1.5">
                  <span
                    class="font-mono-num text-[12px] font-semibold px-2 py-0.5 rounded-md border"
                    :style="deltaStyle(row.delta)"
                  >
                    {{ row.delta.text }}
                  </span>
                  <span
                    v-if="row.delta.pctText"
                    class="font-mono-num text-[11px]"
                    :style="{ color: row.delta.sign === 'up' ? 'var(--ok)' : 'var(--danger)' }"
                  >
                    {{ row.delta.pctText }}
                  </span>
                </div>
              </div>

              <!-- 移动端紧凑 2 行卡片（杜绝横向滚动与挤压） -->
              <div class="md:hidden px-3.5 py-2.5 flex flex-col gap-1.5">
                <div class="flex items-center justify-between gap-2">
                  <span class="text-[13px] font-semibold truncate" style="color: var(--text-primary)">
                    {{ row.name }}
                  </span>
                  <div class="flex items-center gap-1 shrink-0">
                    <span
                      class="font-mono-num text-[11.5px] font-semibold px-2 py-0.5 rounded-md border"
                      :style="deltaStyle(row.delta)"
                    >
                      {{ row.delta.text }}
                    </span>
                    <span
                      v-if="row.delta.pctText"
                      class="font-mono-num text-[10.5px]"
                      :style="{ color: row.delta.sign === 'up' ? 'var(--ok)' : 'var(--danger)' }"
                    >
                      {{ row.delta.pctText }}
                    </span>
                  </div>
                </div>
                <div class="grid grid-cols-2 gap-2 text-[12px] font-mono-num">
                  <div class="flex items-baseline justify-between gap-1 px-2 py-1 rounded" style="background: var(--bg-elevated)">
                    <span class="text-[10.5px] truncate" style="color: var(--accent)">
                      {{ compareMode === 'roles' ? 'A' : '新' }}
                    </span>
                    <span class="font-semibold truncate" style="color: var(--text-primary)">{{ row.leftDisplay }}</span>
                  </div>
                  <div class="flex items-baseline justify-between gap-1 px-2 py-1 rounded" style="background: var(--bg-elevated)">
                    <span class="text-[10.5px] truncate" style="color: var(--text-muted)">
                      {{ compareMode === 'roles' ? 'B' : '旧' }}
                    </span>
                    <span class="truncate" style="color: var(--text-secondary)">{{ row.rightDisplay }}</span>
                  </div>
                </div>
              </div>

              <!-- 点击展开：基础值/加成值拆解对比 + 官方说明 -->
              <div
                v-if="expandedAttrId === row.attrId"
                class="px-4 pb-3 pt-1 flex flex-col gap-1.5 text-[11.5px]"
                style="color: var(--text-secondary)"
              >
                <div class="flex flex-wrap items-center gap-x-4 gap-y-1 font-mono-num">
                  <span>
                    基础值：{{ row.leftBaseDisplay }} vs {{ row.rightBaseDisplay }}
                    <strong
                      :style="{
                        color:
                          row.baseDelta.sign === 'up'
                            ? 'var(--ok)'
                            : row.baseDelta.sign === 'down'
                              ? 'var(--danger)'
                              : 'var(--text-muted)',
                      }"
                    >
                      ({{ row.baseDelta.text }})
                    </strong>
                  </span>
                  <span>
                    额外加成：{{ row.leftExtraDisplay }} vs {{ row.rightExtraDisplay }}
                    <strong
                      :style="{
                        color:
                          row.extraDelta.sign === 'up'
                            ? 'var(--ok)'
                            : row.extraDelta.sign === 'down'
                              ? 'var(--danger)'
                              : 'var(--text-muted)',
                      }"
                    >
                      ({{ row.extraDelta.text }})
                    </strong>
                  </span>
                </div>
                <p v-if="row.desc" class="leading-relaxed" style="color: var(--text-muted)">
                  {{ row.desc }}
                </p>
              </div>
            </div>
          </div>
        </div>
      </section>
    </template>
  </div>
</template>
