<script setup lang="ts">
import { computed, ref } from 'vue'
import Icon from '@/components/Icon.vue'
import {
  formatCoins,
  formatDelta,
  formatDuration,
  formatNumber,
  formatPlatform,
  formatRoleState,
} from '@/lib/format'
import type { AggregatedRole } from '@/stores/nodes'

const props = defineProps<{
  role: AggregatedRole
  showNodeTag: boolean
  reconnecting?: boolean
  pausing?: boolean
}>()

const emit = defineEmits<{
  reconnect: [nodeId: string, roleId: string]
  pause: [nodeId: string, roleId: string]
  resume: [nodeId: string, roleId: string]
  openBag: [nodeId: string, roleId: string]
  openDetail: [nodeId: string, roleId: string]
  openResources: [nodeId: string, roleId: string]
  openRoutines: [nodeId: string, roleId: string]
  openLogs: [nodeId: string, roleId: string]
}>()

const showHealthDetail = ref(false)

const displayName = computed(() => props.role.character_name || props.role.role_name)

const expText = computed(() => {
  const a = props.role.assets
  if (!a) return '—'
  if (a.max_experience <= 0) {
    return a.level >= 200 ? '已满级' : formatCoins(a.experience)
  }
  const pct = Math.min(100, Math.round((a.experience / a.max_experience) * 100))
  return `${pct}%`
})

const townText = computed(() => {
  const a = props.role.assets
  if (!a) return '—'
  if (a.town_name) return a.town_name
  if (a.town_map_id) return `#${a.town_map_id}`
  if (a.town_id) return `#${a.town_id}`
  return '—'
})

const stateMeta = computed(() => formatRoleState(props.role.state))
const isPaused = computed(() => props.role.state === 'Paused')
const canPause = computed(() => !isPaused.value && props.role.state !== 'Closed')
const staminaPct = computed(() => {
  const a = props.role.assets
  if (!a || !a.max_stamina || a.max_stamina <= 0) return 0
  return Math.min(100, Math.round((a.stamina / a.max_stamina) * 100))
})

const abnormalRoutines = computed(() =>
  (props.role.routine_health || []).filter(
    (r) => r.silent_drops > 0 || Boolean(r.quarantined_until),
  ),
)

const ingotDeltaTone = computed(() => {
  const delta = props.role.assets?.ingot_delta_today ?? 0
  if (delta < 0) return 'danger'
  if (delta > 0) return 'ok'
  return 'muted'
})
</script>

