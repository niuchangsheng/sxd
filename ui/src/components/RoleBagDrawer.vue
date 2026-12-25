<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import Icon from '@/components/Icon.vue'
import { ApiError } from '@/lib/api'
import { formatCoins, formatDelta, formatNumber, formatPlatform, formatRoleState } from '@/lib/format'
import { getClientForNode, refreshNode, type AggregatedRole } from '@/stores/nodes'
import { pushToast } from '@/stores/toast'
import type {
  BagBatchOpenResult,
  BagItemInfo,
  JewelMakeResult,
  RoleBagSnapshot,
  RoleJewelSnapshot,
} from '@/types/api'

const props = defineProps<{
  role: AggregatedRole | null
}>()

const emit = defineEmits<{
  close: []
}>()

const loading = ref(false)
const refreshingAttrs = ref(false)
const loadError = ref('')
const bag = ref<RoleBagSnapshot | null>(null)
const bagTab = ref<'pack' | 'warehouse' | 'jewel'>('pack')
const jewelSnap = ref<RoleJewelSnapshot | null>(null)
const jewelLoading = ref(false)
const jewelError = ref('')
const jewelBusy = ref(false)
const jewelToLevel = ref(5)
const jewelIncludeScrap = ref(false)
const jewelMaxCoins = ref(50000000) // 默认 5000 万铜钱预算保护
const jewelConfirmCascade = ref(false)
const jewelSingleConfirmLevel = ref<number | null>(null)
const lastJewelResult = ref<JewelMakeResult | null>(null)
const filterMode = ref<'all' | 'gift' | 'sellable'>('all')
const searchText = ref('')
const selectedKey = ref<string | null>(null)
const busyKey = ref<string | null>(null)
const batchOpening = ref(false)
const lastBatchResult = ref<BagBatchOpenResult | null>(null)
const confirmSellKey = ref<string | null>(null)

function itemKey(it: BagItemInfo): string {
  return `${bagTab.value}:${it.grid_id}:${it.player_item_id}:${it.item_id}`
}

const displayName = computed(() => {
  if (!props.role) return ''
  return bag.value?.character_name || props.role.character_name || props.role.role_name
})

const stateMeta = computed(() => formatRoleState(props.role?.state || ''))

const currentRawItems = computed<BagItemInfo[]>(() => {
  if (!bag.value) return []
  return bagTab.value === 'pack' ? bag.value.pack_items || [] : bag.value.warehouse_items || []
})

const giftCount = computed(() =>
  (bag.value?.pack_items || []).filter((it) => it.is_gift_pack).length,
)

const oneKeyGiftCount = computed(() =>
  (bag.value?.pack_items || []).filter((it) => it.one_key_openable).length,
)

const jewelCascadePreview = computed(() => {
  const snap = jewelSnap.value
  if (!snap) return { totalOps: 0, estCoins: 0, steps: [] as { level: number; name: string; count: number }[], hitBudget: false }
  const coinPer = snap.coin_per_make || 200000
  const budget = jewelMaxCoins.value > 0 ? Math.min(snap.coins, jewelMaxCoins.value) : snap.coins
  let remFree = Math.max(0, snap.free_times || 0)
  let spent = 0
  let totalOps = 0
  let hitBudget = false
  let scrap = snap.jewel_scrap || 0
  const counts: number[] = new Array(11).fill(0)
  for (const lv of snap.levels || []) {
    if (lv.level >= 1 && lv.level <= 10) counts[lv.level] = lv.count
  }
  const steps: { level: number; name: string; count: number }[] = []
  const startLv = jewelIncludeScrap.value ? 1 : 2
  const names = ['', '一级魔石', '二级魔石', '三级魔石', '四级魔石', '五级魔石', '六级魔石', '七级魔石', '八级魔石', '九级魔石', '十级魔石']
  for (let lv = startLv; lv <= jewelToLevel.value; lv++) {
    const avail = lv === 1 ? Math.floor(scrap / 10) : Math.floor(counts[lv - 1] / 3)
    if (avail <= 0) continue
    const remCoins = Math.max(0, budget - spent)
    const maxByCoins = remFree + Math.floor(remCoins / coinPer)
    if (maxByCoins <= 0) {
      hitBudget = true
      break
    }
    const doCount = Math.min(avail, maxByCoins)
    if (doCount < avail) hitBudget = true
    const usedFree = Math.min(doCount, remFree)
    remFree -= usedFree
    spent += (doCount - usedFree) * coinPer
    totalOps += doCount
    if (lv === 1) {
      scrap -= doCount * 10
      counts[1] += doCount
    } else {
      counts[lv - 1] -= doCount * 3
      counts[lv] += doCount
    }
    steps.push({ level: lv, name: names[lv], count: doCount })
  }
  return { totalOps, estCoins: spent, steps, hitBudget }
})

const filteredItems = computed<BagItemInfo[]>(() => {
  const q = searchText.value.trim().toLowerCase()
  return currentRawItems.value.filter((it) => {
    if (filterMode.value === 'gift' && !it.is_gift_pack) return false
    if (filterMode.value === 'sellable' && !it.sellable) return false
    if (q) {
      const hitName = it.name.toLowerCase().includes(q)
      const hitId = String(it.item_id).includes(q)
      const hitDesc = (it.description || '').toLowerCase().includes(q)
      if (!hitName && !hitId && !hitDesc) return false
    }
    return true
  })
})

const selectedItem = computed<BagItemInfo | null>(() => {
  if (!selectedKey.value) return null
  return currentRawItems.value.find((it) => itemKey(it) === selectedKey.value) || null
})

