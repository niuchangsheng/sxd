<script setup lang="ts">
import { computed, reactive, ref } from 'vue'
import Icon from '@/components/Icon.vue'
import RoleBagDrawer from '@/components/RoleBagDrawer.vue'
import RoleCard from '@/components/RoleCard.vue'
import { formatDelta, formatDuration, formatNumber } from '@/lib/format'
import { parseNodeQrPayload } from '@/lib/nodeQr'
import { androidInfo, isAndroidQrSupported, scanAndroidQrCode } from '@/stores/android'
import {
  activeNodeId,
  aggregatedIngotStatus,
  aggregatedRoles,
  getClientForNode,
  importNodesFromQr,
  isSyncingAll,
  orderedNodes,
  refreshAllNodes,
  refreshNode,
  selectActiveNode,
} from '@/stores/nodes'
import { pushToast } from '@/stores/toast'
import type { NavTab } from '@/types/api'

const emit = defineEmits<{
  navigate: [tab: NavTab, context?: { nodeId?: string; roleId?: string }]
}>()

const scope = ref<'all' | string>('all')
const showAuditRecords = ref(false)
const reconnectingMap = reactive<Record<string, boolean>>({})
const pausingMap = reactive<Record<string, boolean>>({})
const batchPauseBusy = ref(false)
const bagDrawerTarget = ref<{ nodeId: string; roleId: string } | null>(null)
const qrScanning = ref(false)
const canNativeQrScan = computed(() => Boolean(androidInfo.value) && isAndroidQrSupported())

async function handleQuickScanNode() {
  qrScanning.value = true
  try {
    const res = await scanAndroidQrCode()
    if (res.cancelled) return
    if (!res.ok || !res.content) {
      pushToast(res.error || '未能识别二维码内容', 'warn', 4500)
      return
    }
    const parsed = parseNodeQrPayload(res.content)
    if (!parsed.ok) {
      pushToast(parsed.error, 'danger', 5000)
      return
    }
    const { added, updated } = importNodesFromQr(parsed.nodes)
    const names = parsed.nodes.map((n) => n.label).join('、')
    const parts: string[] = []
    if (added > 0) parts.push(`新增 ${added} 个`)
    if (updated > 0) parts.push(`更新 ${updated} 个`)
    pushToast(`扫码导入成功（${parts.join('，')}：${names}），正在连接...`, 'ok', 5000)
  } finally {
    qrScanning.value = false
  }
}

const bagDrawerRole = computed(() => {
  if (!bagDrawerTarget.value) return null
  return (
    aggregatedRoles.value.find(
      (r) => r.nodeId === bagDrawerTarget.value?.nodeId && r.role_id === bagDrawerTarget.value?.roleId,
    ) || null
  )
})

function openBagDrawer(nodeId: string, roleId: string) {
  bagDrawerTarget.value = { nodeId, roleId }
}

const visibleRoles = computed(() => {
  if (scope.value === 'all') return aggregatedRoles.value
  return aggregatedRoles.value.filter((r) => r.nodeId === scope.value)
})

const onlineNodesCount = computed(
  () => orderedNodes.value.filter((n) => n.status === 'online').length,
)

const totalOnlineRoles = computed(
  () => aggregatedRoles.value.filter((r) => r.state === 'Active').length,
)

const totalPausedRoles = computed(
  () => aggregatedRoles.value.filter((r) => r.state === 'Paused').length,
)

const visibleRunningCount = computed(
  () => visibleRoles.value.filter((r) => r.state !== 'Paused' && r.state !== 'Closed').length,
)

const visiblePausedCount = computed(
  () => visibleRoles.value.filter((r) => r.state === 'Paused').length,
)

async function handleReconnect(nodeId: string, roleId: string) {
  const key = `${nodeId}:${roleId}`
  reconnectingMap[key] = true
  try {
    await getClientForNode(nodeId).reconnectRole(roleId)
    pushToast(`已向 ${roleId} 下发主动重连指令`, 'ok')
    window.setTimeout(() => void refreshNode(nodeId), 1200)
  } catch (err) {
    pushToast(err instanceof Error ? err.message : '重连指令失败', 'danger')
  } finally {
    reconnectingMap[key] = false
  }
}

