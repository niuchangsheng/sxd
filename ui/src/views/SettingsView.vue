<script setup lang="ts">
import { computed, reactive, ref } from 'vue'
import Icon from '@/components/Icon.vue'
import { NodeApiClient } from '@/lib/api'
import { parseNodeQrPayload } from '@/lib/nodeQr'
import {
  activeNodeId,
  addOrUpdateNode,
  effectivePollIntervalSec,
  importNodesFromQr,
  isEphemeralLocalNode,
  orderedNodes,
  powerTier,
  prefs,
  refreshNode,
  removeNode,
  savePrefs,
  selectActiveNode,
  systemLowPower,
} from '@/stores/nodes'
import {
  desktopBusy,
  desktopInfo,
  openDesktopDataDir,
  setDesktopAutostart,
  startDesktopLocalEngine,
  stopDesktopLocalEngine,
} from '@/stores/desktop'
import {
  androidBusy,
  androidInfo,
  isAndroidQrSupported,
  notifyAndroidNetworkChanged,
  openAndroidAppSettings,
  pickAndroidQrImage,
  requestAndroidBatteryExemption,
  requestAndroidNotificationPermission,
  scanAndroidQrCode,
  startAndroidLocalEngine,
  stopAndroidLocalEngine,
} from '@/stores/android'
import { themePref, type ThemePreference } from '@/stores/theme'
import { pushToast } from '@/stores/toast'
import type { PowerMode } from '@/types/api'

const powerTierLabel = computed(() => {
  if (powerTier.value === 'eco') {
    return systemLowPower.value ? '系统省电已介入' : '极致省电中'
  }
  if (powerTier.value === 'idle') return '前台空闲降频中'
  if (powerTier.value === 'background') return '后台休眠中'
  return '前台活跃'
})

function setPowerMode(mode: PowerMode) {
  prefs.powerMode = mode
  savePrefs()
}

const editingId = ref<string | null>(null)
const form = reactive({
  label: '',
  baseUrl: '',
  token: '',
})
const testing = ref(false)
const testResult = ref<{ ok: boolean; text: string } | null>(null)
const qrScanning = ref(false)
const showQrPasteBox = ref(false)
const qrPasteText = ref('')

const canNativeQrScan = computed(() => Boolean(androidInfo.value) && isAndroidQrSupported())

function applyQrRawText(raw: string): boolean {
  const parsed = parseNodeQrPayload(raw)
  if (!parsed.ok) {
    pushToast(parsed.error, 'danger', 5000)
    return false
  }
  const { added, updated } = importNodesFromQr(parsed.nodes)
  const names = parsed.nodes.map((n) => n.label).join('、')
  const parts: string[] = []
  if (added > 0) parts.push(`新增 ${added} 个`)
  if (updated > 0) parts.push(`更新 ${updated} 个`)
  pushToast(`导入节点成功（${parts.join('，')}：${names}），正在连接...`, 'ok', 5000)
  return true
}

async function handleScanQr(mode: 'camera' | 'gallery') {
  qrScanning.value = true
  try {
    const res = mode === 'camera' ? await scanAndroidQrCode() : await pickAndroidQrImage()
    if (res.cancelled) return
    if (!res.ok || !res.content) {
      pushToast(res.error || '未能识别二维码内容', 'warn', 4500)
      return
    }
    applyQrRawText(res.content)
  } finally {
    qrScanning.value = false
  }
}

function handleImportPastedQr() {
  if (!qrPasteText.value.trim()) {
    pushToast('请先粘贴 sxd://node?... 链接或节点 JSON', 'warn')
    return
  }
  if (applyQrRawText(qrPasteText.value)) {
    qrPasteText.value = ''
    showQrPasteBox.value = false
  }
}