const expDisplay = computed(() => {
  const a = props.role?.assets
  if (!a) return '—'
  if (a.max_experience <= 0) {
    return a.level >= 200 ? '已满级' : formatNumber(a.experience)
  }
  const pct = Math.min(100, Math.round((a.experience / a.max_experience) * 100))
  return `${formatCoins(a.experience)} / ${formatCoins(a.max_experience)} (${pct}%)`
})

const townDisplay = computed(() => {
  const a = props.role?.assets
  if (!a) return '—'
  if (a.town_name) return `${a.town_name} (#${a.town_map_id || a.town_id})`
  if (a.town_map_id) return `地图 #${a.town_map_id}`
  if (a.town_id) return `城镇 #${a.town_id}`
  return '—'
})

function qualityAccent(q: number): { border: string; label: string; color: string } {
  switch (q) {
    case 5:
      return { border: '#D97706', label: '传说', color: '#B45309' }
    case 4:
      return { border: '#9333EA', label: '史诗', color: '#7E22CE' }
    case 3:
      return { border: '#2563EB', label: '精良', color: '#1D4ED8' }
    case 2:
      return { border: '#16A34A', label: '优秀', color: '#15803D' }
    default:
      return { border: 'var(--border-strong)', label: '普通', color: 'var(--text-muted)' }
  }
}

function categoryLabel(cat: string): string {
  switch (cat) {
    case 'gift':
      return '礼包'
    case 'equipment':
      return '装备'
    case 'scroll':
      return '制作卷'
    case 'consumable':
      return '消耗品'
    case 'material':
      return '材料'
    default:
      return '道具'
  }
}

async function loadBag(alsoRefreshAttrs = false) {
  if (!props.role) return
  loading.value = true
  loadError.value = ''
  confirmSellKey.value = null
  const client = getClientForNode(props.role.nodeId)
  try {
    if (alsoRefreshAttrs) {
      refreshingAttrs.value = true
      try {
        await client.refreshRoleAttributes(props.role.role_id)
        await refreshNode(props.role.nodeId)
      } catch {
        // 属性刷新失败不阻断背包读取
      } finally {
        refreshingAttrs.value = false
      }
    }
    const snap = await client.getRoleBag(props.role.role_id)
    bag.value = snap
    if (selectedKey.value && !currentRawItems.value.some((it) => itemKey(it) === selectedKey.value)) {
      selectedKey.value = null
    }
  } catch (err) {
    loadError.value = err instanceof Error ? err.message : '读取角色背包失败'
  } finally {
    loading.value = false
  }
}

function handleSelect(it: BagItemInfo) {
  const k = itemKey(it)
  selectedKey.value = k
  if (confirmSellKey.value && confirmSellKey.value !== k) {
    confirmSellKey.value = null
  }
}

async function handleDoubleClick(it: BagItemInfo) {
  handleSelect(it)
  if (bagTab.value !== 'pack') return
  if (!it.is_gift_pack) {
    // 非礼包类暂不触发操作，仅选中查看详情
    return
  }
  await handleUseGift(it)
}

async function handleUseGift(it: BagItemInfo) {
  if (!props.role || busyKey.value) return
  if (!it.is_gift_pack) {
    pushToast(`「${it.name}」非礼包类道具，暂不支持双击打开`, 'info')
    return
  }
  const key = itemKey(it)
  busyKey.value = key
  confirmSellKey.value = null
  try {
    const client = getClientForNode(props.role.nodeId)
    const res = await client.useRoleGiftItem(props.role.role_id, {
      grid_id: it.grid_id,
      item_id: it.item_id,
      player_item_id: it.player_item_id,
    })
    if (res.bag) {
      bag.value = res.bag
    }
    pushToast(res.message || (res.ok ? `已打开「${it.name}」` : `打开「${it.name}」失败`), res.ok ? 'ok' : 'danger')
    void refreshNode(props.role.nodeId)
  } catch (err) {
    if (err instanceof ApiError && err.status === 409 && err.payload && typeof err.payload === 'object' && 'bag' in err.payload) {
      bag.value = (err.payload as { bag: RoleBagSnapshot }).bag
    }
    pushToast(err instanceof Error ? err.message : '打开礼包失败', 'danger')
  } finally {
    busyKey.value = null
  }
}

async function handleBatchOpenGifts() {
  if (!props.role || batchOpening.value || busyKey.value || oneKeyGiftCount.value === 0) return
  batchOpening.value = true
  confirmSellKey.value = null
  try {
    const client = getClientForNode(props.role.nodeId)
    const res = await client.batchOpenRoleGifts(props.role.role_id)
    if (res.bag) {
      bag.value = res.bag
    }
    if (res.ok && res.opened_count > 0) {
      lastBatchResult.value = res
      selectedKey.value = null
    }
    pushToast(res.message || (res.ok ? '一键打开礼包完成' : '一键打开礼包失败'), res.ok ? 'ok' : 'danger')
    void refreshNode(props.role.nodeId)
  } catch (err) {
    if (err instanceof ApiError && err.payload && typeof err.payload === 'object' && 'bag' in err.payload) {
      bag.value = (err.payload as { bag: RoleBagSnapshot }).bag
    }
    pushToast(err instanceof Error ? err.message : '一键打开礼包失败', 'danger')
  } finally {
    batchOpening.value = false
  }
}

async function loadJewel() {
  if (!props.role) return
  jewelLoading.value = true
  jewelError.value = ''
  jewelConfirmCascade.value = false
  jewelSingleConfirmLevel.value = null
  try {
    const client = getClientForNode(props.role.nodeId)
    jewelSnap.value = await client.getRoleJewel(props.role.role_id)
  } catch (err) {
    jewelError.value = err instanceof Error ? err.message : '读取魔石背包失败'
  } finally {
    jewelLoading.value = false
  }
}

