import { ref } from 'vue'

const THEME_KEY = 'octopus-theme'

const isDark = ref(false)

function initTheme() {
  const saved = localStorage.getItem(THEME_KEY)
  if (saved === 'dark') {
    isDark.value = true
  } else if (saved === 'light') {
    isDark.value = false
  } else {
    isDark.value = window.matchMedia('(prefers-color-scheme: dark)').matches
  }
  syncClass()
}

function toggleTheme() {
  isDark.value = !isDark.value
  localStorage.setItem(THEME_KEY, isDark.value ? 'dark' : 'light')
  syncClass()
}

function syncClass() {
  document.documentElement.classList.toggle('dark', isDark.value)
}

export function useTheme() {
  return { isDark, toggleTheme, initTheme }
}
