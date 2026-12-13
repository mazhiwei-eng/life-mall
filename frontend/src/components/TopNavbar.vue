<template>
  <header class="sticky top-0 z-50 border-b border-gray-100 bg-white/95 backdrop-blur">
    <div class="mx-auto flex h-16 w-full max-w-page items-center gap-2 px-3 sm:gap-3 sm:px-4 lg:gap-5 lg:px-6">
      <!-- Logo -->
      <RouterLink to="/" class="flex shrink-0 items-center gap-2">
        <span class="flex h-9 w-9 items-center justify-center rounded-xl bg-brand text-lg font-bold text-white shadow-sm">L</span>
        <span class="hidden flex-col leading-tight sm:flex">
          <span class="text-base font-semibold text-ink">LifeMall</span>
          <span class="text-[11px] text-ink-muted">生活商城</span>
        </span>
      </RouterLink>

      <!-- 城市定位 -->
      <el-dropdown trigger="click" @command="handleCityCommand">
        <button
          type="button"
          class="flex shrink-0 items-center gap-1 rounded-full px-2 py-1.5 text-sm text-ink-secondary transition-colors hover:bg-canvas hover:text-brand sm:px-2.5"
        >
          <el-icon :size="15"><Location /></el-icon>
          <span class="max-w-[56px] truncate sm:max-w-[72px]">{{ locationStore.city }}</span>
          <el-icon :size="12"><ArrowDown /></el-icon>
        </button>
        <template #dropdown>
          <el-dropdown-menu>
            <el-dropdown-item command="locate">
              <el-icon><Aim /></el-icon>
              <span>{{ locationStore.locating ? '正在定位…' : '使用浏览器定位' }}</span>
            </el-dropdown-item>
            <el-dropdown-item command="reset">
              <el-icon><RefreshLeft /></el-icon>
              <span>恢复默认（杭州）</span>
            </el-dropdown-item>
          </el-dropdown-menu>
        </template>
      </el-dropdown>

      <!-- 全局搜索 -->
      <div class="hidden min-w-0 flex-1 md:block">
        <el-input
          v-model="keyword"
          placeholder="搜索商户名、地点，回车直达商户列表"
          clearable
          @keyup.enter="handleSearch"
        >
          <template #prefix>
            <el-icon><Search /></el-icon>
          </template>
        </el-input>
      </div>

      <!-- 导航 -->
      <nav class="hidden shrink-0 items-center gap-1 text-sm md:flex">
        <RouterLink
          to="/"
          class="rounded-full px-3 py-1.5 transition-colors hover:bg-brand-light hover:text-brand"
          :class="isActive('/', true) ? 'bg-brand-light font-medium text-brand' : 'text-ink-secondary'"
        >
          首页
        </RouterLink>
        <RouterLink
          to="/shops"
          class="rounded-full px-3 py-1.5 transition-colors hover:bg-brand-light hover:text-brand"
          :class="isActive('/shops') ? 'bg-brand-light font-medium text-brand' : 'text-ink-secondary'"
        >
          商户
        </RouterLink>
      </nav>

      <div class="ml-auto flex shrink-0 items-center gap-1.5 sm:gap-2.5">
        <!-- 发笔记 -->
        <div class="hidden sm:block">
          <el-button type="primary" round @click="goCreateBlog">
            <el-icon class="mr-1"><EditPen /></el-icon>
            发笔记
          </el-button>
        </div>

        <!-- 签到 -->
        <button
          type="button"
          class="relative flex items-center gap-1 rounded-full border border-line px-2 py-1.5 text-sm text-ink-secondary transition-colors hover:border-brand hover:text-brand sm:px-3"
          :class="authStore.isLogin && authStore.signCount > 0 ? 'border-brand/40 text-brand' : ''"
          @click="handleSign"
        >
          <el-icon :size="15"><Calendar /></el-icon>
          <span class="hidden sm:inline">{{ authStore.isLogin ? `已签 ${authStore.signCount} 天` : '签到' }}</span>
        </button>

        <!-- 用户下拉 -->
        <el-dropdown v-if="authStore.isLogin" trigger="click" @command="handleUserCommand">
          <button type="button" class="flex items-center gap-2 rounded-full py-1 pl-1 pr-2 transition-colors hover:bg-canvas">
            <img
              :src="resolveMediaUrl(authStore.user?.icon || '/imgs/icons/default-icon.png')"
              alt="avatar"
              class="h-8 w-8 rounded-full border border-line object-cover"
            />
            <span class="hidden max-w-[88px] truncate text-sm text-ink-secondary lg:inline">{{ authStore.nickname }}</span>
            <el-tag v-if="authStore.isDemo" size="small" effect="plain" type="warning" class="hidden lg:inline-flex">
              体验
            </el-tag>
            <el-icon :size="12"><ArrowDown /></el-icon>
          </button>
          <template #dropdown>
            <el-dropdown-menu>
              <el-dropdown-item command="profile">
                <el-icon><User /></el-icon>
                <span>个人中心</span>
              </el-dropdown-item>
              <el-dropdown-item command="myBlogs">
                <el-icon><Notebook /></el-icon>
                <span>我的笔记</span>
              </el-dropdown-item>
              <el-dropdown-item divided command="logout">
                <el-icon><SwitchButton /></el-icon>
                <span>退出登录</span>
              </el-dropdown-item>
            </el-dropdown-menu>
          </template>
        </el-dropdown>

        <el-button v-else type="primary" plain round @click="authStore.openLoginModal()">
          登录 / 体验
        </el-button>
      </div>
    </div>
  </header>
</template>

<script setup lang="ts">
import { ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { Aim, ArrowDown, Calendar, EditPen, Location, Notebook, RefreshLeft, Search, SwitchButton, User } from '@element-plus/icons-vue'

import { useAuthStore } from '@/stores/auth'
import { useLocationStore } from '@/stores/location'
import { resolveMediaUrl } from '@/utils/media'

const route = useRoute()
const router = useRouter()
const authStore = useAuthStore()
const locationStore = useLocationStore()

const keyword = ref('')

watch(
  () => route.query.keyword,
  (value) => {
    keyword.value = typeof value === 'string' ? value : ''
  },
  { immediate: true },
)

function isActive(path: string, exact = false): boolean {
  if (exact) {
    return route.path === path
  }
  return route.path === path || route.path.startsWith(`${path}/`)
}

function handleSearch(): void {
  const value = keyword.value.trim()
  if (!value) {
    return
  }
  void router.push({ path: '/shops', query: { keyword: value } })
}

async function handleCityCommand(command: string): Promise<void> {
  if (command === 'locate') {
    await locationStore.locate()
  } else if (command === 'reset') {
    locationStore.resetToDefault()
  }
}

function goCreateBlog(): void {
  if (!authStore.isLogin) {
    authStore.openLoginModal('/blogs/new')
    return
  }
  void router.push('/blogs/new')
}

async function handleSign(): Promise<void> {
  if (!authStore.isLogin) {
    authStore.openLoginModal()
    return
  }
  await authStore.signIn()
}

async function handleUserCommand(command: string): Promise<void> {
  if (command === 'profile') {
    void router.push('/me')
  } else if (command === 'myBlogs') {
    void router.push({ path: '/me', query: { tab: 'blogs' } })
  } else if (command === 'logout') {
    await authStore.logout()
    if (route.meta.requiresAuth) {
      void router.push('/')
    }
  }
}
</script>