async function handleJewelCascadeMake() {
  if (!props.role || jewelBusy.value || jewelCascadePreview.value.totalOps <= 0) return
  jewelBusy.value = true
  jewelConfirmCascade.value = false
  try {
    const client = getClientForNode(props.role.nodeId)
    const res = await client.makeRoleJewel(props.role.role_id, {
      mode: 'cascade',
      to_level: jewelToLevel.value,
      include_scrap: jewelIncludeScrap.value,
      max_coins: jewelMaxCoins.value,
    })
    if (res.snapshot) {
      jewelSnap.value = res.snapshot
    }
    lastJewelResult.value = res
    pushToast(res.message || '魔石合成完成', res.ok ? 'ok' : 'danger')
    void refreshNode(props.role.nodeId)
  } catch (err) {
    pushToast(err instanceof Error ? err.message : '魔石合成失败', 'danger')
  } finally {
    jewelBusy.value = false
  }
}

async function handleJewelSingleMake(level: number, count: number) {
  if (!props.role || jewelBusy.value || count <= 0) return
  jewelBusy.value = true
  jewelSingleConfirmLevel.value = null
  try {
    const client = getClientForNode(props.role.nodeId)
    const res = await client.makeRoleJewel(props.role.role_id, {
      mode: 'single',
      target_level: level,
      count,
      max_coins: jewelMaxCoins.value,
    })
    if (res.snapshot) {
      jewelSnap.value = res.snapshot
    }
    lastJewelResult.value = res
    pushToast(res.message || '魔石合成完成', res.ok ? 'ok' : 'danger')
    void refreshNode(props.role.nodeId)
  } catch (err) {
    pushToast(err instanceof Error ? err.message : '魔石合成失败', 'danger')
  } finally {
    jewelBusy.value = false
  }
}

async function handleSellItem(it: BagItemInfo) {
  if (!props.role || busyKey.value) return
  const key = itemKey(it)
  busyKey.value = key
  confirmSellKey.value = null
  try {
    const client = getClientForNode(props.role.nodeId)
    const res = await client.sellRoleBagItem(props.role.role_id, {
      grid_id: it.grid_id,
      item_id: it.item_id,
      player_item_id: it.player_item_id,
    })
    if (res.bag) {
      bag.value = res.bag
    }
    if (res.ok) {
      selectedKey.value = null
    }
    pushToast(res.message || (res.ok ? `已售出「${it.name}」` : `售卖「${it.name}」失败`), res.ok ? 'ok' : 'danger')
    void refreshNode(props.role.nodeId)
  } catch (err) {
    if (err instanceof ApiError && err.status === 409 && err.payload && typeof err.payload === 'object' && 'bag' in err.payload) {
      bag.value = (err.payload as { bag: RoleBagSnapshot }).bag
    }
    pushToast(err instanceof Error ? err.message : '售卖道具失败', 'danger')
  } finally {
    busyKey.value = null
  }
}

function handleKeydown(ev: KeyboardEvent) {
  if (ev.key === 'Escape' && props.role) {
    emit('close')
  }
}

watch(
  () => (props.role ? `${props.role.nodeId}:${props.role.role_id}` : ''),
  (val) => {
    bag.value = null
    loadError.value = ''
    selectedKey.value = null
    lastBatchResult.value = null
    jewelSnap.value = null
    jewelError.value = ''
    lastJewelResult.value = null
    jewelConfirmCascade.value = false
    jewelSingleConfirmLevel.value = null
    confirmSellKey.value = null
    bagTab.value = 'pack'
    filterMode.value = 'all'
    searchText.value = ''
    if (val) {
      void loadBag(false)
    }
  },
  { immediate: true },
)

onMounted(() => window.addEventListener('keydown', handleKeydown))
onBeforeUnmount(() => window.removeEventListener('keydown', handleKeydown))
</script>

