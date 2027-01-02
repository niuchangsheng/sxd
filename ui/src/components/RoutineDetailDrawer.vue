<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import AnniversarySignInPanel from '@/components/AnniversarySignInPanel.vue'
import Icon from '@/components/Icon.vue'
import ShuilingGiftConfig, { type ShuilingLiveItemInfo } from '@/components/ShuilingGiftConfig.vue'
import ThreeWorldPanel from '@/components/ThreeWorldPanel.vue'
import DevilExpeditionPanel from '@/components/DevilExpeditionPanel.vue'
import Tier1RoutineConfig, { type Tier1RoutineId } from '@/components/Tier1RoutineConfig.vue'
import {
  getCadenceMeta,
  getCategoryMeta,
  resolveRoutineCadence,
  resolveRoutineCategory,
  resolveRoutineWindowHint,
} from '@/lib/routineTaxonomy'
import {
  effectiveRoutineStatus,
  formatDurationMs,
  formatStatusBadgeText,
  getStatusMeta,
  progressItemStyle,
} from '@/lib/routineStatus'
import {
  INLINE_CONFIG_ROUTINE_IDS,
  applyAnniversarySignInConfig,
  applyDungeonQuestConfig,
  applyDungeonSweepConfig,
  applyMasterPracticeConfig,
  applyPhantomGemLotteryConfig,
  applyTombArtifactsConfig,
  applyZhufaExpeditionConfig,
  applyYearVoteConfig,
  applyClearCloudsConfig,
  applyEraSuperSportConfig,
  applyXianYiDaoZhengConfig,
  applyPilgrimageConfig,
  applySixRealmsConfig,
  applySpiritPoolConfig,
  applyThreeWorldConfig,
  applyTreasureHouseConfig,
  applyWeekendPracticeConfig,
  extractAnniversarySignInConfig,
  extractDungeonQuestConfig,
  extractDungeonSweepConfig,
  extractMasterPracticeConfig,
  extractPhantomGemLotteryConfig,
  extractTombArtifactsConfig,
  extractZhufaExpeditionConfig,
  extractYearVoteConfig,
  extractClearCloudsConfig,
  extractEraSuperSportConfig,
  extractXianYiDaoZhengConfig,
  extractPilgrimageConfig,
  extractSixRealmsConfig,
  extractSpiritPoolConfig,
  extractThreeWorldConfig,
  extractTreasureHouseConfig,
  extractWeekendPracticeConfig,
  type AnniversarySignInYamlConfig,
  type MasterPracticeYamlConfig,
  type PhantomGemLotteryYamlConfig,
  type TombArtifactsYamlConfig,
  type ZhufaExpeditionYamlConfig,
  type YearVoteYamlConfig,
  type ClearCloudsYamlConfig,
  type EraSuperSportYamlConfig,
  type XianYiDaoZhengYamlConfig,
  type PilgrimageYamlConfig,
  type SixRealmsYamlConfig,
  type SpiritPoolYamlConfig,
  type ThreeWorldYamlConfig,
  type TreasureHouseYamlConfig,
  type WeekendPracticeYamlConfig,
} from '@/lib/routineYaml'
import {
  ALL_ALLOWED_CURRENCIES,
  CURRENCY_META,
  applyShopConfigToYaml,
  applyShuilingConfigToYaml,
  extractShopConfigFromYaml,
  extractShuilingConfigFromYaml,
  type AllowedCurrency,
} from '@/lib/shopYaml'
import { activeNodeId, getClientForNode } from '@/stores/nodes'
import { pushToast } from '@/stores/toast'
import type { NavTab, RoleInfo, RolePartnerSummary, RoleRoutineStatus, RoutineStatus, RoutineStrategyCatalog } from '@/types/api'

const props = defineProps<{
  routine: RoutineStatus | null
  roles: RoleInfo[]
  selectedRoleId: string
  persistToggle: boolean
}>()

const emit = defineEmits<{
  close: []
  refresh: []
  toggle: [routine: RoutineStatus, roleId: string]
  trigger: [routine: RoutineStatus, roleId: string]
  'update:persistToggle': [val: boolean]
  navigate: [tab: NavTab]
}>()

const focusedRoleId = ref('')
const itemFilter = ref<'all' | 'done' | 'attention' | 'skipped'>('all')

// 专属配置编辑状态（仅在展开支持专属配置的玩法时拉取 /api/v1/config）
const configLoading = ref(false)
const configSaving = ref(false)
const configLoaded = ref(false)
const rawYaml = ref('')
const configError = ref('')

// shop 专属配置字段（金币/铜钱、道源、黄玉牌独立多选组合）
const shopCurrencies = ref<AllowedCurrency[]>(['coin', 'daoyuan'])
const shopItems = ref<number[]>([])
const shopInherited = ref(false)

function toggleShopCurrency(cur: AllowedCurrency) {
  const idx = shopCurrencies.value.indexOf(cur)
  if (idx >= 0) {
    shopCurrencies.value.splice(idx, 1)
  } else {
    shopCurrencies.value.push(cur)
  }
}

// dungeon (主支线推图) 专属配置字段
const qcEnabled = ref(true)
const qcAutoReplenish = ref(false)
const qcMaxReplenish = ref(200)
const qcInherited = ref(false)

// dungeon_sweep (精英扫荡) 专属配置字段
const swEnabled = ref(true)
const swGlobalElite = ref(false)
const swSellItems = ref(true)
const swInherited = ref(false)

// shuiling_invitation (水灵邀约赠礼) 专属配置字段
const slItems = ref<number[]>([])
const slMaxFavorability = ref(800)
const slReserveCount = ref(0)
const slItemReserves = ref<Record<number, number>>({})
const slInherited = ref(false)

// anniversary_sign_in (周年签到) YAML 预配字段
const annivYamlCfg = ref<AnniversarySignInYamlConfig>({
  autoStart: false,
  scrapItemId: 0,
  tier1ItemId: 0,
  tier2ItemId: 0,
  tier3ItemId: 0,
  tier4ItemId: 0,
  inherited: false,
})

// three_world (三界修炼自动修炼 3 优先级) YAML 策略字段
const twYamlCfg = ref<ThreeWorldYamlConfig>({
  autoPriorityMode: 'max_elements',
  preferElement: '',
  manualTowns: [],
  fallbackWhenFull: true,
  inherited: false,
})

// 第一梯队 6 大核心玩法专属 YAML 策略字段
const pglCfg = ref<PhantomGemLotteryYamlConfig>({ mountain: '灵玉', inherited: false })
const taCfg = ref<TombArtifactsYamlConfig>({ drawType: 'xun_qi', inherited: false })
const zfCfg = ref<ZhufaExpeditionYamlConfig>({ mode: 'auto', claimChest: true, inherited: false })
const yvCfg = ref<YearVoteYamlConfig>({ partnerName: '玲珑', inherited: false })
const ccCfg = ref<ClearCloudsYamlConfig>({ bigAwardIds: [], inherited: false })
const esCfg = ref<EraSuperSportYamlConfig>({ strategy: 'balanced', useFreeRefresh: true, inherited: false })
const xyCfg = ref<XianYiDaoZhengYamlConfig>({ mode: 'auto', priority: 'idle', maxGamesPerRun: 6, cooldownMinutes: 5, continueAfterWeekCap: true, inherited: false })
const spCfg = ref<SpiritPoolYamlConfig>({ refineTarget: 'xuantie', inherited: false })
const thCfg = ref<TreasureHouseYamlConfig>({
  selectionMode: 'rarity',
  preferAwards: [],
  tier1ItemId: 50,
  tier2ItemId: 25,
  tier3ItemId: 42,
  maxDrawTimes: 10,
  inherited: false,
})
const mpCfg = ref<MasterPracticeYamlConfig>({
  practiceOrder: [],
  maxStarsPerJob: 30,
  maxChallengesPerDay: 3,
  maxRetriesPerStar: 2,
  autoNormalizeDeploy: true,
  allowSwitchStunt: true,
  allowStepUp: true,
  switchJobOnFailure: true,
  inherited: false,
})
const srCfg = ref<SixRealmsYamlConfig>({
  autoReset: true,
  autoSellBlue: true,
  autoSellPurple: false,
  maxFloorRetries: 3,
  inherited: false,
})
const pilCfg = ref<PilgrimageYamlConfig>({
  autoRob: true,
  maxRobAttempts: 5,
  maxProbeTargets: 8,
  saintAreaMode: 'auto',
  inherited: false,
})

