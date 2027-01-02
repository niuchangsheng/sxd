<script setup lang="ts">
import { computed, ref } from 'vue'
import Icon from '@/components/Icon.vue'
import type {
  MasterPracticeYamlConfig,
  PhantomGemLotteryYamlConfig,
  PhantomMountainName,
  PilgrimageSaintAreaMode,
  PilgrimageYamlConfig,
  SixRealmsYamlConfig,
  SpiritPoolTarget,
  SpiritPoolYamlConfig,
  TreasureHouseYamlConfig,
  TombArtifactsDrawType,
  TombArtifactsYamlConfig,
  TreasureSelectionMode,
  ZhufaExpeditionMode,
  ZhufaExpeditionYamlConfig,
  YearVoteYamlConfig,
  ClearCloudsYamlConfig,
  EraSuperSportStrategy,
  EraSuperSportYamlConfig,
  XianYiMode,
  XianYiPriorityPreset,
  XianYiDaoZhengYamlConfig,
} from '@/lib/routineYaml'
import type { RoutineStrategyCatalog, TreasureHouseAwardMeta } from '@/types/api'

export type Tier1RoutineId =
  | 'phantom_gem_lottery'
  | 'spirit_pool'
  | 'treasure_house'
  | 'master_practice'
  | 'six_realms'
  | 'pilgrimage'
  | 'tomb_artifacts'
  | 'zhufa_expedition'
  | 'year_vote'
  | 'clear_clouds'
  | 'era_super_sport'
  | 'xian_yi_dao_zheng'

const props = defineProps<{
  routineId: Tier1RoutineId
  scopeLabel: string
  saving: boolean
  catalog: RoutineStrategyCatalog | null
  catalogLoading: boolean
  phantomConfig: PhantomGemLotteryYamlConfig
  spiritPoolConfig: SpiritPoolYamlConfig
  treasureConfig: TreasureHouseYamlConfig
  masterPracticeConfig: MasterPracticeYamlConfig
  sixRealmsConfig: SixRealmsYamlConfig
  pilgrimageConfig: PilgrimageYamlConfig
  tombArtifactsConfig: TombArtifactsYamlConfig
  zhufaExpeditionConfig: ZhufaExpeditionYamlConfig
  yearVoteConfig: YearVoteYamlConfig
  clearCloudsConfig: ClearCloudsYamlConfig
  eraSuperSportConfig: EraSuperSportYamlConfig
  xianYiConfig: XianYiDaoZhengYamlConfig
}>()

const emit = defineEmits<{
  'update:phantomConfig': [val: PhantomGemLotteryYamlConfig]
  'update:spiritPoolConfig': [val: SpiritPoolYamlConfig]
  'update:treasureConfig': [val: TreasureHouseYamlConfig]
  'update:masterPracticeConfig': [val: MasterPracticeYamlConfig]
  'update:sixRealmsConfig': [val: SixRealmsYamlConfig]
  'update:pilgrimageConfig': [val: PilgrimageYamlConfig]
  'update:tombArtifactsConfig': [val: TombArtifactsYamlConfig]
  'update:zhufaExpeditionConfig': [val: ZhufaExpeditionYamlConfig]
  'update:yearVoteConfig': [val: YearVoteYamlConfig]
  'update:clearCloudsConfig': [val: ClearCloudsYamlConfig]
  'update:eraSuperSportConfig': [val: EraSuperSportYamlConfig]
  'update:xianYiConfig': [val: XianYiDaoZhengYamlConfig]
  save: []
}>()

// ── 1. 多宝山四座宝山选项 ──────────────────────────────────────────────
const MOUNTAINS: Array<{ name: PhantomMountainName; id: number; desc: string }> = [
  { name: '灵玉', id: 4, desc: '默认推荐 · 灵玉宝石线' },
  { name: '沧溟', id: 1, desc: '沧溟宝石线' },
  { name: '玄晖', id: 2, desc: '玄晖宝石线' },
  { name: '翠青', id: 3, desc: '翠青宝石线' },
]

// ── 2. 粗铁淬炼池产出选项 ──────────────────────────────────────────────
const SPIRIT_TARGETS: Array<{ id: SpiritPoolTarget; title: string; desc: string }> = [
  { id: 'xuantie', title: '淬炼玄铁 (xuantie)', desc: '默认策略 · 仅耗铜钱一键淬炼玄铁' },
  { id: 'lingcai', title: '提炼灵材 (lingcai)', desc: '仅耗铜钱一键提炼灵材' },
]

// ── 3. 天帝宝库选项与目录检索 ──────────────────────────────────────────
const TREASURE_MODES: Array<{ id: TreasureSelectionMode; title: string; desc: string }> = [
  { id: 'auto', title: '智能需求打分 (auto)', desc: '按账号养成进度自动挑最缺资源' },
  { id: 'rarity', title: '稀有度价值序 (rarity)', desc: '默认策略 · 按稀有度 + 优先清单选奖' },
  { id: 'explicit', title: '固定三档指定 (explicit)', desc: '严格按下方选定的一/二/三档大奖' },
]

const preferSearch = ref('')

const awardsById = computed(() => {
  const m = new Map<number, TreasureHouseAwardMeta>()
  for (const a of props.catalog?.treasure_house_awards || []) {
    m.set(a.id, a)
  }
  return m
})

function awardsForTier(quality: 1 | 2 | 3): TreasureHouseAwardMeta[] {
  return (props.catalog?.treasure_house_awards || []).filter((a) => a.quality === quality)
}

function formatAwardLabel(id: number): string {
  const a = awardsById.value.get(id)
  if (!a) return `条目 #${id}`
  const tierTag = a.quality === 1 ? '一档' : a.quality === 2 ? '二档' : '三档'
  return `${a.name} ×${a.item_num} (#${a.id} · ${tierTag})`
}

const filteredPreferCandidates = computed(() => {
  const all = props.catalog?.treasure_house_awards || []
  const selected = new Set(props.treasureConfig.preferAwards)
  const q = preferSearch.value.trim().toLowerCase()
  return all
    .filter((a) => !selected.has(a.id))
    .filter((a) => !q || a.name.toLowerCase().includes(q) || String(a.id).includes(q))
    .slice(0, 18)
})

function addPreferAward(id: number) {
  if (props.treasureConfig.preferAwards.includes(id)) return
  emit('update:treasureConfig', {
    ...props.treasureConfig,
    preferAwards: [...props.treasureConfig.preferAwards, id],
  })
}

function removePreferAward(id: number) {
  emit('update:treasureConfig', {
    ...props.treasureConfig,
    preferAwards: props.treasureConfig.preferAwards.filter((x) => x !== id),
  })
}

function movePreferAward(idx: number, delta: -1 | 1) {
  const next = [...props.treasureConfig.preferAwards]
  const target = idx + delta
  if (target < 0 || target >= next.length) return
  const tmp = next[idx]
  next[idx] = next[target]
  next[target] = tmp
  emit('update:treasureConfig', {
    ...props.treasureConfig,
    preferAwards: next,
  })
}

// ── 4. 宗师修行职业目录与排序 ──────────────────────────────────────────
const DEFAULT_JOBS = [
  { job_id: 15, name: '天师' },
  { job_id: 3, name: '飞羽' },
  { job_id: 2, name: '剑灵' },
  { job_id: 1, name: '武圣' },
  { job_id: 5, name: '将星' },
  { job_id: 6, name: '术士' },
]

