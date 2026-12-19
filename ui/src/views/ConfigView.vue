<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import Icon from '@/components/Icon.vue'
import { formatNumber, formatPlatform } from '@/lib/format'
import {
  applyShopConfigToYaml,
  extractShopConfigFromYaml,
  type CurrencyMode,
} from '@/lib/shopYaml'
import { activeNode, activeNodeId, getClientForNode, refreshNode } from '@/stores/nodes'
import { pushToast } from '@/stores/toast'
import type { SanitizedConfig, ShopItemInfo } from '@/types/api'

type SubTab = 'accounts' | 'shop' | 'yaml'

const subTab = ref<SubTab>('accounts')
const loadingConfig = ref(false)
const configData = ref<SanitizedConfig | null>(null)
const yamlDraft = ref('')
const yamlError = ref('')
const validating = ref(false)
const savingYaml = ref(false)

// 账号 Cookie 更新抽屉 + 纯 Go 心动官方验证码登录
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

// 商店配置器状态
const shopItems = ref<ShopItemInfo[]>([])
const loadingShop = ref(false)
const shopQuery = ref('')
const shopTabFilter = ref<'all' | '普通' | 'VIP2' | 'VIP5' | 'VIP8'>('all')
const shopCurrencyFilter = ref<'all' | 'coin' | 'daoyuan' | 'ingot'>('all')
const shopScope = ref<string>('') // '' = 全局, else server_id
const shopCurrencyMode = ref<CurrencyMode>('coin_and_daoyuan')
const selectedShopItemIds = ref<number[]>([])
const savingShop = ref(false)

const parsedShop = computed(() => extractShopConfigFromYaml(yamlDraft.value))

function syncShopStateFromYaml() {
  const parsed = parsedShop.value
  if (shopScope.value && !parsed.servers.includes(shopScope.value)) {
    shopScope.value = ''
  }
  const active = shopScope.value ? parsed.byServer[shopScope.value] : parsed.global
  if (active) {
    shopCurrencyMode.value = active.currencyMode
    selectedShopItemIds.value = [...active.items]
  }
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
  cookieInput.value = ''
  void loadConfig()
  void loadShopCatalog()
})

onMounted(() => {
  void loadConfig()
  void loadShopCatalog()
})

