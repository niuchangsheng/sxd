<script setup lang="ts">
import { computed, ref } from 'vue'
import Icon from '@/components/Icon.vue'
import { formatNumber } from '@/lib/format'
import { SHUILING_GIFT_CATALOG, type ShuilingGiftCatalogItem } from '@/lib/shopYaml'
import { pushToast } from '@/stores/toast'

export interface ShuilingLiveItemInfo {
  stock: number
  cost?: number
  favorability?: number
  name?: string
}

const props = withDefaults(
  defineProps<{
    scopeLabel: string
    inherited?: boolean
    items: number[]
    maxFavorability: number
    reserveCount: number
    itemReserves: Record<number, number>
    saving?: boolean
    liveItems?: Record<number, ShuilingLiveItemInfo>
    compact?: boolean
  }>(),
  {
    inherited: false,
    saving: false,
    compact: false,
  },
)

const emit = defineEmits<{
  'update:items': [val: number[]]
  'update:maxFavorability': [val: number]
  'update:reserveCount': [val: number]
  'update:itemReserves': [val: Record<number, number>]
  save: []
}>()

const customItemInput = ref('')

const catalogById = computed(() => {
  const map = new Map<number, ShuilingGiftCatalogItem>()
  for (const it of SHUILING_GIFT_CATALOG) {
    map.set(it.item_id, it)
  }
  return map
})

const mergedCatalog = computed(() => {
  const list: Array<{
    item_id: number
    name: string
    cost: number
    favorability: number
    tag: string
    liveStock: number | null
  }> = []
  const seen = new Set<number>()

  for (const it of SHUILING_GIFT_CATALOG) {
    seen.add(it.item_id)
    const live = props.liveItems?.[it.item_id]
    list.push({
      item_id: it.item_id,
      name: live?.name || it.name,
      cost: live?.cost && live.cost > 0 ? live.cost : it.cost,
      favorability: live?.favorability && live.favorability > 0 ? live.favorability : it.favorability,
      tag: it.tag,
      liveStock: live ? live.stock : null,
    })
  }

  // 合并面板中动态出现但尚未录入静态目录的道具
  if (props.liveItems) {
    for (const [k, live] of Object.entries(props.liveItems)) {
      const id = Number(k)
      if (!Number.isInteger(id) || id <= 0 || seen.has(id)) continue
      seen.add(id)
      list.push({
        item_id: id,
        name: live.name || `道具 #${id}`,
        cost: live.cost || 0,
        favorability: live.favorability || 0,
        tag: '面板新增',
        liveStock: live.stock,
      })
    }
  }
  return list
})

function itemLabel(id: number): string {
  return props.liveItems?.[id]?.name || catalogById.value.get(id)?.name || `道具 #${id}`
}

function priorityIndex(id: number): number {
  return props.items.indexOf(id)
}

function toggleItem(id: number) {
  const next = [...props.items]
  const idx = next.indexOf(id)
  if (idx >= 0) {
    next.splice(idx, 1)
  } else {
    next.push(id)
  }
  emit('update:items', next)
}

function moveItem(index: number, delta: -1 | 1) {
  const target = index + delta
  if (target < 0 || target >= props.items.length) return
  const next = [...props.items]
  const [moved] = next.splice(index, 1)
  next.splice(target, 0, moved)
  emit('update:items', next)
}

function removeItem(id: number) {
  emit(
    'update:items',
    props.items.filter((x) => x !== id),
  )
}

function clearItems() {
  emit('update:items', [])
}

function addCustomItems() {
  const raw = customItemInput.value.trim()
  if (!raw) return
  const next = [...props.items]
  let added = 0
  for (const part of raw.split(/[\s,，]+/)) {
    const n = Number(part)
    if (Number.isInteger(n) && n > 0 && !next.includes(n)) {
      next.push(n)
      added++
    }
  }
  if (added > 0) {
    emit('update:items', next)
    customItemInput.value = ''
    pushToast(`已追加 ${added} 个自定义水灵赠礼道具 ID`, 'ok')
  } else {
    pushToast('请输入有效的正整数 item_id（支持逗号分隔）', 'warn')
  }
}

function updateItemReserve(id: number, rawVal: string) {
  const next = { ...props.itemReserves }
  const trimmed = rawVal.trim()
  if (!trimmed) {
    delete next[id]
  } else {
    const n = Math.floor(Number(trimmed))
    if (Number.isFinite(n) && n > 0) {
      next[id] = n
    } else {
      delete next[id]
    }
  }
  emit('update:itemReserves', next)
}
</script>

