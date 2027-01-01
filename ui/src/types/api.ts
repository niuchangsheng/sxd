export interface HealthResponse {
  status: string
  version: string
  node_name: string
  started_at: string
  uptime_sec: number
  time: string
  roles_total: number
  roles_online: number
  roles_paused?: number
  ingot_alert_count: number
  auth_required: boolean
}

export interface RoleAssets {
  player_id?: number
  level: number
  vip: number
  coins: number
  ingots: number
  health?: number
  max_health?: number
  detail_health?: number
  combat_power?: number
  stamina: number
  max_stamina: number
  extra_stamina?: number
  experience: number
  max_experience: number
  bag_capacity?: number
  bag_used?: number
  bag_total?: number
  town_id: number
  town_map_id?: number
  town_name?: string
  state_source?: number
  is_practicing?: boolean
  ingot_delta_today: number
}

export interface ConnectionHealth {
  conn_generation: number
  conn_age_sec: number
  last_rx_age_sec: number
  passive_disconnects: number
  intentional_reconnects: number
  handshake_failures: number
  stale_probe_triggers: number
  cross_session_active: boolean
  player_state_synced: boolean
  context_switches: number
  control_plane_calls: number
  quarantined_routines: number
  last_disconnect_reason?: string
}

export interface RoutineHealth {
  routine_id: string
  silent_drops: number
  context_resets: number
  control_calls: number
  last_silent_drop?: string
  quarantined_until?: string
  quarantine_reason?: string
}

export interface RoleInfo {
  role_id: string
  role_name: string
  character_name?: string
  server_id: string
  platform?: string
  account_index: number
  state: string
  assets?: RoleAssets
  health?: ConnectionHealth
  routine_health?: RoutineHealth[]
}

export type RoutineRuntimeStatus =
  | 'running'
  | 'completed'
  | 'waiting_next'
  | 'queued'
  | 'waiting_resource'
  | 'cooling'
  | 'not_open'
  | 'ended'
  | 'quarantined'
  | 'disabled'

export interface RoutineProgressItem {
  key?: string
  label: string
  status: 'done' | 'pending' | 'running' | 'skipped' | 'blocked' | 'failed' | string
  detail?: string
}

export interface RoutineProgressInfo {
  status_hint?: string
  summary: string
  items?: RoutineProgressItem[]
  updated_at?: string
}

export interface RoleRoutineStatus {
  role_id: string
  server_id: string
  enabled: boolean
  state: 'Active' | 'Cooling' | 'Disabled' | string
  status?: RoutineRuntimeStatus | string
  reason?: string
  running?: boolean
  last_run_at?: string
  last_duration_ms?: number
  next_run_at?: string
  cooling_until?: string
  run_count?: number
  progress?: RoutineProgressInfo
}

export type RoutineCategoryId =
  | 'welfare'
  | 'shop'
  | 'dungeon'
  | 'homestead'
  | 'growth'
  | 'alliance'
  | 'shanhai'
  | 'era'
  | 'pvp'
  | 'minigame'
  | 'events'
  | 'system'

export type RoutineCadenceId = 'daily' | 'loop' | 'weekly' | 'window' | 'permanent'

export interface RoutineStatus {
  id: string
  name: string
  domain: string
  category?: RoutineCategoryId | string
  cadence?: RoutineCadenceId | string
  window_hint?: string
  schedule: string
  description: string
  enabled: boolean
  state: 'Active' | 'Cooling' | 'Disabled' | string
  status?: RoutineRuntimeStatus | string
  reason?: string
  running?: boolean
  last_run_at?: string
  last_duration_ms?: number
  next_run_at?: string
  cooling_until?: string
  run_count?: number
  progress?: RoutineProgressInfo
  roles?: RoleRoutineStatus[]
}

