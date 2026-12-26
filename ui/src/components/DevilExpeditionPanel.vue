<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import Icon from '@/components/Icon.vue'
import { activeNodeId, getClientForNode } from '@/stores/nodes'
import type { DevilExpeditionSnapshot, RoleInfo } from '@/types/api'

const props = defineProps<{
  roles: RoleInfo[]
  focusedRoleId: string
}>()

const selectedRoleId = ref('')
const loading = ref(false)
const loadError = ref('')
const snap = ref<DevilExpeditionSnapshot | null>(null)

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

const availableRuns = computed(() => {
  if (!snap.value) return 0
  const cost = snap.value.tumoling_cost > 0 ? snap.value.tumoling_cost : 10
  return Math.floor(Math.max(0, snap.value.tumoling_num) / cost)
})

function pct(cur: number, max: number): number {
  if (!max || max <= 0) return 0
  return Math.min(100, Math.round((Math.max(0, cur) / max) * 100))
}

function formatSyncTime(iso?: string): string {
  if (!iso) return ''
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return ''
  return `${String(d.getHours()).padStart(2, '0')}:${String(d.getMinutes()).padStart(2, '0')}:${String(d.getSeconds()).padStart(2, '0')}`
}

function roleLabel(r: RoleInfo): string {
  const name = (r.character_name || '').trim()
  const sid = (r.server_id || '').trim()
  if (name && sid) return `${name} · ${sid}`
  return name || r.role_id
}

async function fetchSnapshot() {
  if (!selectedRoleId.value) return
  loading.value = true
  loadError.value = ''
  try {
    snap.value = await getClientForNode(activeNodeId.value).getRoleDevilExpedition(
      selectedRoleId.value,
    )
  } catch (err) {
    loadError.value = err instanceof Error ? err.message : '拉取魔界远征实时数据失败'
  } finally {
    loading.value = false
  }
}

watch(
  [selectedRoleId, activeNodeId],
  () => {
    snap.value = null
    if (selectedRoleId.value) {
      void fetchSnapshot()
    }
  },
  { immediate: true },
)
</script>

