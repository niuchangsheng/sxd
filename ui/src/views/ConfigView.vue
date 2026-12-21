<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import Icon from '@/components/Icon.vue'
import { formatNumber, formatPlatform, formatRoleState } from '@/lib/format'
import {
  ALL_ALLOWED_CURRENCIES,
  CURRENCY_META,
  applyShopConfigToYaml,
  applyShuilingConfigToYaml,
  extractShopConfigFromYaml,
  extractShuilingConfigFromYaml,
  type AllowedCurrency,
} from '@/lib/shopYaml'
import {
  isAndroidQrImageActionsSupported,
  saveQrAndOpenQQOnAndroid,
  saveQrToGalleryOnAndroid,
  sendQrToQQOnAndroid,
  showAndroidQrImageMenu,
} from '@/stores/android'
import { activeNode, activeNodeId, getClientForNode, refreshNode } from '@/stores/nodes'
import { pushToast } from '@/stores/toast'
import type { RoleInfo, SanitizedAccount, SanitizedConfig, ShopItemInfo } from '@/types/api'

type SubTab = 'accounts' | 'shop' | 'yaml'

const subTab = ref<SubTab>('accounts')
const loadingConfig = ref(false)
const configData = ref<SanitizedConfig | null>(null)
const yamlDraft = ref('')
const yamlError = ref('')
const validating = ref(false)
const savingYaml = ref(false)

// 账号 Cookie 更新抽屉 + 纯 Go 心动官方验证码登录 + QQ 互联扫码登录
const editingAccountIndex = ref<number | null>(null)
const cookieInput = ref('')
const pushingCookie = ref(false)

const xdLoginIndex = ref<number | null>(null)
const xdSessionId = ref('')
const xdCaptchaImg = ref('')
const xdLoadingCaptcha = ref(false)
const xdSubmitting = ref(false)
const xdUsername = ref('')
const xdPassword = ref('')
const xdCaptchaCode = ref('')
const xdError = ref('')

// QQ 快捷登录（QQ 互联 OAuth 2.0 官方扫码）
const qqLoginIndex = ref<number | null>(null)
const qqSessionId = ref('')
const qqQrImg = ref('')
const qqLoadingQr = ref(false)
const qqStatus = ref<'idle' | 'waiting' | 'scanned' | 'success' | 'expired' | 'rejected' | 'error'>('idle')
const qqStatusMsg = ref('')
const qqNickname = ref('')
const supportsAndroidQrActions = computed(() => isAndroidQrImageActionsSupported())
let qqPollTimer: number | null = null
let qqPollingInFlight = false
let qqPollErrorStreak = 0
let qqTouchHoldTimer: number | null = null
let qqTouchStartX = 0
let qqTouchStartY = 0

// 商店配置器状态
const shopItems = ref<ShopItemInfo[]>([])
const loadingShop = ref(false)
const shopQuery = ref('')
const shopTabFilter = ref<string>('all')
const shopCurrencyFilter = ref<'all' | AllowedCurrency | 'ingot'>('all')
const shopScope = ref<string>('') // '' = 全局, else server_id
const selectedCurrencies = ref<AllowedCurrency[]>(['coin', 'daoyuan'])
const selectedShopItemIds = ref<number[]>([])
const customItemIdInput = ref('')
const savingShop = ref(false)

// 水灵邀约赠礼（黄玉牌可选）配置状态
const shuilingAllowYellowJade = ref(false)
const shuilingMaxFavorability = ref(800)
const shuilingReserveYellowJade = ref(0)
const savingShuiling = ref(false)

const SHOP_TABS = [
  'all',
  '普通',
  'VIP2',
  'VIP5',
  'VIP8',
  '限购商城',
  '云游商店',
  '琳琅阁',
  '圣域竞技场',
  '界渊商店',
  '无尽龙域',
  '山海商店',
  '荣誉商店',
  '仙盟功勋',
  '群盟会商店',
  '仙盟商店',
  '圣盟商店',
]

function addCustomShopItemId() {
  const raw = customItemIdInput.value.trim()
  if (!raw) return
  const parts = raw.split(/[\s,，]+/)
  let added = 0
  for (const part of parts) {
    const n = Number(part)
    if (Number.isInteger(n) && n > 0 && !selectedShopItemIds.value.includes(n)) {
      selectedShopItemIds.value.push(n)
      added++
    }
  }
  if (added > 0) {
    customItemIdInput.value = ''
    pushToast(`已添加 ${added} 个自定义道具 ID 到清单`, 'ok')
  } else {
    pushToast('请输入有效的正整数 item_id（支持逗号分隔）', 'warn')
  }
}

const parsedShop = computed(() => extractShopConfigFromYaml(yamlDraft.value))
const parsedShuiling = computed(() => extractShuilingConfigFromYaml(yamlDraft.value))

const activeShopScopeMeta = computed(() =>
  shopScope.value ? parsedShop.value.byServer[shopScope.value] : parsedShop.value.global,
)

const activeShuilingScopeMeta = computed(() =>
  shopScope.value ? parsedShuiling.value.byServer[shopScope.value] : parsedShuiling.value.global,
)

function syncShopStateFromYaml() {
  const parsed = parsedShop.value
  if (shopScope.value && !parsed.servers.includes(shopScope.value)) {
    shopScope.value = ''
  }
  const active = shopScope.value ? parsed.byServer[shopScope.value] : parsed.global
  if (active) {
    selectedCurrencies.value = [...active.allowedCurrencies]
    selectedShopItemIds.value = [...active.items]
  }
  const sl = shopScope.value ? parsedShuiling.value.byServer[shopScope.value] : parsedShuiling.value.global
  if (sl) {
    shuilingAllowYellowJade.value = sl.allowYellowJade
    shuilingMaxFavorability.value = sl.maxFavorability
    shuilingReserveYellowJade.value = sl.reserveYellowJade
  }
}

async function saveShuilingConfig() {
  savingShuiling.value = true
  try {
    const nextYaml = applyShuilingConfigToYaml(yamlDraft.value, shopScope.value, {
      allowYellowJade: shuilingAllowYellowJade.value,
      maxFavorability: shuilingMaxFavorability.value,
      reserveYellowJade: shuilingReserveYellowJade.value,
    })
    const cli = getClientForNode(activeNodeId.value)
    const check = await cli.validateConfig(nextYaml)
    if (!check.valid) {
      pushToast(check.error || '配置校验未通过', 'danger', 5000)
      return
    }
    await cli.saveConfig(nextYaml)
    yamlDraft.value = nextYaml
    const scopeLabel = shopScope.value ? `区服 ${shopScope.value}` : '全局默认'
    pushToast(
      `已保存「${scopeLabel}」水灵邀约赠礼策略（黄玉牌${shuilingAllowYellowJade.value ? '已开启' : '已关闭'}）并热重载生效`,
      'ok',
      4000,
    )
    void refreshNode(activeNodeId.value)
  } catch (err) {
    pushToast(err instanceof Error ? err.message : '保存水灵赠礼配置失败', 'danger')
  } finally {
    savingShuiling.value = false
  }
}

function toggleCurrency(cur: AllowedCurrency) {
  const idx = selectedCurrencies.value.indexOf(cur)
  if (idx >= 0) {
    selectedCurrencies.value.splice(idx, 1)
  } else {
    selectedCurrencies.value.push(cur)
  }
}

function currencyPillStyle(cur: AllowedCurrency, active: boolean): Record<string, string> {
  if (!active) {
    return {
      background: 'var(--bg-surface)',
      borderColor: 'var(--border-strong)',
      color: 'var(--text-secondary)',
    }
  }
  if (cur === 'coin') {
    return { background: 'var(--ok-soft)', borderColor: 'var(--ok-border)', color: 'var(--ok)' }
  }
  if (cur === 'daoyuan') {
    return { background: 'var(--info-soft)', borderColor: 'var(--info-border)', color: 'var(--info)' }
  }
  if (cur === 'yellow_jade') {
    return { background: 'var(--warn-soft)', borderColor: 'var(--warn-border)', color: 'var(--warn)' }
  }
  return { background: 'var(--accent-soft)', borderColor: 'var(--accent-border)', color: 'var(--accent)' }
}

function currencyDisabledHint(it: ShopItemInfo): string {
  if (it.ingot_only || !selectedShopItemIds.value.includes(it.item_id)) return ''
  const cur = it.currency as AllowedCurrency
  if (ALL_ALLOWED_CURRENCIES.includes(cur) && !selectedCurrencies.value.includes(cur)) {
    const label = CURRENCY_META[cur]?.label || cur
    return `当前未勾选「${label}」开关，实际执行时将跳过该${it.tab}商品`
  }
  return ''
}

function itemDisplayPrice(it: ShopItemInfo): string {
  if (it.price && it.price > 0) {
    const unit = it.price_unit || CURRENCY_META[it.currency as AllowedCurrency]?.shortLabel || ''
    return `${formatNumber(it.price)} ${unit}`.trim()
  }
  if (it.currency === 'yellow_jade') return `${formatNumber(it.yellow_jade_price || 0)} 黄玉牌`
  if (it.currency === 'honor') return `${formatNumber(it.honor_price || 0)} 功勋`
  if (it.currency === 'sixvsix_score') return `${formatNumber(it.sixvsix_score_price || 0)} 群盟会积分`
  if (it.currency === 'daoyuan') return `${formatNumber(it.daoyuan_price)} 道源`
  if (it.currency === 'coin') return `${formatNumber(it.coin_price)} 铜钱`
  return '免费'
}

