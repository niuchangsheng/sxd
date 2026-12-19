<script setup lang="ts">
import { computed, onMounted, reactive, ref, watch } from 'vue'
import Icon from '@/components/Icon.vue'
import { domainLabel, ROUTINE_DOMAINS } from '@/lib/format'
import { activeNode, activeNodeId, getClientForNode } from '@/stores/nodes'
import { pushToast } from '@/stores/toast'
import type { RoutineStatus } from '@/types/api'

const props = defineProps<{
  initialRoleId?: string
}>()

const selectedRoleId = ref(props.initialRoleId || '')
const selectedDomain = ref('all')
const statusFilter = ref<'all' | 'Active' | 'Cooling' | 'Disabled'>('all')
const searchText = ref('')
const persistToggle = ref(true)
const loading = ref(false)
const routines = ref<RoutineStatus[]>([])
const busyMap = reactive<Record<string, boolean>>({})

watch(
  () => props.initialRoleId,
  (val) => {
    if (val !== undefined) {
      selectedRoleId.value = val
    }
  },
)

const nodeRoles = computed(() => activeNode.value.roles || [])

async function loadRoutines() {
  if (activeNode.value.status === 'unauthorized') return
  loading.value = true
  try {
    routines.value = await getClientForNode(activeNodeId.value).getRoutines(selectedRoleId.value)
  } catch (err) {
    pushToast(err instanceof Error ? err.message : '加载玩法列表失败', 'danger')
  } finally {
    loading.value = false
  }
}

watch([activeNodeId, selectedRoleId], () => {
  void loadRoutines()
})

onMounted(() => {
  if (
    selectedRoleId.value &&
    !nodeRoles.value.some((r) => r.role_id === selectedRoleId.value)
  ) {
    selectedRoleId.value = ''
  }
  void loadRoutines()
})

const domainCounts = computed(() => {
  const counts: Record<string, { enabled: number; total: number }> = {
    all: { enabled: 0, total: routines.value.length },
  }
  for (const r of routines.value) {
    if (!counts[r.domain]) counts[r.domain] = { enabled: 0, total: 0 }
    counts[r.domain].total++
    if (r.enabled) {
      counts[r.domain].enabled++
      counts.all.enabled++
    }
  }
  return counts
})

const filteredRoutines = computed(() => {
  const kw = searchText.value.trim().toLowerCase()
  return routines.value.filter((r) => {
    if (selectedDomain.value !== 'all' && r.domain !== selectedDomain.value) return false
    if (statusFilter.value !== 'all' && r.state !== statusFilter.value) return false
    if (kw) {
      const hay = `${r.name} ${r.id} ${r.description}`.toLowerCase()
      if (!hay.includes(kw)) return false
    }
    return true
  })
})

async function handleToggle(r: RoutineStatus) {
  const next = !r.enabled
  busyMap[`toggle:${r.id}`] = true
  try {
    await getClientForNode(activeNodeId.value).toggleRoutine(
      selectedRoleId.value,
      r.id,
      next,
      persistToggle.value,
    )
    r.enabled = next
    r.state = next ? 'Active' : 'Disabled'
    pushToast(
      `${r.name} 已${next ? '开启' : '关闭'}${persistToggle.value ? '并写入配置' : '（仅内存生效）'}`,
      'ok',
    )
    void loadRoutines()
  } catch (err) {
    pushToast(err instanceof Error ? err.message : '切换玩法开关失败', 'danger')
  } finally {
    busyMap[`toggle:${r.id}`] = false
  }
}