const availableJobs = computed(() => {
  const jobs = props.catalog?.master_practice_jobs
  return jobs && jobs.length > 0 ? jobs : DEFAULT_JOBS
})

function jobLabel(jobId: number): string {
  const found = availableJobs.value.find((j) => j.job_id === jobId)
  return found ? `${found.name} (#${jobId})` : `职业 #${jobId}`
}

const remainingJobs = computed(() => {
  const chosen = new Set(props.masterPracticeConfig.practiceOrder)
  return availableJobs.value.filter((j) => !chosen.has(j.job_id))
})

function addPracticeJob(jobId: number) {
  if (props.masterPracticeConfig.practiceOrder.includes(jobId)) return
  emit('update:masterPracticeConfig', {
    ...props.masterPracticeConfig,
    practiceOrder: [...props.masterPracticeConfig.practiceOrder, jobId],
  })
}

function removePracticeJob(jobId: number) {
  emit('update:masterPracticeConfig', {
    ...props.masterPracticeConfig,
    practiceOrder: props.masterPracticeConfig.practiceOrder.filter((x) => x !== jobId),
  })
}

function movePracticeJob(idx: number, delta: -1 | 1) {
  const next = [...props.masterPracticeConfig.practiceOrder]
  const target = idx + delta
  if (target < 0 || target >= next.length) return
  const tmp = next[idx]
  next[idx] = next[target]
  next[target] = tmp
  emit('update:masterPracticeConfig', {
    ...props.masterPracticeConfig,
    practiceOrder: next,
  })
}

// ── 6. 西天取经圣域回退选项 ────────────────────────────────────────────
const SAINT_AREA_MODES: Array<{ id: PilgrimageSaintAreaMode; title: string; desc: string }> = [
  { id: 'auto', title: '自动判定', desc: '已开圣域走圣域，未开则走仙界/主服' },
  { id: 'force', title: '固定圣域', desc: '圣域关闭时跳过，绝不回退旧链路' },
  { id: 'allow_fallback', title: '允许回退', desc: '圣域不可用时总是回退仙界/主服' },
]

// ── 7. 诸法器冢免费寻器/招灵选项 ────────────────────────────────────────
const CLEAR_CLOUDS_BIG_AWARDS: Array<{ id: number; floor: number; name: string; limit: number }> = [
  { id: 3, floor: 1, name: '星石×2', limit: 2 },
  { id: 2, floor: 1, name: '血魂石×2', limit: 2 },
  { id: 1, floor: 1, name: '元气丹小礼包×1', limit: 99 },
  { id: 6, floor: 2, name: '神甲晶石×15', limit: 10 },
  { id: 5, floor: 2, name: '永恒灵宝×1', limit: 5 },
  { id: 4, floor: 2, name: '五级魔石×1', limit: 5 },
  { id: 8, floor: 3, name: '幻兽宝石随机包×2', limit: 5 },
  { id: 7, floor: 3, name: '一品神器包×1', limit: 10 },
  { id: 9, floor: 4, name: '轮回石×1', limit: 2 },
  { id: 11, floor: 5, name: '命宫×1', limit: 2 },
  { id: 10, floor: 5, name: '冥想玄简×2', limit: 2 },
  { id: 12, floor: 6, name: '修为资源自选包×3', limit: 2 },
  { id: 14, floor: 7, name: '法器器灵突破包×6', limit: 2 },
  { id: 13, floor: 7, name: '兽魂×1', limit: 2 },
  { id: 15, floor: 8, name: '二品神器包×1', limit: 10 },
  { id: 17, floor: 9, name: '砥剑石×12', limit: 2 },
  { id: 16, floor: 9, name: '金色缘魂自选包×1', limit: 2 },
  { id: 19, floor: 10, name: '新高级资源包×1', limit: 1 },
  { id: 20, floor: 10, name: '至贞元气×30', limit: 2 },
  { id: 18, floor: 10, name: '古宝随机包×1', limit: 2 },
  { id: 23, floor: 11, name: '通玄旁门功法自选包×1', limit: 1 },
  { id: 22, floor: 11, name: '惊鸿灵宝×1', limit: 5 },
  { id: 21, floor: 11, name: '六级魔石×1', limit: 5 },
  { id: 24, floor: 12, name: '特殊资源自选包×1', limit: 1 },
  { id: 25, floor: 12, name: '仙丹礼包×1', limit: 1 },
  { id: 26, floor: 12, name: '黄泉仙葫×1', limit: 1 },
]

function toggleClearCloudsAward(id: number) {
  const cur = [...props.clearCloudsConfig.bigAwardIds]
  const idx = cur.indexOf(id)
  if (idx >= 0) {
    cur.splice(idx, 1)
  } else {
    cur.push(id)
  }
  emit('update:clearCloudsConfig', { ...props.clearCloudsConfig, bigAwardIds: cur })
}


const ERA_SUPER_SPORT_STRATEGIES: Array<{ id: EraSuperSportStrategy; title: string; desc: string }> = [
  { id: 'balanced', title: '稳中冲榜 (balanced)', desc: '默认推荐 · 优先纪元等级不高于自身的对手，明显弱者优先挑高排名加速冲榜' },
  { id: 'safe', title: '稳健保胜 (safe)', desc: '优先挑纪元等级最低的对手，同等级取排名最靠前，降低翻车率' },
  { id: 'climb', title: '激进冲榜 (climb)', desc: '直接优先挑战排名最靠前的未战败对手，最大化单场跨名次提升' },
]

const TOMB_DRAW_TYPES: Array<{ id: TombArtifactsDrawType; title: string; desc: string }> = [
  { id: 'xun_qi', title: '每日免费寻器 (xun_qi)', desc: '默认 · 抽取法器卡池（仅消耗免费次数，0 寻缘诀 0 元宝）' },
  { id: 'zhao_ling', title: '每日免费招灵 (zhao_ling)', desc: '抽取器灵卡池（仅消耗免费次数，0 寻缘诀 0 元宝）' },
]

// ── 8. 诸法洞天挑战模式选项 ──────────────────────────────────────────────
const ZHUFA_MODES: Array<{ id: ZhufaExpeditionMode; title: string; desc: string }> = [
  { id: 'auto', title: '优先斩杀 · 否则正常挑战 (auto)', desc: '默认 · 可斩杀直接秒过，不可斩杀自动发起正常挑战' },
  { id: 'quick_only', title: '仅斩杀 (quick_only)', desc: '只对可斩杀关卡执行斩杀，不可斩杀时停手' },
  { id: 'challenge_only', title: '仅正常挑战 (challenge_only)', desc: '跳过斩杀直接走正常战斗挑战流程' },
]


const XIAN_YI_PRIORITIES: Array<{ id: XianYiPriorityPreset; title: string; badge: string; desc: string }> = [
  { id: 'idle', title: '空闲填充', badge: '1', desc: '默认 · 最低优，严格让路所有日常与限时任务' },
  { id: 'low', title: '低优档', badge: '10', desc: '与练功房/矿山同级' },
  { id: 'normal', title: '常规档', badge: '50', desc: '与常规日常任务同级' },
  { id: 'high', title: '高优冲榜', badge: '100', desc: '优先于日常轮询，集中连打观察胜率' },
  { id: 'core', title: '核心主线', badge: '300', desc: '最高业务优先级（仍低于系统保活）' },
]

