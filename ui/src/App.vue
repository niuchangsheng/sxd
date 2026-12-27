<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import Icon, { type IconName } from '@/components/Icon.vue'
import {
  activeNode,
  activeNodeId,
  aggregatedIngotStatus,
  disposeNodeStore,
  initNodeStore,
  orderedNodes,
  selectActiveNode,
  setActiveConsoleTab,
  setNodeToken,
} from '@/stores/nodes'
import { initTheme, resolvedTheme, toggleQuickTheme } from '@/stores/theme'
import { dismissToast, toasts } from '@/stores/toast'
import type { NavTab } from '@/types/api'
import ConfigView from '@/views/ConfigView.vue'
import DashboardView from '@/views/DashboardView.vue'
import LogsView from '@/views/LogsView.vue'
import ResourcesView from '@/views/ResourcesView.vue'
import RoleDetailView from '@/views/RoleDetailView.vue'
import RoutinesView from '@/views/RoutinesView.vue'
import SettingsView from '@/views/SettingsView.vue'

const currentTab = ref<NavTab>('dashboard')
const focusRoleId = ref<string>('')
const quickTokenInput = ref('')

const navItems: Array<{ id: NavTab; label: string; shortLabel: string; icon: IconName }> = [
  { id: 'dashboard', label: '全局总览', shortLabel: '总览', icon: 'dashboard' },
  { id: 'hero', label: '阵容养成', shortLabel: '阵容', icon: 'hero' },
  { id: 'resources', label: '资源总览', shortLabel: '资源', icon: 'layers' },
  { id: 'routines', label: '玩法调度', shortLabel: '玩法', icon: 'routines' },
  { id: 'config', label: '配置与商店', shortLabel: '配置', icon: 'config' },
  { id: 'logs', label: '实时日志', shortLabel: '日志', icon: 'logs' },
  { id: 'settings', label: '节点与设置', shortLabel: '设置', icon: 'settings' },
]

const currentTitle = computed(
  () => navItems.find((i) => i.id === currentTab.value)?.label ?? '神仙道助手',
)

function handleNavigate(tab: NavTab, ctx?: { nodeId?: string; roleId?: string }) {
  if (ctx?.nodeId && ctx.nodeId !== activeNodeId.value) {
    selectActiveNode(ctx.nodeId)
  }
  focusRoleId.value = ctx?.roleId ?? ''
  currentTab.value = tab
}

function submitQuickToken() {
  if (!quickTokenInput.value.trim()) return
  setNodeToken(activeNodeId.value, quickTokenInput.value)
  quickTokenInput.value = ''
}

watch(
  currentTab,
  (tab) => {
    setActiveConsoleTab(tab)
  },
  { immediate: true },
)

onMounted(() => {
  initTheme()
  initNodeStore()
})

onUnmounted(() => {
  disposeNodeStore()
})
</script>