async function handleTrigger(r: RoutineStatus) {
  const targetRole = selectedRoleId.value || (nodeRoles.value.length === 1 ? nodeRoles.value[0].role_id : '')
  if (!targetRole) {
    pushToast('请先在上方选择具体角色后再手动触发单次执行', 'warn')
    return
  }
  busyMap[`trigger:${r.id}`] = true
  try {
    await getClientForNode(activeNodeId.value).triggerRoutine(targetRole, r.id)
    pushToast(`已立即触发 [${targetRole}] ${r.name}`, 'ok')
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
  <div class="flex flex-col gap-4">
    <!-- 角色选择 + 批量预设工具栏 -->
    <section class="surface-panel p-3.5 flex flex-col gap-3">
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
            {{ r.role_id }}
          </button>
        </div>

        <div class="flex flex-wrap items-center gap-2">
          <label class="inline-flex items-center gap-1.5 text-[12px] cursor-pointer select-none" style="color: var(--text-secondary)">
            <input v-model="persistToggle" type="checkbox" class="accent-[var(--accent)] w-4 h-4" />
            <span>开关变更同步写入 YAML</span>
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

      <!-- 搜索 + 状态过滤 -->
      <div class="flex flex-col sm:flex-row items-stretch sm:items-center gap-2.5">
        <div class="relative flex-1">
          <Icon
            name="search"
            :size="15"
            class="absolute left-3 top-1/2 -translate-y-1/2 pointer-events-none"
            style="color: var(--text-muted)"
          />
          <input
            v-model="searchText"
            type="search"
            class="field-input !pl-9"
            placeholder="搜索玩法名称、ID 或说明"
          />
        </div>

        <div class="flex items-center gap-1.5 overflow-x-auto">
          <button
            v-for="opt in [
              { id: 'all', label: '全部状态' },
              { id: 'Active', label: '运行中' },
              { id: 'Cooling', label: '冷却中' },
              { id: 'Disabled', label: '已禁用' },
            ]"
            :key="opt.id"
            type="button"
            class="min-h-[36px] px-3 rounded-lg border text-[12px] font-medium whitespace-nowrap cursor-pointer"
            :style="
              statusFilter === opt.id
                ? { background: 'var(--accent-soft)', borderColor: 'var(--accent-border)', color: 'var(--accent)' }
                : { background: 'var(--bg-surface)', borderColor: 'var(--border)', color: 'var(--text-secondary)' }
            "
            @click="statusFilter = opt.id as typeof statusFilter"
          >
            {{ opt.label }}
          </button>
          <button type="button" class="btn-secondary !min-h-[36px] !px-2.5" :disabled="loading" @click="void loadRoutines()">
            <Icon name="refresh" :size="14" :class="{ 'animate-spin': loading }" />
          </button>
        </div>
      </div>

      <!-- 7 大业务域页签 -->
      <div class="flex items-center gap-1.5 overflow-x-auto pb-0.5">
        <button
          v-for="dom in ROUTINE_DOMAINS"
          :key="dom.id"
          type="button"
          class="min-h-[32px] px-2.5 rounded-md border text-[12px] whitespace-nowrap cursor-pointer inline-flex items-center gap-1.5"
          :style="
            selectedDomain === dom.id
              ? { background: 'var(--bg-subtle)', borderColor: 'var(--border-strong)', color: 'var(--text-primary)', fontWeight: 600 }
              : { background: 'transparent', borderColor: 'transparent', color: 'var(--text-secondary)' }
          "
          @click="selectedDomain = dom.id"
        >
          <span>{{ dom.label }}</span>
          <span class="font-mono-num text-[11px]" style="color: var(--text-muted)">
            {{ domainCounts[dom.id]?.enabled ?? 0 }}/{{ domainCounts[dom.id]?.total ?? 0 }}
          </span>
        </button>
      </div>
    </section>

    <!-- 玩法清单 -->
    <section class="surface-panel overflow-hidden">
      <div v-if="filteredRoutines.length === 0" class="p-8 text-center text-[13px]" style="color: var(--text-muted)">
        {{ loading ? '正在加载玩法清单...' : '当前筛选条件下没有匹配的玩法' }}
      </div>

      <div v-else class="divide-y" style="border-color: var(--border)">
        <div
          v-for="item in filteredRoutines"
          :key="item.id"
          class="px-4 py-3 flex flex-col sm:flex-row sm:items-center justify-between gap-3"
          style="border-color: var(--border)"
        >
          <div class="min-w-0 flex-1">
            <div class="flex flex-wrap items-center gap-2">
              <span class="font-semibold text-[14px]" style="color: var(--text-primary)">{{ item.name }}</span>
              <span class="font-mono-num text-[11px] px-1.5 py-0.5 rounded" style="background: var(--bg-subtle); color: var(--text-secondary)">
                {{ item.id }}
              </span>
              <span class="text-[11px] px-1.5 py-0.5 rounded border" style="border-color: var(--border); color: var(--text-muted)">
                {{ domainLabel(item.domain) }} · {{ item.schedule }}
              </span>
              <!-- 状态徽章：文字+色块 -->
              <span
                class="text-[11px] font-medium px-2 py-0.5 rounded-full border"
                :style="
                  item.state === 'Active'
                    ? { background: 'var(--ok-soft)', borderColor: 'var(--ok-border)', color: 'var(--ok)' }
                    : item.state === 'Cooling'
                      ? { background: 'var(--info-soft)', borderColor: 'var(--info-border)', color: 'var(--info)' }
                      : { background: 'var(--bg-subtle)', borderColor: 'var(--border)', color: 'var(--text-muted)' }
                "
              >
                {{
                  item.state === 'Active'
                    ? '运行中'
                    : item.state === 'Cooling'
                      ? `冷却至 ${item.cooling_until || '--:--'}`
                      : '已禁用'
                }}
              </span>
            </div>

            <p class="mt-1 text-[12px] leading-relaxed" style="color: var(--text-secondary)">
              {{ item.description }}
            </p>

            <!-- 聚合视图下的每角色明细 -->
            <div v-if="!selectedRoleId && item.roles && item.roles.length > 0" class="mt-1.5 flex flex-wrap gap-1.5">
              <span
                v-for="rr in item.roles"
                :key="rr.role_id"
                class="font-mono-num text-[11px] px-2 py-0.5 rounded border"
                :style="
                  rr.enabled
                    ? { background: 'var(--bg-elevated)', borderColor: 'var(--border-strong)', color: 'var(--text-primary)' }
                    : { background: 'var(--bg-subtle)', borderColor: 'var(--border)', color: 'var(--text-muted)' }
                "
              >
                {{ rr.role_id }}: {{ rr.enabled ? (rr.state === 'Cooling' ? `冷却 ${rr.cooling_until}` : '开') : '关' }}
              </span>
            </div>
          </div>

          <!-- 操作区：立即执行 + 开关 -->
          <div class="flex items-center justify-end gap-2.5 shrink-0">
            <button
              type="button"
              class="btn-secondary !min-h-[34px] !px-2.5 !text-[12px]"
              :disabled="!item.enabled || Boolean(busyMap[`trigger:${item.id}`])"
              :title="selectedRoleId ? `立即在 ${selectedRoleId} 上跑一次` : '请先选中单一角色'"
              @click="handleTrigger(item)"
            >
              <Icon name="play" :size="12" />
              <span>立即跑一次</span>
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
  </div>
</template>