<template>
  <div class="flex flex-col gap-3">
    <!-- 标题与保存栏 -->
    <div class="flex flex-col sm:flex-row sm:items-center justify-between gap-2">
      <div class="min-w-0">
        <div class="flex flex-wrap items-center gap-2">
          <span class="text-[13px] font-semibold" style="color: var(--text-primary)">
            水灵邀约 · 赠礼道具配置
          </span>
          <span
            class="text-[11px] font-mono-num px-1.5 py-0.5 rounded border"
            style="background: var(--bg-subtle); border-color: var(--border); color: var(--text-secondary)"
          >
            {{ scopeLabel }}
          </span>
          <span v-if="inherited" class="text-[11px]" style="color: var(--text-muted)">
            当前继承全局
          </span>
        </div>
        <p class="mt-0.5 text-[11.5px]" style="color: var(--text-muted)">
          按配置顺序优先消耗非元宝道具；前一项不足或触及保留线时自动顺延下一项，留空则仅查询不赠礼（严守 0 元宝红线）。
        </p>
      </div>
      <button
        type="button"
        class="btn-primary !min-h-[32px] !px-3 !text-[12px] shrink-0 self-start sm:self-auto"
        :disabled="saving"
        @click="emit('save')"
      >
        <Icon name="check" :size="13" />
        <span>{{ saving ? '保存中...' : '保存水灵配置' }}</span>
      </button>
    </div>

    <!-- 已选优先队列（可排序、单道具保留线） -->
    <div class="flex flex-col gap-2">
      <div class="flex flex-wrap items-center justify-between gap-2 text-[12px]">
        <span class="font-medium" style="color: var(--text-secondary)">
          生效赠礼顺序（共 <strong class="font-mono-num">{{ items.length }}</strong> 项）
        </span>
        <div class="flex items-center gap-1.5">
          <input
            v-model="customItemInput"
            type="text"
            class="field-input !min-h-[28px] !py-0.5 !px-2 !w-36 text-[11.5px] font-mono-num"
            placeholder="自定义 item_id"
            @keyup.enter="addCustomItems"
          />
          <button
            type="button"
            class="btn-secondary !min-h-[28px] !px-2 !text-[11.5px]"
            @click="addCustomItems"
          >
            添加
          </button>
          <button
            v-if="items.length > 0"
            type="button"
            class="btn-ghost !text-[11.5px] !px-2"
            @click="clearItems"
          >
            清空
          </button>
        </div>
      </div>

      <div v-if="items.length > 0" class="flex flex-col gap-1.5">
        <div
          v-for="(id, idx) in items"
          :key="`sl-pri-${id}`"
          class="flex flex-wrap items-center justify-between gap-2 px-2.5 py-1.5 rounded-lg border text-[12px]"
          style="background: var(--accent-soft); border-color: var(--accent-border)"
        >
          <div class="flex items-center gap-2 min-w-0">
            <span
              class="font-mono-num text-[11px] font-bold px-1.5 py-0.5 rounded"
              style="background: var(--accent); color: var(--accent-fg)"
            >
              #{{ idx + 1 }}
            </span>
            <span class="font-semibold truncate" style="color: var(--text-primary)">
              {{ itemLabel(id) }}
            </span>
            <span class="font-mono-num text-[11px]" style="color: var(--text-muted)">
              #{{ id }}
            </span>
          </div>

          <div class="flex items-center gap-1.5 shrink-0">
            <label class="inline-flex items-center gap-1 text-[11px]" style="color: var(--text-secondary)">
              <span>单独保留</span>
              <input
                type="number"
                min="0"
                :value="itemReserves[id] ?? ''"
                :placeholder="reserveCount > 0 ? `${reserveCount}` : '默认'"
                class="field-input !min-h-[26px] !py-0 !px-1.5 !w-20 font-mono-num text-[11.5px] text-right"
                style="background: var(--bg-surface)"
                @input="updateItemReserve(id, ($event.target as HTMLInputElement).value)"
              />
            </label>
            <button
              type="button"
              class="btn-ghost !p-1 text-[11px] font-mono-num"
              :disabled="idx === 0"
              title="上移优先级"
              @click="moveItem(idx, -1)"
            >
              ↑
            </button>
            <button
              type="button"
              class="btn-ghost !p-1 text-[11px] font-mono-num"
              :disabled="idx === items.length - 1"
              title="下移优先级"
              @click="moveItem(idx, 1)"
            >
              ↓
            </button>
            <button
              type="button"
              class="btn-ghost !p-1"
              :aria-label="`移除 ${itemLabel(id)}`"
              @click="removeItem(id)"
            >
              <Icon name="x" :size="12" />
            </button>
          </div>
        </div>
      </div>

      <div
        v-else
        class="px-3 py-2 rounded-lg border text-[11.5px]"
        style="background: var(--bg-surface); border-color: var(--border); color: var(--text-muted)"
      >
        当前未勾选任何赠礼道具（仅查询好感度与库存，不消耗任何资源）。点击下方道具卡片即可加入赠礼队列。
      </div>
    </div>

    <!-- 可赠道具多选网格 -->
    <div
      class="grid gap-1.5"
      :class="compact ? 'grid-cols-2 sm:grid-cols-3' : 'grid-cols-2 sm:grid-cols-3 lg:grid-cols-4'"
    >
      <button
        v-for="it in mergedCatalog"
        :key="`sl-cat-${it.item_id}`"
        type="button"
        class="text-left px-2.5 py-2 rounded-lg border transition-colors cursor-pointer flex flex-col gap-0.5"
        :style="
          priorityIndex(it.item_id) >= 0
            ? { background: 'var(--accent-soft)', borderColor: 'var(--accent-border)' }
            : { background: 'var(--bg-surface)', borderColor: 'var(--border)' }
        "
        @click="toggleItem(it.item_id)"
      >
        <div class="flex items-center justify-between gap-1.5">
          <span
            class="text-[12px] font-semibold truncate"
            :style="{ color: priorityIndex(it.item_id) >= 0 ? 'var(--accent)' : 'var(--text-primary)' }"
          >
            {{ it.name }}
          </span>
          <span
            v-if="priorityIndex(it.item_id) >= 0"
            class="font-mono-num text-[10px] font-bold px-1.5 py-0.5 rounded shrink-0"
            style="background: var(--accent); color: var(--accent-fg)"
          >
            #{{ priorityIndex(it.item_id) + 1 }}
          </span>
          <span
            v-else
            class="font-mono-num text-[10px] px-1 py-0.5 rounded shrink-0"
            style="background: var(--bg-subtle); color: var(--text-muted)"
          >
            +{{ it.favorability }}好感
          </span>
        </div>
        <div class="flex items-center justify-between gap-1 text-[10.5px] font-mono-num" style="color: var(--text-muted)">
          <span>耗 {{ formatNumber(it.cost) }} · +{{ it.favorability }}好感</span>
          <span>#{{ it.item_id }}</span>
        </div>
        <div
          v-if="it.liveStock !== null"
          class="text-[10.5px] font-mono-num"
          style="color: var(--text-secondary)"
        >
          持有 {{ formatNumber(it.liveStock) }}
        </div>
      </button>
    </div>

    <!-- 好感上限与通用保留线 -->
    <div class="flex flex-wrap items-end gap-3 pt-1">
      <label class="flex flex-col gap-1 text-[11.5px]" style="color: var(--text-secondary)">
        <span>好感度目标上限</span>
        <input
          :value="maxFavorability"
          type="number"
          min="1"
          max="9999"
          class="field-input !min-h-[34px] !py-1 !px-2 !w-28 font-mono-num text-[12.5px]"
          @input="emit('update:maxFavorability', Math.max(1, Math.floor(Number(($event.target as HTMLInputElement).value) || 800)))"
        />
      </label>
      <label class="flex flex-col gap-1 text-[11.5px]" style="color: var(--text-secondary)">
        <span>通用最低保留数量</span>
        <input
          :value="reserveCount"
          type="number"
          min="0"
          step="10"
          class="field-input !min-h-[34px] !py-1 !px-2 !w-32 font-mono-num text-[12.5px]"
          @input="emit('update:reserveCount', Math.max(0, Math.floor(Number(($event.target as HTMLInputElement).value) || 0)))"
        />
      </label>
      <span class="text-[11px] pb-2" style="color: var(--text-muted)">
        提示：不同道具数量级差异较大（如铜钱上亿、育灵丹几十），建议在上方已选队列中为关键道具填写「单独保留」。
      </span>
    </div>
  </div>
</template>