export interface ShopItemInfo {
  id: number
  item_id: number
  name: string
  sign?: string
  tab: string
  need_vip: number
  item_count: number
  item_num: number
  is_max_limit: boolean
  coin_price: number
  daoyuan_price: number
  yellow_jade_price?: number
  honor_price?: number
  sixvsix_score_price?: number
  price?: number
  price_unit?: string
  ingot_price: number
  ingot_only: boolean
  currency:
    | 'coin'
    | 'daoyuan'
    | 'yellow_jade'
    | 'honor'
    | 'sixvsix_score'
    | 'sheng_hun'
    | 'abyss_score'
    | 'dragon_coin'
    | 'shanhai_stone'
    | 'arena_exploit'
    | 'union_contribute'
    | 'qizhong_canxiang'
    | 'ingot'
    | 'free'
    | string
}

export interface SanitizedAccount {
  index: number
  platform: string
  login_method?: 'password' | 'qq' | 'cookie' | string
  username: string
  has_cookie: boolean
  cookie_hint?: string
  roles: string[]
}

export interface SanitizedConfig {
  config_path?: string
  node_name: string
  host: string
  port: number
  accounts: SanitizedAccount[]
  raw_yaml?: string
}

export interface LogEntry {
  time: string
  timestamp?: string
  level: string
  role_id?: string
  message: string
  attrs?: Record<string, string>
  /** 客户端分配的单调递增稳定渲染键，避免日志滑动窗口截断时整表 DOM 重排 */
  _seq?: number
}

export interface NodeSnapshotResponse {
  health: HealthResponse
  roles: RoleInfo[]
  ingot_audit?: IngotAuditSummary
}

export type PowerMode = 'balanced' | 'eco' | 'realtime'

export interface IngotRecord {
  time: string
  role_id: string
  before: number
  after: number
  delta: number
  alert: boolean
}

export interface IngotAuditSummary {
  alert_count: number
  today_date: string
  today_delta: Record<string, number>
  records: IngotRecord[]
}

export interface ServerEvent<T = unknown> {
  id: number
  type: string
  time: string
  role_id?: string
  data?: T
}

export interface NodeProfile {
  id: string
  label: string
  /** 空字符串代表当前页面同源节点 */
  baseUrl: string
  token: string
  builtin?: boolean
}

export interface NodeRuntimeState {
  profile: NodeProfile
  status: 'unknown' | 'online' | 'unauthorized' | 'offline'
  latencyMs: number | null
  lastError: string
  lastSyncAt: number | null
  sseConnected: boolean
  health: HealthResponse | null
  roles: RoleInfo[]
  ingotAudit: IngotAuditSummary | null
}

export type NavTab = 'dashboard' | 'hero' | 'resources' | 'routines' | 'config' | 'logs' | 'settings'

export interface XindongCaptchaChallenge {
  session_id: string
  image_data_url: string
}

export interface XindongQQQRChallenge {
  session_id: string
  qr_image_data_url: string
  expires_in_sec: number
}

export interface XindongQQQRPollResponse {
  status: 'waiting' | 'scanned' | 'success' | 'expired' | 'rejected' | string
  message: string
  qq_nickname?: string
  account_index: number
}

export interface LocalEngineStatus {
  running: boolean
  addr?: string
  base_url?: string
  token?: string
  data_dir?: string
  config_path?: string
  last_error?: string
}

export interface DesktopInfo {
  platform: 'macos' | 'windows' | 'linux' | string
  version: string
  portable: boolean
  data_dir: string
  config_path: string
  autostart_supported: boolean
  autostart_enabled: boolean
  local_engine: LocalEngineStatus
}

export interface AndroidInfo {
  platform: 'android'
  version: string
  sdk_int: number
  ignoring_battery_optimizations: boolean
  notification_permission_granted: boolean
  power_save_mode?: boolean
  qr_scan_supported?: boolean
  qr_image_actions_supported?: boolean
  local_engine: LocalEngineStatus
}

