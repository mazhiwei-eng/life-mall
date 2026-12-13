<template>
  <div class="flex min-h-screen flex-col bg-canvas">
    <TopNavbar />

    <main class="flex-1 pb-16 pt-6">
      <RouterView v-slot="{ Component }">
        <transition name="fade" mode="out-in">
          <component :is="Component" />
        </transition>
      </RouterView>
    </main>

    <footer class="border-t border-line bg-white py-6">
      <div class="lm-page flex flex-col items-center justify-between gap-2 text-xs text-ink-muted sm:flex-row">
        <p>© {{ year }} LifeMall 生活商城 · Vue 3 桌面端重构演示</p>
        <p>Go + Gin + Redis + RabbitMQ · 阿里云 OSS 图片存储</p>
      </div>
    </footer>

    <!-- 全局登录弹窗 -->
    <LoginModal />
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { RouterView } from 'vue-router'

import TopNavbar from '@/components/TopNavbar.vue'
import LoginModal from '@/components/LoginModal.vue'

const year = computed(() => new Date().getFullYear())
</script>
