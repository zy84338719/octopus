import { createRouter, createWebHistory } from 'vue-router'
import { isLoggedIn } from '../api/auth'

const router = createRouter({
  history: createWebHistory(),
  routes: [
    { path: '/login', component: () => import('../views/LoginView.vue'), meta: { public: true } },
    { path: '/', redirect: '/dashboard' },
    { path: '/dashboard', component: () => import('../views/Dashboard.vue') },
    { path: '/platform', component: () => import('../views/PlatformManage.vue'), meta: { admin: true } },
    { path: '/channels', component: () => import('../views/ChannelManage.vue') },
    { path: '/subscribers', component: () => import('../views/SubscriberManage.vue') },
    { path: '/apikeys', component: () => import('../views/ApiKeyManage.vue') },
    { path: '/tasks', component: () => import('../views/TaskManage.vue') },
    { path: '/content', component: () => import('../views/ContentPreview.vue') },
    { path: '/templates', component: () => import('../views/TemplateManage.vue') },
    { path: '/history', component: () => import('../views/SendHistory.vue') },
    { path: '/tickets', component: () => import('../views/AlertTicketsView.vue') },
    { path: '/sessions', component: () => import('../views/AgentSessionsView.vue') },
    { path: '/inbox', component: () => import('../views/InboxView.vue') },
    { path: '/docs', component: () => import('../views/ApiDocsView.vue') },
  ],
})

// 认证守卫：未登录一律先去登录页（记录原目标，登录后回跳）
router.beforeEach((to) => {
  if (to.meta?.public) return true
  if (!isLoggedIn()) {
    return { path: '/login', query: { redirect: to.fullPath } }
  }
  return true
})

// 权限守卫：admin 页面由后端身份接口复核（zeus admin 角色）
router.beforeEach(async (to) => {
  if (!to.meta?.admin) return true
  try {
    const { getMe } = await import('../api/auth')
    const user = await getMe()
    if (user.role !== 'admin') return '/dashboard'
    return true
  } catch {
    return '/dashboard'
  }
})

export default router