export interface BagItemInfo {
  player_item_id: number
  item_id: number
  grid_id: number
  quantity: number
  item_type: number
  name: string
  type_id: number
  quality: number
  require_level: number
  price: number
  ingot: number
  description?: string
  category: 'gift' | 'equipment' | 'scroll' | 'consumable' | 'material' | 'other' | string
  is_gift_pack: boolean
  one_key_openable?: boolean
  sellable: boolean
}

export interface RoleBagSnapshot {
  role_id: string
  character_name?: string
  pack_capacity: number
  pack_used: number
  pack_free: number
  pack_items: BagItemInfo[]
  warehouse_capacity: number
  warehouse_items: BagItemInfo[]
  synced_at: string
}

export interface BagActionResult {
  ok: boolean
  action: 'use_gift' | 'sell' | string
  grid_id: number
  item_id: number
  item_name: string
  result_code: number
  message: string
  bag?: RoleBagSnapshot
}

export interface BagBatchOpenReward {
  item_id: number
  name: string
  quantity: number
}

export interface BagBatchOpenResult {
  ok: boolean
  result_code: number
  opened_count: number
  opened_gifts?: string[]
  rewards?: BagBatchOpenReward[]
  message: string
  bag?: RoleBagSnapshot
}

export interface JewelLevelInfo {
  level: number
  item_id: number
  name: string
  count: number
  material_id: number
  material_num: number
  coin_per_make: number
  max_single_make: number
}

export interface RoleJewelSnapshot {
  role_id: string
  character_name?: string
  coins: number
  jewel_scrap: number
  free_times: number
  coin_per_make: number
  levels: JewelLevelInfo[]
  synced_at: string
}

export interface JewelMakeRequest {
  mode: 'single' | 'cascade'
  target_level?: number
  count?: number
  to_level?: number
  include_scrap?: boolean
  max_coins?: number
}

export interface JewelMakeStepReport {
  level: number
  item_id: number
  name: string
  count: number
  est_coins: number
  result_code: number
}

export interface JewelMakeResult {
  ok: boolean
  mode: string
  total_made: number
  est_coins: number
  steps?: JewelMakeStepReport[]
  stop_reason?: string
  message: string
  snapshot?: RoleJewelSnapshot
}

export interface RoleStuntInfo {
  id: number
  name: string
  short_name?: string
  description: string
}

export interface RoleSuperNaturalInfo {
  id: number
  name: string
  level?: number
  description: string
}

export interface RoleAttrItem {
  attr_id: number
  seq: number
  name: string
  short_name?: string
  desc?: string
  show_type: number
  add_type: number
  total_val: number
  base_val: number
  extra_val: number
  total_text: string
  base_text: string
  extra_text: string
}

export interface RoleAttrCategoryGroup {
  id: number
  name: string
  sign: string
  show_type: number
  attrs: RoleAttrItem[]
}

export interface RolePartnerSummary {
  player_role_id: number
  game_role_id: number
  name: string
  level: number
  job_id: number
  job_name: string
  is_main: boolean
  deploy_state: 'active' | 'replace' | 'idle' | string
  wuli: number
  jueji: number
  fashu: number
  fate_power: number
}

export interface RoleDetailSnapshot {
  role_id: string
  character_name: string
  player_id: number
  main_player_role_id: number
  selected_player_role_id: number
  is_main_role: boolean
  partner_name: string
  game_role_id: number
  job_id: number
  job_name: string
  level: number
  vip: number
  become_immortal_level: number
  immortal_realm_name?: string
  faction_name?: string
  sport_ranking: number
  fame: number
  flower_count: number
  exp: number
  exp_max: number
  wuli: number
  jueji: number
  fashu: number
  fate_power: number
  combat_power?: number
  artifact_level: number
  artifact_stage: number
  is_pass: boolean
  stunt?: RoleStuntInfo
  supernaturals: RoleSuperNaturalInfo[]
  categories: RoleAttrCategoryGroup[]
  partners: RolePartnerSummary[]
  synced_at: string
  from_cache?: boolean
  cached_at?: string
  expires_at?: string
  cache_ttl_sec?: number
}