const filteredShopItems = computed(() => {
  const kw = shopQuery.value.trim().toLowerCase()
  return shopItems.value.filter((it) => {
    if (shopTabFilter.value !== 'all' && it.tab !== shopTabFilter.value) return false
    if (shopCurrencyFilter.value !== 'all' && it.currency !== shopCurrencyFilter.value) return false
    if (kw) {
      const hay = `${it.name} ${it.sign || ''} ${it.tab} ${it.item_id} ${it.id}`.toLowerCase()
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
      shopCurrencyMode.value,
      selectedShopItemIds.value,
    )
    const client = getClientForNode(activeNodeId.value)
    await client.validateConfig(nextYaml)
    await client.saveConfig(nextYaml)
    yamlDraft.value = nextYaml
    pushToast(
      `已保存${shopScope.value ? `区服 ${shopScope.value}` : '全局'}商店清单与货币策略（下次重载或重启生效）`,
      'ok',
    )
    void loadConfig()
  } catch (err) {
    pushToast(err instanceof Error ? err.message : '保存商店配置失败', 'danger')
  } finally {
    savingShop.value = false
  }
}

async function openXindongLoginPanel(accountIndex: number, presetUsername: string) {
  if (xdLoginIndex.value === accountIndex) {
    xdLoginIndex.value = null
    return
  }
  editingAccountIndex.value = null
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
  const cleaned = cookieInput.value.trim()
  if (!cleaned) {
    pushToast('请先粘贴心动会话 Cookie（例如 A1=...; A2=...）', 'warn')
    return
  }
  pushingCookie.value = true
  try {
    await getClientForNode(activeNodeId.value).updateAccountCookie(accountIndex, cleaned)
    pushToast(`账号 #${accountIndex} Cookie 已写入并触发热换票重连`, 'ok')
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
    pushToast('配置已校验并原子保存（原机密占位符已无损保留）', 'ok')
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
    <div class="flex flex-wrap items-center justify-between gap-2.5">
      <div class="inline-flex p-1 rounded-lg border" style="background: var(--bg-subtle); border-color: var(--border)">
        <button
          v-for="tab in [
            { id: 'accounts', label: '账号与心动 Cookie' },
            { id: 'shop', label: '商店可视化配置' },
            { id: 'yaml', label: '专家 YAML' },
          ]"
          :key="tab.id"
          type="button"
          class="min-h-[34px] px-3.5 rounded-md text-[13px] font-medium cursor-pointer transition-colors"
          :style="
            subTab === tab.id
              ? { background: 'var(--bg-surface)', color: 'var(--text-primary)' }
              : { background: 'transparent', color: 'var(--text-secondary)' }
          "
          @click="subTab = tab.id as SubTab"
        >
          {{ tab.label }}
        </button>
      </div>

      <div class="flex items-center gap-2 text-[12px]" style="color: var(--text-muted)">
        <span v-if="configData?.config_path" class="font-mono-num hidden md:inline truncate max-w-[320px]">
          {{ configData.config_path }}
        </span>
        <button type="button" class="btn-secondary !min-h-[34px]" :disabled="loadingConfig" @click="void loadConfig()">
          <Icon name="refresh" :size="14" :class="{ 'animate-spin': loadingConfig }" />
          <span>重新读取</span>
        </button>
      </div>
    </div>

    <!-- 1. 账号与心动 Cookie 热更新 -->
    <section v-if="subTab === 'accounts'" class="flex flex-col gap-3">
      <div class="surface-panel p-4 flex flex-col gap-3">
        <div class="flex flex-wrap items-start justify-between gap-2">
          <div>
            <h2 class="text-[15px] font-semibold" style="color: var(--text-primary)">
              通行证与心动 Cookie 热更新
            </h2>
            <p class="mt-0.5 text-[12px]" style="color: var(--text-secondary)">
              所有明文密码与 Cookie 均在服务端脱敏，更新后无需重启进程，自动作废旧票并重建该账号下全部区服连接。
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
            <div class="flex flex-wrap items-center justify-between gap-3">
              <div class="min-w-0">
                <div class="flex flex-wrap items-center gap-2">
                  <span class="font-mono-num text-[11px] px-1.5 py-0.5 rounded border" style="background: var(--bg-surface); border-color: var(--border); color: var(--text-secondary)">
                    #{{ acc.index }}
                  </span>
                  <span class="font-semibold text-[14px]" style="color: var(--text-primary)">
                    {{ acc.username || '未命名账号' }}
                  </span>
                  <span class="text-[11px] px-2 py-0.5 rounded" style="background: var(--accent-soft); color: var(--accent)">
                    {{ formatPlatform(acc.platform) }}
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

                <div class="mt-1.5 flex flex-wrap gap-1.5">
                  <span
                    v-for="r in acc.roles"
                    :key="r"
                    class="font-mono-num text-[11px] px-2 py-0.5 rounded border"
                    style="background: var(--bg-surface); border-color: var(--border); color: var(--text-secondary)"
                  >
                    {{ r }}
                  </span>
                </div>
              </div>

              <div class="flex flex-wrap items-center gap-2 shrink-0">
                <button
                  v-if="acc.platform.toLowerCase() === 'xindong' || acc.platform.toLowerCase() === 'xd'"
                  type="button"
                  class="btn-primary !min-h-[34px]"
                  @click="openXindongLoginPanel(acc.index, acc.username)"
                >
                  <Icon name="key" :size="14" />
                  <span>{{ xdLoginIndex === acc.index ? '收起登录' : '心动验证码登录' }}</span>
                </button>
                <button
                  type="button"
                  class="btn-secondary !min-h-[34px]"
                  @click="
                    xdLoginIndex = null;
                    editingAccountIndex = editingAccountIndex === acc.index ? null : acc.index
                  "
                >
                  <span>{{ editingAccountIndex === acc.index ? '收起' : '手工粘贴 Cookie' }}</span>
                </button>
              </div>
            </div>

            <!-- 纯 Go 心动官方验证码登录面板（零 Python 依赖，Web / 桌面 / 移动端通用） -->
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

            <!-- 展开的 Cookie 粘贴推送表单 -->
            <div
              v-if="editingAccountIndex === acc.index"
              class="pt-3 border-t flex flex-col gap-2.5"
              style="border-color: var(--border)"
            >
              <label class="text-[12px] font-medium" style="color: var(--text-secondary)">
                粘贴来自心动官网（<span class="font-mono-num">www.xd.com</span>）的最新 Cookie 字符串：
              </label>
              <textarea
                v-model="cookieInput"
                rows="3"
                class="field-input font-mono-num !py-2"
                placeholder="A1=...; A2=..."
              />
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
              商店统一购买清单与货币模式
            </h2>
            <p class="mt-0.5 text-[12px]" style="color: var(--text-secondary)">
              直连 <span class="font-mono-num">gamedata.db</span> 全部道缘/VIP 商店条目；所有元宝定价条目强制加锁不可勾选，与 0 元宝红线保持一致。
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
            <span class="text-[12px] font-medium" style="color: var(--text-secondary)">货币消耗模式（与购买清单同时满足才会购买）</span>
            <div class="flex flex-wrap gap-1.5">
              <button
                type="button"
                class="min-h-[32px] px-3 rounded-md border text-[12px] font-medium cursor-pointer"
                :style="
                  shopCurrencyMode === 'coin_only'
                    ? { background: 'var(--accent-soft)', borderColor: 'var(--accent)', color: 'var(--accent)' }
                    : { background: 'var(--bg-surface)', borderColor: 'var(--border-strong)', color: 'var(--text-secondary)' }
                "
                @click="shopCurrencyMode = 'coin_only'"
              >
                仅花铜钱 (coin_only)
              </button>
              <button
                type="button"
                class="min-h-[32px] px-3 rounded-md border text-[12px] font-medium cursor-pointer"
                :style="
                  shopCurrencyMode === 'coin_and_daoyuan'
                    ? { background: 'var(--accent-soft)', borderColor: 'var(--accent)', color: 'var(--accent)' }
                    : { background: 'var(--bg-surface)', borderColor: 'var(--border-strong)', color: 'var(--text-secondary)' }
                "
                @click="shopCurrencyMode = 'coin_and_daoyuan'"
              >
                铜钱 + 道源 (coin_and_daoyuan)
              </button>
            </div>
          </div>
        </div>

        <!-- 已选商品清单 -->
        <div class="flex flex-col gap-2">
          <div class="flex items-center justify-between text-[12px]">
            <span class="font-medium" style="color: var(--text-secondary)">
              当前已勾选道具 ID（共 <span class="font-mono-num">{{ selectedShopItemIds.length }}</span> 项）
            </span>
            <button
              v-if="selectedShopItemIds.length > 0"
              type="button"
              class="btn-ghost !text-[12px]"
              @click="selectedShopItemIds = []"
            >
              清空清单
            </button>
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
        <div class="flex flex-col sm:flex-row items-stretch sm:items-center gap-2">
          <div class="relative flex-1">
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
              placeholder="搜索商品名、页签或 item_id"
            />
          </div>
          <div class="flex items-center gap-1.5 overflow-x-auto">
            <button
              v-for="t in ['all', '普通', 'VIP2', 'VIP5', 'VIP8']"
              :key="t"
              type="button"
              class="min-h-[36px] px-2.5 rounded-lg border text-[12px] whitespace-nowrap cursor-pointer"
              :style="
                shopTabFilter === t
                  ? { background: 'var(--bg-subtle)', borderColor: 'var(--border-strong)', color: 'var(--text-primary)', fontWeight: 600 }
                  : { background: 'var(--bg-surface)', borderColor: 'var(--border)', color: 'var(--text-secondary)' }
              "
              @click="shopTabFilter = t as typeof shopTabFilter"
            >
              {{ t === 'all' ? '全页签' : t }}
            </button>
          </div>
          <div class="flex items-center gap-1.5 overflow-x-auto">
            <button
              v-for="c in [
                { id: 'all', label: '全货币' },
                { id: 'coin', label: '铜钱' },
                { id: 'daoyuan', label: '道源' },
                { id: 'ingot', label: '元宝(锁定)' },
              ]"
              :key="c.id"
              type="button"
              class="min-h-[36px] px-2.5 rounded-lg border text-[12px] whitespace-nowrap cursor-pointer"
              :style="
                shopCurrencyFilter === c.id
                  ? { background: 'var(--accent-soft)', borderColor: 'var(--accent-border)', color: 'var(--accent)' }
                  : { background: 'var(--bg-surface)', borderColor: 'var(--border)', color: 'var(--text-secondary)' }
              "
              @click="shopCurrencyFilter = c.id as typeof shopCurrencyFilter"
            >
              {{ c.label }}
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
          没有匹配的商店道具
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
                    限购 {{ it.item_num }} 次 × {{ it.item_count }}
                  </span>
                </div>
                <div
                  v-if="selectedShopItemIds.includes(it.item_id) && shopCurrencyMode === 'coin_only' && it.currency === 'daoyuan'"
                  class="mt-0.5 text-[11px]"
                  style="color: var(--warn)"
                >
                  当前为 coin_only 模式，实际执行时将跳过该道源档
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
                {{ formatNumber(it.ingot_price) }} 元宝 · 锁定
              </span>
              <span
                v-else-if="it.currency === 'daoyuan'"
                class="px-2 py-0.5 rounded border"
                style="background: var(--info-soft); border-color: var(--info-border); color: var(--info)"
              >
                {{ formatNumber(it.daoyuan_price) }} 道源
              </span>
              <span
                v-else-if="it.currency === 'coin'"
                class="px-2 py-0.5 rounded border"
                style="background: var(--ok-soft); border-color: var(--ok-border); color: var(--ok)"
              >
                {{ formatNumber(it.coin_price) }} 铜钱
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