watch(shopScope, () => {
  syncShopStateFromYaml()
})

async function loadConfig() {
  if (activeNode.value.status === 'unauthorized') return
  loadingConfig.value = true
  yamlError.value = ''
  try {
    const cfg = await getClientForNode(activeNodeId.value).getConfig()
    configData.value = cfg
    yamlDraft.value = cfg.raw_yaml || ''
    syncShopStateFromYaml()
  } catch (err) {
    pushToast(err instanceof Error ? err.message : '读取节点配置失败', 'danger')
  } finally {
    loadingConfig.value = false
  }
}

async function loadShopCatalog() {
  if (activeNode.value.status === 'unauthorized') return
  loadingShop.value = true
  try {
    shopItems.value = await getClientForNode(activeNodeId.value).searchShopItems('')
  } catch (err) {
    pushToast(err instanceof Error ? err.message : '加载商店字典失败', 'danger')
  } finally {
    loadingShop.value = false
  }
}

watch(activeNodeId, () => {
  editingAccountIndex.value = null
  xdLoginIndex.value = null
  closeQQLoginPanel()
  cookieInput.value = ''
  void loadConfig()
  void loadShopCatalog()
})

onMounted(() => {
  void loadConfig()
  void loadShopCatalog()
  document.addEventListener('visibilitychange', handleQQResumePoll)
  window.addEventListener('focus', handleQQResumePoll)
})

onBeforeUnmount(() => {
  stopQQPolling()
  cancelQQQrTouchHold()
  document.removeEventListener('visibilitychange', handleQQResumePoll)
  window.removeEventListener('focus', handleQQResumePoll)
})

function resolveLoginMethod(acc: SanitizedAccount): 'qq' | 'password' | 'cookie' {
  const m = (acc.login_method || '').toLowerCase()
  if (m === 'qq' || m === 'qq_oauth' || m === 'qq_quick') return 'qq'
  if (m === 'password') return 'password'
  if (m === 'cookie') return 'cookie'
  const plat = (acc.platform || '').toLowerCase()
  if (plat !== 'xindong' && plat !== 'xd') return 'cookie'
  if (/^\d{5,12}$/.test((acc.username || '').trim())) return 'qq'
  return 'password'
}

function isXindongAccount(acc: SanitizedAccount): boolean {
  const p = (acc.platform || '').toLowerCase()
  return p === 'xindong' || p === 'xd'
}

function rolesForAccount(acc: SanitizedAccount): RoleInfo[] {
  return activeNode.value.roles.filter((r) => r.account_index === acc.index)
}

interface ParsedCookiePreview {
  hasA1: boolean
  hasA2: boolean
  normalized: string
  extraCount: number
}

function parseXindongCookieInput(raw: string): ParsedCookiePreview {
  const cleaned = raw.trim().replace(/^cookie\s*:\s*/i, '')
  if (!cleaned) {
    return { hasA1: false, hasA2: false, normalized: '', extraCount: 0 }
  }
  const map = new Map<string, string>()
  for (const part of cleaned.split(/[;\r\n]+/)) {
    const seg = part.trim()
    if (!seg) continue
    const eq = seg.indexOf('=')
    if (eq <= 0) continue
    const k = seg.slice(0, eq).trim()
    const v = seg.slice(eq + 1).trim()
    if (k && v) map.set(k, v)
  }
  const a1 = map.get('A1') || ''
  const a2 = map.get('A2') || ''
  if (a1 && a2) {
    const extraCount = Math.max(0, map.size - 2)
    return {
      hasA1: true,
      hasA2: true,
      normalized: `A1=${a1}; A2=${a2}`,
      extraCount,
    }
  }
  return {
    hasA1: Boolean(a1),
    hasA2: Boolean(a2),
    normalized: cleaned,
    extraCount: 0,
  }
}

const cookiePreview = computed(() => parseXindongCookieInput(cookieInput.value))

const filteredShopItems = computed(() => {
  const kw = shopQuery.value.trim().toLowerCase()
  return shopItems.value.filter((it) => {
    if (shopTabFilter.value !== 'all' && it.tab !== shopTabFilter.value) return false
    if (shopCurrencyFilter.value !== 'all' && it.currency !== shopCurrencyFilter.value) return false
    if (kw) {
      const meta = CURRENCY_META[it.currency as AllowedCurrency]
      const curLabel = meta ? `${it.currency} ${meta.label} ${meta.shortLabel} ${meta.desc}` : 'ingot 元宝'
      const hay = `${it.name} ${it.sign || ''} ${it.tab} ${curLabel} ${it.item_id} ${it.id}`.toLowerCase()
      if (!hay.includes(kw)) return false
    }
    return true
  })
})

const itemNameById = computed(() => {
  const m = new Map<number, string>()
  for (const it of shopItems.value) {
    if (!m.has(it.item_id)) {
      m.set(it.item_id, it.name)
    }
  }
  return m
})

function toggleShopItem(item: ShopItemInfo) {
  if (item.ingot_only) return
  const idx = selectedShopItemIds.value.indexOf(item.item_id)
  if (idx >= 0) {
    selectedShopItemIds.value.splice(idx, 1)
  } else {
    selectedShopItemIds.value.push(item.item_id)
  }
}

function removeSelectedItem(itemId: number) {
  selectedShopItemIds.value = selectedShopItemIds.value.filter((id) => id !== itemId)
}

async function handleSaveShopToYaml() {
  if (!yamlDraft.value.trim()) {
    pushToast('当前节点未提供可写 YAML 配置', 'warn')
    return
  }
  savingShop.value = true
  try {
    const nextYaml = applyShopConfigToYaml(
      yamlDraft.value,
      shopScope.value,
      selectedCurrencies.value,
      selectedShopItemIds.value,
    )
    const client = getClientForNode(activeNodeId.value)
    await client.validateConfig(nextYaml)
    await client.saveConfig(nextYaml)
    yamlDraft.value = nextYaml
    pushToast(
      `已保存${shopScope.value ? `区服 ${shopScope.value}` : '全局'}商店清单与货币策略，并已热重载生效`,
      'ok',
    )
    void loadConfig()
  } catch (err) {
    pushToast(err instanceof Error ? err.message : '保存商店配置失败', 'danger')
  } finally {
    savingShop.value = false
  }
}

function stopQQPolling() {
  if (qqPollTimer !== null) {
    window.clearInterval(qqPollTimer)
    qqPollTimer = null
  }
  qqPollingInFlight = false
  qqPollErrorStreak = 0
}

function handleQQResumePoll() {
  if (document.visibilityState === 'hidden') return
  if (qqLoginIndex.value === null || !qqSessionId.value) return
  if (qqStatus.value !== 'waiting' && qqStatus.value !== 'scanned') return
  void pollQQQrOnce(activeNodeId.value, qqLoginIndex.value)
}

function cancelQQQrTouchHold() {
  if (qqTouchHoldTimer !== null) {
    window.clearTimeout(qqTouchHoldTimer)
    qqTouchHoldTimer = null
  }
}

function handleQQQrTouchStart(ev: TouchEvent) {
  if (!qqQrImg.value || qqLoadingQr.value || !supportsAndroidQrActions.value) return
  if (qqStatus.value === 'expired' || qqStatus.value === 'rejected' || qqStatus.value === 'success') return
  const touch = ev.touches[0]
  if (!touch) return
  qqTouchStartX = touch.clientX
  qqTouchStartY = touch.clientY
  cancelQQQrTouchHold()
  qqTouchHoldTimer = window.setTimeout(() => {
    qqTouchHoldTimer = null
    if (qqQrImg.value) {
      showAndroidQrImageMenu(qqQrImg.value, 'QQ 快捷登录二维码')
    }
  }, 480)
}

function handleQQQrTouchMove(ev: TouchEvent) {
  if (qqTouchHoldTimer === null) return
  const touch = ev.touches[0]
  if (!touch) return
  if (Math.hypot(touch.clientX - qqTouchStartX, touch.clientY - qqTouchStartY) > 14) {
    cancelQQQrTouchHold()
  }
}

function handleQQQrContextMenu(ev: Event) {
  if (!qqQrImg.value || qqLoadingQr.value) return
  if (supportsAndroidQrActions.value) {
    ev.preventDefault()
    showAndroidQrImageMenu(qqQrImg.value, 'QQ 快捷登录二维码')
  }
}

function handleSendQQQr() {
  if (!qqQrImg.value) return
  if (!sendQrToQQOnAndroid(qqQrImg.value)) {
    void downloadQQQrPng()
  }
}

function handleOpenQQScanner() {
  if (!qqQrImg.value) return
  if (!saveQrAndOpenQQOnAndroid(qqQrImg.value)) {
    void downloadQQQrPng()
  }
}

function handleSaveQQQr() {
  if (!qqQrImg.value) return
  if (supportsAndroidQrActions.value) {
    saveQrToGalleryOnAndroid(qqQrImg.value)
    return
  }
  void downloadQQQrPng()
}