<template>
  <div
    class="rounded-xl border p-4 flex flex-col gap-3"
    style="border-color: var(--border); background: var(--bg-elevated)"
  >
    <!-- 顶部栏：标题 + 角色切换 + 实时刷新 -->
    <div class="flex flex-wrap items-center justify-between gap-2">
      <div class="flex items-center gap-2 min-w-0">
        <span class="text-[13px] font-semibold" style="color: var(--text-primary)">
          魔界远征实时材料与进度
        </span>
        <span
          v-if="snap"
          class="text-[11px] font-medium px-2 py-0.5 rounded-full border"
          :style="
            snap.activity_open && snap.panel_ok
              ? { background: 'var(--ok-soft)', borderColor: 'var(--ok-border)', color: 'var(--ok)' }
              : { background: 'var(--warn-soft)', borderColor: 'var(--warn-border)', color: 'var(--warn)' }
          "
        >
          {{ snap.status_text || (snap.activity_open ? '活动开放' : '非活动时段') }}
        </span>
      </div>

      <div class="flex items-center gap-2">
        <select
          v-if="roles.length > 1"
          v-model="selectedRoleId"
          class="field-input !py-1 !px-2 !text-[12px] !min-h-[28px]"
        >
          <option v-for="r in roles" :key="r.role_id" :value="r.role_id">
            {{ roleLabel(r) }}
          </option>
        </select>
        <button
          type="button"
          class="btn-secondary !min-h-[28px] !px-2.5 !text-[11.5px]"
          :disabled="loading || !selectedRoleId"
          @click="fetchSnapshot"
        >
          <Icon name="refresh" :size="12" :class="{ 'animate-spin': loading }" />
          <span>{{ loading ? '刷新中...' : '实时刷新' }}</span>
        </button>
      </div>
    </div>

    <div v-if="loadError" class="text-[12px]" style="color: var(--danger)">
      {{ loadError }}
    </div>

    <div v-else-if="loading && !snap" class="text-[12px] py-2" style="color: var(--text-muted)">
      正在向游戏服查询屠魔令与阴阳石 / 隐仙石 / 魔神魔灵数量...
    </div>

    <template v-else-if="snap">
      <!-- 4 项核心计数卡：屠魔令 + 阴阳石 + 隐仙石 + 魔神魔灵 -->
      <div class="grid grid-cols-2 sm:grid-cols-4 gap-2.5">
        <!-- 1. 屠魔令 -->
        <div
          class="rounded-lg border p-3 flex flex-col gap-1"
          style="border-color: var(--border); background: var(--bg-surface)"
        >
          <div class="flex items-center justify-between gap-1">
            <span class="text-[11.5px]" style="color: var(--text-secondary)">当前屠魔令</span>
            <span
              class="text-[10.5px] px-1.5 py-0.5 rounded font-medium"
              :style="
                availableRuns > 0
                  ? { background: 'var(--ok-soft)', color: 'var(--ok)' }
                  : { background: 'var(--warn-soft)', color: 'var(--warn)' }
              "
            >
              {{ availableRuns > 0 ? `可打 ${availableRuns} 次` : '不足 10' }}
            </span>
          </div>
          <div class="font-mono-num text-[20px] font-bold leading-tight" style="color: var(--accent)">
            {{ snap.tumoling_num }}
            <span class="text-[11px] font-normal ml-0.5" style="color: var(--text-muted)">个</span>
          </div>
          <div class="text-[11px]" style="color: var(--text-muted)">
            单次消耗 {{ snap.tumoling_cost }} 个
          </div>
        </div>

        <!-- 2. 双生 · 阴阳石 -->
        <div
          class="rounded-lg border p-3 flex flex-col gap-1"
          style="border-color: var(--border); background: var(--bg-surface)"
        >
          <div class="flex items-center justify-between gap-1">
            <span class="text-[11.5px]" style="color: var(--text-secondary)">双生 · 阴阳石</span>
            <span
              v-if="snap.panel_ok || snap.panel_cached"
              class="text-[10.5px] px-1.5 py-0.5 rounded font-medium"
              :style="
                snap.yinyang.capped
                  ? { background: 'var(--ok-soft)', color: 'var(--ok)' }
                  : { background: 'var(--bg-subtle)', color: 'var(--text-secondary)' }
              "
            >
              {{ snap.yinyang.capped ? '本周已满' : `本周 ${snap.yinyang.week}/${snap.yinyang.week_max}` }}
            </span>
          </div>
          <div class="font-mono-num text-[20px] font-bold leading-tight" style="color: var(--text-primary)">
            {{ snap.panel_ok || snap.panel_cached ? snap.yinyang.total : '—' }}
            <span class="text-[11px] font-normal ml-0.5" style="color: var(--text-muted)">已获得</span>
          </div>
          <div
            v-if="snap.panel_ok || snap.panel_cached"
            class="h-1.5 rounded-full overflow-hidden mt-0.5"
            style="background: var(--bg-subtle)"
          >
            <div
              class="h-full rounded-full transition-all"
              :style="{
                width: `${pct(snap.yinyang.week, snap.yinyang.week_max)}%`,
                background: snap.yinyang.capped ? 'var(--ok)' : 'var(--accent)',
              }"
            />
          </div>
        </div>

        <!-- 3. 隐仙 · 隐仙石 -->
        <div
          class="rounded-lg border p-3 flex flex-col gap-1"
          style="border-color: var(--border); background: var(--bg-surface)"
        >
          <div class="flex items-center justify-between gap-1">
            <span class="text-[11.5px]" style="color: var(--text-secondary)">隐仙 · 隐仙石</span>
            <span
              v-if="snap.panel_ok || snap.panel_cached"
              class="text-[10.5px] px-1.5 py-0.5 rounded font-medium"
              :style="
                snap.hermit.capped
                  ? { background: 'var(--ok-soft)', color: 'var(--ok)' }
                  : { background: 'var(--bg-subtle)', color: 'var(--text-secondary)' }
              "
            >
              {{ snap.hermit.capped ? '本周已满' : `本周 ${snap.hermit.week}/${snap.hermit.week_max}` }}
            </span>
          </div>
          <div class="font-mono-num text-[20px] font-bold leading-tight" style="color: var(--text-primary)">
            {{ snap.panel_ok || snap.panel_cached ? snap.hermit.total : '—' }}
            <span class="text-[11px] font-normal ml-0.5" style="color: var(--text-muted)">已获得</span>
          </div>
          <div
            v-if="snap.panel_ok || snap.panel_cached"
            class="h-1.5 rounded-full overflow-hidden mt-0.5"
            style="background: var(--bg-subtle)"
          >
            <div
              class="h-full rounded-full transition-all"
              :style="{
                width: `${pct(snap.hermit.week, snap.hermit.week_max)}%`,
                background: snap.hermit.capped ? 'var(--ok)' : 'var(--accent)',
              }"
            />
          </div>
        </div>

        <!-- 4. 魔神 · 魔灵合计 -->
        <div
          class="rounded-lg border p-3 flex flex-col gap-1"
          style="border-color: var(--border); background: var(--bg-surface)"
        >
          <div class="flex items-center justify-between gap-1">
            <span class="text-[11.5px]" style="color: var(--text-secondary)">魔神 · 魔灵</span>
            <span
              v-if="(snap.panel_ok || snap.panel_cached) && snap.monster_gods.length > 0"
              class="text-[10.5px] px-1.5 py-0.5 rounded font-medium"
              :style="
                snap.monster_god_capped
                  ? { background: 'var(--ok-soft)', color: 'var(--ok)' }
                  : { background: 'var(--bg-subtle)', color: 'var(--text-secondary)' }
              "
            >
              {{ snap.monster_god_capped ? '本周已满' : `本周 ${snap.monster_god_week}/${snap.monster_god_week_max}` }}
            </span>
          </div>
          <div class="font-mono-num text-[20px] font-bold leading-tight" style="color: var(--text-primary)">
            {{ snap.panel_ok || snap.panel_cached ? snap.monster_god_total : '—' }}
            <span class="text-[11px] font-normal ml-0.5" style="color: var(--text-muted)">已获得</span>
          </div>
          <div
            v-if="(snap.panel_ok || snap.panel_cached) && snap.monster_god_week_max > 0"
            class="h-1.5 rounded-full overflow-hidden mt-0.5"
            style="background: var(--bg-subtle)"
          >
            <div
              class="h-full rounded-full transition-all"
              :style="{
                width: `${pct(snap.monster_god_week, snap.monster_god_week_max)}%`,
                background: snap.monster_god_capped ? 'var(--ok)' : 'var(--accent)',
              }"
            />
          </div>
        </div>
      </div>

      <!-- 魔神伙伴分项明细（如帝俊 / 魔神各自已获得与本周上限） -->
      <div
        v-if="snap.monster_gods.length > 0"
        class="rounded-lg border p-2.5 flex flex-col gap-2"
        style="border-color: var(--border); background: var(--bg-surface)"
      >
        <div class="text-[11.5px] font-medium" style="color: var(--text-secondary)">
          魔神伙伴魔灵明细（{{ snap.monster_gods.length }} 位）
        </div>
        <div class="grid grid-cols-1 sm:grid-cols-3 gap-2">
          <div
            v-for="mg in snap.monster_gods"
            :key="mg.role_id"
            class="rounded-md border px-2.5 py-2 flex flex-col gap-1"
            style="border-color: var(--border); background: var(--bg-elevated)"
          >
            <div class="flex items-center justify-between gap-2 text-[12px]">
              <span class="font-medium truncate" style="color: var(--text-primary)">
                {{ mg.role_name }}
              </span>
              <span
                class="font-mono-num text-[11px] shrink-0"
                :style="{ color: mg.capped ? 'var(--ok)' : 'var(--text-secondary)' }"
              >
                本周 {{ mg.week }}/{{ mg.week_max }}
              </span>
            </div>
            <div class="flex items-center justify-between text-[11px]" style="color: var(--text-muted)">
              <span>已获得魔灵</span>
              <span class="font-mono-num font-semibold" style="color: var(--text-primary)">
                {{ mg.total }} 个
              </span>
            </div>
            <div class="h-1 rounded-full overflow-hidden" style="background: var(--bg-subtle)">
              <div
                class="h-full rounded-full"
                :style="{
                  width: `${pct(mg.week, mg.week_max)}%`,
                  background: mg.capped ? 'var(--ok)' : 'var(--accent)',
                }"
              />
            </div>
          </div>
        </div>
      </div>

      <!-- 底部备注与同步时间 -->
      <div class="flex flex-wrap items-center justify-between gap-2 text-[11px]" style="color: var(--text-muted)">
        <span v-if="snap.panel_cached">
          当前为非活动时段，阴阳石/隐仙石/魔灵展示上次活动期缓存，屠魔令为实时查询
        </span>
        <span v-else-if="!snap.panel_ok">
          {{ snap.status_text }}（屠魔令已实时读取）
        </span>
        <span v-else>
          三类材料：双生（阴阳石）、隐仙（隐仙石）、魔神（魔灵） · 快速挑战剩余 {{ snap.fast_times }} 次
        </span>
        <span v-if="snap.synced_at" class="font-mono-num">
          同步于 {{ formatSyncTime(snap.synced_at) }}
        </span>
      </div>
    </template>
  </div>
</template>