const containerRuntime = computed(() => {
  if (androidInfo.value) {
    return `Android 客户端 (API ${androidInfo.value.sdk_int} · ForegroundService)`
  }
  if (desktopInfo.value) {
    const p = desktopInfo.value.platform
    const mode = desktopInfo.value.portable ? ' · 便携模式' : ''
    if (p === 'macos') return `macOS 桌面端 (Wails v3${mode})`
    if (p === 'windows') return `Windows 桌面端 (Wails v3${mode})`
    return `桌面端 (Wails v3${mode})`
  }
  const plat = window.sxdBridge?.platform
  if (plat === 'android') return 'Android 客户端 (ForegroundService + WebView)'
  return 'Web 浏览器控制台'
})

function startAdd() {
  editingId.value = null
  form.label = ''
  form.baseUrl = ''
  form.token = ''
  testResult.value = null
}

function startEdit(nodeId: string) {
  const target = orderedNodes.value.find((n) => n.profile.id === nodeId)
  if (!target) return
  editingId.value = nodeId
  form.label = target.profile.label
  form.baseUrl = target.profile.baseUrl
  form.token = target.profile.token
  testResult.value = null
}

async function handleTestConnection() {
  testing.value = true
  testResult.value = null
  try {
    const client = new NodeApiClient({ baseUrl: form.baseUrl, token: form.token })
    const { data, latencyMs } = await client.getHealth()
    testResult.value = {
      ok: true,
      text: `连通成功 (${latencyMs}ms) · 节点 ${data.node_name} · ${data.roles_online}/${data.roles_total} 角色在线`,
    }
  } catch (err) {
    testResult.value = {
      ok: false,
      text: err instanceof Error ? err.message : '连接失败',
    }
  } finally {
    testing.value = false
  }
}

function handleSaveNode() {
  const id = addOrUpdateNode({
    id: editingId.value || undefined,
    label: form.label,
    baseUrl: form.baseUrl,
    token: form.token,
  })
  pushToast(editingId.value ? '节点配置已更新' : '已添加远程节点', 'ok')
  startAdd()
  void refreshNode(id)
}

function handleDeleteNode(id: string, label: string) {
  removeNode(id)
  pushToast(`已移除节点「${label}」`, 'info')
}
</script>