export interface RoleDetailHistoryRecord {
  id: string
  role_id: string
  label: string
  kind: 'auto' | 'manual' | string
  captured_at: string
  snapshot: RoleDetailSnapshot
}

export interface RoleResourceWallet {
  level: number
  vip: number
  coins: number
  ingots: number
  stamina: number
  max_stamina: number
  extra_stamina: number
  state_source: number
}

export interface RoleResourceCategorySummary {
  type: number
  name: string
  total_count: number
  open_count: number
  owned_count: number
}

export interface RoleResourceItem {
  item_id: number
  name: string
  type: number
  category_name: string
  sort: number
  quantity: number
  is_fun_open: boolean
  unlock_hint?: string
  quality: number
  description?: string
}

export interface RoleResourcesSnapshot {
  role_id: string
  character_name: string
  wallet: RoleResourceWallet
  categories: RoleResourceCategorySummary[]
  items: RoleResourceItem[]
  total_count: number
  open_count: number
  owned_count: number
  synced_at: string
  from_cache?: boolean
  cached_at?: string
  expires_at?: string
  cache_ttl_sec?: number
}

export interface AnniversaryAwardItem {
  item_id: number
  name: string
  item_num: number
}

export interface AnniversaryCandidate {
  item_id: number
  name: string
  total_award_num: number
  description?: string
}

export interface AnniversaryTier {
  award_type: number
  tier_name: string
  award_times: number
  selected_item_id: number
  selected_item_name?: string
  now_award_num: number
  total_award_num: number
  candidates: AnniversaryCandidate[]
}

export interface AnniversaryScrapOption {
  scrap_item_id: number
  item_name: string
  role_id: number
  num: number
  limit_num: number
  is_have_role: boolean
}

export interface AnniversaryTotalAward {
  award_times_id: number
  sign_times: number
  is_get: boolean
  can_get: boolean
  awards: AnniversaryAwardItem[]
}

export interface AnniversarySignedDay {
  signed_in_date: number
  awards: AnniversaryAwardItem[]
}

export interface AnniversarySignInSnapshot {
  role_id: string
  character_name?: string
  open: boolean
  started: boolean
  total_signed_in_count: number
  repair_sign_in_count: number
  choose_scrap_item_id: number
  choose_scrap_item_name?: string
  needs_scrap_selection: boolean
  scrap_options: AnniversaryScrapOption[]
  tiers: AnniversaryTier[]
  total_awards: AnniversaryTotalAward[]
  signed_in_days: AnniversarySignedDay[]
  synced_at: string
}

export interface AnniversaryActionResult {
  ok: boolean
  message: string
  snapshot?: AnniversarySignInSnapshot
}

export type ThreeWorldPriorityMode = 'max_elements' | 'manual' | 'off'
export type ThreeWorldElementKey = '' | 'jin' | 'mu' | 'shui' | 'huo' | 'tu'

export interface ThreeWorldTown {
  town_id: number
  name: string
  tier_name: string
  town_type: number
  room_num: number
  room_limit: number
  capacity: number
  jin: number
  mu: number
  shui: number
  huo: number
  tu: number
  element_sum: number
  elements_text: string
  is_unlock: boolean
  seq: number
  recommended_rank: number
}

export interface ThreeWorldSnapshot {
  role_id: string
  character_name?: string
  function_open: boolean
  open: boolean
  status: number
  status_text: string
  field_id: number
  next_time: number
  next_time_text?: string
  next_refine: number
  next_refine_text?: string
  current_town_id: number
  current_town_name?: string
  current_room_id: number
  refine_times: number
  refine_max: number
  week_num: number
  week_max: number
  current_priorities: number[]
  recommended_priorities: number[]
  towns: ThreeWorldTown[]
  catalog: ThreeWorldTown[]
  synced_at: string
}