async function handlePauseRole(nodeId: string, roleId: string) {
  const key = `${nodeId}:${roleId}`
  pausingMap[key] = true
  try {
    await getClientForNode(nodeId).pauseRole(roleId)
    pushToast(`已停止 ${roleId} 挂机并断开游戏连接，可安全手动上号`, 'ok', 4000)
    await refreshNode(nodeId)
  } catch (err) {
    pushToast(err instanceof Error ? err.message : '停止挂机失败', 'danger')
  } finally {
    pausingMap[key] = false
  }
}

async function handleResumeRole(nodeId: string, roleId: string) {
  const key = `${nodeId}:${roleId}`
  pausingMap[key] = true
  try {
    await getClientForNode(nodeId).resumeRole(roleId)
    pushToast(`已恢复 ${roleId} 挂机，正在重新登录上线...`, 'ok', 3500)
    await refreshNode(nodeId)
    window.setTimeout(() => void refreshNode(nodeId), 2500)
  } catch (err) {
    pushToast(err instanceof Error ? err.message : '恢复挂机失败', 'danger')
  } finally {
    pausingMap[key] = false
  }
}

async function handleBatchPause(action: 'pause' | 'resume') {
  const targetNodeIds =
    scope.value === 'all'
      ? orderedNodes.value.filter((n) => n.status === 'online').map((n) => n.profile.id)
      : [scope.value]
  if (targetNodeIds.length === 0) return

  batchPauseBusy.value = true
  try {
    let totalCount = 0
    for (const nid of targetNodeIds) {
      const cli = getClientForNode(nid)
      const res = action === 'pause' ? await cli.pauseAllRoles() : await cli.resumeAllRoles()
      totalCount += res.count || 0
    }
    if (action === 'pause') {
      pushToast(`已停止当前视图 ${totalCount} 个角色挂机，可安全手动上号`, 'ok', 4000)
    } else {
      pushToast(`已恢复当前视图 ${totalCount} 个角色挂机，正在重新上线...`, 'ok', 3500)
    }
    await Promise.all(targetNodeIds.map((nid) => refreshNode(nid)))
    if (action === 'resume') {
      window.setTimeout(() => {
        void Promise.all(targetNodeIds.map((nid) => refreshNode(nid)))
      }, 2500)
    }
  } catch (err) {
    pushToast(
      err instanceof Error ? err.message : action === 'pause' ? '批量停止挂机失败' : '批量恢复挂机失败',
      'danger',
    )
  } finally {
    batchPauseBusy.value = false
  }
}

function handleSelectNodeCard(nodeId: string) {
  selectActiveNode(nodeId)
  scope.value = scope.value === nodeId ? 'all' : nodeId
}
</script>