// weekend_practice (周末修炼) 专属配置：指定优先修炼伙伴顺序 + 兜底开关
const wpCfg = ref<WeekendPracticeYamlConfig>({
  partnerNames: [],
  autoFallback: true,
  inherited: false,
})
const wpPartnerInput = ref('')
const wpRosterLoading = ref(false)
const wpRosterError = ref('')
const wpRosterRoleId = ref('')
const wpRoster = ref<RolePartnerSummary[]>([])

async function loadWeekendPracticeRoster(forceRefresh = false) {
  const targetRoleId = focusedRoleId.value || props.roles[0]?.role_id || ''
  if (!targetRoleId) {
    wpRoster.value = []
    wpRosterRoleId.value = ''
    return
  }
  if (!forceRefresh && wpRosterRoleId.value === targetRoleId && wpRoster.value.length > 0) {
    return
  }
  wpRosterLoading.value = true
  wpRosterError.value = ''
  try {
    const detail = await getClientForNode(activeNodeId.value).getRoleDetail(
      targetRoleId,
      undefined,
      forceRefresh,
    )
    const partners = (detail.partners || [])
      .filter((p) => !p.is_main && Boolean(p.name?.trim()))
      .slice()
      .sort((a, b) => a.level - b.level || a.name.localeCompare(b.name, 'zh-Hans-CN'))
    wpRoster.value = partners
    wpRosterRoleId.value = targetRoleId
  } catch (err) {
    wpRosterError.value = err instanceof Error ? err.message : '拉取伙伴列表失败'
  } finally {
    wpRosterLoading.value = false
  }
}

function wpPartnerLevel(name: string): number | null {
  const found = wpRoster.value.find((p) => p.name === name)
  return found ? found.level : null
}

function toggleWpPartner(name: string) {
  const clean = name.trim()
  if (!clean) return
  const idx = wpCfg.value.partnerNames.indexOf(clean)
  if (idx >= 0) {
    wpCfg.value.partnerNames.splice(idx, 1)
    if (wpCfg.value.partnerNames.length === 0) {
      wpCfg.value.autoFallback = true
    }
  } else {
    const wasEmpty = wpCfg.value.partnerNames.length === 0
    wpCfg.value.partnerNames.push(clean)
    // 首次勾选指定伙伴时自动关闭兜底，避免多余空房误升非目标伙伴（可按需手动再勾回）
    if (wasEmpty) {
      wpCfg.value.autoFallback = false
    }
  }
}

function addWpCustomPartner() {
  const clean = wpPartnerInput.value.trim()
  if (!clean) return
  if (!wpCfg.value.partnerNames.includes(clean)) {
    const wasEmpty = wpCfg.value.partnerNames.length === 0
    wpCfg.value.partnerNames.push(clean)
    if (wasEmpty) {
      wpCfg.value.autoFallback = false
    }
  }
  wpPartnerInput.value = ''
}

function moveWpPartner(index: number, delta: number) {
  const target = index + delta
  const list = wpCfg.value.partnerNames
  if (index < 0 || index >= list.length || target < 0 || target >= list.length) return
  const [item] = list.splice(index, 1)
  list.splice(target, 0, item)
}

// 天帝宝库奖池 + 宗师修行职业静态目录缓存（按节点缓存）
const strategyCatalog = ref<RoutineStrategyCatalog | null>(null)
const strategyCatalogNodeId = ref('')
const strategyCatalogLoading = ref(false)

const TIER1_IDS = new Set<Tier1RoutineId>([
  'phantom_gem_lottery',
  'spirit_pool',
  'treasure_house',
  'master_practice',
  'six_realms',
  'pilgrimage',
  'tomb_artifacts',
  'zhufa_expedition',
  'year_vote',
  'clear_clouds',
  'era_super_sport',
  'xian_yi_dao_zheng',
])

const activeTier1Id = computed<Tier1RoutineId | null>(() => {
  const id = props.routine?.id as Tier1RoutineId | undefined
  return id && TIER1_IDS.has(id) ? id : null
})

const hasInlineConfig = computed(() => {
  const id = props.routine?.id
  return Boolean(id && INLINE_CONFIG_ROUTINE_IDS.has(id))
})

function roleDisplayName(roleId: string): string {
  const found = props.roles.find((r) => r.role_id === roleId)
  if (!found) return roleId
  const name = found.character_name || found.role_name
  return found.server_id ? `${name} (${found.server_id})` : name
}

function roleServerId(roleId: string): string {
  const found = props.roles.find((r) => r.role_id === roleId)
  return found?.server_id || ''
}

// 仅在打开或切换至不同玩法时初始化聚焦视角并加载 YAML 配置，避免后台刷新清空手动草稿
watch(
  () => props.routine?.id ?? '',
  (newId, oldId) => {
    if (!newId) {
      configLoaded.value = false
      configError.value = ''
      return
    }
    if (newId === oldId) return
    if (props.selectedRoleId) {
      focusedRoleId.value = props.selectedRoleId
    } else if (props.roles.length === 1) {
      focusedRoleId.value = props.roles[0].role_id
    } else if (
      focusedRoleId.value &&
      !props.roles.some((r) => r.role_id === focusedRoleId.value)
    ) {
      focusedRoleId.value = ''
    }
    itemFilter.value = 'all'
    configLoaded.value = false
    configError.value = ''
    if (hasInlineConfig.value) {
      void loadConfigForDrawer()
    }
  },
  { immediate: true },
)

watch(
  () => props.selectedRoleId,
  (val) => {
    if (!props.routine) return
    if (val) {
      focusedRoleId.value = val
    }
  },
)

watch(
  () => props.roles.map((r) => r.role_id).join(','),
  () => {
    if (!props.routine) return
    if (!focusedRoleId.value && props.roles.length === 1) {
      focusedRoleId.value = props.roles[0].role_id
    } else if (
      focusedRoleId.value &&
      !props.roles.some((r) => r.role_id === focusedRoleId.value)
    ) {
      focusedRoleId.value = props.roles.length === 1 ? props.roles[0].role_id : ''
    }
  },
)

const activeScopeServerId = computed(() =>
  focusedRoleId.value ? roleServerId(focusedRoleId.value) : '',
)

// 当前展示的数据源（若聚焦了具体角色且聚合列表带 roles 明细，则优先读该角色的精确快照）
const activeSnapshot = computed<RoutineStatus | RoleRoutineStatus | null>(() => {
  const r = props.routine
  if (!r) return null
  if (focusedRoleId.value && r.roles && r.roles.length > 0) {
    const match = r.roles.find((rr) => rr.role_id === focusedRoleId.value)
    if (match) return match
  }
  return r
})

