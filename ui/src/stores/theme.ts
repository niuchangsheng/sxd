import { ref, watch } from 'vue'

export type ThemePreference = 'light' | 'dark' | 'system'

const STORAGE_KEY = 'sxd.theme.v1'

function loadPref(): ThemePreference {
  const raw = localStorage.getItem(STORAGE_KEY)
  if (raw === 'light' || raw === 'dark' || raw === 'system') return raw
  return 'light'
}

export const themePref = ref<ThemePreference>(loadPref())
export const resolvedTheme = ref<'light' | 'dark'>('light')

function applyTheme(pref: ThemePreference) {
  const prefersDark =
    typeof window !== 'undefined' &&
    window.matchMedia('(prefers-color-scheme: dark)').matches
  const next: 'light' | 'dark' =
    pref === 'system' ? (prefersDark ? 'dark' : 'light') : pref
  resolvedTheme.value = next
  document.documentElement.setAttribute('data-theme', next)
  const meta = document.querySelector('meta[name="theme-color"]')
  if (meta) {
    meta.setAttribute('content', next === 'dark' ? '#121413' : '#F6F5F1')
  }
  const bridge = (window as unknown as { sxdAndroid?: { setThemeMode?: (dark: boolean) => void } })
    .sxdAndroid
  bridge?.setThemeMode?.(next === 'dark')
}

export function initTheme() {
  applyTheme(themePref.value)
  watch(themePref, (val) => {
    localStorage.setItem(STORAGE_KEY, val)
    applyTheme(val)
  })
  if (typeof window !== 'undefined') {
    window
      .matchMedia('(prefers-color-scheme: dark)')
      .addEventListener('change', () => {
        if (themePref.value === 'system') applyTheme('system')
      })
  }
}

export function toggleQuickTheme() {
  themePref.value = resolvedTheme.value === 'dark' ? 'light' : 'dark'
}
