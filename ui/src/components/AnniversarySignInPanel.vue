<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import Icon from '@/components/Icon.vue'
import type { AnniversarySignInYamlConfig } from '@/lib/routineYaml'
import { activeNodeId, getClientForNode } from '@/stores/nodes'
import { pushToast } from '@/stores/toast'
import type { AnniversarySignInSnapshot, RoleInfo } from '@/types/api'

const props = defineProps<{
  roles: RoleInfo[]
  focusedRoleId: string
  scopeLabel: string
  yamlConfig: AnniversarySignInYamlConfig
  savingYaml: boolean
}>()

const emit = defineEmits<{
  'update:yamlConfig': [val: AnniversarySignInYamlConfig]
  'save-yaml': []
  refresh: []
}>()

const selectedRoleId = ref('')
const loading = ref(false)
const loadError = ref('')
const snap = ref<AnniversarySignInSnapshot | null>(null)
const submitting = ref(false)
const confirmStartOpen = ref(false)
const pendingScrapId = ref<number>(0)
const confirmScrapOpen = ref(false)
const showYamlBox = ref(false)

// 4 档本地暂选状态（键为 '1'..'4'）
const draftAwards = reactive<Record<string, number>>({
  '1': 0,
  '2': 0,
  '3': 0,
  '4': 0,
})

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

function syncDraftFromSnapshot(s: AnniversarySignInSnapshot | null) {
  draftAwards['1'] = 0
  draftAwards['2'] = 0
  draftAwards['3'] = 0
  draftAwards['4'] = 0
  pendingScrapId.value = 0
  confirmStartOpen.value = false
  confirmScrapOpen.value = false
  if (!s) return
  for (const t of s.tiers) {
    draftAwards[String(t.award_type)] = t.selected_item_id || 0
  }
  if (s.choose_scrap_item_id > 0) {
    pendingScrapId.value = s.choose_scrap_item_id
  } else if (s.scrap_options.length === 1) {
    pendingScrapId.value = s.scrap_options[0].scrap_item_id
  }
}