<template>
  <Teleport to="body">
    <div
      v-if="role"
      class="fixed inset-0 z-50 flex justify-end"
      style="background: rgba(15, 23, 42, 0.48)"
      @click.self="emit('close')"
    >
      <div
        class="w-full max-w-[820px] h-full flex flex-col border-l shadow-2xl overflow-hidden"
        style="background: var(--bg-canvas); border-color: var(--border-strong)"
      >
        <!-- 顶栏：角色名、身份与操作 -->
        <header
          class="px-5 py-3.5 border-b flex flex-wrap items-center justify-between gap-3 shrink-0"
          style="background: var(--bg-surface); border-color: var(--border)"
        >
          <div class="min-w-0">
            <div class="flex flex-wrap items-center gap-2">
              <h2 class="text-[17px] font-semibold tracking-tight truncate" style="color: var(--text-primary)">
                {{ displayName }}
              </h2>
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
              <span
                class="text-[11px] font-medium px-2 py-0.5 rounded-full border"
                :style="
                  stateMeta.tone === 'ok'
                    ? { background: 'var(--ok-soft)', borderColor: 'var(--ok-border)', color: 'var(--ok)' }
                    : { background: 'var(--warn-soft)', borderColor: 'var(--warn-border)', color: 'var(--warn)' }
                "
              >
                {{ stateMeta.label }}
              </span>
            </div>
            <div class="mt-1 flex flex-wrap items-center gap-x-2.5 gap-y-0.5 text-[12px]" style="color: var(--text-muted)">
              <span class="font-mono-num">{{ role.role_id }}</span>
              <span v-if="role.assets?.player_id" class="font-mono-num">UID {{ role.assets.player_id }}</span>
              <span>{{ formatPlatform(role.platform) }}</span>
              <span>节点 {{ role.nodeLabel }}</span>
            </div>
          </div>

          <div class="flex items-center gap-2 shrink-0">
            <button
              type="button"
              class="btn-secondary !min-h-[34px] !text-[12px]"
              :disabled="loading || refreshingAttrs"
              @click="void loadBag(true)"
            >
              <Icon name="refresh" :size="13" :class="{ 'animate-spin': loading || refreshingAttrs }" />
              <span>刷新属性与背包</span>
            </button>
            <button
              type="button"
              class="btn-ghost !min-h-[34px] !px-2"
              title="关闭 (Esc)"
              @click="emit('close')"
            >
              <Icon name="x" :size="18" />
            </button>
          </div>
        </header>

        <!-- 主体滚动区域 -->
        <div class="flex-1 overflow-y-auto p-4 sm:p-5 flex flex-col gap-4">
          <!-- 1. 角色属性面板 -->
          <section class="surface-panel p-3.5 flex flex-col gap-3">
            <div class="flex items-center justify-between gap-2">
              <h3 class="text-[13px] font-semibold" style="color: var(--text-primary)">角色属性总览</h3>
              <span v-if="bag?.synced_at" class="font-mono-num text-[11px]" style="color: var(--text-muted)">
                背包同步 {{ bag.synced_at.replace('T', ' ').slice(11, 19) }}
              </span>
            </div>

            <div
              v-if="role.assets"
              class="grid grid-cols-2 sm:grid-cols-4 gap-2.5 text-[12px]"
            >
              <div class="p-2.5 rounded-lg border" style="background: var(--bg-elevated); border-color: var(--border)">
                <div class="text-[11px]" style="color: var(--text-muted)">角色名</div>
                <div class="mt-0.5 font-semibold truncate" style="color: var(--text-primary)">
                  {{ displayName }}
                </div>
              </div>

              <div class="p-2.5 rounded-lg border" style="background: var(--bg-elevated); border-color: var(--border)">
                <div class="text-[11px]" style="color: var(--text-muted)">元宝（0 消耗红线）</div>
                <div class="mt-0.5 font-mono-num font-semibold flex items-center gap-1.5" style="color: var(--text-primary)">
                  <span>{{ formatNumber(role.assets.ingots) }}</span>
                  <span
                    class="text-[10px] px-1 py-0.2 rounded"
                    :style="
                      role.assets.ingot_delta_today < 0
                        ? { background: 'var(--danger-soft)', color: 'var(--danger)' }
                        : { background: 'var(--bg-subtle)', color: 'var(--text-muted)' }
                    "
                  >
                    {{ formatDelta(role.assets.ingot_delta_today) }}
                  </span>
                </div>
              </div>

              <div class="p-2.5 rounded-lg border" style="background: var(--bg-elevated); border-color: var(--border)">
                <div class="text-[11px]" style="color: var(--text-muted)">铜钱</div>
                <div
                  class="mt-0.5 font-mono-num font-semibold truncate"
                  style="color: var(--text-primary)"
                  :title="formatNumber(role.assets.coins)"
                >
                  {{ formatCoins(role.assets.coins) }}
                </div>
              </div>

              <div class="p-2.5 rounded-lg border" style="background: var(--bg-elevated); border-color: var(--border)">
                <div class="text-[11px]" style="color: var(--text-muted)">体力（基础 / 额外）</div>
                <div class="mt-0.5 font-mono-num font-semibold" style="color: var(--text-primary)">
                  {{ role.assets.stamina }}/{{ role.assets.max_stamina || 300 }}
                  <span v-if="role.assets.extra_stamina" class="text-[11px] font-normal" style="color: var(--accent)">
                    +{{ role.assets.extra_stamina }}
                  </span>
                </div>
              </div>

              <div class="p-2.5 rounded-lg border" style="background: var(--bg-elevated); border-color: var(--border)">
                <div class="text-[11px]" style="color: var(--text-muted)">生命值</div>
                <div class="mt-0.5 font-mono-num font-medium truncate" style="color: var(--text-primary)">
                  {{
                    role.assets.detail_health
                      ? formatCoins(role.assets.detail_health)
                      : role.assets.max_health
                        ? formatCoins(role.assets.max_health)
                        : '—'
                  }}
                </div>
              </div>

              <div class="p-2.5 rounded-lg border" style="background: var(--bg-elevated); border-color: var(--border)">
                <div class="text-[11px]" style="color: var(--text-muted)">当前经验</div>
                <div class="mt-0.5 font-mono-num font-medium truncate" style="color: var(--text-primary)" :title="expDisplay">
                  {{ expDisplay }}
                </div>
              </div>

              <div class="p-2.5 rounded-lg border" style="background: var(--bg-elevated); border-color: var(--border)">
                <div class="text-[11px]" style="color: var(--text-muted)">所在城镇</div>
                <div class="mt-0.5 font-medium truncate" style="color: var(--text-primary)">
                  {{ townDisplay }}
                </div>
              </div>

              <div class="p-2.5 rounded-lg border" style="background: var(--bg-elevated); border-color: var(--border)">
                <div class="text-[11px]" style="color: var(--text-muted)">背包占用</div>
                <div class="mt-0.5 font-mono-num font-medium" style="color: var(--text-primary)">
                  {{
                    bag
                      ? `${bag.pack_used}/${bag.pack_capacity} (余 ${bag.pack_free})`
                      : role.assets.bag_total
                        ? `${role.assets.bag_used ?? Math.max(0, role.assets.bag_total - (role.assets.bag_capacity ?? 0))}/${role.assets.bag_total} (余 ${role.assets.bag_capacity ?? 0})`
                        : role.assets.bag_capacity !== undefined
                          ? `余 ${role.assets.bag_capacity} 格`
                          : '加载中...'
                  }}
                </div>
              </div>
            </div>
            <div v-else class="text-[12px]" style="color: var(--text-muted)">
              角色尚未同步资产，请等待上线或点击右上角「刷新属性与背包」。
            </div>
          </section>

          <!-- 2. 背包物品与交互区 -->
          <section class="surface-panel p-3.5 flex flex-col gap-3">
            <div class="flex flex-wrap items-center justify-between gap-2.5">
              <div class="inline-flex p-0.5 rounded-lg border" style="background: var(--bg-subtle); border-color: var(--border)">
                <button
                  type="button"
                  class="px-3 py-1.5 rounded-md text-[12px] font-medium cursor-pointer"
                  :style="
                    bagTab === 'pack'
                      ? { background: 'var(--bg-surface)', color: 'var(--text-primary)' }
                      : { color: 'var(--text-secondary)' }
                  "
                  @click="bagTab = 'pack'; selectedKey = null; confirmSellKey = null"
                >
                  主背包 ({{ bag ? `${bag.pack_used}/${bag.pack_capacity}` : '…' }})
                </button>
                <button
                  type="button"
                  class="px-3 py-1.5 rounded-md text-[12px] font-medium cursor-pointer"
                  :style="
                    bagTab === 'warehouse'
                      ? { background: 'var(--bg-surface)', color: 'var(--text-primary)' }
                      : { color: 'var(--text-secondary)' }
                  "
                  @click="bagTab = 'warehouse'; selectedKey = null; confirmSellKey = null"
                >
                  随身仓库 ({{ bag ? bag.warehouse_items.length : '…' }})
                </button>
                <button
                  type="button"
                  class="px-3 py-1.5 rounded-md text-[12px] font-medium cursor-pointer"
                  :style="
                    bagTab === 'jewel'
                      ? { background: 'var(--bg-surface)', color: 'var(--text-primary)' }
                      : { color: 'var(--text-secondary)' }
                  "
                  @click="bagTab = 'jewel'; selectedKey = null; confirmSellKey = null; if (!jewelSnap) void loadJewel()"
                >
                  魔石合成
                </button>
              </div>

              <div v-if="bagTab !== 'jewel'" class="flex flex-wrap items-center gap-1.5">
                <button
                  v-if="bagTab === 'pack'"
                  type="button"
                  class="px-2.5 py-1 rounded-md border text-[12px] font-medium inline-flex items-center gap-1.5 transition-opacity"
                  :class="oneKeyGiftCount > 0 && !batchOpening ? 'cursor-pointer' : 'opacity-50 cursor-not-allowed'"
                  :disabled="oneKeyGiftCount === 0 || batchOpening || !!busyKey || loading"
                  :style="
                    oneKeyGiftCount > 0
                      ? { background: 'var(--accent)', borderColor: 'var(--accent)', color: '#fff' }
                      : { background: 'var(--bg-subtle)', borderColor: 'var(--border)', color: 'var(--text-muted)' }
                  "
                  title="对应游戏内「一键打开礼包」，自动开启活动礼包、随机礼包及官方白名单礼包（不含自选礼包）"
                  @click="void handleBatchOpenGifts()"
                >
                  <Icon name="gift" :size="13" />
                  <span>{{ batchOpening ? '正在开启...' : `一键打开礼包 (${oneKeyGiftCount})` }}</span>
                </button>
                <button
                  v-for="f in [
                    { id: 'all', label: '全部' },
                    { id: 'gift', label: `可开礼包 (${giftCount})` },
                    { id: 'sellable', label: '可售卖' },
                  ]"
                  :key="f.id"
                  type="button"
                  class="px-2.5 py-1 rounded-md border text-[12px] cursor-pointer"
                  :style="
                    filterMode === f.id
                      ? { background: 'var(--accent-soft)', borderColor: 'var(--accent-border)', color: 'var(--accent)' }
                      : { background: 'var(--bg-surface)', borderColor: 'var(--border)', color: 'var(--text-secondary)' }
                  "
                  @click="filterMode = f.id as 'all' | 'gift' | 'sellable'"
                >
                  {{ f.label }}
                </button>
              </div>
            </div>

            <!-- 魔石手动合成面板（Mod 207，耗铜钱、0元宝，手动确认触发） -->
            <template v-if="bagTab === 'jewel'">
              <div class="flex flex-wrap items-center justify-between gap-2 p-3 rounded-lg border" style="background: var(--bg-subtle); border-color: var(--border)">
                <div class="flex flex-wrap items-center gap-4 text-[12px]">
                  <span>
                    持有铜钱：<strong class="num" style="color: var(--text-primary)">{{ jewelSnap ? formatCoins(jewelSnap.coins) : '…' }}</strong>
                  </span>
                  <span>
                    魔石碎片：<strong class="num" style="color: var(--text-primary)">{{ jewelSnap ? formatNumber(jewelSnap.jewel_scrap) : '…' }}</strong>
                  </span>
                  <span v-if="jewelSnap && jewelSnap.free_times > 0" class="px-1.5 py-0.5 rounded text-[11px]" style="background: var(--ok-soft); color: var(--ok)">
                    福神免费次数：{{ jewelSnap.free_times }}
                  </span>
                  <span class="text-[11px]" style="color: var(--text-muted)">单次合成 20 万铜钱 · 绝不消耗元宝</span>
                </div>
                <button type="button" class="btn-secondary !min-h-[30px] !text-[11px]" :disabled="jewelLoading || jewelBusy" @click="void loadJewel()">
                  {{ jewelLoading ? '加载中...' : '刷新魔石' }}
                </button>
              </div>

              <div v-if="jewelError" class="p-3 rounded-lg border text-[12px]" style="background: var(--danger-soft); border-color: var(--danger-border); color: var(--danger)">
                {{ jewelError }}
              </div>

              <div v-else-if="jewelLoading && !jewelSnap" class="py-10 text-center text-[13px]" style="color: var(--text-muted)">
                正在查询魔石背包与碎片库存...
              </div>

              <template v-else-if="jewelSnap">
                <div
                  v-if="lastJewelResult"
                  class="p-2.5 rounded-lg border text-[12px] flex items-center justify-between gap-2"
                  :style="lastJewelResult.ok
                    ? { background: 'var(--ok-soft)', borderColor: 'var(--ok-border)', color: 'var(--text-primary)' }
                    : { background: 'var(--danger-soft)', borderColor: 'var(--danger-border)', color: 'var(--danger)' }"
                >
                  <span>{{ lastJewelResult.message }}</span>
                  <button type="button" class="text-[11px] cursor-pointer hover:underline" style="color: var(--text-muted)" @click="lastJewelResult = null">
                    收起
                  </button>
                </div>

                <!-- 级联合成控制卡片 -->
                <div class="p-3.5 rounded-lg border flex flex-col gap-3" style="background: var(--bg-surface); border-color: var(--border)">
                  <div class="flex flex-wrap items-center justify-between gap-2">
                    <span class="text-[13px] font-semibold" style="color: var(--text-primary)">手动逐级合成（铜钱预算保护）</span>
                    <label class="inline-flex items-center gap-1.5 text-[12px] cursor-pointer" style="color: var(--text-secondary)">
                      <input v-model="jewelIncludeScrap" type="checkbox" class="cursor-pointer" @change="jewelConfirmCascade = false" />
                      含碎片→一级魔石（10碎片=1个）
                    </label>
                  </div>

                  <div class="flex flex-wrap items-center gap-3 text-[12px]">
                    <div class="flex items-center gap-1.5">
                      <span style="color: var(--text-muted)">合成至：</span>
                      <select
                        v-model.number="jewelToLevel"
                        class="field-input !w-auto !min-h-[30px] !py-1 !text-[12px]"
                        @change="jewelConfirmCascade = false"
                      >
                        <option v-for="lv in [2,3,4,5,6,7,8,9,10]" :key="lv" :value="lv">{{ lv }} 级魔石</option>
                      </select>
                    </div>
                    <div class="flex flex-wrap items-center gap-1">
                      <span style="color: var(--text-muted)">铜钱上限：</span>
                      <button
                        v-for="opt in [
                          { v: 10000000, l: '1000万' },
                          { v: 50000000, l: '5000万' },
                          { v: 100000000, l: '1亿' },
                          { v: 200000000, l: '2亿' },
                          { v: 0, l: '不限' },
                        ]"
                        :key="opt.v"
                        type="button"
                        class="px-2 py-0.5 rounded border text-[11px] cursor-pointer"
                        :style="jewelMaxCoins === opt.v
                          ? { background: 'var(--accent-soft)', borderColor: 'var(--accent-border)', color: 'var(--accent)' }
                          : { background: 'var(--bg-subtle)', borderColor: 'var(--border)', color: 'var(--text-secondary)' }"
                        @click="jewelMaxCoins = opt.v; jewelConfirmCascade = false"
                      >
                        {{ opt.l }}
                      </button>
                    </div>
                  </div>

                  <div class="p-2.5 rounded-md text-[12px] flex flex-wrap items-center justify-between gap-2" style="background: var(--bg-subtle)">
                    <div class="flex flex-col gap-0.5">
                      <template v-if="jewelCascadePreview.totalOps > 0">
                        <span style="color: var(--text-primary)">
                          预计执行 <strong>{{ jewelCascadePreview.totalOps }}</strong> 次合成，消耗约
                          <strong style="color: var(--warn)">{{ formatCoins(jewelCascadePreview.estCoins) }}</strong> 铜钱
                          <span v-if="jewelCascadePreview.hitBudget" style="color: var(--text-muted)">（受铜钱上限截断）</span>
                        </span>
                        <span class="text-[11px]" style="color: var(--text-muted)">
                          明细：{{ jewelCascadePreview.steps.map((s) => `${s.name}×${s.count}`).join(' → ') }}
                        </span>
                      </template>
                      <span v-else style="color: var(--text-muted)">
                        当前条件下无可合成魔石（材料不足或铜钱预算不足）
                      </span>
                    </div>

                    <div class="flex items-center gap-1.5">
                      <template v-if="!jewelConfirmCascade">
                        <button
                          type="button"
                          class="px-3 py-1.5 rounded-md text-[12px] font-medium border"
                          :class="jewelCascadePreview.totalOps > 0 && !jewelBusy ? 'cursor-pointer' : 'opacity-50 cursor-not-allowed'"
                          :disabled="jewelCascadePreview.totalOps <= 0 || jewelBusy"
                          style="background: var(--accent); border-color: var(--accent); color: #fff"
                          @click="jewelConfirmCascade = true"
                        >
                          {{ jewelBusy ? '合成中...' : '手动执行级联合成' }}
                        </button>
                      </template>
                      <template v-else>
                        <button
                          type="button"
                          class="px-3 py-1.5 rounded-md text-[12px] font-medium border cursor-pointer"
                          style="background: var(--warn); border-color: var(--warn); color: #fff"
                          :disabled="jewelBusy"
                          @click="void handleJewelCascadeMake()"
                        >
                          确认花费 {{ formatCoins(jewelCascadePreview.estCoins) }} 合成
                        </button>
                        <button
                          type="button"
                          class="btn-secondary !min-h-[30px] !text-[12px]"
                          @click="jewelConfirmCascade = false"
                        >
                          取消
                        </button>
                      </template>
                    </div>
                  </div>
                </div>

                <!-- 1~10 级魔石库存与单级合成列表 -->
                <div class="grid grid-cols-1 sm:grid-cols-2 gap-2">
                  <div
                    v-for="lv in jewelSnap.levels"
                    :key="lv.level"
                    class="p-2.5 rounded-lg border flex items-center justify-between gap-2 text-[12px]"
                    style="background: var(--bg-surface); border-color: var(--border)"
                  >
                    <div class="flex flex-col gap-0.5 min-w-0">
                      <div class="flex items-center gap-2">
                        <span class="font-semibold" style="color: var(--text-primary)">{{ lv.name }}</span>
                        <span class="num px-1.5 py-0.5 rounded text-[11px]" style="background: var(--bg-subtle); color: var(--text-secondary)">
                          库存 {{ lv.count }}
                        </span>
                      </div>
                      <span class="text-[11px]" style="color: var(--text-muted)">
                        {{ lv.level === 1 ? '10 碎片 → 1 个' : `3 个 ${lv.level - 1} 级 → 1 个` }} · 当前最多可合 {{ lv.max_single_make }} 个
                      </span>
                    </div>
                    <div class="flex items-center gap-1 shrink-0">
                      <template v-if="jewelSingleConfirmLevel === lv.level">
                        <button
                          type="button"
                          class="px-2 py-1 rounded text-[11px] font-medium cursor-pointer"
                          style="background: var(--warn); color: #fff"
                          :disabled="jewelBusy"
                          @click="void handleJewelSingleMake(lv.level, lv.max_single_make)"
                        >
                          确认合{{ lv.max_single_make }}个
                        </button>
                        <button
                          type="button"
                          class="px-1.5 py-1 rounded text-[11px] cursor-pointer"
                          style="color: var(--text-muted)"
                          @click="jewelSingleConfirmLevel = null"
                        >
                          取消
                        </button>
                      </template>
                      <button
                        v-else
                        type="button"
                        class="btn-secondary !min-h-[28px] !px-2.5 !text-[11px]"
                        :disabled="lv.max_single_make <= 0 || jewelBusy"
                        @click="jewelSingleConfirmLevel = lv.level"
                      >
                        合满本级
                      </button>
                    </div>
                  </div>
                </div>
              </template>
            </template>

            <template v-else>
            <div class="flex flex-wrap items-center justify-between gap-2">
              <div class="relative flex-1 min-w-[180px]">
                <Icon
                  name="search"
                  :size="14"
                  class="absolute left-3 top-1/2 -translate-y-1/2 pointer-events-none"
                  style="color: var(--text-muted)"
                />
                <input
                  v-model="searchText"
                  type="text"
                  class="field-input !pl-8 !min-h-[34px] !text-[12px]"
                  placeholder="搜索物品名称 / 道具 ID / 描述..."
                />
              </div>
              <span class="text-[11px]" style="color: var(--text-muted)">
                双击「礼包」直接打开 · 单击查看详情或售卖
              </span>
            </div>

            <!-- 一键开礼包结果摘要 -->
            <div
              v-if="lastBatchResult && lastBatchResult.ok && lastBatchResult.opened_count > 0"
              class="p-2.5 rounded-lg border text-[12px] flex flex-col gap-1.5"
              style="background: var(--ok-soft); border-color: var(--ok-border); color: var(--text-primary)"
            >
              <div class="flex items-center justify-between gap-2">
                <span class="font-medium" style="color: var(--ok)">
                  已一键打开 {{ lastBatchResult.opened_count }} 个礼包
                </span>
                <button
                  type="button"
                  class="text-[11px] cursor-pointer hover:underline"
                  style="color: var(--text-muted)"
                  @click="lastBatchResult = null"
                >
                  收起
                </button>
              </div>
              <div v-if="lastBatchResult.rewards && lastBatchResult.rewards.length > 0" class="flex flex-wrap gap-1.5">
                <span
                  v-for="rw in lastBatchResult.rewards"
                  :key="rw.item_id"
                  class="px-2 py-0.5 rounded text-[11px] border"
                  style="background: var(--bg-surface); border-color: var(--border); color: var(--text-secondary)"
                >
                  {{ rw.name }} ×{{ rw.quantity }}
                </span>
              </div>
            </div>

            <!-- 错误提示 -->
            <div
              v-if="loadError"
              class="p-3 rounded-lg border text-[12px] flex items-center justify-between gap-2"
              style="background: var(--danger-soft); border-color: var(--danger-border); color: var(--danger)"
            >
              <span>{{ loadError }}</span>
              <button type="button" class="btn-secondary !min-h-[30px] !text-[11px]" @click="void loadBag(false)">
                重试
              </button>
            </div>

            <!-- 加载态 -->
            <div
              v-else-if="loading && !bag"
              class="py-10 text-center text-[13px]"
              style="color: var(--text-muted)"
            >
              正在向游戏网关拉取实时背包数据...
            </div>

            <!-- 物品网格 -->
            <div
              v-else-if="filteredItems.length > 0"
              class="grid grid-cols-2 sm:grid-cols-3 md:grid-cols-4 gap-2"
            >
              <button
                v-for="item in filteredItems"
                :key="itemKey(item)"
                type="button"
                class="text-left p-2.5 rounded-lg border transition-all cursor-pointer flex flex-col justify-between gap-1.5 min-h-[78px] relative overflow-hidden"
                :style="{
                  background: selectedKey === itemKey(item) ? 'var(--accent-soft)' : 'var(--bg-elevated)',
                  borderColor: selectedKey === itemKey(item) ? 'var(--accent)' : 'var(--border)',
                  borderLeftWidth: '3px',
                  borderLeftColor: qualityAccent(item.quality).border,
                  opacity: busyKey === itemKey(item) ? 0.6 : 1,
                }"
                :title="item.is_gift_pack && bagTab === 'pack' ? `${item.name}（双击直接打开礼包）` : item.name"
                @click="handleSelect(item)"
                @dblclick.prevent="void handleDoubleClick(item)"
              >
                <div class="flex items-start justify-between gap-1.5">
                  <span
                    class="text-[12.5px] font-medium leading-snug line-clamp-2"
                    style="color: var(--text-primary)"
                  >
                    {{ item.name }}
                  </span>
                  <span
                    class="font-mono-num text-[11px] font-semibold px-1.5 py-0.2 rounded shrink-0"
                    style="background: var(--bg-subtle); color: var(--text-primary)"
                  >
                    ×{{ item.quantity }}
                  </span>
                </div>

                <div class="flex items-center justify-between gap-1 text-[10.5px]">
                  <span class="font-mono-num" style="color: var(--text-muted)">
                    #{{ item.grid_id }}
                  </span>
                  <div class="flex items-center gap-1">
                    <span
                      v-if="item.is_gift_pack"
                      class="inline-flex items-center gap-0.5 px-1.5 py-0.2 rounded font-medium"
                      style="background: var(--ok-soft); color: var(--ok)"
                    >
                      <Icon name="gift" :size="10" />
                      <span>礼包</span>
                    </span>
                    <span
                      v-else-if="item.price > 0"
                      class="font-mono-num"
                      style="color: var(--text-muted)"
                    >
                      {{ formatCoins(item.price) }}
                    </span>
                  </div>
                </div>
              </button>
            </div>

            <div
              v-else
              class="py-8 text-center text-[12px] rounded-lg border"
              style="background: var(--bg-elevated); border-color: var(--border); color: var(--text-muted)"
            >
              当前筛选条件下没有背包物品。
            </div>
            </template>
          </section>
        </div>

        <!-- 底部固定：选中物品详情与操作栏（打开礼包 / 二次确认售卖） -->
        <footer
          v-if="selectedItem"
          class="px-5 py-3.5 border-t shrink-0 flex flex-col gap-2.5"
          style="background: var(--bg-surface); border-color: var(--border-strong)"
        >
          <div class="flex flex-wrap items-start justify-between gap-3">
            <div class="min-w-0 flex-1">
              <div class="flex flex-wrap items-center gap-2">
                <span class="text-[14px] font-semibold" style="color: var(--text-primary)">
                  {{ selectedItem.name }}
                </span>
                <span
                  class="text-[11px] px-1.5 py-0.5 rounded border"
                  style="background: var(--bg-subtle); border-color: var(--border)"
                  :style="{ color: qualityAccent(selectedItem.quality).color }"
                >
                  {{ qualityAccent(selectedItem.quality).label }} · {{ categoryLabel(selectedItem.category) }}
                </span>
                <span class="font-mono-num text-[11px]" style="color: var(--text-muted)">
                  格位 #{{ selectedItem.grid_id }} · ID {{ selectedItem.item_id }} · 数量 ×{{ selectedItem.quantity }}
                </span>
              </div>
              <p v-if="selectedItem.description" class="mt-1 text-[12px]" style="color: var(--text-secondary)">
                {{ selectedItem.description }}
              </p>
              <div class="mt-1 text-[11.5px] font-mono-num" style="color: var(--text-muted)">
                <span v-if="selectedItem.price > 0">
                  售卖单价 {{ formatNumber(selectedItem.price) }} 铜钱 · 整格预计 {{ formatCoins(selectedItem.price * selectedItem.quantity) }} 铜钱
                </span>
                <span v-else>字典售卖单价 0 铜钱（可能为不可售/特殊物品）</span>
                <span v-if="selectedItem.require_level > 0" class="ml-2">· 需求 Lv.{{ selectedItem.require_level }}</span>
              </div>
            </div>

            <!-- 操作按钮区（仅主背包可打开礼包/售卖） -->
            <div v-if="bagTab === 'pack'" class="flex flex-wrap items-center gap-2 shrink-0">
              <button
                v-if="selectedItem.is_gift_pack"
                type="button"
                class="btn-primary !min-h-[34px] !text-[12px]"
                :disabled="Boolean(busyKey)"
                @click="void handleUseGift(selectedItem)"
              >
                <Icon name="gift" :size="14" />
                <span>{{ busyKey === itemKey(selectedItem) ? '打开中...' : '打开礼包' }}</span>
              </button>

              <template v-if="confirmSellKey !== itemKey(selectedItem)">
                <button
                  type="button"
                  class="btn-secondary !min-h-[34px] !text-[12px]"
                  style="border-color: var(--danger-border); color: var(--danger)"
                  :disabled="Boolean(busyKey)"
                  @click="confirmSellKey = itemKey(selectedItem)"
                >
                  <Icon name="trash" :size="13" />
                  <span>售卖此格</span>
                </button>
              </template>
              <template v-else>
                <div class="flex items-center gap-1.5">
                  <button
                    type="button"
                    class="min-h-[34px] px-3 rounded-lg text-[12px] font-medium text-white cursor-pointer"
                    style="background: var(--danger)"
                    :disabled="Boolean(busyKey)"
                    @click="void handleSellItem(selectedItem)"
                  >
                    {{ busyKey === itemKey(selectedItem) ? '售卖中...' : `确认售卖 ×${selectedItem.quantity}` }}
                  </button>
                  <button
                    type="button"
                    class="btn-secondary !min-h-[34px] !text-[12px]"
                    @click="confirmSellKey = null"
                  >
                    取消
                  </button>
                </div>
              </template>
            </div>
            <div v-else class="text-[11.5px] shrink-0" style="color: var(--text-muted)">
              随身仓库仅支持查看
            </div>
          </div>
        </footer>
      </div>
    </div>
  </Teleport>
</template>