function handleOpenQQQrMenu() {
  if (!qqQrImg.value) return
  if (!showAndroidQrImageMenu(qqQrImg.value, 'QQ 快捷登录二维码')) {
    void downloadQQQrPng()
  }
}

async function downloadQQQrPng() {
  if (!qqQrImg.value) return
  try {
    const img = new Image()
    await new Promise<void>((resolve, reject) => {
      img.onload = () => resolve()
      img.onerror = () => reject(new Error('二维码图片加载失败'))
      img.src = qqQrImg.value
    })
    const outSize = 720
    const pad = 60
    const inner = outSize - pad * 2
    const canvas = document.createElement('canvas')
    canvas.width = outSize
    canvas.height = outSize
    const ctx = canvas.getContext('2d')
    let downloadUrl = qqQrImg.value
    if (ctx) {
      ctx.fillStyle = '#FFFFFF'
      ctx.fillRect(0, 0, outSize, outSize)
      ctx.imageSmoothingEnabled = false
      ctx.drawImage(img, pad, pad, inner, inner)
      downloadUrl = canvas.toDataURL('image/png')
    }
    const a = document.createElement('a')
    a.href = downloadUrl
    a.download = `sxd-qq-login-qr-${Date.now()}.png`
    document.body.appendChild(a)
    a.click()
    a.remove()
    pushToast('高清白边二维码已保存，请打开手机 QQ 扫一扫选择该图片', 'ok', 4500)
  } catch (err) {
    pushToast(err instanceof Error ? err.message : '保存二维码失败', 'danger')
  }
}

function closeQQLoginPanel() {
  stopQQPolling()
  cancelQQQrTouchHold()
  qqLoginIndex.value = null
  qqSessionId.value = ''
  qqQrImg.value = ''
  qqStatus.value = 'idle'
  qqStatusMsg.value = ''
  qqNickname.value = ''
}

async function openQQLoginPanel(accountIndex: number) {
  if (qqLoginIndex.value === accountIndex) {
    closeQQLoginPanel()
    return
  }
  editingAccountIndex.value = null
  xdLoginIndex.value = null
  qqLoginIndex.value = accountIndex
  await refreshQQQr(accountIndex)
}

async function refreshQQQr(accountIndex: number) {
  stopQQPolling()
  qqLoadingQr.value = true
  qqStatus.value = 'idle'
  qqStatusMsg.value = '正在拉取 QQ 互联官方二维码...'
  qqQrImg.value = ''
  qqSessionId.value = ''
  qqNickname.value = ''

  try {
    const ch = await getClientForNode(activeNodeId.value).startXindongQQQR()
    if (qqLoginIndex.value !== accountIndex) return
    qqSessionId.value = ch.session_id
    qqQrImg.value = ch.qr_image_data_url
    qqStatus.value = 'waiting'
    qqStatusMsg.value = '请打开手机 QQ 扫描左侧二维码'

    const targetNodeId = activeNodeId.value
    qqPollTimer = window.setInterval(() => {
      void pollQQQrOnce(targetNodeId, accountIndex)
    }, 2000)
  } catch (err) {
    qqStatus.value = 'error'
    qqStatusMsg.value = err instanceof Error ? err.message : '拉取 QQ 二维码失败'
  } finally {
    qqLoadingQr.value = false
  }
}

async function pollQQQrOnce(nodeId: string, accountIndex: number) {
  if (document.visibilityState === 'hidden') {
    return
  }
  if (qqPollingInFlight || !qqSessionId.value || qqLoginIndex.value !== accountIndex || nodeId !== activeNodeId.value) {
    return
  }
  qqPollingInFlight = true
  try {
    const res = await getClientForNode(nodeId).pollXindongQQQR({
      account_index: accountIndex,
      session_id: qqSessionId.value,
    })
    if (qqLoginIndex.value !== accountIndex) return
    qqPollErrorStreak = 0
    qqStatusMsg.value = res.message || ''
    if (res.qq_nickname) {
      qqNickname.value = res.qq_nickname
    }
    if (res.status === 'waiting') {
      qqStatus.value = 'waiting'
    } else if (res.status === 'scanned') {
      qqStatus.value = 'scanned'
    } else if (res.status === 'success') {
      qqStatus.value = 'success'
      stopQQPolling()
      pushToast(
        `账号 #${accountIndex} QQ 快捷登录成功${res.qq_nickname ? ` (${res.qq_nickname})` : ''}，Cookie 已落盘并热重连`,
        'ok',
        6000,
      )
      void loadConfig()
      window.setTimeout(() => void refreshNode(nodeId), 1500)
    } else if (res.status === 'expired') {
      qqStatus.value = 'expired'
      stopQQPolling()
    } else if (res.status === 'rejected') {
      qqStatus.value = 'rejected'
      stopQQPolling()
    }
  } catch (err) {
    // 单手机切到 QQ 扫码再切回时可能遇到短暂的网络挂起，容忍最多 3 次瞬时失败避免误中断轮询
    qqPollErrorStreak++
    if (qqPollErrorStreak >= 3) {
      qqStatus.value = 'error'
      qqStatusMsg.value = err instanceof Error ? err.message : 'QQ 授权换取 Cookie 失败'
      stopQQPolling()
    }
  } finally {
    qqPollingInFlight = false
  }
}

async function openXindongLoginPanel(accountIndex: number, presetUsername: string) {
  if (xdLoginIndex.value === accountIndex) {
    xdLoginIndex.value = null
    return
  }
  editingAccountIndex.value = null
  closeQQLoginPanel()
  xdLoginIndex.value = accountIndex
  xdUsername.value = presetUsername || ''
  xdPassword.value = ''
  xdCaptchaCode.value = ''
  xdError.value = ''
  await refreshXindongCaptcha()
}

async function refreshXindongCaptcha() {
  xdLoadingCaptcha.value = true
  xdError.value = ''
  try {
    const ch = await getClientForNode(activeNodeId.value).startXindongCaptcha()
    xdSessionId.value = ch.session_id
    xdCaptchaImg.value = ch.image_data_url
    xdCaptchaCode.value = ''
  } catch (err) {
    xdError.value = err instanceof Error ? err.message : '获取心动验证码失败'
  } finally {
    xdLoadingCaptcha.value = false
  }
}

async function handleSubmitXindongLogin(accountIndex: number) {
  if (!xdUsername.value.trim() || !xdPassword.value || !xdCaptchaCode.value.trim()) {
    xdError.value = '请完整填写账号、密码与图形验证码'
    return
  }
  xdSubmitting.value = true
  xdError.value = ''
  try {
    await getClientForNode(activeNodeId.value).completeXindongLogin({
      account_index: accountIndex,
      session_id: xdSessionId.value,
      username: xdUsername.value.trim(),
      password: xdPassword.value,
      captcha: xdCaptchaCode.value.trim(),
    })
    pushToast(`账号 #${accountIndex} 心动登录成功，Cookie 已落盘并触发热重连`, 'ok')
    xdPassword.value = ''
    xdCaptchaCode.value = ''
    xdLoginIndex.value = null
    void loadConfig()
    window.setTimeout(() => void refreshNode(activeNodeId.value), 1500)
  } catch (err) {
    xdError.value = err instanceof Error ? err.message : '心动登录失败'
    await refreshXindongCaptcha()
  } finally {
    xdSubmitting.value = false
  }
}

async function handlePushCookie(accountIndex: number) {
  const preview = parseXindongCookieInput(cookieInput.value)
  const payload = preview.normalized.trim()
  if (!payload) {
    pushToast('请先粘贴包含 A1、A2 的心动会话 Cookie', 'warn')
    return
  }
  pushingCookie.value = true
  try {
    await getClientForNode(activeNodeId.value).updateAccountCookie(accountIndex, payload)
    pushToast(
      `账号 #${accountIndex} Cookie 已${preview.extraCount > 0 ? '自动精简提取 A1/A2 并' : ''}写入，正在触发热重连`,
      'ok',
    )
    cookieInput.value = ''
    editingAccountIndex.value = null
    void loadConfig()
    window.setTimeout(() => void refreshNode(activeNodeId.value), 1500)
  } catch (err) {
    pushToast(err instanceof Error ? err.message : '推送 Cookie 失败', 'danger')
  } finally {
    pushingCookie.value = false
  }
}

async function handleValidateYaml() {
  validating.value = true
  yamlError.value = ''
  try {
    await getClientForNode(activeNodeId.value).validateConfig(yamlDraft.value)
    pushToast('YAML 语法与配置结构校验通过', 'ok')
  } catch (err) {
    yamlError.value = err instanceof Error ? err.message : '校验失败'
    pushToast(yamlError.value, 'danger')
  } finally {
    validating.value = false
  }
}

async function handleSaveYaml() {
  savingYaml.value = true
  yamlError.value = ''
  try {
    const client = getClientForNode(activeNodeId.value)
    await client.validateConfig(yamlDraft.value)
    await client.saveConfig(yamlDraft.value)
    pushToast('配置已校验、原子保存并热重载生效（原机密占位符已无损保留）', 'ok')
    await loadConfig()
  } catch (err) {
    yamlError.value = err instanceof Error ? err.message : '保存失败'
    pushToast(yamlError.value, 'danger')
  } finally {
    savingYaml.value = false
  }
}