async function fetchSnapshot() {
  if (!selectedRoleId.value) return
  loading.value = true
  loadError.value = ''
  try {
    const res = await getClientForNode(activeNodeId.value).getRoleAnniversarySignIn(selectedRoleId.value)
    snap.value = res
    syncDraftFromSnapshot(res)
  } catch (err) {
    loadError.value = err instanceof Error ? err.message : '加载周年签到实时状态失败'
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

const chosenCount = computed(() => {
  let c = 0
  for (const k of ['1', '2', '3', '4']) {
    if ((draftAwards[k] || 0) > 0) c++
  }
  return c
})

const canStart = computed(() => {
  if (!snap.value || !snap.value.open || snap.value.started) return false
  if (snap.value.needs_scrap_selection) return false
  return chosenCount.value === 4
})

function candidateName(tierType: number, itemId: number): string {
  const tier = snap.value?.tiers.find((t) => t.award_type === tierType)
  if (!tier || itemId <= 0) return '未设置'
  const cand = tier.candidates.find((c) => c.item_id === itemId)
  return cand?.name || (tier.selected_item_id === itemId ? tier.selected_item_name || `道具#${itemId}` : `道具#${itemId}`)
}

async function confirmChooseScrap() {
  if (!selectedRoleId.value || pendingScrapId.value <= 0) return
  submitting.value = true
  try {
    const res = await getClientForNode(activeNodeId.value).chooseRoleAnniversaryScrap(
      selectedRoleId.value,
      pendingScrapId.value,
    )
    if (res.snapshot) {
      snap.value = res.snapshot
      syncDraftFromSnapshot(res.snapshot)
    }
    pushToast(res.message || '已选定累签伙伴碎片', 'ok', 4000)
    emit('refresh')
  } catch (err) {
    pushToast(err instanceof Error ? err.message : '选定累签碎片失败', 'danger', 5000)
  } finally {
    submitting.value = false
    confirmScrapOpen.value = false
  }
}

async function submitAwards(start: boolean) {
  if (!selectedRoleId.value) return
  submitting.value = true
  try {
    const payload: Record<string, number> = {
      '1': draftAwards['1'] || 0,
      '2': draftAwards['2'] || 0,
      '3': draftAwards['3'] || 0,
      '4': draftAwards['4'] || 0,
    }
    const res = await getClientForNode(activeNodeId.value).saveRoleAnniversaryAwards(
      selectedRoleId.value,
      payload,
      start,
    )
    if (res.snapshot) {
      snap.value = res.snapshot
      syncDraftFromSnapshot(res.snapshot)
    }
    pushToast(res.message || (start ? '已开启周年签到' : '已保存 4 档自选奖励'), 'ok', 4500)
    emit('refresh')
  } catch (err) {
    pushToast(err instanceof Error ? err.message : '提交周年签到奖励失败', 'danger', 5000)
  } finally {
    submitting.value = false
    confirmStartOpen.value = false
  }
}

function updateYamlField<K extends keyof AnniversarySignInYamlConfig>(
  key: K,
  val: AnniversarySignInYamlConfig[K],
) {
  emit('update:yamlConfig', {
    ...props.yamlConfig,
    [key]: val,
  })
}

function fillYamlFromCurrentSelection() {
  emit('update:yamlConfig', {
    ...props.yamlConfig,
    scrapItemId: snap.value?.choose_scrap_item_id || pendingScrapId.value || props.yamlConfig.scrapItemId,
    tier1ItemId: draftAwards['1'] || props.yamlConfig.tier1ItemId,
    tier2ItemId: draftAwards['2'] || props.yamlConfig.tier2ItemId,
    tier3ItemId: draftAwards['3'] || props.yamlConfig.tier3ItemId,
    tier4ItemId: draftAwards['4'] || props.yamlConfig.tier4ItemId,
  })
  showYamlBox.value = true
  pushToast('已将当前 4 档选择填入下方 YAML 预配草稿（需手动点击保存才会写入文件）', 'ok')
}
</script>

<template>
  <div class="flex flex-col gap-3.5">
    <!-- 顶栏：角色切换 + 刷新实时面板 -->
    <div class="flex flex-wrap items-center justify-between gap-2">
      <div class="flex flex-wrap items-center gap-1.5">
        <span class="text-[13px] font-semibold" style="color: var(--text-primary)">
          游戏服实时选奖与开启（Mod 603 · 直接保存于游戏服）
        </span>
        <span
          v-if="snap"
          class="text-[11px] font-medium px-2 py-0.5 rounded-full border"
          :style="
            !snap.open
              ? { background: 'var(--bg-subtle)', borderColor: 'var(--border)', color: 'var(--text-muted)' }
              : snap.started
                ? { background: 'var(--ok-soft)', borderColor: 'var(--ok-border)', color: 'var(--ok)' }
                : { background: 'var(--warn-soft)', borderColor: 'var(--warn-border)', color: 'var(--warn)' }
          "
        >
          {{ !snap.open ? '活动未开放' : snap.started ? `已开启 · 累签 ${snap.total_signed_in_count} 天` : `待开启 · 已选 ${chosenCount}/4 档` }}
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
          <span>{{ loading ? '加载中...' : '刷新奖池' }}</span>
        </button>
      </div>
    </div>

    <!-- 加载/错误/未开放状态 -->
    <div v-if="loading && !snap" class="text-[12px] py-3" style="color: var(--text-muted)">
      正在向游戏服务器实时拉取周年签到状态与 4 档可选奖池...
    </div>
    <div
      v-else-if="loadError"
      class="px-3 py-2 rounded-lg border text-[12px]"
      style="background: var(--danger-soft); border-color: var(--danger-border); color: var(--danger)"
    >
      {{ loadError }}
    </div>
    <div
      v-else-if="snap && !snap.open"
      class="px-3 py-2.5 rounded-lg border text-[12px]"
      style="background: var(--bg-elevated); border-color: var(--border); color: var(--text-secondary)"
    >
      该角色当前不在周年签到活动窗口内，活动开放后刷新即可在此可视化选奖并一键开启。
    </div>

    <!-- 活动开放主体 -->
    <template v-else-if="snap && snap.open">
      <!-- 1. 累签伙伴碎片选定区（若有候选列表或已选碎片） -->
      <div
        v-if="snap.scrap_options.length > 0 || snap.choose_scrap_item_id > 0"
        class="p-3 rounded-lg border flex flex-col gap-2"
        style="background: var(--bg-elevated); border-color: var(--border)"
      >
        <div class="flex flex-wrap items-center justify-between gap-2">
          <span class="text-[12.5px] font-semibold" style="color: var(--text-primary)">
            步骤 1 · 累签伙伴碎片
          </span>
          <span
            v-if="snap.choose_scrap_item_id > 0"
            class="text-[11.5px] font-medium px-2 py-0.5 rounded-full border"
            style="background: var(--ok-soft); border-color: var(--ok-border); color: var(--ok)"
          >
            已锁定：{{ snap.choose_scrap_item_name || `道具#${snap.choose_scrap_item_id}` }} (#{{ snap.choose_scrap_item_id }})
          </span>
          <span
            v-else
            class="text-[11.5px] font-medium"
            style="color: var(--warn)"
          >
            请先选定累签伙伴碎片（选定后不可更改）
          </span>
        </div>

        <template v-if="snap.needs_scrap_selection">
          <div class="grid grid-cols-2 sm:grid-cols-3 gap-1.5">
            <button
              v-for="sc in snap.scrap_options"
              :key="`sc-${sc.scrap_item_id}`"
              type="button"
              class="text-left px-2.5 py-2 rounded-lg border cursor-pointer transition-colors"
              :style="
                pendingScrapId === sc.scrap_item_id
                  ? { background: 'var(--accent-soft)', borderColor: 'var(--accent-border)' }
                  : { background: 'var(--bg-surface)', borderColor: 'var(--border)' }
              "
              @click="pendingScrapId = sc.scrap_item_id; confirmScrapOpen = false"
            >
              <div class="text-[12px] font-semibold truncate" style="color: var(--text-primary)">
                {{ sc.item_name }}
              </div>
              <div class="text-[10.5px] font-mono-num mt-0.5" style="color: var(--text-muted)">
                #{{ sc.scrap_item_id }} · {{ sc.is_have_role ? '已拥有伙伴' : '未拥有' }} · {{ sc.num }}/{{ sc.limit_num }}
              </div>
            </button>
          </div>
          <div class="flex flex-wrap items-center justify-end gap-2 pt-1">
            <template v-if="!confirmScrapOpen">
              <button
                type="button"
                class="btn-primary !min-h-[32px] !text-[12px]"
                :disabled="submitting || pendingScrapId <= 0"
                @click="confirmScrapOpen = true"
              >
                选定此伙伴碎片
              </button>
            </template>
            <template v-else>
              <span class="text-[11.5px] font-medium" style="color: var(--warn)">
                选定后无法更改，确认选择 #{{ pendingScrapId }}？
              </span>
              <button type="button" class="btn-secondary !min-h-[30px] !text-[12px]" @click="confirmScrapOpen = false">
                取消
              </button>
              <button
                type="button"
                class="btn-primary !min-h-[30px] !text-[12px]"
                :disabled="submitting"
                @click="void confirmChooseScrap()"
              >
                {{ submitting ? '提交中...' : '确认选定碎片' }}
              </button>
            </template>
          </div>
        </template>
      </div>

      <!-- 2. 未开启阶段：4 档可视化自选奖池 + 保存 / 锁定开启 -->
      <template v-if="!snap.started">
        <div class="flex flex-col gap-2.5">
          <div
            v-for="tier in snap.tiers"
            :key="`tier-${tier.award_type}`"
            class="p-3 rounded-lg border flex flex-col gap-2"
            style="background: var(--bg-elevated); border-color: var(--border)"
          >
            <div class="flex flex-wrap items-center justify-between gap-2">
              <div class="flex items-center gap-2">
                <span class="text-[12.5px] font-semibold" style="color: var(--text-primary)">
                  第 {{ tier.award_type }} 档 · {{ tier.tier_name }}
                </span>
                <span class="text-[11px] font-mono-num px-1.5 py-0.5 rounded" style="background: var(--bg-subtle); color: var(--text-secondary)">
                  活动期共抽 {{ tier.award_times }} 次
                </span>
              </div>
              <span
                class="text-[11.5px] font-medium"
                :style="{ color: draftAwards[String(tier.award_type)] > 0 ? 'var(--accent)' : 'var(--warn)' }"
              >
                {{
                  draftAwards[String(tier.award_type)] > 0
                    ? `已选：${candidateName(tier.award_type, draftAwards[String(tier.award_type)])}`
                    : '未选择'
                }}
              </span>
            </div>

            <div class="grid grid-cols-2 sm:grid-cols-4 gap-1.5">
              <button
                v-for="cand in tier.candidates"
                :key="`cand-${tier.award_type}-${cand.item_id}`"
                type="button"
                class="text-left px-2.5 py-2 rounded-lg border cursor-pointer transition-colors"
                :style="
                  draftAwards[String(tier.award_type)] === cand.item_id
                    ? { background: 'var(--accent-soft)', borderColor: 'var(--accent-border)' }
                    : { background: 'var(--bg-surface)', borderColor: 'var(--border)' }
                "
                :title="cand.description || cand.name"
                @click="draftAwards[String(tier.award_type)] = cand.item_id; confirmStartOpen = false"
              >
                <div
                  class="text-[12px] font-semibold truncate"
                  :style="{ color: draftAwards[String(tier.award_type)] === cand.item_id ? 'var(--accent)' : 'var(--text-primary)' }"
                >
                  {{ cand.name }}
                </div>
                <div class="flex items-center justify-between text-[10.5px] font-mono-num mt-0.5" style="color: var(--text-muted)">
                  <span>共 {{ cand.total_award_num }} 份</span>
                  <span>#{{ cand.item_id }}</span>
                </div>
              </button>
            </div>
          </div>
        </div>

        <!-- 底部操作栏：暂存（可改） vs 锁定并开启（二次确认） -->
        <div
          class="p-3 rounded-lg border flex flex-col gap-2.5"
          style="background: var(--bg-surface); border-color: var(--border-strong)"
        >
          <div class="flex flex-wrap items-center justify-between gap-2">
            <button
              type="button"
              class="btn-ghost !text-[11.5px] !px-2"
              @click="fillYamlFromCurrentSelection"
            >
              填入 YAML 预配草稿
            </button>
            <div class="flex flex-wrap items-center gap-2">
              <button
                type="button"
                class="btn-secondary !min-h-[34px] !text-[12px]"
                :disabled="submitting || chosenCount === 0"
                @click="void submitAwards(false)"
              >
                {{ submitting ? '提交中...' : '仅保存已选（开启前可改）' }}
              </button>
              <button
                v-if="!confirmStartOpen"
                type="button"
                class="btn-primary !min-h-[34px] !text-[12px]"
                :disabled="submitting || !canStart"
                @click="confirmStartOpen = true"
              >
                <Icon name="check" :size="13" />
                <span>锁定 4 档并开启签到</span>
              </button>
            </div>
          </div>

          <div
            v-if="confirmStartOpen"
            class="p-2.5 rounded-lg border flex flex-col gap-2"
            style="background: var(--warn-soft); border-color: var(--warn-border)"
          >
            <div class="text-[12px] font-semibold" style="color: var(--warn)">
              开启签到后将不可更换所选 4 档奖励，确认锁定以下配置并立即开启？
            </div>
            <div class="text-[11.5px] flex flex-wrap gap-x-3 gap-y-1" style="color: var(--text-primary)">
              <span v-for="t in [1, 2, 3, 4]" :key="`cf-${t}`">
                第{{ t }}档：<strong>{{ candidateName(t, draftAwards[String(t)]) }}</strong>
              </span>
            </div>
            <div class="flex items-center justify-end gap-2">
              <button type="button" class="btn-secondary !min-h-[30px] !text-[12px]" @click="confirmStartOpen = false">
                返回修改
              </button>
              <button
                type="button"
                class="btn-primary !min-h-[30px] !text-[12px]"
                :disabled="submitting"
                @click="void submitAwards(true)"
              >
                {{ submitting ? '开启中...' : '确认锁定并开启周年签到' }}
              </button>
            </div>
          </div>
        </div>
      </template>

      <!-- 3. 已开启阶段：展示 4 档已锁定进度 + 累签里程碑 -->
      <template v-else>
        <div class="grid grid-cols-2 gap-2">
          <div
            v-for="tier in snap.tiers"
            :key="`locked-${tier.award_type}`"
            class="px-3 py-2 rounded-lg border"
            style="background: var(--bg-elevated); border-color: var(--border)"
          >
            <div class="flex items-center justify-between text-[11px]" style="color: var(--text-muted)">
              <span>{{ tier.tier_name }}</span>
              <span class="font-mono-num">已得 {{ tier.now_award_num }}/{{ tier.total_award_num }}</span>
            </div>
            <div class="text-[12.5px] font-semibold mt-0.5 truncate" style="color: var(--text-primary)">
              {{ tier.selected_item_name || `道具#${tier.selected_item_id}` }}
            </div>
          </div>
        </div>

        <div v-if="snap.total_awards.length > 0" class="flex flex-col gap-1.5">
          <div class="text-[12px] font-medium" style="color: var(--text-secondary)">
            累签里程碑奖励（已签 {{ snap.total_signed_in_count }} 天 · 达标后每日自动免费领取）
          </div>
          <div class="grid grid-cols-3 sm:grid-cols-6 gap-1.5">
            <div
              v-for="ta in snap.total_awards"
              :key="`ta-${ta.award_times_id}`"
              class="px-2 py-1.5 rounded-lg border text-center"
              :style="
                ta.is_get
                  ? { background: 'var(--ok-soft)', borderColor: 'var(--ok-border)', color: 'var(--ok)' }
                  : ta.can_get
                    ? { background: 'var(--accent-soft)', borderColor: 'var(--accent-border)', color: 'var(--accent)' }
                    : { background: 'var(--bg-surface)', borderColor: 'var(--border)', color: 'var(--text-muted)' }
              "
            >
              <div class="text-[11px] font-mono-num font-semibold">{{ ta.sign_times }}天</div>
              <div class="text-[10px] truncate">{{ ta.is_get ? '已领' : ta.can_get ? '可领' : '未达' }}</div>
            </div>
          </div>
        </div>
      </template>
    </template>

    <!-- 4. 可折叠 YAML 自动开启策略配置（支持多区服预配，auto_start 默认 false 防误锁） -->
    <div class="rounded-lg border overflow-hidden" style="border-color: var(--border)">
      <button
        type="button"
        class="w-full px-3 py-2 flex items-center justify-between gap-2 text-left cursor-pointer"
        style="background: var(--bg-elevated)"
        @click="showYamlBox = !showYamlBox"
      >
        <div class="flex flex-wrap items-center gap-2">
          <span class="text-[12px] font-semibold" style="color: var(--text-primary)">
            高级：新活动无人值守自动开启模板（{{ scopeLabel }} · 非必填）
          </span>
          <span
            class="text-[10.5px] px-1.5 py-0.5 rounded border"
            :style="
              yamlConfig.autoStart
                ? { background: 'var(--warn-soft)', borderColor: 'var(--warn-border)', color: 'var(--warn)' }
                : { background: 'var(--bg-subtle)', borderColor: 'var(--border)', color: 'var(--text-muted)' }
            "
          >
            auto_start: {{ yamlConfig.autoStart ? '已开启' : '关闭（防误锁）' }}
          </span>
        </div>
        <span class="text-[11px]" style="color: var(--text-muted)">{{ showYamlBox ? '收起' : '展开' }}</span>
      </button>

      <div v-if="showYamlBox" class="p-3 border-t flex flex-col gap-2.5" style="border-color: var(--border)">
        <p class="text-[11.5px]" style="color: var(--text-muted)">
          上方点选的 4 档奖励与开启状态<strong>直接保存在游戏服务器中</strong>，已开启期间无需在 YAML 维护。下方模板仅用于多小号在新一届活动尚未开启时按预设 ID 自动锁定开启；<strong>默认 <code>auto_start: false</code> 防误锁，一般留空即可</strong>。
        </p>

        <label class="flex items-center justify-between gap-3 py-1 cursor-pointer">
          <div>
            <div class="text-[12.5px] font-medium" style="color: var(--text-primary)">
              允许后台自动按以下 4 档 ID 锁定并开启周年签到 (auto_start)
            </div>
            <div class="text-[11px]" style="color: var(--warn)">
              注意：开启后对尚未开始的角色将自动执行 4 次选奖并永久锁定开启！
            </div>
          </div>
          <input
            type="checkbox"
            :checked="yamlConfig.autoStart"
            class="accent-[var(--accent)] w-4 h-4 shrink-0"
            @change="updateYamlField('autoStart', ($event.target as HTMLInputElement).checked)"
          />
        </label>

        <div class="grid grid-cols-2 sm:grid-cols-3 gap-2">
          <label class="flex flex-col gap-1 text-[11px]" style="color: var(--text-secondary)">
            <span>第 1 档 · 顶级奖励 ID</span>
            <input
              type="number"
              min="0"
              :value="yamlConfig.tier1ItemId"
              class="field-input !min-h-[32px] !py-1 !px-2 font-mono-num text-[12px]"
              @input="updateYamlField('tier1ItemId', Math.max(0, Number(($event.target as HTMLInputElement).value) || 0))"
            />
          </label>
          <label class="flex flex-col gap-1 text-[11px]" style="color: var(--text-secondary)">
            <span>第 2 档 · 高级奖励 ID</span>
            <input
              type="number"
              min="0"
              :value="yamlConfig.tier2ItemId"
              class="field-input !min-h-[32px] !py-1 !px-2 font-mono-num text-[12px]"
              @input="updateYamlField('tier2ItemId', Math.max(0, Number(($event.target as HTMLInputElement).value) || 0))"
            />
          </label>
          <label class="flex flex-col gap-1 text-[11px]" style="color: var(--text-secondary)">
            <span>第 3 档 · 中级奖励 ID</span>
            <input
              type="number"
              min="0"
              :value="yamlConfig.tier3ItemId"
              class="field-input !min-h-[32px] !py-1 !px-2 font-mono-num text-[12px]"
              @input="updateYamlField('tier3ItemId', Math.max(0, Number(($event.target as HTMLInputElement).value) || 0))"
            />
          </label>
          <label class="flex flex-col gap-1 text-[11px]" style="color: var(--text-secondary)">
            <span>第 4 档 · 初级奖励 ID</span>
            <input
              type="number"
              min="0"
              :value="yamlConfig.tier4ItemId"
              class="field-input !min-h-[32px] !py-1 !px-2 font-mono-num text-[12px]"
              @input="updateYamlField('tier4ItemId', Math.max(0, Number(($event.target as HTMLInputElement).value) || 0))"
            />
          </label>
          <label class="flex flex-col gap-1 text-[11px]" style="color: var(--text-secondary)">
            <span>累签伙伴碎片 ID（可选）</span>
            <input
              type="number"
              min="0"
              :value="yamlConfig.scrapItemId"
              class="field-input !min-h-[32px] !py-1 !px-2 font-mono-num text-[12px]"
              @input="updateYamlField('scrapItemId', Math.max(0, Number(($event.target as HTMLInputElement).value) || 0))"
            />
          </label>
        </div>

        <div class="flex justify-end pt-1">
          <button
            type="button"
            class="btn-primary !min-h-[32px] !text-[12px]"
            :disabled="savingYaml"
            @click="emit('save-yaml')"
          >
            {{ savingYaml ? '保存中...' : '校验并保存 YAML 预配' }}
          </button>
        </div>
      </div>
    </div>
  </div>
</template>
