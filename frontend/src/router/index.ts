import { createRouter, createWebHistory, type RouteRecordRaw } from 'vue-router'

import { useAuthStore } from '@/stores/auth'

const routes: RouteRecordRaw[] = [
  {
    path: '/',
    component: () => import('@/layouts/MainLayout.vue'),
    children: [
      {
        path: '',
        name: 'home',
        component: () => import('@/views/HomeView.vue'),
        meta: { title: '首页' },
      },
      {
        path: 'shops',
        name: 'shop-list',
        component: () => import('@/views/ShopListView.vue'),
        meta: { title: '商户列表' },
      },
      {
        path: 'shops/:id',
        name: 'shop-detail',
        component: () => import('@/views/ShopDetailView.vue'),
        meta: { title: '商户详情' },
      },
      {
        path: 'blogs/new',
        name: 'blog-edit',
        component: () => import('@/views/BlogEditView.vue'),
        meta: { title: '发布探店笔记', requiresAuth: true },
      },
      {
        path: 'blogs/:id',
        name: 'blog-detail',
        component: () => import('@/views/BlogDetailView.vue'),
        meta: { title: '探店笔记' },
      },
      {
        path: 'me',
        name: 'profile',
        component: () => import('@/views/ProfileView.vue'),
        meta: { title: '个人中心', requiresAuth: true },
      },
      {
        path: 'users/:id',
        name: 'user-profile',
        component: () => import('@/views/UserProfileView.vue'),
        meta: { title: '用户主页' },
      },
      {
        path: 'login',
        name: 'login',
        component: () => import('@/views/LoginView.vue'),
        meta: { title: '登录' },
      },
    ],
  },
  {
    path: '/:pathMatch(.*)*',
    redirect: '/',
  },
]

const router = createRouter({
  history: createWebHistory(import.meta.env.BASE_URL),
  routes,
  scrollBehavior(_to, _from, savedPosition) {
    if (savedPosition) {
      return savedPosition
    }
    return { top: 0, behavior: 'smooth' }
  },
})

router.beforeEach((to) => {
  const auth = useAuthStore()
  if (to.meta.requiresAuth && !auth.isLogin) {
    return {
      path: '/login',
      query: { redirect: to.fullPath },
    }
  }
  return true
})

router.afterEach((to) => {
  const title = to.meta.title as string | undefined
  document.title = title ? `${title} - LifeMall 生活商城` : 'LifeMall 生活商城'
})

export default router