function handleExportYaml() {
  const blob = new Blob([yamlDraft.value], { type: 'text/yaml;charset=utf-8' })
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = `${configData.value?.node_name || 'sxd-config'}-redacted.yaml`
  a.click()
  URL.revokeObjectURL(url)
}
</script>

<template>
  <div class="flex flex-col gap-4">
    <!-- 顶部二级导航 -->
    <div class="flex flex-col sm:flex-row sm:items-center sm:justify-between gap-2.5">
      <div
        class="w-full sm:w-auto grid grid-cols-3 sm:inline-flex p-1 rounded-lg border"
        style="background: var(--bg-subtle); border-color: var(--border)"
      >
        <button
          v-for="tab in [
            { id: 'accounts', label: '账号与 Cookie', desktopLabel: '账号与登录 Cookie' },
            { id: 'shop', label: '商店配置', desktopLabel: '商店可视化配置' },
            { id: 'yaml', label: '专家 YAML', desktopLabel: '专家 YAML' },
          ]"
          :key="tab.id"
          type="button"
          class="min-h-[34px] px-2 sm:px-3.5 rounded-md text-[12px] sm:text-[13px] font-medium cursor-pointer transition-colors text-center whitespace-nowrap"
          :style="
            subTab === tab.id
              ? { background: 'var(--bg-surface)', color: 'var(--text-primary)' }
              : { background: 'transparent', color: 'var(--text-secondary)' }
          "
          @click="subTab = tab.id as SubTab"
        >
          <span class="sm:hidden">{{ tab.label }}</span>
          <span class="hidden sm:inline">{{ tab.desktopLabel }}</span>
        </button>
      </div>

      <div class="flex items-center justify-between sm:justify-end gap-2 text-[12px]" style="color: var(--text-muted)">
        <span v-if="configData?.config_path" class="font-mono-num hidden md:inline truncate max-w-[320px]">
          {{ configData.config_path }}
        </span>
        <button type="button" class="btn-secondary !min-h-[34px] ml-auto sm:ml-0" :disabled="loadingConfig" @click="void loadConfig()">
          <Icon name="refresh" :size="14" :class="{ 'animate-spin': loadingConfig }" />
          <span>重新读取</span>
        </button>
      </div>
    </div>

    <!-- 1. 账号与登录 Cookie 热更新（按登录方式区分 QQ 快捷登录 / 心动账密登录） -->
    <section v-if="subTab === 'accounts'" class="flex flex-col gap-3">
      <div class="surface-panel p-4 flex flex-col gap-3">
        <div class="flex flex-wrap items-start justify-between gap-2">
          <div>
            <h2 class="text-[15px] font-semibold" style="color: var(--text-primary)">
              账号认证与会话 Cookie 热更新
            </h2>
            <p class="mt-0.5 text-[12px]" style="color: var(--text-secondary)">
              自动区分 <strong>QQ 快捷登录（QQ 互联扫码）</strong> 与 <strong>心动账号密码（官方图形验证码）</strong>；所有密钥在服务端脱敏，更新后无需重启进程，自动作废旧票并重建该账号下全部角色连接。
            </p>
          </div>
        </div>

        <div v-if="!configData || configData.accounts.length === 0" class="p-6 text-center text-[13px]" style="color: var(--text-muted)">
          {{ loadingConfig ? '正在读取账号信息...' : '当前节点未配置任何账号' }}
        </div>

        <div v-else class="flex flex-col gap-3">
          <div
            v-for="acc in configData.accounts"
            :key="acc.index"
            class="p-3.5 rounded-lg border flex flex-col gap-3"
            style="background: var(--bg-elevated); border-color: var(--border)"
          >
            <div class="flex flex-col sm:flex-row sm:items-start sm:justify-between gap-3">
              <div class="w-full sm:flex-1 min-w-0">
                <div class="flex flex-wrap items-center gap-2">
                  <span class="font-mono-num text-[11px] px-1.5 py-0.5 rounded border" style="background: var(--bg-surface); border-color: var(--border); color: var(--text-secondary)">
                    #{{ acc.index }}
                  </span>
                  <span class="font-semibold text-[14px]" style="color: var(--text-primary)">
                    {{ resolveLoginMethod(acc) === 'qq' && acc.username ? `QQ ${acc.username}` : acc.username || '未命名账号' }}
                  </span>
                  <span
                    v-if="resolveLoginMethod(acc) === 'qq'"
                    class="text-[11px] font-medium px-2 py-0.5 rounded border"
                    style="background: var(--accent-soft); border-color: var(--accent-border); color: var(--accent)"
                  >
                    QQ 快捷登录 · 心动互联
                  </span>
                  <span
                    v-else-if="resolveLoginMethod(acc) === 'password'"
                    class="text-[11px] font-medium px-2 py-0.5 rounded border"
                    style="background: var(--bg-subtle); border-color: var(--border-strong); color: var(--text-secondary)"
                  >
                    {{ formatPlatform(acc.platform) }} · 账密登录
                  </span>
                  <span
                    v-else
                    class="text-[11px] px-2 py-0.5 rounded"
                    style="background: var(--bg-subtle); color: var(--text-secondary)"
                  >
                    {{ formatPlatform(acc.platform) }} · 手工 Cookie
                  </span>
                  <span
                    class="text-[11px] font-medium px-2 py-0.5 rounded-full border"
                    :style="
                      acc.has_cookie
                        ? { background: 'var(--ok-soft)', borderColor: 'var(--ok-border)', color: 'var(--ok)' }
                        : { background: 'var(--warn-soft)', borderColor: 'var(--warn-border)', color: 'var(--warn)' }
                    "
                  >
                    {{ acc.has_cookie ? acc.cookie_hint || 'Cookie 已配置' : '未配置 Cookie' }}
                  </span>
                </div>

                <!-- 该账号绑定的实时角色状态 -->
                <div class="mt-2 flex flex-wrap gap-1.5">
                  <template v-if="rolesForAccount(acc).length > 0">
                    <span
                      v-for="r in rolesForAccount(acc)"
                      :key="r.role_id"
                      class="inline-flex items-center gap-1.5 text-[11.5px] px-2 py-0.5 rounded border"
                      style="background: var(--bg-surface); border-color: var(--border); color: var(--text-primary)"
                    >
                      <span
                        class="w-1.5 h-1.5 rounded-full shrink-0"
                        :style="{
                          background:
                            formatRoleState(r.state).tone === 'ok'
                              ? 'var(--ok)'
                              : formatRoleState(r.state).tone === 'warn'
                                ? 'var(--warn)'
                                : 'var(--danger)',
                        }"
                      />
                      <span class="font-medium">{{ r.character_name || r.role_name }}</span>
                      <span class="font-mono-num text-[11px]" style="color: var(--text-muted)">{{ r.server_id }}</span>
                      <span class="text-[10.5px]" style="color: var(--text-muted)">{{ formatRoleState(r.state).label }}</span>
                    </span>
                  </template>
                  <template v-else>
                    <span
                      v-for="r in acc.roles"
                      :key="r"
                      class="font-mono-num text-[11px] px-2 py-0.5 rounded border"
                      style="background: var(--bg-surface); border-color: var(--border); color: var(--text-secondary)"
                    >
                      {{ r }}
                    </span>
                  </template>
                </div>

                <p
                  v-if="resolveLoginMethod(acc) === 'qq'"
                  class="mt-2 text-[11.5px]"
                  style="color: var(--text-muted)"
                >
                  QQ 快捷登录号通过 QQ 互联 OAuth 换取心动 <span class="font-mono-num">A1/A2</span> 会话，不支持心动账密接口；Cookie 过期时可直接用手机 QQ 扫码一键续期。
                </p>
              </div>

              <!-- 针对登录方式的操作按钮组 -->
              <div class="w-full sm:w-auto flex flex-wrap items-center gap-2 sm:shrink-0">
                <!-- QQ 快捷登录号：主操作 = QQ 扫码登录 -->
                <template v-if="resolveLoginMethod(acc) === 'qq'">
                  <button
                    type="button"
                    class="btn-primary !min-h-[34px]"
                    @click="void openQQLoginPanel(acc.index)"
                  >
                    <Icon name="qrcode" :size="14" />
                    <span>{{ qqLoginIndex === acc.index ? '收起 QQ 扫码' : 'QQ 扫码登录' }}</span>
                  </button>
                  <button
                    type="button"
                    class="btn-secondary !min-h-[34px]"
                    @click="
                      closeQQLoginPanel();
                      xdLoginIndex = null;
                      editingAccountIndex = editingAccountIndex === acc.index ? null : acc.index
                    "
                  >
                    <span>{{ editingAccountIndex === acc.index ? '收起' : '粘贴 Cookie' }}</span>
                  </button>
                </template>

                <!-- 心动账密登录号：主操作 = 心动验证码登录，附带 QQ 扫码与手工粘贴 -->
                <template v-else-if="isXindongAccount(acc)">
                  <button
                    type="button"
                    class="btn-primary !min-h-[34px]"
                    @click="void openXindongLoginPanel(acc.index, acc.username)"
                  >
                    <Icon name="key" :size="14" />
                    <span>{{ xdLoginIndex === acc.index ? '收起登录' : '心动验证码登录' }}</span>
                  </button>
                  <button
                    type="button"
                    class="btn-secondary !min-h-[34px]"
                    @click="void openQQLoginPanel(acc.index)"
                  >
                    <Icon name="qrcode" :size="14" />
                    <span>{{ qqLoginIndex === acc.index ? '收起扫码' : 'QQ 扫码' }}</span>
                  </button>
                  <button
                    type="button"
                    class="btn-secondary !min-h-[34px]"
                    @click="
                      closeQQLoginPanel();
                      xdLoginIndex = null;
                      editingAccountIndex = editingAccountIndex === acc.index ? null : acc.index
                    "
                  >
                    <span>{{ editingAccountIndex === acc.index ? '收起' : '粘贴 Cookie' }}</span>
                  </button>
                </template>

                <!-- 其他平台：仅手工粘贴 Cookie -->
                <template v-else>
                  <button
                    type="button"
                    class="btn-primary !min-h-[34px]"
                    @click="editingAccountIndex = editingAccountIndex === acc.index ? null : acc.index"
                  >
                    <span>{{ editingAccountIndex === acc.index ? '收起' : '更新 Cookie' }}</span>
                  </button>
                </template>
              </div>
            </div>

            <!-- QQ 快捷登录（QQ 互联官方扫码面板，独立隔离 CookieJar，不污染浏览器 Cookie） -->
            <div
              v-if="qqLoginIndex === acc.index"
              class="pt-3.5 border-t flex flex-col sm:flex-row items-center sm:items-start gap-4"
              style="border-color: var(--border)"
            >
              <div class="flex flex-col items-center gap-2 shrink-0">
                <div
                  class="w-[172px] h-[172px] rounded-xl border bg-white p-2.5 flex items-center justify-center relative overflow-hidden select-none"
                  style="border-color: var(--border-strong); -webkit-user-select: none; -webkit-touch-callout: none"
                  @touchstart.passive="handleQQQrTouchStart"
                  @touchmove.passive="handleQQQrTouchMove"
                  @touchend="cancelQQQrTouchHold"
                  @touchcancel="cancelQQQrTouchHold"
                  @contextmenu="handleQQQrContextMenu"
                >
                  <img
                    v-if="qqQrImg && !qqLoadingQr"
                    :src="qqQrImg"
                    alt="QQ 互联官方登录二维码"
                    draggable="false"
                    class="w-full h-full object-contain"
                    style="image-rendering: pixelated"
                  />
                  <button
                    v-else
                    type="button"
                    class="w-full h-full flex items-center justify-center text-[12px] text-neutral-500 cursor-pointer"
                    :disabled="qqLoadingQr"
                    @click="void refreshQQQr(acc.index)"
                  >
                    {{ qqLoadingQr ? '生成二维码中...' : '点击获取二维码' }}
                  </button>

                  <!-- 过期/取消/成功遮罩 -->
                  <button
                    v-if="qqStatus === 'expired' || qqStatus === 'rejected' || qqStatus === 'success'"
                    type="button"
                    class="absolute inset-0 flex flex-col items-center justify-center gap-1.5 text-center px-2 cursor-pointer"
                    style="background: rgba(15, 23, 42, 0.78); color: #fff"
                    @click="qqStatus !== 'success' && void refreshQQQr(acc.index)"
                  >
                    <Icon :name="qqStatus === 'success' ? 'check' : 'refresh'" :size="20" />
                    <span class="text-[12px] font-medium">
                      {{
                        qqStatus === 'success'
                          ? '登录成功'
                          : qqStatus === 'expired'
                            ? '已过期，点此刷新'
                            : '已取消，点此重试'
                      }}
                    </span>
                  </button>
                </div>
                <span class="text-[11px] text-center max-w-[180px]" style="color: var(--text-muted)">
                  {{
                    supportsAndroidQrActions
                      ? '长按二维码可发给 QQ、存相册或分享'
                      : '可点击下方按钮保存高清二维码到本地'
                  }}
                </span>
              </div>

              <div class="flex-1 min-w-0 flex flex-col gap-2.5 w-full">
                <div class="flex flex-wrap items-center gap-2">
                  <span class="text-[13.5px] font-semibold" style="color: var(--text-primary)">
                    手机 QQ 扫码快捷登录心动
                  </span>
                  <span
                    class="text-[11px] font-medium px-2 py-0.5 rounded-full border"
                    :style="
                      qqStatus === 'success'
                        ? { background: 'var(--ok-soft)', borderColor: 'var(--ok-border)', color: 'var(--ok)' }
                        : qqStatus === 'scanned'
                          ? { background: 'var(--accent-soft)', borderColor: 'var(--accent-border)', color: 'var(--accent)' }
                          : qqStatus === 'error' || qqStatus === 'expired' || qqStatus === 'rejected'
                            ? { background: 'var(--danger-soft)', borderColor: 'var(--danger-border)', color: 'var(--danger)' }
                            : { background: 'var(--warn-soft)', borderColor: 'var(--warn-border)', color: 'var(--warn)' }
                    "
                  >
                    {{
                      qqStatus === 'waiting'
                        ? '等待扫码'
                        : qqStatus === 'scanned'
                          ? '已扫码 · 请在手机确认'
                          : qqStatus === 'success'
                            ? `已授权${qqNickname ? ` (${qqNickname})` : ''}`
                            : qqStatus === 'expired'
                              ? '二维码已过期'
                              : qqStatus === 'rejected'
                                ? '已取消授权'
                                : qqStatus === 'error'
                                  ? '拉取/授权失败'
                                  : '初始化中'
                    }}
                  </span>
                </div>

                <div
                  v-if="qqStatusMsg"
                  class="px-3 py-2 rounded-lg border text-[12px]"
                  :style="
                    qqStatus === 'error'
                      ? { background: 'var(--danger-soft)', borderColor: 'var(--danger-border)', color: 'var(--danger)' }
                      : qqStatus === 'success'
                        ? { background: 'var(--ok-soft)', borderColor: 'var(--ok-border)', color: 'var(--ok)' }
                        : { background: 'var(--bg-surface)', borderColor: 'var(--border)', color: 'var(--text-secondary)' }
                  "
                >
                  {{ qqStatusMsg }}
                </div>

                <ol class="text-[12px] space-y-1 list-decimal list-inside" style="color: var(--text-secondary)">
                  <li v-if="supportsAndroidQrActions">
                    单手机推荐点下方「<strong>直接发给 QQ 识别</strong>」（选「我的电脑」发送后，点开图片长按「识别图中二维码」）；或点「存相册并开 QQ」后在 QQ 右上角「+」→ 扫一扫 → 相册选第 1 张；
                  </li>
                  <li v-else>
                    打开手机 QQ 右上角「扫一扫」，扫描左侧官方 QQ 互联二维码（单手机可点下方「保存二维码」后在 QQ 扫一扫选择本地图片）；
                  </li>
                  <li>在手机端确认授权登录 <span class="font-mono-num">www.xd.com</span>（心动网络），确认后切回本应用即可自动完成；</li>
                  <li>服务端在独立隔离会话中自动提取 <span class="font-mono-num">A1/A2</span> Cookie 落盘并热重连，<strong>不污染你手机/电脑的浏览器 Cookie</strong>。</li>
                </ol>

                <div class="w-full grid grid-cols-2 sm:flex sm:flex-wrap sm:items-center sm:justify-end gap-2 pt-1">
                  <template v-if="qqQrImg && !qqLoadingQr && qqStatus !== 'expired' && qqStatus !== 'success'">
                    <template v-if="supportsAndroidQrActions">
                      <button
                        type="button"
                        class="btn-primary col-span-2 sm:col-span-1 !min-h-[36px] sm:!min-h-[32px] !text-[12px]"
                        @click="handleSendQQQr()"
                      >
                        <Icon name="qrcode" :size="13" />
                        <span>直接发给 QQ 识别（推荐）</span>
                      </button>
                      <button
                        type="button"
                        class="btn-secondary !min-h-[34px] sm:!min-h-[32px] !text-[12px]"
                        @click="handleOpenQQScanner()"
                      >
                        <span>存相册并开 QQ</span>
                      </button>
                      <button
                        type="button"
                        class="btn-secondary !min-h-[34px] sm:!min-h-[32px] !text-[12px]"
                        @click="handleSaveQQQr()"
                      >
                        <Icon name="download" :size="13" />
                        <span>仅存相册</span>
                      </button>
                      <button
                        type="button"
                        class="btn-secondary !min-h-[34px] sm:!min-h-[32px] !text-[12px]"
                        @click="handleOpenQQQrMenu()"
                      >
                        <span>更多选项</span>
                      </button>
                    </template>
                    <button
                      v-else
                      type="button"
                      class="btn-primary col-span-2 sm:col-span-1 !min-h-[36px] sm:!min-h-[32px] !text-[12px]"
                      @click="handleSaveQQQr()"
                    >
                      <Icon name="download" :size="13" />
                      <span>保存二维码到本地</span>
                    </button>
                  </template>
                  <button
                    type="button"
                    class="btn-secondary !min-h-[34px] sm:!min-h-[32px] !text-[12px]"
                    :disabled="qqLoadingQr"
                    @click="void refreshQQQr(acc.index)"
                  >
                    <Icon name="refresh" :size="13" :class="{ 'animate-spin': qqLoadingQr }" />
                    <span>刷新二维码</span>
                  </button>
                  <button
                    type="button"
                    class="btn-ghost col-span-2 sm:col-span-1 !min-h-[32px] !text-[12px]"
                    @click="closeQQLoginPanel()"
                  >
                    关闭
                  </button>
                </div>
              </div>
            </div>

            <!-- 纯 Go 心动官方验证码登录面板（仅账密登录号） -->
            <form
              v-if="xdLoginIndex === acc.index"
              class="pt-3 border-t flex flex-col gap-3"
              style="border-color: var(--border)"
              @submit.prevent="handleSubmitXindongLogin(acc.index)"
            >
              <div class="text-[12px]" style="color: var(--text-secondary)">
                由节点直连 <span class="font-mono-num">www.xd.com</span> 拉取官方图形验证码，登录后自动提取 <span class="font-mono-num">A1/A2</span> Cookie 并热重连所有区服（无需 Python）。
              </div>
              <div class="grid grid-cols-1 sm:grid-cols-3 gap-2.5">
                <div>
                  <label class="block text-[12px] mb-1" style="color: var(--text-secondary)">心动账号</label>
                  <input v-model="xdUsername" type="text" class="field-input" autocomplete="username" placeholder="用户名 / 邮箱 / 手机" />
                </div>
                <div>
                  <label class="block text-[12px] mb-1" style="color: var(--text-secondary)">登录密码</label>
                  <input v-model="xdPassword" type="password" class="field-input" autocomplete="current-password" placeholder="输入密码（仅用于本次换取 Cookie）" />
                </div>
                <div>
                  <label class="block text-[12px] mb-1" style="color: var(--text-secondary)">图形验证码（点击图片刷新）</label>
                  <div class="flex items-center gap-2">
                    <input v-model="xdCaptchaCode" type="text" maxlength="6" class="field-input font-mono-num" autocomplete="off" placeholder="4 位字符" />
                    <button
                      type="button"
                      class="h-[38px] min-w-[96px] rounded-lg border overflow-hidden flex items-center justify-center bg-white shrink-0 cursor-pointer"
                      style="border-color: var(--border-strong)"
                      title="点击刷新验证码"
                      @click="refreshXindongCaptcha"
                    >
                      <img v-if="xdCaptchaImg && !xdLoadingCaptcha" :src="xdCaptchaImg" alt="心动图形验证码" class="h-full w-auto object-contain" />
                      <span v-else class="text-[11px] text-neutral-500 px-2">{{ xdLoadingCaptcha ? '加载中' : '刷新' }}</span>
                    </button>
                  </div>
                </div>
              </div>

              <div
                v-if="xdError"
                class="px-3 py-2 rounded-lg border text-[12px]"
                style="background: var(--danger-soft); border-color: var(--danger-border); color: var(--danger)"
              >
                {{ xdError }}
              </div>

              <div class="flex items-center justify-end gap-2">
                <button type="button" class="btn-secondary !min-h-[34px]" @click="xdLoginIndex = null">
                  取消
                </button>
                <button type="submit" class="btn-primary !min-h-[34px]" :disabled="xdSubmitting || xdLoadingCaptcha">
                  <Icon name="zap" :size="14" />
                  <span>{{ xdSubmitting ? '登录换票中...' : '登录并热同步 Cookie' }}</span>
                </button>
              </div>
            </form>

            <!-- 展开的智能 Cookie 粘贴与 A1/A2 自动提取表单 -->
            <div
              v-if="editingAccountIndex === acc.index"
              class="pt-3 border-t flex flex-col gap-2.5"
              style="border-color: var(--border)"
            >
              <div
                v-if="resolveLoginMethod(acc) === 'qq'"
                class="p-2.5 rounded-lg border text-[12px] flex flex-col sm:flex-row sm:items-center sm:justify-between gap-2"
                style="background: var(--bg-surface); border-color: var(--border); color: var(--text-secondary)"
              >
                <span>
                  QQ 快捷登录备选提取：在无痕窗口完成官方 QQ 登录 → 按 F12 在 Network 任意 <span class="font-mono-num">xd.com</span> 请求头复制整行 <span class="font-mono-num">Cookie</span> 粘贴到下方（自动精简提取 <span class="font-mono-num">A1/A2</span>）。
                </span>
                <a
                  href="https://www.xd.com/oauth/qq_login"
                  target="_blank"
                  rel="noopener noreferrer"
                  class="btn-secondary !min-h-[30px] !text-[11.5px] shrink-0 no-underline"
                >
                  打开心动 QQ 登录页
                </a>
              </div>
              <label v-else class="text-[12px] font-medium" style="color: var(--text-secondary)">
                粘贴来自心动官网（<span class="font-mono-num">www.xd.com</span>）的最新 Cookie（支持直接粘贴整段请求头，自动提取 <span class="font-mono-num">A1/A2</span>）：
              </label>

              <textarea
                v-model="cookieInput"
                rows="3"
                class="field-input font-mono-num !py-2"
                placeholder="直接粘贴 A1=...; A2=... 或 F12 复制的整行 Cookie:"
              />

              <!-- 实时 A1 / A2 解析状态反馈 -->
              <div v-if="cookieInput.trim()" class="flex flex-wrap items-center gap-2 text-[11.5px]">
                <span
                  class="px-2 py-0.5 rounded-full border font-medium"
                  :style="
                    cookiePreview.hasA1 && cookiePreview.hasA2
                      ? { background: 'var(--ok-soft)', borderColor: 'var(--ok-border)', color: 'var(--ok)' }
                      : { background: 'var(--warn-soft)', borderColor: 'var(--warn-border)', color: 'var(--warn)' }
                  "
                >
                  {{
                    cookiePreview.hasA1 && cookiePreview.hasA2
                      ? `已精准提取 A1 + A2${cookiePreview.extraCount > 0 ? `（已自动过滤 ${cookiePreview.extraCount} 项无关字段）` : ''}`
                      : `检测不完整：${cookiePreview.hasA1 ? 'A1 正常' : '缺少 A1'} · ${cookiePreview.hasA2 ? 'A2 正常' : '缺少 A2'}`
                  }}
                </span>
              </div>

              <div class="flex flex-wrap items-center justify-between gap-2">
                <span class="text-[11px]" style="color: var(--text-muted)">
                  提交后立即落盘（权限 0600），并向该账号下的全部角色下发换票重连。
                </span>
                <div class="flex items-center gap-2">
                  <button
                    type="button"
                    class="btn-secondary !min-h-[34px]"
                    @click="editingAccountIndex = null"
                  >
                    取消
                  </button>
                  <button
                    type="button"
                    class="btn-primary !min-h-[34px]"
                    :disabled="pushingCookie"
                    @click="handlePushCookie(acc.index)"
                  >
                    <Icon name="zap" :size="14" />
                    <span>{{ pushingCookie ? '推送中...' : '推送并热重连' }}</span>
                  </button>
                </div>
              </div>
            </div>
          </div>
        </div>
      </div>
    </section>

    <!-- 2. 商店可视化配置器 -->
    <section v-else-if="subTab === 'shop'" class="flex flex-col gap-3.5">
      <div class="surface-panel p-4 flex flex-col gap-3.5">
        <div class="flex flex-wrap items-start justify-between gap-3">
          <div>
            <h2 class="text-[15px] font-semibold" style="color: var(--text-primary)">
              商店统一购买清单与独立货币开关
            </h2>
            <p class="mt-0.5 text-[12px]" style="color: var(--text-secondary)">
              统一覆盖全部 <strong>12 座商店</strong>（道缘/VIP、限购商城、云游、琳琅阁、圣域竞技场、界渊、无尽龙域、山海、荣誉、仙盟功勋、群盟会、仙盟/圣盟商店）；11 种非元宝货币可任意独立组合，元宝档始终加锁不可勾选。
            </p>
          </div>
          <button
            type="button"
            class="btn-primary"
            :disabled="savingShop"
            @click="handleSaveShopToYaml"
          >
            <Icon name="check" :size="14" />
            <span>{{ savingShop ? '保存中...' : '写入配置并保存' }}</span>
          </button>
        </div>

        <!-- 作用域 + 货币策略 -->
        <div class="grid grid-cols-1 lg:grid-cols-2 gap-3 p-3 rounded-lg border" style="background: var(--bg-elevated); border-color: var(--border)">
          <div class="flex flex-col gap-1.5">
            <span class="text-[12px] font-medium" style="color: var(--text-secondary)">配置作用域（支持按区服独立覆盖）</span>
            <div class="flex flex-wrap gap-1.5">
              <button
                type="button"
                class="min-h-[32px] px-3 rounded-md border text-[12px] font-medium cursor-pointer"
                :style="
                  shopScope === ''
                    ? { background: 'var(--accent)', borderColor: 'var(--accent)', color: 'var(--accent-fg)' }
                    : { background: 'var(--bg-surface)', borderColor: 'var(--border-strong)', color: 'var(--text-primary)' }
                "
                @click="shopScope = ''"
              >
                全局默认
              </button>
              <button
                v-for="sid in parsedShop.servers"
                :key="sid"
                type="button"
                class="min-h-[32px] px-3 rounded-md border text-[12px] font-medium font-mono-num cursor-pointer"
                :style="
                  shopScope === sid
                    ? { background: 'var(--accent)', borderColor: 'var(--accent)', color: 'var(--accent-fg)' }
                    : { background: 'var(--bg-surface)', borderColor: 'var(--border-strong)', color: 'var(--text-primary)' }
                "
                @click="shopScope = sid"
              >
                {{ sid }}
              </button>
            </div>
          </div>

          <div class="flex flex-col gap-1.5">
            <div class="flex flex-wrap items-center justify-between gap-1">
              <span class="text-[12px] font-medium" style="color: var(--text-secondary)">
                允许消耗的货币组合（独立多选，须与下方清单同时满足才会购买）
              </span>
              <span
                v-if="shopScope && activeShopScopeMeta?.inheritedCurrency"
                class="text-[11px]"
                style="color: var(--text-muted)"
              >
                当前继承全局
              </span>
            </div>
            <div class="flex flex-wrap gap-1.5">
              <button
                v-for="cur in ALL_ALLOWED_CURRENCIES"
                :key="cur"
                type="button"
                class="inline-flex items-center gap-1.5 min-h-[32px] px-3 rounded-md border text-[12px] font-medium cursor-pointer transition-colors"
                :style="currencyPillStyle(cur, selectedCurrencies.includes(cur))"
                :title="CURRENCY_META[cur].desc"
                @click="toggleCurrency(cur)"
              >
                <span
                  class="w-3.5 h-3.5 rounded border flex items-center justify-center shrink-0"
                  :style="
                    selectedCurrencies.includes(cur)
                      ? { background: 'currentColor', borderColor: 'currentColor' }
                      : { background: 'transparent', borderColor: 'var(--border-strong)' }
                  "
                >
                  <Icon
                    v-if="selectedCurrencies.includes(cur)"
                    name="check"
                    :size="10"
                    style="color: var(--bg-surface)"
                  />
                </span>
                <span>{{ CURRENCY_META[cur].label }}</span>
              </button>
              <span
                class="inline-flex items-center gap-1 min-h-[32px] px-2.5 rounded-md border text-[11.5px] opacity-75 select-none"
                style="background: var(--danger-soft); border-color: var(--danger-border); color: var(--danger)"
                title="严守 0 元宝红线，元宝货币永不允许自动消耗"
              >
                <Icon name="lock" :size="11" />
                <span>元宝 · 红线禁购</span>
              </span>
            </div>
            <div
              v-if="selectedCurrencies.length === 0"
              class="text-[11.5px]"
              style="color: var(--warn)"
            >
              当前未开启任何货币开关，保存后自动商店将跳过全部购买。
            </div>
          </div>
        </div>

        <!-- 水灵邀约赠礼策略（Mod 676 · 黄玉牌独立可选） -->
        <div
          class="p-3.5 rounded-lg border flex flex-col gap-3"
          style="background: var(--bg-elevated); border-color: var(--border)"
        >
          <div class="flex flex-col sm:flex-row sm:items-center justify-between gap-2">
            <div class="min-w-0">
              <div class="flex flex-wrap items-center gap-2">
                <span class="text-[13px] font-semibold" style="color: var(--text-primary)">
                  水灵邀约 · 赠礼水灵（黄玉牌可选）
                </span>
                <span
                  class="text-[11px] font-mono-num px-1.5 py-0.5 rounded border"
                  style="background: var(--bg-subtle); border-color: var(--border); color: var(--text-secondary)"
                >
                  {{ shopScope ? `区服 ${shopScope}` : '全局默认' }}
                </span>
                <span
                  v-if="shopScope && activeShuilingScopeMeta?.inherited"
                  class="text-[11px]"
                  style="color: var(--text-muted)"
                >
                  当前继承全局
                </span>
              </div>
              <p class="mt-0.5 text-[11.5px]" style="color: var(--text-muted)">
                205 级开放（Mod 676）；开启后每日自动赠送黄玉牌 (#347) 提升水灵好感度，达到目标好感或触及保留数量即自动停手。
              </p>
            </div>
            <button
              type="button"
              class="btn-primary !min-h-[32px] !px-3 !text-[12px] shrink-0 self-start sm:self-auto"
              :disabled="savingShuiling"
              @click="void saveShuilingConfig()"
            >
              <span>{{ savingShuiling ? '保存中...' : '保存水灵设置' }}</span>
            </button>
          </div>

          <div class="flex flex-col sm:flex-row sm:items-end gap-3">
            <button
              type="button"
              class="inline-flex items-center gap-2 min-h-[36px] px-3 rounded-lg border text-[12.5px] font-medium cursor-pointer self-start"
              :style="
                shuilingAllowYellowJade
                  ? { background: 'var(--warn-soft)', borderColor: 'var(--warn-border)', color: 'var(--warn)' }
                  : { background: 'var(--bg-surface)', borderColor: 'var(--border-strong)', color: 'var(--text-secondary)' }
              "
              @click="shuilingAllowYellowJade = !shuilingAllowYellowJade"
            >
              <span
                class="w-3.5 h-3.5 rounded border flex items-center justify-center shrink-0"
                :style="
                  shuilingAllowYellowJade
                    ? { background: 'currentColor', borderColor: 'currentColor' }
                    : { background: 'transparent', borderColor: 'var(--border-strong)' }
                "
              >
                <Icon
                  v-if="shuilingAllowYellowJade"
                  name="check"
                  :size="10"
                  style="color: var(--bg-surface)"
                />
              </span>
              <span>{{ shuilingAllowYellowJade ? '已允许赠送黄玉牌 (#347)' : '不赠送黄玉牌（仅查询好感）' }}</span>
            </button>

            <div class="flex flex-wrap items-end gap-2.5">
              <label class="flex flex-col gap-1 text-[11.5px]" style="color: var(--text-secondary)">
                <span>好感度目标上限</span>
                <input
                  v-model.number="shuilingMaxFavorability"
                  type="number"
                  min="1"
                  max="9999"
                  class="field-input !min-h-[34px] !py-1 !px-2 !w-28 font-mono-num text-[12.5px]"
                />
              </label>
              <label class="flex flex-col gap-1 text-[11.5px]" style="color: var(--text-secondary)">
                <span>黄玉牌最低保留</span>
                <input
                  v-model.number="shuilingReserveYellowJade"
                  type="number"
                  min="0"
                  step="10"
                  class="field-input !min-h-[34px] !py-1 !px-2 !w-28 font-mono-num text-[12.5px]"
                />
              </label>
            </div>
          </div>
        </div>

        <!-- 已选商品清单 -->
        <div class="flex flex-col gap-2">
          <div class="flex flex-wrap items-center justify-between gap-2 text-[12px]">
            <span class="font-medium" style="color: var(--text-secondary)">
              当前已勾选道具 ID（共 <span class="font-mono-num">{{ selectedShopItemIds.length }}</span> 项）
            </span>
            <div class="flex items-center gap-1.5">
              <input
                v-model="customItemIdInput"
                type="text"
                class="field-input !min-h-[30px] !py-1 !px-2 !w-44 text-[12px] font-mono-num"
                placeholder="手动添加 item_id"
                @keyup.enter="addCustomShopItemId"
              />
              <button
                type="button"
                class="btn-secondary !min-h-[30px] !px-2.5 !text-[12px]"
                @click="addCustomShopItemId"
              >
                添加
              </button>
              <button
                v-if="selectedShopItemIds.length > 0"
                type="button"
                class="btn-ghost !text-[12px]"
                @click="selectedShopItemIds = []"
              >
                清空清单
              </button>
            </div>
          </div>
          <div v-if="selectedShopItemIds.length > 0" class="flex flex-wrap gap-1.5">
            <span
              v-for="id in selectedShopItemIds"
              :key="`sel-${id}`"
              class="inline-flex items-center gap-1.5 text-[12px] px-2.5 py-1 rounded-full border"
              style="background: var(--accent-soft); border-color: var(--accent-border); color: var(--accent)"
            >
              <span class="font-medium">{{ itemNameById.get(id) || `道具 #${id}` }}</span>
              <span class="font-mono-num text-[11px] opacity-80">{{ id }}</span>
              <button
                type="button"
                class="cursor-pointer hover:opacity-75"
                :aria-label="`移除 ${id}`"
                @click="removeSelectedItem(id)"
              >
                <Icon name="x" :size="12" />
              </button>
            </span>
          </div>
          <p v-else class="text-[12px]" style="color: var(--text-muted)">
            未显式勾选道具（保存为空列表将停止自动购买；默认推荐为天魂自选包 7089、屠魔令 6192、神甲晶石 7298）。
          </p>
        </div>

        <!-- 搜索与页签过滤 -->
        <div class="flex flex-col gap-2">
          <div class="relative">
            <Icon
              name="search"
              :size="15"
              class="absolute left-3 top-1/2 -translate-y-1/2 pointer-events-none"
              style="color: var(--text-muted)"
            />
            <input
              v-model="shopQuery"
              type="search"
              class="field-input !pl-9"
              placeholder="搜索商品名、页签、货币（如 琳琅阁/云游/山海/界渊/龙域/荣誉/卡魂）或 item_id"
            />
          </div>
          <div class="flex items-center gap-1.5 overflow-x-auto pb-0.5">
            <button
              v-for="t in SHOP_TABS"
              :key="t"
              type="button"
              class="min-h-[32px] px-2.5 rounded-lg border text-[12px] whitespace-nowrap cursor-pointer"
              :style="
                shopTabFilter === t
                  ? { background: 'var(--bg-subtle)', borderColor: 'var(--border-strong)', color: 'var(--text-primary)', fontWeight: 600 }
                  : { background: 'var(--bg-surface)', borderColor: 'var(--border)', color: 'var(--text-secondary)' }
              "
              @click="shopTabFilter = t"
            >
              {{ t === 'all' ? '全页签' : t }}
            </button>
          </div>
          <div class="flex items-center gap-1.5 overflow-x-auto pb-0.5">
            <button
              type="button"
              class="min-h-[30px] px-2.5 rounded-lg border text-[11.5px] whitespace-nowrap cursor-pointer"
              :style="
                shopCurrencyFilter === 'all'
                  ? { background: 'var(--accent-soft)', borderColor: 'var(--accent-border)', color: 'var(--accent)' }
                  : { background: 'var(--bg-surface)', borderColor: 'var(--border)', color: 'var(--text-secondary)' }
              "
              @click="shopCurrencyFilter = 'all'"
            >
              全货币
            </button>
            <button
              v-for="cur in ALL_ALLOWED_CURRENCIES"
              :key="`f-${cur}`"
              type="button"
              class="min-h-[30px] px-2.5 rounded-lg border text-[11.5px] whitespace-nowrap cursor-pointer"
              :style="
                shopCurrencyFilter === cur
                  ? { background: 'var(--accent-soft)', borderColor: 'var(--accent-border)', color: 'var(--accent)' }
                  : { background: 'var(--bg-surface)', borderColor: 'var(--border)', color: 'var(--text-secondary)' }
              "
              @click="shopCurrencyFilter = cur"
            >
              {{ CURRENCY_META[cur].shortLabel }}
            </button>
            <button
              type="button"
              class="min-h-[30px] px-2.5 rounded-lg border text-[11.5px] whitespace-nowrap cursor-pointer"
              :style="
                shopCurrencyFilter === 'ingot'
                  ? { background: 'var(--danger-soft)', borderColor: 'var(--danger-border)', color: 'var(--danger)' }
                  : { background: 'var(--bg-surface)', borderColor: 'var(--border)', color: 'var(--text-secondary)' }
              "
              @click="shopCurrencyFilter = 'ingot'"
            >
              元宝(锁定)
            </button>
          </div>
        </div>
      </div>

      <!-- 商品字典列表 -->
      <div class="surface-panel overflow-hidden">
        <div v-if="loadingShop" class="p-8 text-center text-[13px]" style="color: var(--text-muted)">
          正在加载 gamedata.db 商店目录...
        </div>
        <div v-else-if="filteredShopItems.length === 0" class="p-8 text-center text-[13px]" style="color: var(--text-muted)">
          <template v-if="shopTabFilter === '圣域竞技场' || shopTabFilter === '圣盟商店'">
            「{{ shopTabFilter }}」商品列表由游戏服务器实时动态下发：开启对应货币开关并触发一次 shop 调度后将自动缓存至此目录；现在也可在上方勾选任意道具或直接「手动添加 item_id」。
          </template>
          <template v-else>
            没有匹配的商店道具
          </template>
        </div>
        <div v-else class="divide-y max-h-[540px] overflow-y-auto" style="border-color: var(--border)">
          <div
            v-for="it in filteredShopItems"
            :key="`${it.id}-${it.item_id}-${it.tab}`"
            class="px-4 py-2.5 flex items-center justify-between gap-3"
            :class="it.ingot_only ? 'opacity-60' : 'cursor-pointer hover:bg-[var(--bg-elevated)]'"
            style="border-color: var(--border)"
            @click="toggleShopItem(it)"
          >
            <div class="flex items-center gap-3 min-w-0">
              <div
                class="w-5 h-5 rounded border flex items-center justify-center shrink-0"
                :style="
                  it.ingot_only
                    ? { background: 'var(--bg-subtle)', borderColor: 'var(--border)', color: 'var(--danger)' }
                    : selectedShopItemIds.includes(it.item_id)
                      ? { background: 'var(--accent)', borderColor: 'var(--accent)', color: 'var(--accent-fg)' }
                      : { background: 'var(--bg-surface)', borderColor: 'var(--border-strong)' }
                "
              >
                <Icon v-if="it.ingot_only" name="lock" :size="11" />
                <Icon v-else-if="selectedShopItemIds.includes(it.item_id)" name="check" :size="12" />
              </div>

              <div class="min-w-0">
                <div class="flex flex-wrap items-center gap-2">
                  <span class="font-medium text-[13px] truncate" style="color: var(--text-primary)">
                    {{ it.name }}
                  </span>
                  <span class="font-mono-num text-[11px] px-1.5 py-0.5 rounded" style="background: var(--bg-subtle); color: var(--text-secondary)">
                    item_id {{ it.item_id }}
                  </span>
                  <span class="text-[11px] px-1.5 py-0.5 rounded border" style="border-color: var(--border); color: var(--text-muted)">
                    {{ it.tab }}
                  </span>
                  <span v-if="it.item_num > 0" class="font-mono-num text-[11px]" style="color: var(--text-muted)">
                    {{
                      it.tab === '限购商城'
                        ? `每周限购 ${it.item_num} 份`
                        : it.tab === '琳琅阁'
                          ? `刷新货架 × ${it.item_count}（最高 4 折）`
                          : it.tab === '仙盟功勋' || it.tab === '群盟会商店'
                            ? `限购 ${it.item_num} 份`
                            : `限购 ${it.item_num} 次 × ${it.item_count}`
                    }}
                  </span>
                </div>
                <div
                  v-if="currencyDisabledHint(it)"
                  class="mt-0.5 text-[11px]"
                  style="color: var(--warn)"
                >
                  {{ currencyDisabledHint(it) }}
                </div>
              </div>
            </div>

            <div class="shrink-0 text-right font-mono-num text-[12px]">
              <span
                v-if="it.ingot_only"
                class="inline-flex items-center gap-1 px-2 py-0.5 rounded border font-medium"
                style="background: var(--danger-soft); border-color: var(--danger-border); color: var(--danger)"
              >
                <Icon name="lock" :size="11" />
                {{ formatNumber(it.ingot_price || it.price || 0) }} 元宝 · 锁定
              </span>
              <span
                v-else-if="it.currency === 'yellow_jade'"
                class="px-2 py-0.5 rounded border font-medium"
                style="background: var(--warn-soft); border-color: var(--warn-border); color: var(--warn)"
              >
                {{ itemDisplayPrice(it) }}
              </span>
              <span
                v-else-if="it.currency === 'daoyuan'"
                class="px-2 py-0.5 rounded border"
                style="background: var(--info-soft); border-color: var(--info-border); color: var(--info)"
              >
                {{ itemDisplayPrice(it) }}
              </span>
              <span
                v-else-if="it.currency === 'coin'"
                class="px-2 py-0.5 rounded border"
                style="background: var(--ok-soft); border-color: var(--ok-border); color: var(--ok)"
              >
                {{ itemDisplayPrice(it) }}
              </span>
              <span
                v-else-if="it.currency !== 'free'"
                class="px-2 py-0.5 rounded border font-medium"
                style="background: var(--accent-soft); border-color: var(--accent-border); color: var(--accent)"
              >
                {{ itemDisplayPrice(it) }}
              </span>
              <span v-else class="px-2 py-0.5 rounded" style="background: var(--bg-subtle); color: var(--text-muted)">
                免费
              </span>
            </div>
          </div>
        </div>
      </div>
    </section>

    <!-- 3. 专家 YAML 编辑器 -->
    <section v-else class="surface-panel p-4 flex flex-col gap-3">
      <div class="flex flex-wrap items-center justify-between gap-2">
        <div>
          <h2 class="text-[15px] font-semibold" style="color: var(--text-primary)">
            原始 YAML 编辑器（脱敏安全模式）
          </h2>
          <p class="mt-0.5 text-[12px]" style="color: var(--text-secondary)">
            敏感字段显示为 <span class="font-mono-num">"***REDACTED***"</span>；保持不变直接保存时，后端会自动无损还原原磁盘机密。
          </p>
        </div>

        <div class="flex flex-wrap items-center gap-2">
          <button type="button" class="btn-secondary !min-h-[34px]" @click="handleExportYaml">
            <Icon name="download" :size="14" />
            <span>导出脱敏 YAML</span>
          </button>
          <button type="button" class="btn-secondary !min-h-[34px]" :disabled="validating" @click="handleValidateYaml">
            <span>{{ validating ? '校验中...' : '校验语法' }}</span>
          </button>
          <button type="button" class="btn-primary !min-h-[34px]" :disabled="savingYaml" @click="handleSaveYaml">
            <Icon name="check" :size="14" />
            <span>{{ savingYaml ? '保存中...' : '保存配置' }}</span>
          </button>
        </div>
      </div>

      <div
        v-if="yamlError"
        class="p-3 rounded-lg border text-[12px] font-mono-num"
        style="background: var(--danger-soft); border-color: var(--danger-border); color: var(--danger)"
      >
        {{ yamlError }}
      </div>

      <textarea
        v-model="yamlDraft"
        rows="22"
        spellcheck="false"
        class="field-input font-mono-num !text-[12.5px] !leading-relaxed !p-3"
        placeholder="当前节点未返回 YAML 配置内容"
      />
    </section>
  </div>
</template>