<template>
  <article class="surface-panel p-4 flex flex-col gap-3.5 min-w-0">
    <!-- 顶部身份栏（移动端自动分两行，避免挤压左侧角色信息） -->
    <div class="flex flex-col sm:flex-row sm:items-start justify-between gap-2.5">
      <div class="min-w-0 sm:flex-1">
        <div class="flex flex-wrap items-center gap-2">
          <h3 class="text-[16px] font-semibold tracking-tight truncate" style="color: var(--text-primary)">
            {{ displayName }}
          </h3>
          <span
            class="font-mono-num text-[11px] px-1.5 py-0.5 rounded border"
            style="background: var(--bg-subtle); border-color: var(--border); color: var(--text-secondary)"
          >
            {{ role.server_id }}
          </span>
          <span
            v-if="role.assets?.level"
            class="font-mono-num text-[11px] px-1.5 py-0.5 rounded border"
            style="background: var(--bg-subtle); border-color: var(--border); color: var(--text-secondary)"
          >
            Lv.{{ role.assets.level }}
          </span>
          <span
            v-if="role.assets && role.assets.vip > 0"
            class="font-mono-num text-[11px] font-medium px-1.5 py-0.5 rounded border"
            style="background: var(--warn-soft); border-color: var(--warn-border); color: var(--warn)"
          >
            VIP{{ role.assets.vip }}
          </span>
        </div>

        <div class="mt-1 flex flex-wrap items-center gap-x-2.5 gap-y-1 text-[12px]" style="color: var(--text-muted)">
          <span class="font-mono-num truncate">{{ role.role_id }}</span>
          <span v-if="role.assets?.player_id" class="font-mono-num">UID {{ role.assets.player_id }}</span>
          <span>{{ formatPlatform(role.platform) }}</span>
          <span v-if="showNodeTag" class="px-1.5 py-0.5 rounded text-[11px]" style="background: var(--accent-soft); color: var(--accent)">
            {{ role.nodeLabel }}
          </span>
        </div>
      </div>

      <!-- 状态标签 + 停止/恢复挂机 + 重连 -->
      <div class="flex flex-wrap items-center gap-1.5 shrink-0">
        <span
          class="inline-flex items-center gap-1.5 text-[12px] font-medium px-2.5 py-1 rounded-full border"
          :style="
            stateMeta.tone === 'ok'
              ? { background: 'var(--ok-soft)', borderColor: 'var(--ok-border)', color: 'var(--ok)' }
              : stateMeta.tone === 'warn'
                ? { background: 'var(--warn-soft)', borderColor: 'var(--warn-border)', color: 'var(--warn)' }
                : stateMeta.tone === 'danger'
                  ? { background: 'var(--danger-soft)', borderColor: 'var(--danger-border)', color: 'var(--danger)' }
                  : { background: 'var(--bg-subtle)', borderColor: 'var(--border)', color: 'var(--text-secondary)' }
          "
        >
          <Icon
            :name="isPaused ? 'pause' : stateMeta.tone === 'ok' ? 'check' : stateMeta.tone === 'danger' ? 'x' : 'wifi'"
            :size="12"
          />
          {{ stateMeta.label }}
        </span>

        <button
          v-if="isPaused"
          type="button"
          class="btn-primary !min-h-[32px] !px-2.5 !text-[12px]"
          :disabled="pausing"
          title="恢复该角色自动挂机并重新登录游戏服务器"
          @click="emit('resume', role.nodeId, role.role_id)"
        >
          <Icon name="play" :size="12" />
          <span>{{ pausing ? '恢复中...' : '恢复挂机' }}</span>
        </button>

        <button
          v-else-if="canPause"
          type="button"
          class="btn-secondary !min-h-[32px] !px-2.5 !text-[12px]"
          style="border-color: var(--warn-border); color: var(--warn)"
          :disabled="pausing"
          title="停止该角色挂机并断开游戏连接（不会自动重连，可安全手动上号）"
          @click="emit('pause', role.nodeId, role.role_id)"
        >
          <Icon name="pause" :size="12" />
          <span>{{ pausing ? '停止中...' : '停止挂机' }}</span>
        </button>

        <button
          v-if="!isPaused"
          type="button"
          class="btn-secondary !min-h-[32px] !px-2.5 !text-[12px]"
          :disabled="reconnecting || pausing"
          title="主动重建该角色网关连接"
          @click="emit('reconnect', role.nodeId, role.role_id)"
        >
          <Icon name="refresh" :size="13" :class="{ 'animate-spin': reconnecting }" />
          <span>重连</span>
        </button>
      </div>
    </div>

    <!-- 停止挂机状态提示条 -->
    <div
      v-if="isPaused"
      class="px-3 py-2 rounded-lg border text-[12px] flex items-center gap-2"
      style="background: var(--bg-subtle); border-color: var(--border-strong); color: var(--text-secondary)"
    >
      <Icon name="pause" :size="13" class="shrink-0" style="color: var(--warn)" />
      <span>挂机已停止 · 已断开游戏连接并暂停自动重连，现在可以安全手动上号游玩；玩完点「恢复挂机」即可续挂。</span>
    </div>

    <!-- 核心资产网格（4 列齐平：战力 / 元宝 / 铜钱 / 体力） -->
    <div
      v-if="role.assets"
      class="grid grid-cols-2 sm:grid-cols-4 gap-2.5 p-3 rounded-lg border"
      style="background: var(--bg-elevated); border-color: var(--border)"
    >
      <div class="min-w-0">
        <div class="text-[11px]" style="color: var(--text-muted)">战力</div>
        <div
          class="mt-0.5 font-mono-num text-[17px] font-bold truncate"
          :style="{ color: role.assets.combat_power ? 'var(--accent)' : 'var(--text-muted)' }"
          :title="role.assets.combat_power ? formatNumber(role.assets.combat_power) : '同步中'"
        >
          {{
            role.assets.combat_power
              ? role.assets.combat_power >= 1e9
                ? formatCoins(role.assets.combat_power)
                : formatNumber(role.assets.combat_power)
              : '—'
          }}
        </div>
      </div>

      <div class="min-w-0">
        <div class="text-[11px]" style="color: var(--text-muted)">元宝（0 消耗红线）</div>
        <div class="mt-0.5 flex flex-wrap items-baseline gap-1.5">
          <span class="font-mono-num text-[17px] font-semibold" style="color: var(--text-primary)">
            {{ formatNumber(role.assets.ingots) }}
          </span>
          <span
            class="font-mono-num text-[11px] font-medium px-1.5 py-0.5 rounded"
            :style="
              ingotDeltaTone === 'danger'
                ? { background: 'var(--danger-soft)', color: 'var(--danger)' }
                : ingotDeltaTone === 'ok'
                  ? { background: 'var(--ok-soft)', color: 'var(--ok)' }
                  : { background: 'var(--bg-subtle)', color: 'var(--text-muted)' }
            "
          >
            今日 {{ formatDelta(role.assets.ingot_delta_today) }}
          </span>
        </div>
      </div>

      <div class="min-w-0">
        <div class="text-[11px]" style="color: var(--text-muted)">铜钱</div>
        <div
          class="mt-0.5 font-mono-num text-[17px] font-semibold truncate"
          style="color: var(--text-primary)"
          :title="formatNumber(role.assets.coins)"
        >
          {{ formatCoins(role.assets.coins) }}
        </div>
      </div>

      <div class="min-w-0">
        <div class="flex items-center justify-between text-[11px]" style="color: var(--text-muted)">
          <span>体力</span>
          <span class="font-mono-num">
            {{ role.assets.stamina }}/{{ role.assets.max_stamina || 300 }}
            <span v-if="role.assets.extra_stamina" style="color: var(--accent)">+{{ role.assets.extra_stamina }}</span>
          </span>
        </div>
        <div class="mt-2 h-2 rounded-full overflow-hidden" style="background: var(--bg-subtle)">
          <div
            class="h-full rounded-full transition-all duration-200"
            :style="{ width: `${staminaPct}%`, background: 'var(--accent)' }"
          />
        </div>
      </div>

      <!-- 角色扩展属性条 -->
      <div
        class="col-span-2 sm:col-span-4 pt-2.5 mt-0.5 border-t grid grid-cols-2 sm:grid-cols-4 gap-2 text-[11.5px]"
        style="border-color: var(--border)"
      >
        <div class="min-w-0">
          <span style="color: var(--text-muted)">生命</span>
          <div
            class="font-mono-num font-medium truncate"
            style="color: var(--text-primary)"
            :title="role.assets.detail_health ? role.assets.detail_health.toLocaleString('zh-CN') : role.assets.max_health ? role.assets.max_health.toLocaleString('zh-CN') : ''"
          >
            {{
              role.assets.detail_health
                ? formatCoins(role.assets.detail_health)
                : role.assets.max_health
                  ? formatCoins(role.assets.max_health)
                  : '—'
            }}
          </div>
        </div>
        <div class="min-w-0">
          <span style="color: var(--text-muted)">经验</span>
          <div class="font-mono-num font-medium truncate" style="color: var(--text-primary)">
            {{ expText }}
          </div>
        </div>
        <div class="min-w-0">
          <span style="color: var(--text-muted)">所在城镇</span>
          <div class="font-medium truncate" style="color: var(--text-primary)">
            {{ townText }}
          </div>
        </div>
        <div class="min-w-0">
          <span style="color: var(--text-muted)">背包</span>
          <div
            class="font-mono-num font-medium truncate"
            :style="{ color: role.assets.bag_total && (role.assets.bag_capacity ?? 0) <= 0 ? 'var(--danger)' : 'var(--text-primary)' }"
          >
            {{
              role.assets.bag_total
                ? `${role.assets.bag_used ?? Math.max(0, role.assets.bag_total - (role.assets.bag_capacity ?? 0))}/${role.assets.bag_total} (${(role.assets.bag_capacity ?? 0) <= 0 ? '已满' : `余${role.assets.bag_capacity}`})`
                : role.assets.bag_capacity !== undefined
                  ? `余 ${role.assets.bag_capacity} 格`
                  : '点击查看'
            }}
          </div>
        </div>
      </div>
    </div>

    <div
      v-else
      class="px-3 py-2.5 rounded-lg border text-[12px]"
      style="background: var(--bg-elevated); border-color: var(--border); color: var(--text-muted)"
    >
      尚未同步角色实时资产（角色处于未登录或等待握手状态）
    </div>

    <!-- 连接遥测与快捷跳转 -->
    <div class="flex flex-wrap items-center justify-between gap-2 pt-1 border-t" style="border-color: var(--border)">
      <div v-if="role.health" class="flex flex-wrap items-center gap-x-3 gap-y-1 text-[12px] font-mono-num" style="color: var(--text-secondary)">
        <span>连接 #{{ role.health.conn_generation }}</span>
        <span v-if="role.health.conn_age_sec > 0">存活 {{ formatDuration(role.health.conn_age_sec) }}</span>
        <span v-if="role.health.last_rx_age_sec >= 0">收包 {{ formatDuration(role.health.last_rx_age_sec) }}前</span>
        <span v-if="role.health.passive_disconnects > 0" style="color: var(--warn)">
          被动断线 {{ role.health.passive_disconnects }}
        </span>
        <span
          v-if="role.health.quarantined_routines > 0"
          class="font-medium"
          style="color: var(--danger)"
        >
          隔离例程 {{ role.health.quarantined_routines }}
        </span>
      </div>
      <div v-else class="text-[12px]" style="color: var(--text-muted)">暂无连接指标</div>

      <div class="flex flex-wrap items-center gap-1">
        <button
          type="button"
          class="btn-secondary !min-h-[30px] !px-2 !text-[12px]"
          title="查看阵容详细属性、单角色养成与全队系统"
          @click="emit('openDetail', role.nodeId, role.role_id)"
        >
          <Icon name="hero" :size="13" />
          <span>属性</span>
        </button>
        <button
          type="button"
          class="btn-secondary !min-h-[30px] !px-2 !text-[12px]"
          title="查看游戏内资源总览（基础常用/进阶珍稀/幻兽宝石）"
          @click="emit('openResources', role.nodeId, role.role_id)"
        >
          <Icon name="layers" :size="13" />
          <span>资源</span>
        </button>
        <button
          type="button"
          class="btn-secondary !min-h-[30px] !px-2 !text-[12px]"
          title="查看角色属性与背包（双击打开礼包、售卖道具）"
          @click="emit('openBag', role.nodeId, role.role_id)"
        >
          <Icon name="package" :size="13" />
          <span>背包</span>
        </button>
        <button
          v-if="abnormalRoutines.length > 0 || role.health?.last_disconnect_reason"
          type="button"
          class="btn-ghost !text-[12px]"
          @click="showHealthDetail = !showHealthDetail"
        >
          <span>诊断</span>
          <Icon name="chevron-down" :size="13" :class="{ 'rotate-180': showHealthDetail }" class="transition-transform" />
        </button>
        <button
          type="button"
          class="btn-ghost !text-[12px]"
          @click="emit('openRoutines', role.nodeId, role.role_id)"
        >
          玩法
        </button>
        <button
          type="button"
          class="btn-ghost !text-[12px]"
          @click="emit('openLogs', role.nodeId, role.role_id)"
        >
          日志
        </button>
      </div>
    </div>

    <!-- 可展开诊断详情 -->
    <div
      v-if="showHealthDetail"
      class="p-2.5 rounded-lg border text-[12px] flex flex-col gap-1.5"
      style="background: var(--bg-subtle); border-color: var(--border)"
    >
      <div v-if="role.health?.last_disconnect_reason" style="color: var(--text-secondary)">
        最近断线原因：<span class="font-mono-num">{{ role.health.last_disconnect_reason }}</span>
      </div>
      <div
        v-for="item in abnormalRoutines"
        :key="item.routine_id"
        class="flex flex-wrap items-center justify-between gap-2 font-mono-num"
      >
        <span style="color: var(--text-primary)">{{ item.routine_id }}</span>
        <span style="color: var(--warn)">静默丢包 {{ item.silent_drops }} · 上下文重置 {{ item.context_resets }}</span>
        <span v-if="item.quarantined_until" style="color: var(--danger)">
          隔离至 {{ item.quarantined_until }} {{ item.quarantine_reason ? `(${item.quarantine_reason})` : '' }}
        </span>
      </div>
    </div>
  </article>
</template>