export interface ThreeWorldSaveRequest {
  mode: 'auto' | 'manual'
  prefer_element?: ThreeWorldElementKey
  town_ids?: number[]
  trigger_now?: boolean
}

export interface ThreeWorldActionResult {
  ok: boolean
  message: string
  snapshot?: ThreeWorldSnapshot
}

export interface TreasureHouseAwardMeta {
  id: number
  item_id: number
  name: string
  item_num: number
  quality: number // 1=一档珍品, 2=二档上品, 3=三档凡品
  award_type: number
  sort: number
  description?: string
}

export interface MasterPracticeJobMeta {
  job_id: number
  name: string
}

export interface RoutineStrategyCatalog {
  treasure_house_awards: TreasureHouseAwardMeta[]
  master_practice_jobs: MasterPracticeJobMeta[]
}

export interface CultivationMetric {
  label: string
  value: string
  hint?: string
  tone?: 'ok' | 'accent' | 'warn' | 'muted' | string
}

export interface CultivationAttrPill {
  text: string
  sub_text?: string
  color?: 'white' | 'green' | 'blue' | 'purple' | 'gold' | 'orange' | 'red' | 'muted' | string
  color_label?: string
  is_max?: boolean
  highlight?: boolean
  badge?: string
  hint?: string
}

export interface CultivationSubSection {
  title: string
  badge?: string
  summary?: string
  layout?: 'tiles' | string
  pills?: CultivationAttrPill[]
}

export interface CultivationItem {
  title: string
  subtitle?: string
  badge?: string
  detail?: string
  base_attrs_label?: string
  base_attrs?: string[]
  attrs?: string[]
  attr_pills_label?: string
  attr_pills?: CultivationAttrPill[]
  attr_pills_empty_hint?: string
  tone?: 'ok' | 'accent' | 'warn' | 'muted' | string
  quality?: number
}

export interface CultivationModuleCard {
  key: string
  name: string
  group: 'equip' | 'inner' | 'advanced' | 'main_exclusive' | 'team' | string
  status: 'ok' | 'not_open' | 'unavailable' | string
  badge?: string
  summary: string
  metrics?: CultivationMetric[]
  sub_sections?: CultivationSubSection[]
  items?: CultivationItem[]
  note?: string
}

export interface RoleCultivationSnapshot {
  role_id: string
  character_name: string
  player_id: number
  main_player_role_id: number
  selected_player_role_id: number
  is_main_role: boolean
  partner_name: string
  game_role_id: number
  job_name: string
  level: number
  partners: RolePartnerSummary[]
  modules: CultivationModuleCard[]
  synced_at: string
  from_cache?: boolean
  cached_at?: string
  expires_at?: string
  cache_ttl_sec?: number
}

export interface RoleTeamSystemsSnapshot {
  role_id: string
  character_name: string
  player_id: number
  level: number
  modules: CultivationModuleCard[]
  synced_at: string
  from_cache?: boolean
  cached_at?: string
  expires_at?: string
  cache_ttl_sec?: number
}


export interface DevilExpeditionMaterial {
  name: string
  total: number
  week: number
  week_max: number
  capped: boolean
}

export interface DevilExpeditionSoul {
  role_id: number
  role_name: string
  total: number
  week: number
  week_max: number
  capped: boolean
}

export interface DevilExpeditionSnapshot {
  role_id: string
  character_name?: string
  activity_open: boolean
  panel_ok: boolean
  panel_cached?: boolean
  panel_result: number
  status_text: string
  tumoling_num: number
  tumoling_source: string
  tumoling_cost: number
  panel_tumoling_num: number
  fast_times: number
  left_join: number
  yinyang: DevilExpeditionMaterial
  hermit: DevilExpeditionMaterial
  monster_god_total: number
  monster_god_week: number
  monster_god_week_max: number
  monster_god_capped: boolean
  monster_gods: DevilExpeditionSoul[]
  synced_at: string
}