const XIAN_YI_MODES: Array<{ id: XianYiMode; title: string; desc: string }> = [
  { id: 'auto', title: '综合自动 (auto)', desc: '默认 · 指南+周分+秘籍+冲境综合最大化' },
  { id: 'climb', title: '全力冲境 (climb)', desc: '直接冲击已解锁最高难度' },
  { id: 'farm_week', title: '稳刷周分 (farm_week)', desc: '周分满 10000 后自动停止' },
  { id: 'achievement', title: '图鉴成就 (achievement)', desc: '定向补全天缘与策略/环境图鉴' },
]

function applyXianYiPreset(preset: 'idle' | 'burst') {
  if (preset === 'burst') {
    emit('update:xianYiConfig', {
      ...props.xianYiConfig,
      priority: 'high',
      maxGamesPerRun: 20,
      cooldownMinutes: 1,
      continueAfterWeekCap: true,
    })
  } else {
    emit('update:xianYiConfig', {
      ...props.xianYiConfig,
      priority: 'idle',
      maxGamesPerRun: 6,
      cooldownMinutes: 5,
      continueAfterWeekCap: true,
    })
  }
}

const isInherited = computed(() => {
  switch (props.routineId) {
    case 'phantom_gem_lottery':
      return props.phantomConfig.inherited
    case 'spirit_pool':
      return props.spiritPoolConfig.inherited
    case 'treasure_house':
      return props.treasureConfig.inherited
    case 'master_practice':
      return props.masterPracticeConfig.inherited
    case 'six_realms':
      return props.sixRealmsConfig.inherited
    case 'pilgrimage':
      return props.pilgrimageConfig.inherited
    case 'tomb_artifacts':
      return props.tombArtifactsConfig.inherited
    case 'zhufa_expedition':
      return props.zhufaExpeditionConfig.inherited
    case 'year_vote':
      return props.yearVoteConfig.inherited
    case 'clear_clouds':
      return props.clearCloudsConfig.inherited
    case 'era_super_sport':
      return props.eraSuperSportConfig.inherited
    case 'xian_yi_dao_zheng':
      return props.xianYiConfig.inherited
  }
})

const saveButtonLabel = computed(() => {
  switch (props.routineId) {
    case 'phantom_gem_lottery':
      return '校验并保存多宝山配置'
    case 'spirit_pool':
      return '校验并保存淬炼池配置'
    case 'treasure_house':
      return '校验并保存天帝宝库配置'
    case 'master_practice':
      return '校验并保存宗师修行配置'
    case 'six_realms':
      return '校验并保存六道轮回配置'
    case 'pilgrimage':
      return '校验并保存西天取经配置'
    case 'tomb_artifacts':
      return '校验并保存诸法器冢配置'
    case 'zhufa_expedition':
      return '校验并保存诸法洞天配置'
    case 'year_vote':
      return '校验并保存年度票选配置'
    case 'clear_clouds':
      return '校验并保存拨云见日配置'
    case 'era_super_sport':
      return '校验并保存戮仙易位台配置'
    case 'xian_yi_dao_zheng':
      return '校验并保存仙弈道争配置'
  }
})
</script>