<template>
  <div class="flex flex-col gap-5">
    <!-- Android 专属：手机本机挂机服务 + 后台保活自检清单（仅在 Android 客户端内显示） -->
    <section v-if="androidInfo" class="surface-panel p-4 flex flex-col gap-3.5">
      <div class="flex flex-wrap items-start justify-between gap-3">
        <div>
          <div class="flex flex-wrap items-center gap-2">
            <h2 class="text-[15px] font-semibold" style="color: var(--text-primary)">
              Android 本机辅助引擎（按需启停）
            </h2>
            <span
              class="text-[11px] font-medium px-2 py-0.5 rounded-full border"
              :style="
                androidInfo.local_engine.running
                  ? { background: 'var(--ok-soft)', borderColor: 'var(--ok-border)', color: 'var(--ok)' }
                  : { background: 'var(--bg-subtle)', borderColor: 'var(--border)', color: 'var(--text-secondary)' }
              "
            >
              {{
                androidInfo.local_engine.running
                  ? `运行中 · ${androidInfo.local_engine.addr || '127.0.0.1'}`
                  : '未启动（默认远程遥控模式）'
              }}
            </span>
          </div>
          <p class="mt-1 text-[12px]" style="color: var(--text-secondary)">
            日常推荐遥控 <span class="font-mono-num">dev</span> / NAS 24 小时节点；临时需要在手机本地挂机时可一键拉起前台保活服务（内置 <span class="font-mono-num">sxdcore.aar</span>，自动监听 Wi-Fi / 5G 切网重连）。
          </p>
        </div>

        <div class="flex flex-wrap items-center gap-2 shrink-0">
          <button
            v-if="androidInfo.local_engine.running"
            type="button"
            class="btn-secondary !min-h-[36px]"
            @click="notifyAndroidNetworkChanged()"
          >
            <Icon name="wifi" :size="14" />
            <span>切网重连</span>
          </button>
          <button
            v-if="!androidInfo.local_engine.running"
            type="button"
            class="btn-primary !min-h-[36px]"
            :disabled="androidBusy"
            @click="startAndroidLocalEngine()"
          >
            <Icon name="play" :size="13" />
            <span>{{ androidBusy ? '启动中...' : '启动手机本机引擎' }}</span>
          </button>
          <button
            v-else
            type="button"
            class="btn-secondary !min-h-[36px]"
            style="border-color: var(--danger-border); color: var(--danger)"
            :disabled="androidBusy"
            @click="stopAndroidLocalEngine()"
          >
            <Icon name="pause" :size="13" />
            <span>{{ androidBusy ? '停止中...' : '停止本机引擎' }}</span>
          </button>
        </div>
      </div>

      <div
        v-if="androidInfo.local_engine.last_error"
        class="px-3 py-2 rounded-lg border text-[12px]"
        style="background: var(--danger-soft); border-color: var(--danger-border); color: var(--danger)"
      >
        最近一次引擎异常：{{ androidInfo.local_engine.last_error }}
      </div>

      <!-- 后台保活自检清单 -->
      <div class="pt-3 border-t flex flex-col gap-2.5" style="border-color: var(--border)">
        <div class="text-[12px] font-semibold" style="color: var(--text-primary)">
          后台保活自检清单（仅开启手机本机挂机时需要）
        </div>

        <div
          class="p-3 rounded-lg border flex flex-wrap items-center justify-between gap-2.5"
          style="background: var(--bg-elevated); border-color: var(--border)"
        >
          <div class="min-w-0 flex-1">
            <div class="flex items-center gap-2">
              <span class="text-[13px] font-medium" style="color: var(--text-primary)">常驻前台通知权限</span>
              <span
                class="text-[11px] font-medium px-2 py-0.5 rounded-full border"
                :style="
                  androidInfo.notification_permission_granted
                    ? { background: 'var(--ok-soft)', borderColor: 'var(--ok-border)', color: 'var(--ok)' }
                    : { background: 'var(--warn-soft)', borderColor: 'var(--warn-border)', color: 'var(--warn)' }
                "
              >
                {{ androidInfo.notification_permission_granted ? '已授予' : '未授予' }}
              </span>
            </div>
            <div class="mt-0.5 text-[12px]" style="color: var(--text-muted)">
              Android 13+ 必须授予通知权限，才能展示 ForegroundService 保活状态与「停止本机引擎」快捷按钮。
            </div>
          </div>
          <button
            v-if="!androidInfo.notification_permission_granted"
            type="button"
            class="btn-secondary !min-h-[34px] !text-[12px] shrink-0"
            @click="requestAndroidNotificationPermission()"
          >
            申请权限
          </button>
        </div>

        <div
          class="p-3 rounded-lg border flex flex-wrap items-center justify-between gap-2.5"
          style="background: var(--bg-elevated); border-color: var(--border)"
        >
          <div class="min-w-0 flex-1">
            <div class="flex items-center gap-2">
              <span class="text-[13px] font-medium" style="color: var(--text-primary)">忽略电池优化白名单</span>
              <span
                class="text-[11px] font-medium px-2 py-0.5 rounded-full border"
                :style="
                  androidInfo.ignoring_battery_optimizations
                    ? { background: 'var(--ok-soft)', borderColor: 'var(--ok-border)', color: 'var(--ok)' }
                    : { background: 'var(--warn-soft)', borderColor: 'var(--warn-border)', color: 'var(--warn)' }
                "
              >
                {{ androidInfo.ignoring_battery_optimizations ? '已放行' : '受系统休眠限制' }}
              </span>
            </div>
            <div class="mt-0.5 text-[12px]" style="color: var(--text-muted)">
              避免息屏进入 Doze 模式后暂停 Go 引擎心跳与 WebSocket / TCP 长连接。
            </div>
          </div>
          <button
            v-if="!androidInfo.ignoring_battery_optimizations"
            type="button"
            class="btn-secondary !min-h-[34px] !text-[12px] shrink-0"
            @click="requestAndroidBatteryExemption()"
          >
            前往放行
          </button>
        </div>

        <div
          class="p-3 rounded-lg border flex flex-wrap items-center justify-between gap-2.5"
          style="background: var(--bg-elevated); border-color: var(--border)"
        >
          <div class="min-w-0 flex-1">
            <div class="text-[13px] font-medium" style="color: var(--text-primary)">厂商省电策略与自启动</div>
            <div class="mt-0.5 text-[12px]" style="color: var(--text-muted)">
              小米 / 华为 / OPPO / vivo 机型建议在「应用详情 → 省电策略」中设为「无限制」并在多任务卡片锁定。
            </div>
          </div>
          <button
            type="button"
            class="btn-secondary !min-h-[34px] !text-[12px] shrink-0"
            @click="openAndroidAppSettings()"
          >
            打开应用详情
          </button>
        </div>

        <div
          v-if="androidInfo.local_engine.config_path"
          class="flex flex-col gap-0.5 pt-1 text-[12px] min-w-0"
        >
          <span style="color: var(--text-muted)">手机本机配置文件路径（沙箱私有目录）</span>
          <span class="font-mono-num break-all" style="color: var(--text-secondary)">
            {{ androidInfo.local_engine.config_path }}
          </span>
        </div>
      </div>
    </section>

    <!-- 桌面端专属：本机辅助挂机引擎与系统托盘/开机自启（仅在 macOS / Windows 桌面端显示） -->
    <section v-if="desktopInfo" class="surface-panel p-4 flex flex-col gap-3.5">
      <div class="flex flex-wrap items-start justify-between gap-3">
        <div>
          <div class="flex flex-wrap items-center gap-2">
            <h2 class="text-[15px] font-semibold" style="color: var(--text-primary)">
              桌面端本机辅助引擎（按需启停）
            </h2>
            <span
              class="text-[11px] font-medium px-2 py-0.5 rounded-full border"
              :style="
                desktopInfo.local_engine.running
                  ? { background: 'var(--ok-soft)', borderColor: 'var(--ok-border)', color: 'var(--ok)' }
                  : { background: 'var(--bg-subtle)', borderColor: 'var(--border)', color: 'var(--text-secondary)' }
              "
            >
              {{ desktopInfo.local_engine.running ? `运行中 · ${desktopInfo.local_engine.addr}` : '未启动（默认远程遥控模式）' }}
            </span>
            <span
              v-if="desktopInfo.portable"
              class="text-[11px] px-2 py-0.5 rounded border"
              style="background: var(--accent-soft); border-color: var(--accent-border); color: var(--accent)"
            >
              便携模式 (portable.flag)
            </span>
          </div>
          <p class="mt-1 text-[12px]" style="color: var(--text-secondary)">
            以远程遥控 <span class="font-mono-num">dev</span> / NAS 为主；需要临时在本机挂机时可一键拉起本机引擎（仅监听随机回环端口并自动注入一次性 32 字节令牌）。关闭主窗口将最小化至系统托盘继续保活。
          </p>
        </div>

        <div class="flex flex-wrap items-center gap-2 shrink-0">
          <button type="button" class="btn-secondary !min-h-[34px]" @click="void openDesktopDataDir()">
            打开本地目录
          </button>
          <button
            v-if="!desktopInfo.local_engine.running"
            type="button"
            class="btn-primary !min-h-[34px]"
            :disabled="desktopBusy"
            @click="void startDesktopLocalEngine()"
          >
            <Icon name="play" :size="13" />
            <span>{{ desktopBusy ? '启动中...' : '启动本机引擎' }}</span>
          </button>
          <button
            v-else
            type="button"
            class="btn-secondary !min-h-[34px]"
            style="border-color: var(--danger-border); color: var(--danger)"
            :disabled="desktopBusy"
            @click="void stopDesktopLocalEngine()"
          >
            <Icon name="pause" :size="13" />
            <span>{{ desktopBusy ? '停止中...' : '停止本机引擎' }}</span>
          </button>
        </div>
      </div>

      <div class="grid grid-cols-1 md:grid-cols-2 gap-3 pt-3 border-t text-[12px]" style="border-color: var(--border)">
        <div class="flex flex-col gap-1 min-w-0">
          <span style="color: var(--text-muted)">本机配置文件路径</span>
          <span class="font-mono-num break-all" style="color: var(--text-secondary)">{{ desktopInfo.config_path }}</span>
        </div>

        <div class="flex items-center justify-between gap-3">
          <div>
            <div class="text-[13px] font-medium" style="color: var(--text-primary)">系统登录时自动启动</div>
            <div class="text-[12px]" style="color: var(--text-muted)">
              {{ desktopInfo.autostart_supported ? '写入系统启动项（macOS SMAppService / Windows Run）' : '当前运行方式不支持自动注册启动项' }}
            </div>
          </div>
          <input
            type="checkbox"
            class="w-4 h-4 accent-[var(--accent)]"
            :checked="desktopInfo.autostart_enabled"
            :disabled="!desktopInfo.autostart_supported || desktopBusy"
            @change="void setDesktopAutostart(($event.target as HTMLInputElement).checked)"
          />
        </div>
      </div>
    </section>

    <!-- 多节点管理（远程为主 / 本机为辅） -->
    <section class="surface-panel p-4 flex flex-col gap-4">
      <div class="flex flex-wrap items-start justify-between gap-3">
        <div>
          <h2 class="text-[15px] font-semibold" style="color: var(--text-primary)">
            多节点连接管理（远程 dev / NAS + 本机引擎）
          </h2>
          <p class="mt-0.5 text-[12px]" style="color: var(--text-secondary)">
            支持同屏聚合管理多个 <span class="font-mono-num">sxd-pie-ng</span> 实例（如
            <span class="font-mono-num">dev:8080</span> 与 <span class="font-mono-num">:8081</span>）。节点地址与 Token 仅保存在本机浏览器/App 存储中。
          </p>
        </div>

        <div class="flex flex-wrap items-center gap-2 shrink-0">
          <template v-if="canNativeQrScan">
            <button
              type="button"
              class="btn-primary !min-h-[36px]"
              :disabled="qrScanning"
              @click="void handleScanQr('camera')"
            >
              <Icon name="qrcode" :size="15" />
              <span>{{ qrScanning ? '扫码中...' : '扫码添加节点' }}</span>
            </button>
            <button
              type="button"
              class="btn-secondary !min-h-[36px] !text-[12px]"
              :disabled="qrScanning"
              @click="void handleScanQr('gallery')"
            >
              <span>相册识别</span>
            </button>
          </template>
          <button
            type="button"
            class="btn-secondary !min-h-[36px] !text-[12px]"
            @click="showQrPasteBox = !showQrPasteBox"
          >
            <Icon name="qrcode" :size="14" />
            <span>{{ showQrPasteBox ? '收起链接导入' : '链接/文本导入' }}</span>
          </button>
        </div>
      </div>

      <!-- 粘贴 sxd://node?... 或合并 JSON 快速导入 -->
      <div
        v-if="showQrPasteBox"
        class="p-3.5 rounded-lg border flex flex-col gap-2.5"
        style="background: var(--bg-elevated); border-color: var(--accent-border)"
      >
        <div class="text-[12px]" style="color: var(--text-secondary)">
          粘贴由 <span class="font-mono-num">dev</span> 生成的 <span class="font-mono-num">sxd://node?...</span> 链接或合并 JSON，自动解析地址与 Token 并按地址去重更新：
        </div>
        <textarea
          v-model="qrPasteText"
          rows="2"
          class="field-input font-mono-num text-[12px]"
          placeholder="sxd://node?v=1&label=dev-niuchangsheng&url=http%3A%2F%2F...&token=..."
        />
        <div class="flex justify-end gap-2">
          <button type="button" class="btn-ghost !text-[12px]" @click="showQrPasteBox = false">
            取消
          </button>
          <button type="button" class="btn-primary !min-h-[34px] !text-[12px]" @click="handleImportPastedQr">
            解析并导入节点
          </button>
        </div>
      </div>

      <!-- 已有节点列表 -->
      <div class="flex flex-col gap-2">
        <div
          v-for="node in orderedNodes"
          :key="node.profile.id"
          class="p-3 rounded-lg border flex flex-wrap items-center justify-between gap-3"
          style="background: var(--bg-elevated); border-color: var(--border)"
        >
          <div class="min-w-0 flex-1">
            <div class="flex flex-wrap items-center gap-2">
              <span
                class="w-2 h-2 rounded-full shrink-0"
                :style="{
                  background:
                    node.status === 'online'
                      ? 'var(--ok)'
                      : node.status === 'unauthorized'
                        ? 'var(--warn)'
                        : 'var(--danger)',
                }"
              />
              <span class="font-semibold text-[13px]" style="color: var(--text-primary)">
                {{ node.health?.node_name || node.profile.label }}
              </span>
              <span v-if="node.profile.builtin" class="text-[11px] px-1.5 py-0.5 rounded" style="background: var(--bg-subtle); color: var(--text-secondary)">
                {{ isEphemeralLocalNode(node.profile.id) ? '本机托管' : '内置同源' }}
              </span>
              <span v-if="node.profile.token" class="text-[11px] px-1.5 py-0.5 rounded" style="background: var(--ok-soft); color: var(--ok)">
                已配 Token
              </span>
            </div>
            <div class="mt-1 font-mono-num text-[12px] break-all" style="color: var(--text-muted)">
              {{ node.profile.baseUrl || '当前页面同源 (/api/v1)' }}
              <span v-if="node.lastError" class="ml-2" style="color: var(--warn)">· {{ node.lastError }}</span>
            </div>
          </div>

          <div class="flex items-center gap-1.5 shrink-0">
            <button
              v-if="node.profile.id !== activeNodeId"
              type="button"
              class="btn-secondary !min-h-[32px] !text-[12px]"
              @click="selectActiveNode(node.profile.id)"
            >
              设为当前
            </button>
            <button
              v-if="!isEphemeralLocalNode(node.profile.id)"
              type="button"
              class="btn-secondary !min-h-[32px] !text-[12px]"
              @click="startEdit(node.profile.id)"
            >
              编辑
            </button>
            <button
              v-if="!node.profile.builtin"
              type="button"
              class="btn-ghost !min-h-[32px] !px-2"
              style="color: var(--danger)"
              title="移除节点"
              @click="handleDeleteNode(node.profile.id, node.profile.label)"
            >
              <Icon name="trash" :size="14" />
            </button>
          </div>
        </div>
      </div>

      <!-- 新增/编辑表单 -->
      <div class="p-3.5 rounded-lg border flex flex-col gap-3" style="background: var(--bg-surface); border-color: var(--border-strong)">
        <div class="flex items-center justify-between">
          <h3 class="text-[13px] font-semibold" style="color: var(--text-primary)">
            {{ editingId ? '编辑节点' : '添加远程节点' }}
          </h3>
          <button v-if="editingId" type="button" class="btn-ghost !text-[12px]" @click="startAdd">
            取消编辑
          </button>
        </div>

        <div class="grid grid-cols-1 md:grid-cols-3 gap-2.5">
          <div>
            <label class="block text-[12px] mb-1" style="color: var(--text-secondary)">节点备注名</label>
            <input v-model="form.label" type="text" class="field-input" placeholder="如 dev-niuchangsheng" />
          </div>
          <div>
            <label class="block text-[12px] mb-1" style="color: var(--text-secondary)">节点地址（内置同源可留空）</label>
            <input
              v-model="form.baseUrl"
              type="url"
              class="field-input font-mono-num"
              placeholder="http://100.x.y.z:8080"
              :disabled="Boolean(editingId && orderedNodes.find((n) => n.profile.id === editingId)?.profile.builtin)"
            />
          </div>
          <div>
            <label class="block text-[12px] mb-1" style="color: var(--text-secondary)">Bearer API Token</label>
            <input
              v-model="form.token"
              type="password"
              autocomplete="off"
              class="field-input font-mono-num"
              placeholder="对应 server.api_token"
            />
          </div>
        </div>

        <div
          v-if="testResult"
          class="px-3 py-2 rounded-lg border text-[12px]"
          :style="
            testResult.ok
              ? { background: 'var(--ok-soft)', borderColor: 'var(--ok-border)', color: 'var(--ok)' }
              : { background: 'var(--danger-soft)', borderColor: 'var(--danger-border)', color: 'var(--danger)' }
          "
        >
          {{ testResult.text }}
        </div>

        <div class="flex flex-wrap items-center justify-end gap-2">
          <button type="button" class="btn-secondary" :disabled="testing" @click="handleTestConnection">
            <Icon name="wifi" :size="14" />
            <span>{{ testing ? '测试中...' : '测试连通性' }}</span>
          </button>
          <button type="button" class="btn-primary" @click="handleSaveNode">
            <Icon :name="editingId ? 'check' : 'plus'" :size="14" />
            <span>{{ editingId ? '保存修改' : '添加节点' }}</span>
          </button>
        </div>
      </div>
    </section>

    <!-- 界面与同步偏好 -->
    <section class="grid grid-cols-1 lg:grid-cols-2 gap-4">
      <div class="surface-panel p-4 flex flex-col gap-3.5">
        <h2 class="text-[14px] font-semibold" style="color: var(--text-primary)">界面与实时流设置</h2>

        <div class="flex flex-col gap-1.5">
          <span class="text-[12px]" style="color: var(--text-secondary)">主题外观</span>
          <div class="flex flex-wrap gap-2">
            <button
              v-for="t in [
                { id: 'light', label: '浅色 · 宣纸' },
                { id: 'dark', label: '深色 · 松烟' },
                { id: 'system', label: '跟随系统' },
              ]"
              :key="t.id"
              type="button"
              class="min-h-[34px] px-3 rounded-lg border text-[12px] font-medium cursor-pointer"
              :style="
                themePref === t.id
                  ? { background: 'var(--accent-soft)', borderColor: 'var(--accent)', color: 'var(--accent)' }
                  : { background: 'var(--bg-surface)', borderColor: 'var(--border-strong)', color: 'var(--text-secondary)' }
              "
              @click="themePref = t.id as ThemePreference"
            >
              {{ t.label }}
            </button>
          </div>
        </div>

        <div class="flex flex-col gap-1.5 pt-2 border-t" style="border-color: var(--border)">
          <div class="flex items-center justify-between gap-2">
            <span class="text-[12px]" style="color: var(--text-secondary)">前台省电策略</span>
            <span
              class="font-mono-num text-[11px] px-2 py-0.5 rounded-full border"
              style="background: var(--bg-subtle); border-color: var(--border); color: var(--text-secondary)"
            >
              {{ powerTierLabel }} · 当前 {{ effectivePollIntervalSec }}s
            </span>
          </div>
          <div class="flex flex-wrap gap-2">
            <button
              v-for="m in [
                { id: 'balanced', label: '均衡省电（推荐）' },
                { id: 'eco', label: '极致省电' },
                { id: 'realtime', label: '高频实时' },
              ]"
              :key="m.id"
              type="button"
              class="min-h-[34px] px-3 rounded-lg border text-[12px] font-medium cursor-pointer"
              :style="
                prefs.powerMode === m.id
                  ? { background: 'var(--accent-soft)', borderColor: 'var(--accent)', color: 'var(--accent)' }
                  : { background: 'var(--bg-surface)', borderColor: 'var(--border-strong)', color: 'var(--text-secondary)' }
              "
              @click="setPowerMode(m.id as PowerMode)"
            >
              {{ m.label }}
            </button>
          </div>
          <p class="text-[11.5px]" style="color: var(--text-muted)">
            {{
              prefs.powerMode === 'eco'
                ? '极致省电：轮询 ≥60s（空闲 180s），仅打开日志页才连 SSE，并禁用过渡与加载动画。'
                : prefs.powerMode === 'realtime'
                  ? '高频实时：前台不自动空闲降频，按下方周期持续同步。'
                  : '均衡省电：单次聚合快照 + ETag 304 零流量刷新；失焦或 60 秒无操作自动降频 3 倍，0 元宝告警仍实时推送。'
            }}
          </p>
        </div>

        <div class="flex items-center justify-between gap-3 pt-2 border-t" style="border-color: var(--border)">
          <div>
            <div class="text-[13px] font-medium" style="color: var(--text-primary)">SSE 实时事件流</div>
            <div class="text-[12px]" style="color: var(--text-muted)">实时推送 0 元宝红线告警与状态变更（仅在日志页推送日志流，隐藏至后台自动断开省电）</div>
          </div>
          <input v-model="prefs.sseEnabled" type="checkbox" class="w-4 h-4 accent-[var(--accent)]" @change="savePrefs()" />
        </div>

        <div class="flex items-center justify-between gap-3 pt-2 border-t" style="border-color: var(--border)">
          <div>
            <div class="text-[13px] font-medium" style="color: var(--text-primary)">多节点轮询周期</div>
            <div class="text-[12px]" style="color: var(--text-muted)">同步角色资产与健康度指标的时间间隔（窗口隐藏/退到后台时自动暂停）</div>
          </div>
          <select v-model.number="prefs.pollIntervalSec" class="field-input !w-28" @change="savePrefs()">
            <option :value="5">5 秒</option>
            <option :value="10">10 秒</option>
            <option :value="15">15 秒</option>
            <option :value="30">30 秒</option>
            <option :value="60">60 秒</option>
            <option :value="120">120 秒</option>
          </select>
        </div>
      </div>

      <!-- 运行容器与安全边界信息 -->
      <div class="surface-panel p-4 flex flex-col gap-3">
        <h2 class="text-[14px] font-semibold" style="color: var(--text-primary)">运行环境与安全边界</h2>
        <dl class="grid grid-cols-[110px_1fr] gap-y-2 text-[12px]">
          <dt style="color: var(--text-muted)">当前容器</dt>
          <dd class="font-medium" style="color: var(--text-primary)">{{ containerRuntime }}</dd>
          <dt style="color: var(--text-muted)">心动登录桥接</dt>
          <dd style="color: var(--text-secondary)">
            纯 Go 内置心动官方验证码登录（免 Python，全平台通用）
          </dd>
          <dt style="color: var(--text-muted)">远控安全建议</dt>
          <dd style="color: var(--text-secondary)">
            推荐通过 Tailscale 内网绑定 + 必填 <span class="font-mono-num">server.api_token</span> 访问远程节点，避免公网裸露端口。
          </dd>
          <dt style="color: var(--text-muted)">0 元宝红线</dt>
          <dd style="color: var(--ok)">
            引擎层与商店配置器双重拦截，任何负变动立即触发红线审计告警。
          </dd>
        </dl>
      </div>
    </section>
  </div>
</template>