const currentStatus = computed(() =>
  activeSnapshot.value ? effectiveRoutineStatus(activeSnapshot.value) : 'queued',
)
const currentStatusMeta = computed(() => getStatusMeta(currentStatus.value))
const currentBadgeText = computed(() =>
  activeSnapshot.value ? formatStatusBadgeText(activeSnapshot.value) : '',
)

const progressItems = computed(() => activeSnapshot.value?.progress?.items ?? [])

// 解析水灵邀约实时进度明细中的各道具持有量与单次消耗，供抽屉内配置卡片直接参考
const shuilingLiveItems = computed<Record<number, ShuilingLiveItemInfo>>(() => {
  if (props.routine?.id !== 'shuiling_invitation') return {}
  const map: Record<number, ShuilingLiveItemInfo> = {}
  for (const it of progressItems.value) {
    if (!it.key?.startsWith('item_')) continue
    const id = Number(it.key.slice(5))
    if (!Number.isInteger(id) || id <= 0) continue
    const m = /持有\s*(\d+)\s*·\s*每次耗\s*(\d+)\s*\(\+(\d+)好感\)/.exec(it.detail || '')
    const nameMatch = /^(?:#\d+\s+)?(.+?)\s*\(#\d+\)$/.exec(it.label || '')
    if (m) {
      map[id] = {
        stock: Number(m[1]),
        cost: Number(m[2]),
        favorability: Number(m[3]),
        name: nameMatch?.[1]?.trim(),
      }
    }
  }
  return map
})

const progressCounts = computed(() => {
  const c = { all: 0, done: 0, attention: 0, skipped: 0 }
  for (const it of progressItems.value) {
    c.all++
    if (it.status === 'done') c.done++
    else if (it.status === 'skipped') c.skipped++
    else c.attention++
  }
  return c
})

const filteredProgressItems = computed(() => {
  if (itemFilter.value === 'all') return progressItems.value
  return progressItems.value.filter((it) => {
    if (itemFilter.value === 'done') return it.status === 'done'
    if (itemFilter.value === 'skipped') return it.status === 'skipped'
    return it.status !== 'done' && it.status !== 'skipped'
  })
})

function syncFieldsFromYaml() {
  const id = props.routine?.id
  const sid = activeScopeServerId.value
  if (id === 'shop') {
    const ov = extractShopConfigFromYaml(rawYaml.value)
    const scope = sid && ov.byServer[sid] ? ov.byServer[sid] : ov.global
    shopCurrencies.value = [...scope.allowedCurrencies]
    shopItems.value = [...scope.items]
    shopInherited.value = Boolean(sid) && scope.inheritedCurrency
  } else if (id === 'dungeon') {
    const qc = extractDungeonQuestConfig(rawYaml.value, sid)
    qcEnabled.value = qc.enabled
    qcAutoReplenish.value = qc.autoReplenishStamina
    qcMaxReplenish.value = qc.maxReplenishStamina
    qcInherited.value = qc.inherited
  } else if (id === 'dungeon_sweep') {
    const sw = extractDungeonSweepConfig(rawYaml.value, sid)
    swEnabled.value = sw.enabled
    swGlobalElite.value = sw.globalElite
    swSellItems.value = sw.sellSweptItems
    swInherited.value = sw.inherited
  } else if (id === 'shuiling_invitation') {
    const slOv = extractShuilingConfigFromYaml(rawYaml.value)
    const scope = sid && slOv.byServer[sid] ? slOv.byServer[sid] : slOv.global
    slItems.value = [...scope.items]
    slMaxFavorability.value = scope.maxFavorability
    slReserveCount.value = scope.reserveCount
    slItemReserves.value = { ...scope.itemReserves }
    slInherited.value = Boolean(sid) && scope.inherited
  } else if (id === 'anniversary_sign_in') {
    annivYamlCfg.value = extractAnniversarySignInConfig(rawYaml.value, sid)
  } else if (id === 'three_world') {
    twYamlCfg.value = extractThreeWorldConfig(rawYaml.value, sid)
  } else if (id === 'phantom_gem_lottery') {
    pglCfg.value = extractPhantomGemLotteryConfig(rawYaml.value, sid)
  } else if (id === 'tomb_artifacts') {
    taCfg.value = extractTombArtifactsConfig(rawYaml.value, sid)
  } else if (id === 'zhufa_expedition') {
    zfCfg.value = extractZhufaExpeditionConfig(rawYaml.value, sid)
  } else if (id === 'year_vote') {
    yvCfg.value = extractYearVoteConfig(rawYaml.value, sid)
  } else if (id === 'clear_clouds') {
    ccCfg.value = extractClearCloudsConfig(rawYaml.value, sid)
  } else if (id === 'era_super_sport') {
    esCfg.value = extractEraSuperSportConfig(rawYaml.value, sid)
  } else if (id === 'xian_yi_dao_zheng') {
    xyCfg.value = extractXianYiDaoZhengConfig(rawYaml.value, sid)
  } else if (id === 'spirit_pool') {
    spCfg.value = extractSpiritPoolConfig(rawYaml.value, sid)
  } else if (id === 'treasure_house') {
    thCfg.value = extractTreasureHouseConfig(rawYaml.value, sid)
  } else if (id === 'master_practice') {
    mpCfg.value = extractMasterPracticeConfig(rawYaml.value, sid)
  } else if (id === 'six_realms') {
    srCfg.value = extractSixRealmsConfig(rawYaml.value, sid)
  } else if (id === 'pilgrimage') {
    pilCfg.value = extractPilgrimageConfig(rawYaml.value, sid)
  } else if (id === 'weekend_practice') {
    wpCfg.value = extractWeekendPracticeConfig(rawYaml.value, sid)
    void loadWeekendPracticeRoster()
  }
}

async function ensureStrategyCatalog() {
  const id = props.routine?.id
  if (id !== 'treasure_house' && id !== 'master_practice') return
  if (strategyCatalog.value && strategyCatalogNodeId.value === activeNodeId.value) return
  strategyCatalogLoading.value = true
  try {
    strategyCatalog.value = await getClientForNode(activeNodeId.value).getRoutineStrategyCatalog()
    strategyCatalogNodeId.value = activeNodeId.value
  } catch {
    // 静态字典拉取失败时保留空目录，表单自动回退至数字输入/默认职业表
  } finally {
    strategyCatalogLoading.value = false
  }
}

watch(activeScopeServerId, (newSid, oldSid) => {
  if (configLoaded.value && newSid !== oldSid) {
    syncFieldsFromYaml()
  }
})

watch(focusedRoleId, (newRoleId, oldRoleId) => {
  if (props.routine?.id === 'weekend_practice' && newRoleId !== oldRoleId) {
    void loadWeekendPracticeRoster()
  }
})

async function loadConfigForDrawer() {
  configLoading.value = true
  configError.value = ''
  try {
    const cfg = await getClientForNode(activeNodeId.value).getConfig()
    rawYaml.value = cfg.raw_yaml || ''
    configLoaded.value = true
    syncFieldsFromYaml()
    void ensureStrategyCatalog()
  } catch (err) {
    configError.value = err instanceof Error ? err.message : '加载节点配置失败'
  } finally {
    configLoading.value = false
  }
}

async function saveInlineConfig() {
  if (!props.routine || !configLoaded.value) return
  configSaving.value = true
  try {
    const sid = activeScopeServerId.value
    let nextYaml = rawYaml.value
    if (props.routine.id === 'shop') {
      nextYaml = applyShopConfigToYaml(rawYaml.value, sid, shopCurrencies.value, shopItems.value)
    } else if (props.routine.id === 'dungeon') {
      nextYaml = applyDungeonQuestConfig(rawYaml.value, sid, {
        enabled: qcEnabled.value,
        autoReplenishStamina: qcAutoReplenish.value,
        maxReplenishStamina: qcMaxReplenish.value,
      })
    } else if (props.routine.id === 'dungeon_sweep') {
      nextYaml = applyDungeonSweepConfig(rawYaml.value, sid, {
        enabled: swEnabled.value,
        globalElite: swGlobalElite.value,
        sellSweptItems: swSellItems.value,
      })
    } else if (props.routine.id === 'shuiling_invitation') {
      nextYaml = applyShuilingConfigToYaml(rawYaml.value, sid, {
        items: slItems.value,
        maxFavorability: slMaxFavorability.value,
        reserveCount: slReserveCount.value,
        itemReserves: slItemReserves.value,
      })
    } else if (props.routine.id === 'anniversary_sign_in') {
      nextYaml = applyAnniversarySignInConfig(rawYaml.value, sid, annivYamlCfg.value)
    } else if (props.routine.id === 'three_world') {
      nextYaml = applyThreeWorldConfig(rawYaml.value, sid, twYamlCfg.value)
    } else if (props.routine.id === 'phantom_gem_lottery') {
      nextYaml = applyPhantomGemLotteryConfig(rawYaml.value, sid, pglCfg.value)
    } else if (props.routine.id === 'tomb_artifacts') {
      nextYaml = applyTombArtifactsConfig(rawYaml.value, sid, taCfg.value)
    } else if (props.routine.id === 'zhufa_expedition') {
      nextYaml = applyZhufaExpeditionConfig(rawYaml.value, sid, zfCfg.value)
    } else if (props.routine.id === 'year_vote') {
      nextYaml = applyYearVoteConfig(rawYaml.value, sid, yvCfg.value)
    } else if (props.routine.id === 'clear_clouds') {
      nextYaml = applyClearCloudsConfig(rawYaml.value, sid, ccCfg.value)
    } else if (props.routine.id === 'era_super_sport') {
      nextYaml = applyEraSuperSportConfig(rawYaml.value, sid, esCfg.value)
    } else if (props.routine.id === 'xian_yi_dao_zheng') {
      nextYaml = applyXianYiDaoZhengConfig(rawYaml.value, sid, xyCfg.value)
    } else if (props.routine.id === 'spirit_pool') {
      nextYaml = applySpiritPoolConfig(rawYaml.value, sid, spCfg.value)
    } else if (props.routine.id === 'treasure_house') {
      nextYaml = applyTreasureHouseConfig(rawYaml.value, sid, thCfg.value)
    } else if (props.routine.id === 'master_practice') {
      nextYaml = applyMasterPracticeConfig(rawYaml.value, sid, mpCfg.value)
    } else if (props.routine.id === 'six_realms') {
      nextYaml = applySixRealmsConfig(rawYaml.value, sid, srCfg.value)
    } else if (props.routine.id === 'pilgrimage') {
      nextYaml = applyPilgrimageConfig(rawYaml.value, sid, pilCfg.value)
    } else if (props.routine.id === 'weekend_practice') {
      nextYaml = applyWeekendPracticeConfig(rawYaml.value, sid, wpCfg.value)
    }
    const client = getClientForNode(activeNodeId.value)
    const val = await client.validateConfig(nextYaml)
    if (!val.valid) {
      pushToast(`配置校验未通过：${val.error || 'YAML 语法或字段异常'}`, 'danger')
      return
    }
    await client.saveConfig(nextYaml)
    rawYaml.value = nextYaml
    syncFieldsFromYaml()
    pushToast(
      `已保存「${props.routine.name}」${sid ? `区服 ${sid}` : '全局'}配置至 YAML，并已热重载生效`,
      'ok',
    )
  } catch (err) {
    pushToast(err instanceof Error ? err.message : '保存配置失败', 'danger')
  } finally {
    configSaving.value = false
  }
}

function onKeyDown(e: KeyboardEvent) {
  if (e.key === 'Escape' && props.routine) {
    emit('close')
  }
}

onMounted(() => window.addEventListener('keydown', onKeyDown))
onBeforeUnmount(() => window.removeEventListener('keydown', onKeyDown))
</script>

<template>
  <Teleport to="body">
    <div
      v-if="routine"
      class="fixed inset-0 z-40 flex justify-end"
      style="background: rgba(10, 14, 23, 0.48)"
      @click.self="emit('close')"
    >
      <aside
        class="w-full max-w-2xl h-full flex flex-col border-l shadow-2xl overflow-hidden"
        style="background: var(--bg-surface); border-color: var(--border-strong)"
        role="dialog"
        aria-modal="true"
        :aria-label="`${routine.name} 详情与配置`"
      >
        <!-- 顶栏 -->
        <header
          class="px-5 py-4 border-b flex items-start justify-between gap-3 shrink-0"
          style="border-color: var(--border)"
        >
          <div class="min-w-0">
            <div class="flex flex-wrap items-center gap-2">
              <h2 class="text-[16px] font-bold tracking-tight truncate" style="color: var(--text-primary)">
                {{ routine.name }}
              </h2>
              <span
                class="font-mono-num text-[11px] px-1.5 py-0.5 rounded"
                style="background: var(--bg-subtle); color: var(--text-secondary)"
              >
                {{ routine.id }}
              </span>
              <span
                class="text-[11px] px-1.5 py-0.5 rounded border"
                style="border-color: var(--border); color: var(--text-secondary)"
              >
                {{ getCategoryMeta(resolveRoutineCategory(routine)).label }}
              </span>
              <span
                class="text-[11px] font-medium px-1.5 py-0.5 rounded border"
                :style="{
                  background: getCadenceMeta(resolveRoutineCadence(routine)).bg,
                  borderColor: getCadenceMeta(resolveRoutineCadence(routine)).border,
                  color: getCadenceMeta(resolveRoutineCadence(routine)).color,
                }"
              >
                {{ getCadenceMeta(resolveRoutineCadence(routine)).label }} · {{ resolveRoutineWindowHint(routine) }}
              </span>
            </div>
            <p class="mt-1 text-[12px] leading-relaxed" style="color: var(--text-secondary)">
              {{ routine.description }}
            </p>
          </div>

          <div class="flex items-center gap-1.5 shrink-0">
            <span
              class="hidden sm:inline-flex items-center px-2 py-0.5 rounded-md border text-[11px]"
              style="background: var(--bg-subtle); border-color: var(--border); color: var(--text-muted)"
              title="配置抽屉打开期间已暂停列表自动刷新，保存或关闭后恢复"
            >
              已暂停自动刷新
            </span>
            <button
              type="button"
              class="btn-secondary !min-h-[34px] !px-2.5"
              title="手动刷新实时进度（抽屉打开期间已暂停自动刷新）"
              @click="emit('refresh')"
            >
              <Icon name="refresh" :size="14" />
            </button>
            <button
              type="button"
              class="btn-ghost !p-1.5"
              aria-label="关闭抽屉"
              @click="emit('close')"
            >
              <Icon name="x" :size="18" />
            </button>
          </div>
        </header>

        <!-- 角色作用域切换条（多角色节点时显示） -->
        <div
          v-if="roles.length > 1"
          class="px-5 py-2.5 border-b flex flex-wrap items-center gap-1.5 shrink-0"
          style="background: var(--bg-elevated); border-color: var(--border)"
        >
          <span class="text-[11px] font-medium mr-1" style="color: var(--text-muted)">查看视角</span>
          <button
            type="button"
            class="min-h-[28px] px-2.5 rounded-md border text-[12px] font-medium cursor-pointer"
            :style="
              focusedRoleId === ''
                ? { background: 'var(--accent)', borderColor: 'var(--accent)', color: 'var(--accent-fg)' }
                : { background: 'var(--bg-surface)', borderColor: 'var(--border)', color: 'var(--text-secondary)' }
            "
            @click="focusedRoleId = ''"
          >
            全部聚合
          </button>
          <button
            v-for="r in roles"
            :key="r.role_id"
            type="button"
            class="min-h-[28px] px-2.5 rounded-md border text-[12px] font-medium cursor-pointer"
            :style="
              focusedRoleId === r.role_id
                ? { background: 'var(--accent)', borderColor: 'var(--accent)', color: 'var(--accent-fg)' }
                : { background: 'var(--bg-surface)', borderColor: 'var(--border)', color: 'var(--text-secondary)' }
            "
            @click="focusedRoleId = r.role_id"
          >
            {{ roleDisplayName(r.role_id) }}
          </button>
        </div>

        <!-- 主滚动区：上半段状态与明细（只读） + 下半段控制与配置（可写） -->
        <div class="flex-1 overflow-y-auto px-5 py-4 flex flex-col gap-5">
          <!-- ========== 上半段：实时运行态与结构化执行明细 ========== -->
          <section class="flex flex-col gap-3">
            <div class="flex items-center justify-between gap-2">
              <h3 class="text-[13px] font-semibold" style="color: var(--text-primary)">
                实时执行状态与进度
              </h3>
              <span
                class="inline-flex items-center gap-1.5 text-[11.5px] font-medium px-2.5 py-0.5 rounded-full border"
                :style="{
                  background: currentStatusMeta.bg,
                  borderColor: currentStatusMeta.border,
                  color: currentStatusMeta.color,
                }"
              >
                <span
                  class="w-1.5 h-1.5 rounded-full"
                  :style="{ background: currentStatusMeta.dot }"
                />
                <span>{{ currentBadgeText }}</span>
              </span>
            </div>

            <!-- 4 格运行指标条 -->
            <div class="grid grid-cols-2 sm:grid-cols-4 gap-2">
              <div class="rounded-lg border px-3 py-2" style="background: var(--bg-elevated); border-color: var(--border)">
                <div class="text-[11px]" style="color: var(--text-muted)">最近执行</div>
                <div class="font-mono-num text-[13px] font-semibold mt-0.5" style="color: var(--text-primary)">
                  {{ activeSnapshot?.last_run_at || '尚未运行' }}
                </div>
              </div>
              <div class="rounded-lg border px-3 py-2" style="background: var(--bg-elevated); border-color: var(--border)">
                <div class="text-[11px]" style="color: var(--text-muted)">最近耗时</div>
                <div class="font-mono-num text-[13px] font-semibold mt-0.5" style="color: var(--text-primary)">
                  {{ formatDurationMs(activeSnapshot?.last_duration_ms) }}
                </div>
              </div>
              <div class="rounded-lg border px-3 py-2" style="background: var(--bg-elevated); border-color: var(--border)">
                <div class="text-[11px]" style="color: var(--text-muted)">下次唤醒</div>
                <div class="font-mono-num text-[13px] font-semibold mt-0.5" style="color: var(--text-primary)">
                  {{ activeSnapshot?.cooling_until || activeSnapshot?.next_run_at || '—' }}
                </div>
              </div>
              <div class="rounded-lg border px-3 py-2" style="background: var(--bg-elevated); border-color: var(--border)">
                <div class="text-[11px]" style="color: var(--text-muted)">累计次数</div>
                <div class="font-mono-num text-[13px] font-semibold mt-0.5" style="color: var(--text-primary)">
                  {{ activeSnapshot?.run_count ?? 0 }} 次
                </div>
              </div>
            </div>

            <!-- 摘要卡 -->
            <div
              class="rounded-xl border px-3.5 py-3 text-[12.5px] leading-relaxed"
              :style="{
                background: currentStatusMeta.bg,
                borderColor: currentStatusMeta.border,
                color: 'var(--text-primary)',
              }"
            >
              <div class="flex items-center justify-between gap-2">
                <span class="font-medium">
                  {{ activeSnapshot?.progress?.summary || activeSnapshot?.reason || '暂无额外状态说明，等待下一次调度执行。' }}
                </span>
                <span
                  v-if="activeSnapshot?.progress?.updated_at"
                  class="font-mono-num text-[11px] shrink-0"
                  style="color: var(--text-muted)"
                >
                  更新于 {{ activeSnapshot.progress.updated_at }}
                </span>
              </div>
            </div>

            <!-- 魔界远征实时材料与屠魔令面板 -->
            <DevilExpeditionPanel
              v-if="routine.id === 'devil_expedition'"
              :roles="roles"
              :focused-role-id="focusedRoleId"
            />

            <!-- 结构化明细清单（副本城镇 / 推图任务 / 商店商品等） -->
            <div v-if="progressItems.length > 0" class="flex flex-col gap-2">
              <div class="flex flex-wrap items-center justify-between gap-2">
                <span class="text-[12px] font-medium" style="color: var(--text-secondary)">
                  执行明细 ({{ progressCounts.all }})
                </span>
                <div v-if="progressCounts.all > 4" class="flex items-center gap-1">
                  <button
                    v-for="tab in [
                      { id: 'all', label: `全部 ${progressCounts.all}` },
                      { id: 'done', label: `已完成 ${progressCounts.done}` },
                      { id: 'attention', label: `待处理/受阻 ${progressCounts.attention}` },
                      { id: 'skipped', label: `已跳过 ${progressCounts.skipped}` },
                    ]"
                    :key="tab.id"
                    type="button"
                    class="px-2 py-0.5 rounded-md border text-[11px] cursor-pointer"
                    :style="
                      itemFilter === tab.id
                        ? { background: 'var(--accent-soft)', borderColor: 'var(--accent-border)', color: 'var(--accent)' }
                        : { background: 'var(--bg-surface)', borderColor: 'var(--border)', color: 'var(--text-muted)' }
                    "
                    @click="itemFilter = tab.id as typeof itemFilter"
                  >
                    {{ tab.label }}
                  </button>
                </div>
              </div>

              <div
                class="rounded-xl border divide-y max-h-72 overflow-y-auto"
                style="border-color: var(--border); background: var(--bg-elevated)"
              >
                <div
                  v-for="(it, idx) in filteredProgressItems"
                  :key="it.key || `${it.label}-${idx}`"
                  class="px-3 py-2 flex items-center justify-between gap-3 text-[12px]"
                  style="border-color: var(--border)"
                >
                  <div class="min-w-0 flex-1">
                    <div class="font-medium truncate" style="color: var(--text-primary)">{{ it.label }}</div>
                    <div v-if="it.detail" class="text-[11.5px] mt-0.5 truncate" style="color: var(--text-secondary)">
                      {{ it.detail }}
                    </div>
                  </div>
                  <span
                    class="shrink-0 text-[11px] font-medium px-2 py-0.5 rounded-full border"
                    :style="{
                      background: progressItemStyle(it.status).bg,
                      borderColor: progressItemStyle(it.status).border,
                      color: progressItemStyle(it.status).color,
                    }"
                  >
                    {{ progressItemStyle(it.status).label }}
                  </span>
                </div>
              </div>
            </div>

            <!-- 多角色对照表（聚合视图下展示） -->
            <div
              v-if="!focusedRoleId && routine.roles && routine.roles.length > 1"
              class="flex flex-col gap-1.5"
            >
              <span class="text-[12px] font-medium" style="color: var(--text-secondary)">
                各角色状态对照（点击可切换单角色明细）
              </span>
              <div class="rounded-xl border divide-y" style="border-color: var(--border)">
                <button
                  v-for="rr in routine.roles"
                  :key="rr.role_id"
                  type="button"
                  class="w-full text-left px-3 py-2 flex items-center justify-between gap-3 cursor-pointer hover:opacity-90"
                  style="border-color: var(--border)"
                  @click="focusedRoleId = rr.role_id"
                >
                  <div class="min-w-0">
                    <div class="text-[12.5px] font-semibold" style="color: var(--text-primary)">
                      {{ roleDisplayName(rr.role_id) }}
                    </div>
                    <div class="text-[11.5px] truncate mt-0.5" style="color: var(--text-secondary)">
                      {{ rr.progress?.summary || rr.reason || '暂无进度记录' }}
                    </div>
                  </div>
                  <span
                    class="shrink-0 text-[11px] font-medium px-2 py-0.5 rounded-full border"
                    :style="{
                      background: getStatusMeta(effectiveRoutineStatus(rr)).bg,
                      borderColor: getStatusMeta(effectiveRoutineStatus(rr)).border,
                      color: getStatusMeta(effectiveRoutineStatus(rr)).color,
                    }"
                  >
                    {{ formatStatusBadgeText(rr) }}
                  </span>
                </button>
              </div>
            </div>
          </section>

          <hr style="border-color: var(--border)" />

          <!-- ========== 下半段：开关控制与该玩法专属配置（读写隔离，显式保存） ========== -->
          <section class="flex flex-col gap-3.5">
            <div class="flex items-center justify-between gap-2">
              <h3 class="text-[13px] font-semibold" style="color: var(--text-primary)">
                控制与玩法专属配置
              </h3>
              <span
                class="text-[11px] px-2 py-0.5 rounded-md border"
                style="background: var(--bg-subtle); border-color: var(--border); color: var(--text-secondary)"
              >
                作用域：{{ activeScopeServerId ? `区服 ${activeScopeServerId}` : '节点全局' }}
              </span>
            </div>

            <!-- 开关 + 立即触发控制条 -->
            <div
              class="rounded-xl border p-3.5 flex flex-wrap items-center justify-between gap-3"
              style="background: var(--bg-elevated); border-color: var(--border)"
            >
              <div class="flex items-center gap-3">
                <button
                  type="button"
                  role="switch"
                  :aria-checked="activeSnapshot?.enabled ?? routine.enabled"
                  class="relative inline-flex items-center w-11 h-6 rounded-full border transition-colors cursor-pointer shrink-0"
                  :style="
                    (activeSnapshot?.enabled ?? routine.enabled)
                      ? { background: 'var(--accent)', borderColor: 'var(--accent)' }
                      : { background: 'var(--bg-subtle)', borderColor: 'var(--border-strong)' }
                  "
                  @click="emit('toggle', routine, focusedRoleId)"
                >
                  <span
                    class="inline-block w-4 h-4 rounded-full bg-white transition-transform"
                    :class="(activeSnapshot?.enabled ?? routine.enabled) ? 'translate-x-5.5' : 'translate-x-0.5'"
                  />
                </button>
                <div class="flex flex-col">
                  <span class="text-[13px] font-medium" style="color: var(--text-primary)">
                    {{ (activeSnapshot?.enabled ?? routine.enabled) ? '已开启自动调度' : '已停用此玩法' }}
                  </span>
                  <label class="inline-flex items-center gap-1.5 text-[11.5px] cursor-pointer mt-0.5" style="color: var(--text-muted)">
                    <input
                      :checked="persistToggle"
                      type="checkbox"
                      class="accent-[var(--accent)] w-3.5 h-3.5"
                      @change="emit('update:persistToggle', ($event.target as HTMLInputElement).checked)"
                    />
                    <span>开关变更同步持久化到 YAML</span>
                  </label>
                </div>
              </div>

              <button
                type="button"
                class="btn-primary !min-h-[34px] !text-[12px]"
                :disabled="!(activeSnapshot?.enabled ?? routine.enabled)"
                @click="emit('trigger', routine, focusedRoleId)"
              >
                <Icon name="play" :size="12" />
                <span>立即跑一次</span>
              </button>
            </div>

            <!-- 专属配置区（shop / dungeon / dungeon_sweep / shuiling_invitation / anniversary_sign_in / three_world） -->
            <div v-if="hasInlineConfig" class="rounded-xl border p-4 flex flex-col gap-3" style="border-color: var(--border)">
              <div v-if="configLoading && !configLoaded" class="text-[12px]" style="color: var(--text-muted)">
                正在读取节点 YAML 策略配置...
              </div>
              <div v-else-if="configError" class="text-[12px]" style="color: var(--danger)">
                {{ configError }}
              </div>

              <!-- 1. 通用商店专属配置 -->
              <template v-else-if="routine.id === 'shop'">
                <div class="flex items-center justify-between gap-2">
                  <div>
                    <div class="text-[13px] font-semibold" style="color: var(--text-primary)">允许消耗的货币组合（独立多选）</div>
                    <div class="text-[11.5px] mt-0.5" style="color: var(--text-muted)">
                      全部 11 种非元宝货币可任意独立组合开关；严守 0 元宝红线，且仅购买已勾选清单中的道具。
                      <span v-if="shopInherited">（当前继承自全局配置）</span>
                    </div>
                  </div>
                </div>
                <div class="flex flex-wrap gap-1.5">
                  <button
                    v-for="cur in ALL_ALLOWED_CURRENCIES"
                    :key="cur"
                    type="button"
                    class="inline-flex items-center gap-1.5 min-h-[32px] px-2.5 rounded-lg border text-[12px] font-medium cursor-pointer transition-colors"
                    :style="
                      shopCurrencies.includes(cur)
                        ? { background: 'var(--accent-soft)', borderColor: 'var(--accent-border)', color: 'var(--accent)' }
                        : { background: 'var(--bg-surface)', borderColor: 'var(--border)', color: 'var(--text-secondary)' }
                    "
                    :title="CURRENCY_META[cur].desc"
                    @click="toggleShopCurrency(cur)"
                  >
                    <span
                      class="w-3.5 h-3.5 rounded border flex items-center justify-center shrink-0"
                      :style="
                        shopCurrencies.includes(cur)
                          ? { background: 'var(--accent)', borderColor: 'var(--accent)', color: 'var(--accent-fg)' }
                          : { background: 'transparent', borderColor: 'var(--border-strong)' }
                      "
                    >
                      <Icon v-if="shopCurrencies.includes(cur)" name="check" :size="9" />
                    </span>
                    <span>{{ CURRENCY_META[cur].label }}</span>
                  </button>
                </div>
                <div
                  v-if="shopCurrencies.length === 0"
                  class="text-[11.5px]"
                  style="color: var(--warn)"
                >
                  当前未勾选任何货币，保存后自动商店将跳过所有购买。
                </div>

                <div class="flex flex-wrap items-center justify-between gap-2 pt-1">
                  <span class="text-[12px]" style="color: var(--text-secondary)">
                    当前已配置 <strong class="font-mono-num">{{ shopItems.length }}</strong> 种目标道具
                  </span>
                  <div class="flex items-center gap-2">
                    <button
                      type="button"
                      class="btn-secondary !min-h-[34px] !text-[12px]"
                      @click="emit('close'); emit('navigate', 'config')"
                    >
                      <Icon name="config" :size="13" />
                      <span>打开完整商品勾选器</span>
                    </button>
                    <button
                      type="button"
                      class="btn-primary !min-h-[34px] !text-[12px]"
                      :disabled="configSaving"
                      @click="saveInlineConfig"
                    >
                      {{ configSaving ? '保存中...' : '校验并保存策略' }}
                    </button>
                  </div>
                </div>
              </template>

              <!-- 2. 主支线推图专属配置 -->
              <template v-else-if="routine.id === 'dungeon'">
                <div class="text-[13px] font-semibold" style="color: var(--text-primary)">
                  推图策略配置
                  <span v-if="qcInherited" class="font-normal text-[11.5px] ml-1" style="color: var(--text-muted)">（当前继承自全局）</span>
                </div>
                <label class="flex items-center justify-between gap-3 py-1 cursor-pointer">
                  <div>
                    <div class="text-[12.5px] font-medium" style="color: var(--text-primary)">启用主支线自动推图循环</div>
                    <div class="text-[11px]" style="color: var(--text-muted)">自动接任务、打主线关卡并交付结算</div>
                  </div>
                  <input v-model="qcEnabled" type="checkbox" class="accent-[var(--accent)] w-4 h-4" />
                </label>
                <label class="flex items-center justify-between gap-3 py-1 cursor-pointer">
                  <div>
                    <div class="text-[12.5px] font-medium" style="color: var(--text-primary)">推图体力不足时自动吃药补充</div>
                    <div class="text-[11px]" style="color: var(--text-muted)">仅作用于推图（不消耗元宝，仅使用背包体力道具）</div>
                  </div>
                  <input v-model="qcAutoReplenish" type="checkbox" class="accent-[var(--accent)] w-4 h-4" />
                </label>
                <div v-if="qcAutoReplenish" class="flex items-center justify-between gap-3 py-1">
                  <div>
                    <div class="text-[12.5px] font-medium" style="color: var(--text-primary)">单轮最多补充体力上限</div>
                    <div class="text-[11px]" style="color: var(--text-muted)">防止单次调度吃光全部库存体力药</div>
                  </div>
                  <input
                    v-model.number="qcMaxReplenish"
                    type="number"
                    min="0"
                    max="2000"
                    step="10"
                    class="field-input !w-24 font-mono-num text-right !min-h-[34px]"
                  />
                </div>
                <div class="flex justify-end pt-1">
                  <button
                    type="button"
                    class="btn-primary !min-h-[34px] !text-[12px]"
                    :disabled="configSaving"
                    @click="saveInlineConfig"
                  >
                    {{ configSaving ? '保存中...' : '校验并保存推图配置' }}
                  </button>
                </div>
              </template>

              <!-- 3. 精英副本扫荡专属配置 -->
              <template v-else-if="routine.id === 'dungeon_sweep'">
                <div class="text-[13px] font-semibold" style="color: var(--text-primary)">
                  副本扫荡策略配置
                  <span v-if="swInherited" class="font-normal text-[11.5px] ml-1" style="color: var(--text-muted)">（当前继承自全局）</span>
                </div>
                <label class="flex items-center justify-between gap-3 py-1 cursor-pointer">
                  <div>
                    <div class="text-[12.5px] font-medium" style="color: var(--text-primary)">启用英雄副本多城镇扫荡</div>
                    <div class="text-[11px]" style="color: var(--text-muted)">只使用自然体力与免费扫荡，绝不消耗元宝或吃体力药</div>
                  </div>
                  <input v-model="swEnabled" type="checkbox" class="accent-[var(--accent)] w-4 h-4" />
                </label>
                <label class="flex items-center justify-between gap-3 py-1 cursor-pointer">
                  <div>
                    <div class="text-[12.5px] font-medium" style="color: var(--text-primary)">同时执行全局精英扫荡 (Mod 25)</div>
                    <div class="text-[11px]" style="color: var(--text-muted)">在英雄城镇扫荡之后追加全局副本子关卡扫荡</div>
                  </div>
                  <input v-model="swGlobalElite" type="checkbox" class="accent-[var(--accent)] w-4 h-4" />
                </label>
                <label class="flex items-center justify-between gap-3 py-1 cursor-pointer">
                  <div>
                    <div class="text-[12.5px] font-medium" style="color: var(--text-primary)">扫荡后自动出售扫荡掉落与装备制作卷</div>
                    <div class="text-[11px]" style="color: var(--text-muted)">防止背包被材料/制作卷填满导致扫荡中断（保护丹药卷与元宝道具）</div>
                  </div>
                  <input v-model="swSellItems" type="checkbox" class="accent-[var(--accent)] w-4 h-4" />
                </label>
                <div class="flex justify-end pt-1">
                  <button
                    type="button"
                    class="btn-primary !min-h-[34px] !text-[12px]"
                    :disabled="configSaving"
                    @click="saveInlineConfig"
                  >
                    {{ configSaving ? '保存中...' : '校验并保存扫荡配置' }}
                  </button>
                </div>
              </template>

              <!-- 4. 水灵邀约赠礼专属配置 -->
              <template v-else-if="routine.id === 'shuiling_invitation'">
                <ShuilingGiftConfig
                  v-model:items="slItems"
                  v-model:max-favorability="slMaxFavorability"
                  v-model:reserve-count="slReserveCount"
                  v-model:item-reserves="slItemReserves"
                  :scope-label="activeScopeServerId ? `区服 ${activeScopeServerId}` : '全局默认'"
                  :inherited="slInherited"
                  :saving="configSaving"
                  :live-items="shuilingLiveItems"
                  compact
                  @save="saveInlineConfig"
                />
              </template>

              <!-- 5. 周年签到专属配置与实时 4 档选奖 -->
              <template v-else-if="routine.id === 'anniversary_sign_in'">
                <AnniversarySignInPanel
                  v-model:yaml-config="annivYamlCfg"
                  :roles="roles"
                  :focused-role-id="focusedRoleId"
                  :scope-label="activeScopeServerId ? `区服 ${activeScopeServerId}` : '全局默认'"
                  :saving-yaml="configSaving"
                  @save-yaml="saveInlineConfig"
                  @refresh="emit('refresh')"
                />
              </template>

              <!-- 6. 三界修炼自动修炼 3 优先级实时同步与 YAML 策略 -->
              <template v-else-if="routine.id === 'three_world'">
                <ThreeWorldPanel
                  v-model:yaml-config="twYamlCfg"
                  :roles="roles"
                  :focused-role-id="focusedRoleId"
                  :scope-label="activeScopeServerId ? `区服 ${activeScopeServerId}` : '全局默认'"
                  :saving-yaml="configSaving"
                  @save-yaml="saveInlineConfig"
                  @refresh="emit('refresh')"
                />
              </template>

              <!-- 7. 第一梯队 6 大核心玩法专属可视化配置 -->
              <template v-else-if="activeTier1Id">
                <Tier1RoutineConfig
                  :routine-id="activeTier1Id"
                  :scope-label="activeScopeServerId ? `区服 ${activeScopeServerId}` : '全局默认'"
                  :saving="configSaving"
                  :catalog="strategyCatalog"
                  :catalog-loading="strategyCatalogLoading"
                  v-model:phantom-config="pglCfg"
                  v-model:spirit-pool-config="spCfg"
                  v-model:treasure-config="thCfg"
                  v-model:master-practice-config="mpCfg"
                  v-model:six-realms-config="srCfg"
                  v-model:pilgrimage-config="pilCfg"
                  v-model:tomb-artifacts-config="taCfg"
                  v-model:zhufa-expedition-config="zfCfg"
                  v-model:year-vote-config="yvCfg"
                  v-model:clear-clouds-config="ccCfg"
                  v-model:era-super-sport-config="esCfg"
                  v-model:xian-yi-config="xyCfg"
                  @save="saveInlineConfig"
                />
              </template>

              <!-- 8. 周末修炼伙伴自选配置 -->
              <template v-else-if="routine.id === 'weekend_practice'">
                <div class="space-y-3 text-[12px]">
                  <div class="flex flex-wrap items-center justify-between gap-2">
                    <div class="flex items-center gap-2">
                      <span class="font-medium" style="color: var(--text-primary)">
                        优先修炼伙伴顺序
                      </span>
                      <span
                        class="rounded px-1.5 py-0.5 text-[11px]"
                        style="background: var(--bg-subtle); color: var(--text-secondary)"
                      >
                        {{ activeScopeServerId ? `区服 ${activeScopeServerId}` : '全局默认' }}
                        {{ wpCfg.inherited ? ' · 继承全局' : '' }}
                      </span>
                    </div>
                    <button
                      type="button"
                      class="btn-secondary !min-h-[26px] !px-2 !text-[11px]"
                      :disabled="wpRosterLoading"
                      @click="loadWeekendPracticeRoster(true)"
                    >
                      {{ wpRosterLoading ? '刷新中...' : '刷新伙伴名单' }}
                    </button>
                  </div>

                  <!-- 已选优先队列 -->
                  <div
                    class="rounded-lg border p-2.5 space-y-1.5"
                    style="border-color: var(--border); background: var(--bg-subtle)"
                  >
                    <div
                      v-if="wpCfg.partnerNames.length === 0"
                      class="text-[11px] py-1"
                      style="color: var(--text-secondary)"
                    >
                      暂未指定优先伙伴，将按等级从低到高自动选择可修炼伙伴。点击下方伙伴即可加入队列。
                    </div>
                    <div
                      v-for="(pname, idx) in wpCfg.partnerNames"
                      :key="pname"
                      class="flex items-center justify-between gap-2 rounded-md border px-2.5 py-1.5"
                      style="border-color: var(--border); background: var(--bg-surface)"
                    >
                      <div class="flex items-center gap-2 min-w-0">
                        <span
                          class="inline-flex h-5 min-w-[24px] items-center justify-center rounded px-1 text-[11px] font-semibold"
                          style="background: var(--accent-soft); color: var(--accent)"
                        >
                          #{{ idx + 1 }}
                        </span>
                        <span class="truncate font-medium" style="color: var(--text-primary)">
                          {{ pname }}
                        </span>
                        <span
                          v-if="wpPartnerLevel(pname) !== null"
                          class="text-[11px]"
                          style="color: var(--text-secondary)"
                        >
                          Lv.{{ wpPartnerLevel(pname) }}
                        </span>
                      </div>
                      <div class="flex items-center gap-1 shrink-0">
                        <button
                          type="button"
                          class="btn-secondary !min-h-[24px] !px-1.5 !text-[11px]"
                          :disabled="idx === 0"
                          title="上移优先级"
                          @click="moveWpPartner(idx, -1)"
                        >
                          ↑
                        </button>
                        <button
                          type="button"
                          class="btn-secondary !min-h-[24px] !px-1.5 !text-[11px]"
                          :disabled="idx === wpCfg.partnerNames.length - 1"
                          title="下移优先级"
                          @click="moveWpPartner(idx, 1)"
                        >
                          ↓
                        </button>
                        <button
                          type="button"
                          class="btn-secondary !min-h-[24px] !px-1.5 !text-[11px]"
                          title="移出列表"
                          @click="toggleWpPartner(pname)"
                        >
                          ×
                        </button>
                      </div>
                    </div>
                  </div>

                  <!-- 角色伙伴快速点选 -->
                  <div class="space-y-1.5">
                    <div class="flex items-center justify-between text-[11px]" style="color: var(--text-secondary)">
                      <span>
                        当前伙伴列表
                        <template v-if="wpRosterRoleId">（{{ roleDisplayName(wpRosterRoleId) }}）</template>
                      </span>
                      <span v-if="wpRoster.length > 0">共 {{ wpRoster.length }} 名，点击勾选/取消</span>
                    </div>
                    <div v-if="wpRosterError" class="text-[11px]" style="color: var(--danger)">
                      {{ wpRosterError }}（仍可在下方手动输入伙伴名称）
                    </div>
                    <div v-else-if="wpRosterLoading && wpRoster.length === 0" class="text-[11px]" style="color: var(--text-secondary)">
                      正在加载角色伙伴列表...
                    </div>
                    <div v-else-if="wpRoster.length > 0" class="flex flex-wrap gap-1.5 max-h-[168px] overflow-y-auto pr-1">
                      <button
                        v-for="p in wpRoster"
                        :key="p.player_role_id"
                        type="button"
                        class="rounded-md border px-2 py-1 text-[11px] transition-colors flex items-center gap-1"
                        :style="
                          wpCfg.partnerNames.includes(p.name)
                            ? 'border-color: var(--accent); background: var(--accent-soft); color: var(--accent)'
                            : 'border-color: var(--border); background: var(--bg-surface); color: var(--text-primary)'
                        "
                        @click="toggleWpPartner(p.name)"
                      >
                        <span v-if="wpCfg.partnerNames.includes(p.name)">✓</span>
                        <span>{{ p.name }}</span>
                        <span class="opacity-70">Lv.{{ p.level }}</span>
                      </button>
                    </div>
                  </div>

                  <!-- 手动补充伙伴名称 -->
                  <div class="flex items-center gap-2">
                    <input
                      v-model="wpPartnerInput"
                      type="text"
                      class="input flex-1 !min-h-[32px] !text-[12px]"
                      placeholder="手动输入伙伴名称（如：飞卫、仙姑、十九妹）"
                      @keydown.enter.prevent="addWpCustomPartner"
                    />
                    <button
                      type="button"
                      class="btn-secondary !min-h-[32px] !px-3 !text-[12px]"
                      :disabled="!wpPartnerInput.trim()"
                      @click="addWpCustomPartner"
                    >
                      添加
                    </button>
                  </div>

                  <!-- 兜底开关 -->
                  <label class="flex items-start gap-2 cursor-pointer select-none pt-0.5">
                    <input
                      v-model="wpCfg.autoFallback"
                      type="checkbox"
                      class="mt-0.5 accent-[var(--accent)]"
                    />
                    <span style="color: var(--text-secondary)">
                      当优先名单均在修炼、不可选或存在多余空房时，自动按等级从低到高兜底选择其他未满级伙伴（关闭则仅挂上方指定伙伴，避免误升非目标伙伴）
                    </span>
                  </label>

                  <div class="flex flex-wrap items-center justify-between gap-2 pt-1">
                    <span class="text-[11px]" style="color: var(--text-secondary)">
                      收经验固定走普通领取（0 元宝，不消耗元宝加倍或解锁房间）
                    </span>
                    <button
                      type="button"
                      class="btn-primary !min-h-[34px] !text-[12px]"
                      :disabled="configSaving"
                      @click="saveInlineConfig"
                    >
                      {{ configSaving ? '保存中...' : '校验并保存修炼配置' }}
                    </button>
                  </div>
                </div>
              </template>
            </div>

            <!-- 其他通用玩法的配置入口 -->
            <div
              v-else
              class="rounded-xl border px-3.5 py-3 flex flex-wrap items-center justify-between gap-2 text-[12px]"
              style="border-color: var(--border); color: var(--text-secondary)"
            >
              <span>此玩法以自动开关控制为主，如需调整高级参数可在配置中心 YAML 中编辑。</span>
              <button
                type="button"
                class="btn-secondary !min-h-[32px] !text-[12px]"
                @click="emit('close'); emit('navigate', 'config')"
              >
                <Icon name="config" :size="13" />
                <span>前往配置中心</span>
              </button>
            </div>
          </section>
        </div>
      </aside>
    </div>
  </Teleport>
</template>