<template>
  <div class="flex flex-col gap-5">
    <!-- 0 元宝红线总览条（核心业务聚焦元素） -->
    <section
      class="rounded-xl border p-4 flex flex-col gap-3"
      :style="
        aggregatedIngotStatus.alertCount > 0
          ? { background: 'var(--danger-soft)', borderColor: 'var(--danger-border)' }
          : { background: 'var(--bg-surface)', borderColor: 'var(--border)' }
      "
    >
      <div class="flex flex-wrap items-center justify-between gap-3">
        <div class="flex items-start gap-3 min-w-0">
          <div
            class="w-9 h-9 rounded-lg flex items-center justify-center shrink-0 border"
            :style="
              aggregatedIngotStatus.alertCount > 0
                ? { background: 'var(--danger)', borderColor: 'var(--danger)', color: '#fff' }
                : { background: 'var(--ok-soft)', borderColor: 'var(--ok-border)', color: 'var(--ok)' }
            "
          >
            <Icon :name="aggregatedIngotStatus.alertCount > 0 ? 'alert' : 'shield-check'" :size="18" />
          </div>
          <div class="min-w-0">
            <div class="flex flex-wrap items-center gap-2">
              <h2 class="text-[15px] font-semibold" style="color: var(--text-primary)">
                {{
                  aggregatedIngotStatus.alertCount > 0
                    ? `0 元宝红线告警 · 检测到 ${aggregatedIngotStatus.alertCount} 笔负变动`
                    : '0 元宝红线 · 运行正常'
                }}
              </h2>
              <span
                class="font-mono-num text-[12px] font-medium px-2 py-0.5 rounded"
                :style="
                  aggregatedIngotStatus.totalDeltaToday < 0
                    ? { background: 'var(--danger)', color: '#fff' }
                    : { background: 'var(--ok-soft)', color: 'var(--ok)' }
                "
              >
                全节点今日元宝净变化 {{ formatDelta(aggregatedIngotStatus.totalDeltaToday) }}
              </span>
            </div>
            <p class="mt-0.5 text-[12px]" style="color: var(--text-secondary)">
              已聚合 {{ onlineNodesCount }}/{{ orderedNodes.length }} 个节点 · 在线角色
              <span class="font-mono-num font-medium">{{ totalOnlineRoles }}/{{ aggregatedRoles.length }}</span>
              <span v-if="totalPausedRoles > 0" class="font-mono-num" style="color: var(--warn)">
                · 已停止 {{ totalPausedRoles }}
              </span>
              · 所有角色元宝余额变动实时审计
            </p>
          </div>
        </div>

        <div class="flex items-center gap-2 shrink-0">
          <button
            type="button"
            class="btn-secondary !min-h-[34px]"
            @click="showAuditRecords = !showAuditRecords"
          >
            <span>{{ showAuditRecords ? '收起审计明细' : `审计明细 (${aggregatedIngotStatus.recentRecords.length})` }}</span>
          </button>
          <button
            type="button"
            class="btn-primary !min-h-[34px]"
            :disabled="isSyncingAll"
            @click="void refreshAllNodes({ manual: true })"
          >
            <Icon name="refresh" :size="14" :class="{ 'animate-spin': isSyncingAll }" />
            <span>刷新全节点</span>
          </button>
        </div>
      </div>

      <!-- 展开的元宝变动审计表 -->
      <div
        v-if="showAuditRecords || aggregatedIngotStatus.alertCount > 0"
        class="rounded-lg border overflow-x-auto"
        style="background: var(--bg-surface); border-color: var(--border)"
      >
        <table v-if="aggregatedIngotStatus.recentRecords.length > 0" class="w-full text-left border-collapse text-[12px]">
          <thead>
            <tr class="border-b" style="background: var(--bg-subtle); border-color: var(--border); color: var(--text-secondary)">
              <th class="py-2 px-3 font-medium">时间</th>
              <th class="py-2 px-3 font-medium">节点</th>
              <th class="py-2 px-3 font-medium">角色</th>
              <th class="py-2 px-3 font-medium text-right">变动前</th>
              <th class="py-2 px-3 font-medium text-right">变动后</th>
              <th class="py-2 px-3 font-medium text-right">差值</th>
            </tr>
          </thead>
          <tbody>
            <tr
              v-for="(rec, idx) in aggregatedIngotStatus.recentRecords"
              :key="`${rec.nodeId}-${rec.time}-${idx}`"
              class="border-b last:border-b-0 font-mono-num"
              :style="
                rec.alert || rec.delta < 0
                  ? { background: 'var(--danger-soft)', borderColor: 'var(--danger-border)' }
                  : { borderColor: 'var(--border)' }
              "
            >
              <td class="py-2 px-3 whitespace-nowrap" style="color: var(--text-secondary)">{{ rec.time.replace('T', ' ').slice(0, 19) }}</td>
              <td class="py-2 px-3 whitespace-nowrap">{{ rec.nodeLabel }}</td>
              <td class="py-2 px-3 whitespace-nowrap font-medium">{{ rec.role_id }}</td>
              <td class="py-2 px-3 text-right">{{ formatNumber(rec.before) }}</td>
              <td class="py-2 px-3 text-right">{{ formatNumber(rec.after) }}</td>
              <td
                class="py-2 px-3 text-right font-semibold"
                :style="{ color: rec.delta < 0 ? 'var(--danger)' : 'var(--ok)' }"
              >
                {{ formatDelta(rec.delta) }}
              </td>
            </tr>
          </tbody>
        </table>
        <div v-else class="p-3 text-[12px]" style="color: var(--text-muted)">
          本次进程启动以来尚无元宝余额变动记录（0 异常）。
        </div>
      </div>
    </section>

    <!-- 多节点状态条 -->
    <section class="flex flex-col gap-2.5">
      <div class="flex items-center justify-between gap-2">
        <h2 class="text-[13px] font-semibold" style="color: var(--text-secondary)">
          已接入节点（点击按节点筛选角色）
        </h2>
        <button
          type="button"
          class="btn-ghost !text-[12px]"
          @click="emit('navigate', 'settings')"
        >
          <Icon name="plus" :size="13" />
          <span>管理远程节点</span>
        </button>
      </div>

      <div class="grid grid-cols-1 sm:grid-cols-2 xl:grid-cols-3 gap-2.5">
        <button
          v-for="node in orderedNodes"
          :key="node.profile.id"
          type="button"
          class="text-left p-3 rounded-lg border transition-colors cursor-pointer min-w-0"
          :style="
            scope === node.profile.id
              ? { background: 'var(--accent-soft)', borderColor: 'var(--accent)' }
              : { background: 'var(--bg-surface)', borderColor: 'var(--border)' }
          "
          @click="handleSelectNodeCard(node.profile.id)"
        >
          <div class="flex items-center justify-between gap-2">
            <div class="flex items-center gap-2 min-w-0">
              <span
                class="w-2 h-2 rounded-full shrink-0"
                :style="{
                  background:
                    node.status === 'online'
                      ? 'var(--ok)'
                      : node.status === 'unauthorized'
                        ? 'var(--warn)'
                        : 'var(--danger)',
                }"
              />
              <span class="font-semibold text-[13px] truncate" style="color: var(--text-primary)">
                {{ node.health?.node_name || node.profile.label }}
              </span>
              <span
                v-if="node.profile.id === activeNodeId"
                class="text-[10px] px-1.5 py-0.5 rounded font-medium shrink-0"
                style="background: var(--bg-subtle); color: var(--text-secondary)"
              >
                当前控制
              </span>
            </div>
            <span class="font-mono-num text-[11px] shrink-0" style="color: var(--text-muted)">
              {{ node.latencyMs !== null ? `${node.latencyMs}ms` : node.status === 'unauthorized' ? '401' : '离线' }}
            </span>
          </div>

          <div class="mt-1.5 flex flex-wrap items-center justify-between gap-2 text-[12px]" style="color: var(--text-muted)">
            <span class="font-mono-num truncate">{{ node.profile.baseUrl || '同源地址' }}</span>
            <span v-if="node.health" class="font-mono-num shrink-0">
              {{ node.health.roles_online }}/{{ node.health.roles_total }} 在线
              <span v-if="(node.health.roles_paused || 0) > 0" style="color: var(--warn)">
                · {{ node.health.roles_paused }} 暂停
              </span>
              · {{ formatDuration(node.health.uptime_sec) }}
            </span>
            <span v-else class="truncate" style="color: var(--warn)">
              {{ node.lastError || '等待首次连接' }}
            </span>
          </div>
        </button>
      </div>
    </section>

    <!-- 角色舰队 -->
    <section class="flex flex-col gap-3">
      <div class="flex flex-col sm:flex-row sm:items-center justify-between gap-2.5">
        <div class="flex flex-wrap items-center gap-2">
          <h2 class="text-[14px] font-semibold" style="color: var(--text-primary)">
            角色资产与连接状态
          </h2>
          <span class="font-mono-num text-[12px]" style="color: var(--text-muted)">
            ({{ visibleRoles.length }})
          </span>
        </div>

        <div class="flex flex-wrap items-center gap-1.5 text-[12px]">
          <button
            v-if="visibleRunningCount > 0"
            type="button"
            class="btn-secondary !min-h-[30px] !px-2.5 !text-[12px]"
            style="border-color: var(--warn-border); color: var(--warn)"
            :disabled="batchPauseBusy"
            @click="void handleBatchPause('pause')"
          >
            <Icon name="pause" :size="12" />
            <span>{{ visibleRoles.length > 1 ? '全部停止挂机' : '停止挂机' }}</span>
          </button>
          <button
            v-if="visiblePausedCount > 0"
            type="button"
            class="btn-primary !min-h-[30px] !px-2.5 !text-[12px]"
            :disabled="batchPauseBusy"
            @click="void handleBatchPause('resume')"
          >
            <Icon name="play" :size="12" />
            <span>{{ visiblePausedCount > 1 ? '全部恢复挂机' : '恢复挂机' }}</span>
          </button>

          <template v-if="orderedNodes.length > 1">
            <button
              type="button"
              class="px-2.5 py-1 rounded-md border cursor-pointer"
              :style="
                scope === 'all'
                  ? { background: 'var(--accent-soft)', borderColor: 'var(--accent-border)', color: 'var(--accent)' }
                  : { background: 'var(--bg-surface)', borderColor: 'var(--border)', color: 'var(--text-secondary)' }
              "
              @click="scope = 'all'"
            >
              全部节点
            </button>
            <button
              v-for="node in orderedNodes"
              :key="`filter-${node.profile.id}`"
              type="button"
              class="px-2.5 py-1 rounded-md border cursor-pointer"
              :style="
                scope === node.profile.id
                  ? { background: 'var(--accent-soft)', borderColor: 'var(--accent-border)', color: 'var(--accent)' }
                  : { background: 'var(--bg-surface)', borderColor: 'var(--border)', color: 'var(--text-secondary)' }
              "
              @click="scope = node.profile.id"
            >
              {{ node.health?.node_name || node.profile.label }}
            </button>
          </template>
        </div>
      </div>

      <div v-if="visibleRoles.length > 0" class="grid grid-cols-1 xl:grid-cols-2 gap-3.5">
        <RoleCard
          v-for="role in visibleRoles"
          :key="`${role.nodeId}:${role.role_id}`"
          :role="role"
          :show-node-tag="orderedNodes.length > 1"
          :reconnecting="Boolean(reconnectingMap[`${role.nodeId}:${role.role_id}`])"
          :pausing="Boolean(pausingMap[`${role.nodeId}:${role.role_id}`])"
          @reconnect="handleReconnect"
          @pause="handlePauseRole"
          @resume="handleResumeRole"
          @open-bag="openBagDrawer"
          @open-detail="(nid, rid) => emit('navigate', 'hero', { nodeId: nid, roleId: rid })"
          @open-resources="(nid, rid) => emit('navigate', 'resources', { nodeId: nid, roleId: rid })"
          @open-routines="(nid, rid) => emit('navigate', 'routines', { nodeId: nid, roleId: rid })"
          @open-logs="(nid, rid) => emit('navigate', 'logs', { nodeId: nid, roleId: rid })"
        />
      </div>

      <div
        v-else
        class="surface-panel p-8 text-center flex flex-col items-center gap-2.5"
      >
        <Icon name="server" :size="24" style="color: var(--text-muted)" />
        <p class="text-[14px] font-medium" style="color: var(--text-primary)">当前视图暂无角色数据</p>
        <p class="text-[12px] max-w-md" style="color: var(--text-muted)">
          请确认目标节点已启动且完成了 Bearer Token 鉴权，或前往「节点与设置」添加远程 dev / NAS 地址。
        </p>
        <div class="flex flex-wrap items-center justify-center gap-2 mt-1">
          <button
            v-if="canNativeQrScan"
            type="button"
            class="btn-primary"
            :disabled="qrScanning"
            @click="void handleQuickScanNode()"
          >
            <Icon name="qrcode" :size="15" />
            <span>{{ qrScanning ? '扫码中...' : '扫码添加远程节点' }}</span>
          </button>
          <button type="button" class="btn-secondary" @click="emit('navigate', 'settings')">
            前往节点设置
          </button>
        </div>
      </div>
    </section>

    <!-- 角色属性与可交互背包抽屉（双击开礼包 / 二次确认售卖） -->
    <RoleBagDrawer :role="bagDrawerRole" @close="bagDrawerTarget = null" />
  </div>
</template>