<template>
  <div class="min-h-screen flex flex-col lg:flex-row" style="background: var(--bg-canvas); color: var(--text-primary)">
    <!-- 桌面端左侧导航栏 -->
    <aside
      class="hidden lg:flex lg:flex-col lg:w-60 lg:fixed lg:inset-y-0 border-r z-20"
      style="background: var(--bg-surface); border-color: var(--border)"
    >
      <div class="h-14 px-4 flex items-center justify-between border-b" style="border-color: var(--border)">
        <div class="min-w-0">
          <div class="text-[15px] font-bold tracking-tight truncate">神仙道助手</div>
          <div class="font-mono-num text-[11px] truncate" style="color: var(--text-muted)">
            sxd-pie-ng · {{ activeNode.health?.version || 'v1' }}
          </div>
        </div>
        <button
          type="button"
          class="btn-ghost !p-1.5"
          :title="resolvedTheme === 'dark' ? '切换浅色主题' : '切换深色主题'"
          @click="toggleQuickTheme"
        >
          <Icon :name="resolvedTheme === 'dark' ? 'sun' : 'moon'" :size="16" />
        </button>
      </div>

      <nav class="p-2.5 flex flex-col gap-1" aria-label="主导航">
        <button
          v-for="item in navItems"
          :key="item.id"
          type="button"
          class="w-full min-h-[40px] px-3 rounded-lg flex items-center gap-2.5 text-[13.5px] font-medium cursor-pointer transition-colors"
          :style="
            currentTab === item.id
              ? { background: 'var(--accent-soft)', color: 'var(--accent)' }
              : { background: 'transparent', color: 'var(--text-secondary)' }
          "
          @click="handleNavigate(item.id)"
        >
          <Icon :name="item.icon" :size="16" />
          <span>{{ item.label }}</span>
        </button>
      </nav>

      <!-- 侧边栏节点快速切换 -->
      <div class="mt-auto p-3 border-t flex flex-col gap-2" style="border-color: var(--border)">
        <div class="flex items-center justify-between text-[11px] font-medium" style="color: var(--text-muted)">
          <span>活跃节点 ({{ orderedNodes.length }})</span>
          <button type="button" class="cursor-pointer hover:underline" @click="handleNavigate('settings')">
            管理
          </button>
        </div>
        <div class="flex flex-col gap-1 max-h-40 overflow-y-auto">
          <button
            v-for="node in orderedNodes"
            :key="`rail-${node.profile.id}`"
            type="button"
            class="w-full px-2.5 py-2 rounded-md border text-left flex items-center justify-between gap-2 cursor-pointer"
            :style="
              node.profile.id === activeNodeId
                ? { background: 'var(--bg-subtle)', borderColor: 'var(--border-strong)', color: 'var(--text-primary)' }
                : { background: 'transparent', borderColor: 'transparent', color: 'var(--text-secondary)' }
            "
            @click="selectActiveNode(node.profile.id)"
          >
            <span class="flex items-center gap-2 min-w-0">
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
              <span class="text-[12px] font-medium truncate">
                {{ node.health?.node_name || node.profile.label }}
              </span>
            </span>
            <span class="font-mono-num text-[11px] shrink-0" style="color: var(--text-muted)">
              {{ node.health ? `${node.health.roles_online}/${node.health.roles_total}` : '--' }}
            </span>
          </button>
        </div>
      </div>
    </aside>

    <!-- 右侧主工作区 -->
    <div class="flex-1 flex flex-col min-w-0 lg:pl-60">
      <!-- 顶部固定栏：当前节点 + 0 元宝红线常驻守卫（适配安全区，避免被状态栏/刘海遮挡无法点击） -->
      <header
        class="sticky top-0 z-20 safe-pt border-b"
        style="background: var(--bg-surface); border-color: var(--border)"
      >
        <div class="h-14 px-3.5 sm:px-4 lg:px-6 flex items-center justify-between gap-2.5">
        <div class="flex items-center gap-2 min-w-0">
          <h1 class="text-[15px] font-semibold tracking-tight truncate">{{ currentTitle }}</h1>
          <select
            :value="activeNodeId"
            aria-label="切换当前控制节点"
            class="field-input !min-h-[34px] !py-1 !px-2 !w-auto max-w-[132px] sm:max-w-[175px] !text-[12px]"
            @change="selectActiveNode(($event.target as HTMLSelectElement).value)"
          >
            <option v-for="node in orderedNodes" :key="`sel-${node.profile.id}`" :value="node.profile.id">
              {{ node.health?.node_name || node.profile.label }}
            </option>
          </select>
        </div>

        <div class="flex items-center gap-1.5 sm:gap-2 shrink-0">
          <!-- 0 元宝红线常驻徽章 -->
          <button
            type="button"
            class="inline-flex items-center gap-1.5 min-h-[34px] px-2.5 rounded-full border text-[12px] font-medium cursor-pointer"
            :style="
              aggregatedIngotStatus.alertCount > 0
                ? { background: 'var(--danger)', borderColor: 'var(--danger)', color: '#fff' }
                : { background: 'var(--ok-soft)', borderColor: 'var(--ok-border)', color: 'var(--ok)' }
            "
            @click="handleNavigate('dashboard')"
          >
            <Icon :name="aggregatedIngotStatus.alertCount > 0 ? 'alert' : 'shield-check'" :size="14" />
            <span class="hidden sm:inline">0 元宝红线</span>
            <span class="font-mono-num">
              {{ aggregatedIngotStatus.alertCount > 0 ? `告警 ${aggregatedIngotStatus.alertCount}` : '安全' }}
            </span>
          </button>

          <button
            type="button"
            class="btn-ghost !min-h-[36px] !min-w-[36px] !p-1.5 lg:hidden"
            :aria-label="resolvedTheme === 'dark' ? '切换浅色主题' : '切换深色主题'"
            @click="toggleQuickTheme"
          >
            <Icon :name="resolvedTheme === 'dark' ? 'sun' : 'moon'" :size="16" />
          </button>
        </div>
        </div>
      </header>

      <!-- 主内容区 -->
      <main class="flex-1 w-full max-w-[1440px] mx-auto px-2.5 sm:px-5 lg:px-6 py-3 sm:py-4 pb-[calc(4.75rem+env(safe-area-inset-bottom))] lg:pb-8">
        <!-- 当前节点 401 鉴权快捷引导条 -->
        <div
          v-if="activeNode.status === 'unauthorized'"
          class="mb-4 p-4 rounded-xl border flex flex-col sm:flex-row sm:items-center justify-between gap-3"
          style="background: var(--warn-soft); border-color: var(--warn-border)"
        >
          <div class="min-w-0">
            <div class="font-semibold text-[14px]" style="color: var(--text-primary)">
              节点「{{ activeNode.profile.label }}」已启用控制面鉴权 (401)
            </div>
            <p class="text-[12px] mt-0.5" style="color: var(--text-secondary)">
              请输入该节点配置文件中的 <span class="font-mono-num">server.api_token</span>（或环境变量 <span class="font-mono-num">SXD_API_TOKEN</span>）以建立连接。
            </p>
          </div>
          <form class="flex items-center gap-2 shrink-0" @submit.prevent="submitQuickToken">
            <input
              v-model="quickTokenInput"
              type="password"
              class="field-input !w-52 font-mono-num"
              placeholder="输入 Bearer Token"
            />
            <button type="submit" class="btn-primary !min-h-[38px]">连接</button>
          </form>
        </div>

        <DashboardView v-if="currentTab === 'dashboard'" @navigate="handleNavigate" />
        <RoleDetailView v-else-if="currentTab === 'hero'" :initial-role-id="focusRoleId" />
        <ResourcesView v-else-if="currentTab === 'resources'" :initial-role-id="focusRoleId" />
        <RoutinesView v-else-if="currentTab === 'routines'" :initial-role-id="focusRoleId" @navigate="handleNavigate" />
        <ConfigView v-else-if="currentTab === 'config'" />
        <LogsView v-else-if="currentTab === 'logs'" :initial-role-id="focusRoleId" />
        <SettingsView v-else-if="currentTab === 'settings'" />
      </main>
    </div>

    <!-- 移动端底部 7-Tab 导航栏（触控目标 >= 44px） -->
    <nav
      class="lg:hidden fixed bottom-0 inset-x-0 z-20 border-t safe-pb"
      style="background: var(--bg-surface); border-color: var(--border)"
      aria-label="底部导航"
    >
      <div class="grid grid-cols-7 h-14">
        <button
          v-for="item in navItems"
          :key="`mob-${item.id}`"
          type="button"
          class="flex flex-col items-center justify-center gap-0.5 min-h-[44px] px-0.5 text-[10px] font-medium cursor-pointer active:scale-95 transition-transform"
          :style="{ color: currentTab === item.id ? 'var(--accent)' : 'var(--text-muted)' }"
          @click="handleNavigate(item.id)"
        >
          <Icon :name="item.icon" :size="17" />
          <span class="truncate max-w-full">{{ item.shortLabel }}</span>
        </button>
      </div>
    </nav>

    <!-- 右下角 Toast 通知栈 -->
    <div
      class="fixed right-3 bottom-20 lg:bottom-4 z-50 flex flex-col gap-2 max-w-sm w-[calc(100vw-24px)] pointer-events-none"
      aria-live="polite"
    >
      <div
        v-for="t in toasts"
        :key="t.id"
        class="pointer-events-auto px-3.5 py-2.5 rounded-lg border flex items-center justify-between gap-2 text-[12.5px] font-medium"
        :style="
          t.tone === 'ok'
            ? { background: 'var(--bg-surface)', borderColor: 'var(--ok-border)', color: 'var(--ok)' }
            : t.tone === 'danger'
              ? { background: 'var(--danger-soft)', borderColor: 'var(--danger-border)', color: 'var(--danger)' }
              : t.tone === 'warn'
                ? { background: 'var(--warn-soft)', borderColor: 'var(--warn-border)', color: 'var(--warn)' }
                : { background: 'var(--bg-surface)', borderColor: 'var(--border-strong)', color: 'var(--text-primary)' }
        "
      >
        <span class="break-words">{{ t.message }}</span>
        <button type="button" class="shrink-0 opacity-70 hover:opacity-100 cursor-pointer" @click="dismissToast(t.id)">
          <Icon name="x" :size="14" />
        </button>
      </div>
    </div>
  </div>
</template>