<template>
  <div class="flex flex-col gap-3">
    <!-- 生效范围提示 -->
    <div class="flex flex-wrap items-center justify-between gap-2 text-[11.5px]" style="color: var(--text-muted)">
      <span>
        当前编辑范围：<strong style="color: var(--text-primary)">{{ scopeLabel }}</strong>
        <span v-if="isInherited" class="ml-1.5 px-1.5 py-0.5 rounded text-[10.5px]" style="background: var(--bg-subtle); color: var(--text-secondary)">
          继承全局默认
        </span>
      </span>
      <span class="text-[11px]" style="color: var(--ok)">保存后热重载立即生效 · 严守 0 元宝红线</span>
    </div>

    <!-- 10. 拨云见日探云大奖优先级 -->
    <template v-if="routineId === 'clear_clouds'">
      <div class="text-[12px]" style="color: var(--text-secondary)">
        按点击顺序设置优先选择的「探云大奖」（留空时自动优先当前层最高解锁的限量大奖；每日免费领取 600 活跃度 3 枚探云令并自动探索，绝不购买元宝礼包）：
      </div>
      <div class="flex flex-wrap gap-1.5">
        <button
          v-for="aw in CLEAR_CLOUDS_BIG_AWARDS"
          :key="aw.id"
          type="button"
          class="px-2 py-1 rounded-md border text-[11px] transition-colors cursor-pointer"
          :style="
            clearCloudsConfig.bigAwardIds.includes(aw.id)
              ? { background: 'var(--accent-soft)', borderColor: 'var(--accent-border)', color: 'var(--accent)' }
              : { background: 'var(--bg-surface)', borderColor: 'var(--border)', color: 'var(--text-secondary)' }
          "
          @click="toggleClearCloudsAward(aw.id)"
        >
          <span v-if="clearCloudsConfig.bigAwardIds.includes(aw.id)" class="font-mono-num font-bold mr-1">
            #{{ clearCloudsConfig.bigAwardIds.indexOf(aw.id) + 1 }}
          </span>
          <span>{{ aw.floor }}层·{{ aw.name }}</span>
        </button>
      </div>
      <div v-if="clearCloudsConfig.bigAwardIds.length > 0" class="flex items-center justify-between text-[11px]" style="color: var(--text-muted)">
        <span>已选 {{ clearCloudsConfig.bigAwardIds.length }} 项优先大奖（未解锁或已达上限时自动顺延）</span>
        <button
          type="button"
          class="underline cursor-pointer"
          @click="emit('update:clearCloudsConfig', { ...clearCloudsConfig, bigAwardIds: [] })"
        >
          清空（恢复智能默认）
        </button>
      </div>
    </template>

    <!-- 9. 年度票选·人气伙伴 -->
    <template v-if="routineId === 'year_vote'">
      <div class="text-[12px]" style="color: var(--text-secondary)">
        活动期间每日自动消耗全部免费票数（每日 2 票）投给指定人气伙伴，并自动领取累计 4/8/12/16/20 票奖励（0 元宝）：
      </div>
      <label class="flex flex-col gap-1 text-[11.5px]" style="color: var(--text-secondary)">
        <span>目标人气伙伴名称（支持简写，例如「玲珑」自动匹配候选中的玲珑/圣玲珑/佛玲珑）</span>
        <input
          type="text"
          :value="yearVoteConfig.partnerName"
          placeholder="玲珑"
          class="field-input !min-h-[34px] text-[12px]"
          @input="
            emit('update:yearVoteConfig', {
              ...yearVoteConfig,
              partnerName: ($event.target as HTMLInputElement).value,
            })
          "
        />
      </label>
    </template>

    <!-- 7. 诸法器冢每日免费寻器/招灵 -->
    <template v-if="routineId === 'tomb_artifacts'">
      <div class="text-[12px]" style="color: var(--text-secondary)">
        选择每日免费抽取卡池（仅在每日免费次数 &gt; 0 时单抽，绝不消耗寻缘诀或元宝）：
      </div>
      <div class="grid grid-cols-1 sm:grid-cols-2 gap-2">
        <button
          v-for="opt in TOMB_DRAW_TYPES"
          :key="opt.id"
          type="button"
          class="p-2.5 rounded-lg border text-left transition-colors cursor-pointer"
          :style="
            tombArtifactsConfig.drawType === opt.id
              ? { background: 'var(--accent-soft)', borderColor: 'var(--accent-border)', color: 'var(--accent)' }
              : { background: 'var(--bg-subtle)', borderColor: 'var(--border)', color: 'var(--text-primary)' }
          "
          @click="emit('update:tombArtifactsConfig', { ...tombArtifactsConfig, drawType: opt.id, inherited: false })"
        >
          <div class="text-[12.5px] font-semibold">{{ opt.title }}</div>
          <div class="text-[11px] mt-0.5 opacity-80">{{ opt.desc }}</div>
        </button>
      </div>
    </template>

    <!-- 8. 诸法洞天挑战 -->
    <template v-if="routineId === 'zhufa_expedition'">
      <div class="text-[12px]" style="color: var(--text-secondary)">
        选择诸法洞天（远征洞天）关卡推进方式：
      </div>
      <div class="grid grid-cols-1 gap-2">
        <button
          v-for="opt in ZHUFA_MODES"
          :key="opt.id"
          type="button"
          class="p-2.5 rounded-lg border text-left transition-colors cursor-pointer"
          :style="
            zhufaExpeditionConfig.mode === opt.id
              ? { background: 'var(--accent-soft)', borderColor: 'var(--accent-border)', color: 'var(--accent)' }
              : { background: 'var(--bg-subtle)', borderColor: 'var(--border)', color: 'var(--text-primary)' }
          "
          @click="emit('update:zhufaExpeditionConfig', { ...zhufaExpeditionConfig, mode: opt.id, inherited: false })"
        >
          <div class="text-[12.5px] font-semibold">{{ opt.title }}</div>
          <div class="text-[11px] mt-0.5 opacity-80">{{ opt.desc }}</div>
        </button>
      </div>
      <label class="flex items-center gap-2 text-[12px] pt-1 cursor-pointer" style="color: var(--text-primary)">
        <input
          type="checkbox"
          :checked="zhufaExpeditionConfig.claimChest"
          @change="
            emit('update:zhufaExpeditionConfig', {
              ...zhufaExpeditionConfig,
              claimChest: ($event.target as HTMLInputElement).checked,
              inherited: false,
            })
          "
        />
        <span>通关后自动领取关卡宝箱（消耗体力，体力不足自动跳过，0 元宝）</span>
      </label>
    </template>

    <!-- 1. 多宝山普通寻宝 -->
    <template v-if="routineId === 'phantom_gem_lottery'">
      <div class="text-[12px]" style="color: var(--text-secondary)">
        选择每日普通寻宝目标宝山（仅消耗道源，绝不调用高级/元宝寻宝）：
      </div>
      <div class="grid grid-cols-2 gap-2">
        <button
          v-for="m in MOUNTAINS"
          :key="m.name"
          type="button"
          class="p-2.5 rounded-lg border text-left transition-colors cursor-pointer"
          :style="
            phantomConfig.mountain === m.name
              ? { background: 'var(--accent-soft)', borderColor: 'var(--accent-border)', color: 'var(--accent)' }
              : { background: 'var(--bg-surface)', borderColor: 'var(--border)', color: 'var(--text-primary)' }
          "
          @click="emit('update:phantomConfig', { ...phantomConfig, mountain: m.name })"
        >
          <div class="flex items-center justify-between">
            <span class="text-[13px] font-semibold">{{ m.name }}宝山</span>
            <span class="text-[10.5px] font-mono-num opacity-70">#{{ m.id }}</span>
          </div>
          <div class="text-[11px] mt-0.5 opacity-80">{{ m.desc }}</div>
        </button>
      </div>
    </template>

    <!-- 2. 粗铁淬炼池 -->
    <template v-else-if="routineId === 'spirit_pool'">
      <div class="text-[12px]" style="color: var(--text-secondary)">
        选择一键淬炼产出目标（两种目标均只消耗铜钱，不消耗元宝）：
      </div>
      <div class="grid grid-cols-1 sm:grid-cols-2 gap-2">
        <button
          v-for="t in SPIRIT_TARGETS"
          :key="t.id"
          type="button"
          class="p-2.5 rounded-lg border text-left transition-colors cursor-pointer"
          :style="
            spiritPoolConfig.refineTarget === t.id
              ? { background: 'var(--accent-soft)', borderColor: 'var(--accent-border)', color: 'var(--accent)' }
              : { background: 'var(--bg-surface)', borderColor: 'var(--border)', color: 'var(--text-primary)' }
          "
          @click="emit('update:spiritPoolConfig', { ...spiritPoolConfig, refineTarget: t.id })"
        >
          <div class="text-[13px] font-semibold">{{ t.title }}</div>
          <div class="text-[11px] mt-0.5 opacity-80">{{ t.desc }}</div>
        </button>
      </div>
    </template>

    <!-- 3. 天帝宝库自选 -->
    <template v-else-if="routineId === 'treasure_house'">
      <div class="flex flex-col gap-2">
        <div class="text-[12px] font-medium" style="color: var(--text-primary)">选奖策略模式</div>
        <div class="grid grid-cols-1 sm:grid-cols-3 gap-2">
          <button
            v-for="m in TREASURE_MODES"
            :key="m.id"
            type="button"
            class="p-2 rounded-lg border text-left transition-colors cursor-pointer"
            :style="
              treasureConfig.selectionMode === m.id
                ? { background: 'var(--accent-soft)', borderColor: 'var(--accent-border)', color: 'var(--accent)' }
                : { background: 'var(--bg-surface)', borderColor: 'var(--border)', color: 'var(--text-primary)' }
            "
            @click="emit('update:treasureConfig', { ...treasureConfig, selectionMode: m.id })"
          >
            <div class="text-[12px] font-semibold">{{ m.title }}</div>
            <div class="text-[10.5px] mt-0.5 opacity-80">{{ m.desc }}</div>
          </button>
        </div>
      </div>

      <!-- 单轮最大抽奖次数 -->
      <div class="flex items-center justify-between gap-3 py-1">
        <div>
          <div class="text-[12.5px] font-medium" style="color: var(--text-primary)">单轮最大抽奖次数</div>
          <div class="text-[11px]" style="color: var(--text-muted)">消耗已有宝库钥匙（范围 1～50，默认 10）</div>
        </div>
        <input
          type="number"
          min="1"
          max="50"
          :value="treasureConfig.maxDrawTimes"
          class="field-input !w-24 !min-h-[34px] text-right font-mono-num"
          @input="
            emit('update:treasureConfig', {
              ...treasureConfig,
              maxDrawTimes: Math.min(50, Math.max(1, Number(($event.target as HTMLInputElement).value) || 10)),
            })
          "
        />
      </div>

      <!-- explicit 模式：三档大奖选择器 -->
      <div
        v-if="treasureConfig.selectionMode === 'explicit'"
        class="p-3 rounded-lg border flex flex-col gap-2.5"
        style="background: var(--bg-surface); border-color: var(--border)"
      >
        <div class="text-[12px] font-semibold" style="color: var(--text-primary)">
          固定三档自选大奖
          <span v-if="catalogLoading" class="ml-1.5 text-[11px] font-normal" style="color: var(--text-muted)">(加载奖池字典...)</span>
        </div>

        <label class="flex flex-col gap-1 text-[11.5px]" style="color: var(--text-secondary)">
          <span>一档 · 珍品大奖</span>
          <select
            v-if="awardsForTier(1).length > 0"
            :value="treasureConfig.tier1ItemId"
            class="field-input !min-h-[34px] text-[12px]"
            @change="
              emit('update:treasureConfig', {
                ...treasureConfig,
                tier1ItemId: Number(($event.target as HTMLSelectElement).value) || 50,
              })
            "
          >
            <option
              v-if="!awardsForTier(1).some((a) => a.id === treasureConfig.tier1ItemId)"
              :value="treasureConfig.tier1ItemId"
            >
              当前条目 #{{ treasureConfig.tier1ItemId }}
            </option>
            <option v-for="a in awardsForTier(1)" :key="a.id" :value="a.id">
              #{{ a.id }} · {{ a.name }} ×{{ a.item_num }}
            </option>
          </select>
          <input
            v-else
            type="number"
            min="1"
            :value="treasureConfig.tier1ItemId"
            class="field-input !min-h-[34px] font-mono-num text-[12px]"
            @input="
              emit('update:treasureConfig', {
                ...treasureConfig,
                tier1ItemId: Math.max(1, Number(($event.target as HTMLInputElement).value) || 50),
              })
            "
          />
        </label>

        <label class="flex flex-col gap-1 text-[11.5px]" style="color: var(--text-secondary)">
          <span>二档 · 上品大奖</span>
          <select
            v-if="awardsForTier(2).length > 0"
            :value="treasureConfig.tier2ItemId"
            class="field-input !min-h-[34px] text-[12px]"
            @change="
              emit('update:treasureConfig', {
                ...treasureConfig,
                tier2ItemId: Number(($event.target as HTMLSelectElement).value) || 25,
              })
            "
          >
            <option
              v-if="!awardsForTier(2).some((a) => a.id === treasureConfig.tier2ItemId)"
              :value="treasureConfig.tier2ItemId"
            >
              当前条目 #{{ treasureConfig.tier2ItemId }}
            </option>
            <option v-for="a in awardsForTier(2)" :key="a.id" :value="a.id">
              #{{ a.id }} · {{ a.name }} ×{{ a.item_num }}
            </option>
          </select>
          <input
            v-else
            type="number"
            min="1"
            :value="treasureConfig.tier2ItemId"
            class="field-input !min-h-[34px] font-mono-num text-[12px]"
            @input="
              emit('update:treasureConfig', {
                ...treasureConfig,
                tier2ItemId: Math.max(1, Number(($event.target as HTMLInputElement).value) || 25),
              })
            "
          />
        </label>

        <label class="flex flex-col gap-1 text-[11.5px]" style="color: var(--text-secondary)">
          <span>三档 · 凡品大奖</span>
          <select
            v-if="awardsForTier(3).length > 0"
            :value="treasureConfig.tier3ItemId"
            class="field-input !min-h-[34px] text-[12px]"
            @change="
              emit('update:treasureConfig', {
                ...treasureConfig,
                tier3ItemId: Number(($event.target as HTMLSelectElement).value) || 42,
              })
            "
          >
            <option
              v-if="!awardsForTier(3).some((a) => a.id === treasureConfig.tier3ItemId)"
              :value="treasureConfig.tier3ItemId"
            >
              当前条目 #{{ treasureConfig.tier3ItemId }}
            </option>
            <option v-for="a in awardsForTier(3)" :key="a.id" :value="a.id">
              #{{ a.id }} · {{ a.name }} ×{{ a.item_num }}
            </option>
          </select>
          <input
            v-else
            type="number"
            min="1"
            :value="treasureConfig.tier3ItemId"
            class="field-input !min-h-[34px] font-mono-num text-[12px]"
            @input="
              emit('update:treasureConfig', {
                ...treasureConfig,
                tier3ItemId: Math.max(1, Number(($event.target as HTMLInputElement).value) || 42),
              })
            "
          />
        </label>
      </div>

      <!-- rarity 模式的优先奖励清单 -->
      <div
        v-else-if="treasureConfig.selectionMode === 'rarity'"
        class="p-3 rounded-lg border flex flex-col gap-2"
        style="background: var(--bg-surface); border-color: var(--border)"
      >
        <div class="flex items-center justify-between gap-2">
          <div class="text-[12px] font-semibold" style="color: var(--text-primary)">
            优先奖励清单（可选，按顺序命中当前开放候选即选）
          </div>
          <span class="text-[11px] font-mono-num" style="color: var(--text-muted)">
            已选 {{ treasureConfig.preferAwards.length }} 项
          </span>
        </div>

        <div v-if="treasureConfig.preferAwards.length > 0" class="flex flex-col gap-1.5">
          <div
            v-for="(aid, idx) in treasureConfig.preferAwards"
            :key="aid"
            class="flex items-center justify-between gap-2 px-2.5 py-1.5 rounded-md border text-[12px]"
            style="background: var(--bg-elevated); border-color: var(--border)"
          >
            <span class="truncate" style="color: var(--text-primary)">
              <span class="font-mono-num mr-1.5 opacity-60">{{ idx + 1 }}.</span>{{ formatAwardLabel(aid) }}
            </span>
            <div class="flex items-center gap-1 shrink-0">
              <button
                type="button"
                class="btn-ghost !min-h-[24px] !px-1.5 !text-[11px]"
                :disabled="idx === 0"
                @click="movePreferAward(idx, -1)"
              >↑</button>
              <button
                type="button"
                class="btn-ghost !min-h-[24px] !px-1.5 !text-[11px]"
                :disabled="idx === treasureConfig.preferAwards.length - 1"
                @click="movePreferAward(idx, 1)"
              >↓</button>
              <button
                type="button"
                class="btn-ghost !min-h-[24px] !px-1.5 !text-[11px]"
                style="color: var(--danger)"
                @click="removePreferAward(aid)"
              >✕</button>
            </div>
          </div>
        </div>
        <div v-else class="text-[11.5px]" style="color: var(--text-muted)">
          未配置优先清单时，将按内置高价值稀有度顺序自动挑选三档大奖。
        </div>

        <input
          v-model="preferSearch"
          type="text"
          class="field-input !min-h-[32px] !text-[12px]"
          placeholder="搜索道具名或条目编号以添加（如 鸿蒙紫气 / 血魂石 / 八卦阵）"
        />
        <div v-if="filteredPreferCandidates.length > 0" class="flex flex-wrap gap-1.5 max-h-28 overflow-y-auto pt-0.5">
          <button
            v-for="cand in filteredPreferCandidates"
            :key="cand.id"
            type="button"
            class="px-2 py-1 rounded-md border text-[11px] cursor-pointer transition-colors"
            style="background: var(--bg-elevated); border-color: var(--border); color: var(--text-secondary)"
            @click="addPreferAward(cand.id)"
          >
            + {{ cand.name }} ×{{ cand.item_num }} (#{{ cand.id }})
          </button>
        </div>
      </div>

      <div
        v-else
        class="px-3 py-2 rounded-lg border text-[11.5px]"
        style="background: var(--bg-surface); border-color: var(--border); color: var(--text-secondary)"
      >
        智能需求打分模式会自动采集账号法阵、龙珠、血脉、藏经阁、圣器、兵法与幻兽养成进度，动态选择三档最缺资源。
      </div>
    </template>

    <!-- 4. 宗师修行试炼 -->
    <template v-else-if="routineId === 'master_practice'">
      <!-- 职业修行顺序 -->
      <div class="p-3 rounded-lg border flex flex-col gap-2" style="background: var(--bg-surface); border-color: var(--border)">
        <div class="flex items-center justify-between gap-2">
          <div class="text-[12px] font-semibold" style="color: var(--text-primary)">
            职业修行顺序（practice_order）
          </div>
          <span class="text-[11px]" style="color: var(--text-muted)">
            {{ masterPracticeConfig.practiceOrder.length > 0 ? `已排 ${masterPracticeConfig.practiceOrder.length} 个职业` : '留空 = 仅修主角当前职业' }}
          </span>
        </div>

        <div v-if="masterPracticeConfig.practiceOrder.length > 0" class="flex flex-col gap-1.5">
          <div
            v-for="(jid, idx) in masterPracticeConfig.practiceOrder"
            :key="jid"
            class="flex items-center justify-between gap-2 px-2.5 py-1.5 rounded-md border text-[12px]"
            style="background: var(--bg-elevated); border-color: var(--border)"
          >
            <span style="color: var(--text-primary)">
              <span class="font-mono-num mr-1.5 opacity-60">{{ idx + 1 }}.</span>{{ jobLabel(jid) }}
            </span>
            <div class="flex items-center gap-1">
              <button
                type="button"
                class="btn-ghost !min-h-[24px] !px-1.5 !text-[11px]"
                :disabled="idx === 0"
                @click="movePracticeJob(idx, -1)"
              >↑</button>
              <button
                type="button"
                class="btn-ghost !min-h-[24px] !px-1.5 !text-[11px]"
                :disabled="idx === masterPracticeConfig.practiceOrder.length - 1"
                @click="movePracticeJob(idx, 1)"
              >↓</button>
              <button
                type="button"
                class="btn-ghost !min-h-[24px] !px-1.5 !text-[11px]"
                style="color: var(--danger)"
                @click="removePracticeJob(jid)"
              >✕</button>
            </div>
          </div>
        </div>

        <div v-if="remainingJobs.length > 0" class="flex flex-wrap items-center gap-1.5 pt-0.5">
          <span class="text-[11px]" style="color: var(--text-muted)">点击追加：</span>
          <button
            v-for="j in remainingJobs"
            :key="j.job_id"
            type="button"
            class="px-2 py-1 rounded-md border text-[11.5px] cursor-pointer"
            style="background: var(--bg-elevated); border-color: var(--border); color: var(--text-secondary)"
            @click="addPracticeJob(j.job_id)"
          >
            + {{ j.name }} (#{{ j.job_id }})
          </button>
        </div>
      </div>

      <!-- 次数与星级数值参数 -->
      <div class="grid grid-cols-3 gap-2">
        <label class="flex flex-col gap-1 text-[11px]" style="color: var(--text-secondary)">
          <span>单职业星数上限</span>
          <input
            type="number"
            min="1"
            max="99"
            :value="masterPracticeConfig.maxStarsPerJob"
            class="field-input !min-h-[34px] font-mono-num text-[12px]"
            @input="
              emit('update:masterPracticeConfig', {
                ...masterPracticeConfig,
                maxStarsPerJob: Math.min(99, Math.max(1, Number(($event.target as HTMLInputElement).value) || 30)),
              })
            "
          />
        </label>
        <label class="flex flex-col gap-1 text-[11px]" style="color: var(--text-secondary)">
          <span>每日挑战上限</span>
          <input
            type="number"
            min="1"
            max="10"
            :value="masterPracticeConfig.maxChallengesPerDay"
            class="field-input !min-h-[34px] font-mono-num text-[12px]"
            @input="
              emit('update:masterPracticeConfig', {
                ...masterPracticeConfig,
                maxChallengesPerDay: Math.min(10, Math.max(1, Number(($event.target as HTMLInputElement).value) || 3)),
              })
            "
          />
        </label>
        <label class="flex flex-col gap-1 text-[11px]" style="color: var(--text-secondary)">
          <span>单星失败重试</span>
          <input
            type="number"
            min="0"
            max="10"
            :value="masterPracticeConfig.maxRetriesPerStar"
            class="field-input !min-h-[34px] font-mono-num text-[12px]"
            @input="
              emit('update:masterPracticeConfig', {
                ...masterPracticeConfig,
                maxRetriesPerStar: Math.min(10, Math.max(0, Number(($event.target as HTMLInputElement).value) || 0)),
              })
            "
          />
        </label>
      </div>

      <!-- 4 个策略开关 -->
      <div class="flex flex-col gap-1.5">
        <label class="flex items-center justify-between gap-3 py-1 cursor-pointer">
          <div>
            <div class="text-[12.5px] font-medium" style="color: var(--text-primary)">自动调整为同职业上阵阵容</div>
            <div class="text-[11px]" style="color: var(--text-muted)">下阵异职业伙伴、自动上阵同职业伙伴满足官方限制</div>
          </div>
          <input
            type="checkbox"
            :checked="masterPracticeConfig.autoNormalizeDeploy"
            class="accent-[var(--accent)] w-4 h-4 shrink-0"
            @change="
              emit('update:masterPracticeConfig', {
                ...masterPracticeConfig,
                autoNormalizeDeploy: ($event.target as HTMLInputElement).checked,
              })
            "
          />
        </label>
        <label class="flex items-center justify-between gap-3 py-1 cursor-pointer">
          <div>
            <div class="text-[12.5px] font-medium" style="color: var(--text-primary)">允许切换主角神器绝技以切换职业</div>
            <div class="text-[11px]" style="color: var(--text-muted)">通过官方 Mod 85 切换已激活神器绝技，自动转修其他职业</div>
          </div>
          <input
            type="checkbox"
            :checked="masterPracticeConfig.allowSwitchStunt"
            class="accent-[var(--accent)] w-4 h-4 shrink-0"
            @change="
              emit('update:masterPracticeConfig', {
                ...masterPracticeConfig,
                allowSwitchStunt: ($event.target as HTMLInputElement).checked,
              })
            "
          />
        </label>
        <label class="flex items-center justify-between gap-3 py-1 cursor-pointer">
          <div>
            <div class="text-[12.5px] font-medium" style="color: var(--text-primary)">挑战成功后自动升阶</div>
            <div class="text-[11px]" style="color: var(--text-muted)">星级达标自动触发突破升阶（不消耗元宝）</div>
          </div>
          <input
            type="checkbox"
            :checked="masterPracticeConfig.allowStepUp"
            class="accent-[var(--accent)] w-4 h-4 shrink-0"
            @change="
              emit('update:masterPracticeConfig', {
                ...masterPracticeConfig,
                allowStepUp: ($event.target as HTMLInputElement).checked,
              })
            "
          />
        </label>
        <label class="flex items-center justify-between gap-3 py-1 cursor-pointer">
          <div>
            <div class="text-[12.5px] font-medium" style="color: var(--text-primary)">战败打不过时切换下一可修行职业</div>
            <div class="text-[11px]" style="color: var(--text-muted)">避免卡在当前高星关浪费每日 3 次挑战机会</div>
          </div>
          <input
            type="checkbox"
            :checked="masterPracticeConfig.switchJobOnFailure"
            class="accent-[var(--accent)] w-4 h-4 shrink-0"
            @change="
              emit('update:masterPracticeConfig', {
                ...masterPracticeConfig,
                switchJobOnFailure: ($event.target as HTMLInputElement).checked,
              })
            "
          />
        </label>
      </div>
    </template>

    <!-- 5. 六道轮回挑战 -->
    <template v-else-if="routineId === 'six_realms'">
      <label class="flex items-center justify-between gap-3 py-1 cursor-pointer">
        <div>
          <div class="text-[12.5px] font-medium" style="color: var(--text-primary)">通关后自动免费重置</div>
          <div class="text-[11px]" style="color: var(--text-muted)">仅使用每日免费重置次数，绝不花元宝重置</div>
        </div>
        <input
          type="checkbox"
          :checked="sixRealmsConfig.autoReset"
          class="accent-[var(--accent)] w-4 h-4 shrink-0"
          @change="
            emit('update:sixRealmsConfig', {
              ...sixRealmsConfig,
              autoReset: ($event.target as HTMLInputElement).checked,
            })
          "
        />
      </label>
      <label class="flex items-center justify-between gap-3 py-1 cursor-pointer">
        <div>
          <div class="text-[12.5px] font-medium" style="color: var(--text-primary)">自动卖出蓝色灵件</div>
          <div class="text-[11px]" style="color: var(--text-muted)">默认开启，防止封灵背包被蓝件塞满</div>
        </div>
        <input
          type="checkbox"
          :checked="sixRealmsConfig.autoSellBlue"
          class="accent-[var(--accent)] w-4 h-4 shrink-0"
          @change="
            emit('update:sixRealmsConfig', {
              ...sixRealmsConfig,
              autoSellBlue: ($event.target as HTMLInputElement).checked,
            })
          "
        />
      </label>
      <label class="flex items-center justify-between gap-3 py-1 cursor-pointer">
        <div>
          <div class="text-[12.5px] font-medium" style="color: var(--text-primary)">自动卖出紫色灵件</div>
          <div class="text-[11px]" style="color: var(--text-muted)">默认关闭，如后期已淘汰紫色灵件可开启自动清理</div>
        </div>
        <input
          type="checkbox"
          :checked="sixRealmsConfig.autoSellPurple"
          class="accent-[var(--accent)] w-4 h-4 shrink-0"
          @change="
            emit('update:sixRealmsConfig', {
              ...sixRealmsConfig,
              autoSellPurple: ($event.target as HTMLInputElement).checked,
            })
          "
        />
      </label>
      <div class="flex items-center justify-between gap-3 py-1">
        <div>
          <div class="text-[12.5px] font-medium" style="color: var(--text-primary)">单层战败最大重试次数</div>
          <div class="text-[11px]" style="color: var(--text-muted)">同一层连续战败达到上限后暂停等待战力提升（1～10，默认 3）</div>
        </div>
        <input
          type="number"
          min="1"
          max="10"
          :value="sixRealmsConfig.maxFloorRetries"
          class="field-input !w-24 !min-h-[34px] text-right font-mono-num"
          @input="
            emit('update:sixRealmsConfig', {
              ...sixRealmsConfig,
              maxFloorRetries: Math.min(10, Math.max(1, Number(($event.target as HTMLInputElement).value) || 3)),
            })
          "
        />
      </div>
    </template>

    <!-- 6. 西天取经护送 -->
    <template v-else-if="routineId === 'pilgrimage'">
      <label class="flex items-center justify-between gap-3 py-1 cursor-pointer">
        <div>
          <div class="text-[12.5px] font-medium" style="color: var(--text-primary)">护送巡检后自动免费打劫</div>
          <div class="text-[11px]" style="color: var(--text-muted)">仅使用每日免费打劫次数，自动筛选等级相近队伍</div>
        </div>
        <input
          type="checkbox"
          :checked="pilgrimageConfig.autoRob"
          class="accent-[var(--accent)] w-4 h-4 shrink-0"
          @change="
            emit('update:pilgrimageConfig', {
              ...pilgrimageConfig,
              autoRob: ($event.target as HTMLInputElement).checked,
            })
          "
        />
      </label>

      <div class="grid grid-cols-2 gap-2.5">
        <label class="flex flex-col gap-1 text-[11.5px]" style="color: var(--text-secondary)">
          <span>单轮最多打劫次数 (1～5)</span>
          <input
            type="number"
            min="1"
            max="5"
            :disabled="!pilgrimageConfig.autoRob"
            :value="pilgrimageConfig.maxRobAttempts"
            class="field-input !min-h-[34px] font-mono-num text-[12px]"
            @input="
              emit('update:pilgrimageConfig', {
                ...pilgrimageConfig,
                maxRobAttempts: Math.min(5, Math.max(1, Number(($event.target as HTMLInputElement).value) || 5)),
              })
            "
          />
        </label>
        <label class="flex flex-col gap-1 text-[11.5px]" style="color: var(--text-secondary)">
          <span>单轮探测队伍上限 (1～50)</span>
          <input
            type="number"
            min="1"
            max="50"
            :disabled="!pilgrimageConfig.autoRob"
            :value="pilgrimageConfig.maxProbeTargets"
            class="field-input !min-h-[34px] font-mono-num text-[12px]"
            @input="
              emit('update:pilgrimageConfig', {
                ...pilgrimageConfig,
                maxProbeTargets: Math.min(50, Math.max(1, Number(($event.target as HTMLInputElement).value) || 8)),
              })
            "
          />
        </label>
      </div>

      <div class="flex flex-col gap-1.5">
        <div class="text-[12px] font-medium" style="color: var(--text-primary)">圣域取经回退策略</div>
        <div class="grid grid-cols-1 sm:grid-cols-3 gap-2">
          <button
            v-for="m in SAINT_AREA_MODES"
            :key="m.id"
            type="button"
            class="p-2 rounded-lg border text-left transition-colors cursor-pointer"
            :style="
              pilgrimageConfig.saintAreaMode === m.id
                ? { background: 'var(--accent-soft)', borderColor: 'var(--accent-border)', color: 'var(--accent)' }
                : { background: 'var(--bg-surface)', borderColor: 'var(--border)', color: 'var(--text-primary)' }
            "
            @click="emit('update:pilgrimageConfig', { ...pilgrimageConfig, saintAreaMode: m.id })"
          >
            <div class="text-[12px] font-semibold">{{ m.title }}</div>
            <div class="text-[10.5px] mt-0.5 opacity-80">{{ m.desc }}</div>
          </button>
        </div>
      </div>
    </template>


    <!-- ── 戮仙易位台配置 ── -->
    <template v-else-if="routineId === 'era_super_sport'">
      <div class="flex flex-col gap-1.5">
        <div class="text-[12px] font-medium" style="color: var(--text-primary)">易位选对手策略</div>
        <div class="grid grid-cols-1 sm:grid-cols-3 gap-2">
          <button
            v-for="m in ERA_SUPER_SPORT_STRATEGIES"
            :key="m.id"
            type="button"
            class="p-2.5 rounded-lg border text-left transition-colors cursor-pointer"
            :style="
              eraSuperSportConfig.strategy === m.id
                ? { background: 'var(--accent-soft)', borderColor: 'var(--accent-border)', color: 'var(--accent)' }
                : { background: 'var(--bg-surface)', borderColor: 'var(--border)', color: 'var(--text-primary)' }
            "
            @click="emit('update:eraSuperSportConfig', { ...eraSuperSportConfig, strategy: m.id })"
          >
            <div class="text-[12px] font-semibold">{{ m.title }}</div>
            <div class="text-[10.5px] mt-0.5 opacity-80">{{ m.desc }}</div>
          </button>
        </div>
      </div>

      <label
        class="flex items-start gap-2.5 p-2.5 rounded-lg border cursor-pointer"
        style="background: var(--bg-surface); border-color: var(--border)"
      >
        <input
          type="checkbox"
          class="mt-0.5 accent-[var(--accent)]"
          :checked="eraSuperSportConfig.useFreeRefresh"
          @change="
            emit('update:eraSuperSportConfig', {
              ...eraSuperSportConfig,
              useFreeRefresh: ($event.target as HTMLInputElement).checked,
            })
          "
        />
        <div class="flex flex-col gap-0.5">
          <span class="text-[12px] font-medium" style="color: var(--text-primary)">
            自动使用每轮免费刷新对手（最多 2 次 · 0 元宝）
          </span>
          <span class="text-[11px]" style="color: var(--text-secondary)">
            当当前对手均高于自身纪元等级或均已战败时，自动消耗免费刷新次数换一批对手；绝不调用元宝购买挑战次数。
          </span>
        </div>
      </label>
    </template>


    <!-- ── 仙弈道争（自走棋）配置 ── -->
    <template v-else-if="routineId === 'xian_yi_dao_zheng'">
      <div class="flex flex-wrap items-center justify-between gap-2">
        <div class="text-[12px] font-medium" style="color: var(--text-primary)">调度优先级 (priority)</div>
        <div class="flex items-center gap-1.5">
          <button
            type="button"
            class="px-2 py-1 rounded-md border text-[11px] font-medium cursor-pointer transition-colors"
            style="background: var(--bg-surface); border-color: var(--border); color: var(--text-secondary)"
            @click="applyXianYiPreset('idle')"
          >
            日常空闲档 (idle·6局·5分)
          </button>
          <button
            type="button"
            class="px-2 py-1 rounded-md border text-[11px] font-medium cursor-pointer transition-colors"
            style="background: var(--accent-soft); border-color: var(--accent-border); color: var(--accent)"
            @click="applyXianYiPreset('burst')"
          >
            集中冲榜档 (high·20局·1分)
          </button>
        </div>
      </div>

      <div class="grid grid-cols-2 sm:grid-cols-5 gap-2">
        <button
          v-for="p in XIAN_YI_PRIORITIES"
          :key="p.id"
          type="button"
          class="p-2 rounded-lg border text-left transition-colors cursor-pointer"
          :style="
            xianYiConfig.priority === p.id
              ? { background: 'var(--accent-soft)', borderColor: 'var(--accent-border)', color: 'var(--accent)' }
              : { background: 'var(--bg-surface)', borderColor: 'var(--border)', color: 'var(--text-primary)' }
          "
          @click="emit('update:xianYiConfig', { ...xianYiConfig, priority: p.id })"
        >
          <div class="flex items-center justify-between gap-1">
            <span class="text-[12px] font-semibold">{{ p.title }}</span>
            <span class="text-[10.5px] font-mono-num opacity-75">{{ p.badge }}</span>
          </div>
          <div class="text-[10px] mt-0.5 leading-snug opacity-80">{{ p.desc }}</div>
        </button>
      </div>

      <div class="flex items-center justify-between gap-3 py-0.5">
        <div>
          <div class="text-[12px] font-medium" style="color: var(--text-primary)">自定义优先级数值 / 档位</div>
          <div class="text-[10.5px]" style="color: var(--text-muted)">
            支持 idle / low / normal / high / core 或 1～490 数字，保存后热更新生效无需重启
          </div>
        </div>
        <input
          type="text"
          :value="xianYiConfig.priority"
          placeholder="idle / high / 100"
          class="field-input !w-28 !min-h-[34px] text-right font-mono-num"
          @input="
            emit('update:xianYiConfig', {
              ...xianYiConfig,
              priority: ($event.target as HTMLInputElement).value.trim(),
            })
          "
        />
      </div>

      <div class="flex flex-col gap-1.5">
        <div class="text-[12px] font-medium" style="color: var(--text-primary)">对弈目标模式 (mode)</div>
        <div class="grid grid-cols-2 gap-2">
          <button
            v-for="m in XIAN_YI_MODES"
            :key="m.id"
            type="button"
            class="p-2 rounded-lg border text-left transition-colors cursor-pointer"
            :style="
              xianYiConfig.mode === m.id
                ? { background: 'var(--accent-soft)', borderColor: 'var(--accent-border)', color: 'var(--accent)' }
                : { background: 'var(--bg-surface)', borderColor: 'var(--border)', color: 'var(--text-primary)' }
            "
            @click="emit('update:xianYiConfig', { ...xianYiConfig, mode: m.id })"
          >
            <div class="text-[12px] font-semibold">{{ m.title }}</div>
            <div class="text-[10.5px] mt-0.5 opacity-80">{{ m.desc }}</div>
          </button>
        </div>
      </div>

      <div class="grid grid-cols-1 sm:grid-cols-2 gap-2.5">
        <div
          class="flex items-center justify-between gap-2 p-2.5 rounded-lg border"
          style="background: var(--bg-surface); border-color: var(--border)"
        >
          <div>
            <div class="text-[12px] font-medium" style="color: var(--text-primary)">单轮连打局数</div>
            <div class="text-[10.5px]" style="color: var(--text-muted)">1～50 局（空闲 6 / 冲榜 20）</div>
          </div>
          <input
            type="number"
            min="1"
            max="50"
            :value="xianYiConfig.maxGamesPerRun"
            class="field-input !w-20 !min-h-[34px] text-right font-mono-num"
            @input="
              emit('update:xianYiConfig', {
                ...xianYiConfig,
                maxGamesPerRun: Math.min(50, Math.max(1, Number(($event.target as HTMLInputElement).value) || 6)),
              })
            "
          />
        </div>

        <div
          class="flex items-center justify-between gap-2 p-2.5 rounded-lg border"
          style="background: var(--bg-surface); border-color: var(--border)"
        >
          <div>
            <div class="text-[12px] font-medium" style="color: var(--text-primary)">轮间冷却（分钟）</div>
            <div class="text-[10.5px]" style="color: var(--text-muted)">1～120 分钟（空闲 5 / 冲榜 1）</div>
          </div>
          <input
            type="number"
            min="1"
            max="120"
            :value="xianYiConfig.cooldownMinutes"
            class="field-input !w-20 !min-h-[34px] text-right font-mono-num"
            @input="
              emit('update:xianYiConfig', {
                ...xianYiConfig,
                cooldownMinutes: Math.min(120, Math.max(1, Number(($event.target as HTMLInputElement).value) || 5)),
              })
            "
          />
        </div>
      </div>

      <label
        class="flex items-start gap-2.5 p-2.5 rounded-lg border cursor-pointer"
        style="background: var(--bg-surface); border-color: var(--border)"
      >
        <input
          type="checkbox"
          class="mt-0.5 accent-[var(--accent)]"
          :checked="xianYiConfig.continueAfterWeekCap"
          @change="
            emit('update:xianYiConfig', {
              ...xianYiConfig,
              continueAfterWeekCap: ($event.target as HTMLInputElement).checked,
            })
          "
        />
        <div class="flex flex-col gap-0.5">
          <span class="text-[12px] font-medium" style="color: var(--text-primary)">
            周分满 10000 后继续连打冲境 / 秘籍 / 成就
          </span>
          <span class="text-[11px]" style="color: var(--text-secondary)">
            保持 0 元宝红线与零点重置避让窗 (23:58～00:20)；未满 Lv.100 或 54 秘籍节点时也会自动持续对弈。
          </span>
        </div>
      </label>
    </template>

    <!-- 统一保存按钮 -->
    <div class="flex justify-end pt-1">
      <button
        type="button"
        class="btn-primary !min-h-[34px] !text-[12px]"
        :disabled="saving"
        @click="emit('save')"
      >
        <Icon name="check" :size="13" />
        <span>{{ saving ? '保存中...' : saveButtonLabel }}</span>
      </button>
    </div>
  </div>
</template>
