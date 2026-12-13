<template>
  <div class="w-full">
    <!-- 主操作：一键体验登录 -->
    <el-button
      type="primary"
      size="large"
      round
      class="w-full"
      :loading="guestLoading"
      :disabled="presetLoadingKey !== ''"
      @click="handleGuest"
    >
      🚀 一键体验登录（推荐访客）
    </el-button>
    <p class="mt-2 text-center text-xs text-ink-muted">
      无需注册，立刻体验点赞、收藏、抢券等完整功能
    </p>

    <!-- 预置达人快捷登录 -->
    <div class="mt-4">
      <p class="text-xs text-ink-muted">或直接进入达人账号</p>
      <div class="mt-2 grid grid-cols-3 gap-2">
        <el-button
          v-for="preset in PRESET_ACCOUNTS"
          :key="preset.key"
          round
          size="small"
          class="!m-0"
          :loading="presetLoadingKey === preset.key"
          :disabled="guestLoading || (presetLoadingKey !== '' && presetLoadingKey !== preset.key)"
          @click="handlePreset(preset.key)"
        >
          {{ preset.label }}
        </el-button>
      </div>
    </div>

    <div class="my-5 flex items-center gap-3 text-xs text-ink-muted">
      <span class="h-px flex-1 bg-line"></span>
      <span class="shrink-0">或使用手机号登录</span>
      <span class="h-px flex-1 bg-line"></span>
    </div>

    <el-tabs v-model="activeTab">
      <!-- 验证码登录 -->
      <el-tab-pane label="验证码登录" name="code">
        <el-form
          ref="codeFormRef"
          :model="codeForm"
          :rules="codeRules"
          label-position="top"
          hide-required-asterisk
          @submit.prevent
        >
          <el-form-item prop="phone">
            <el-input
              v-model="codeForm.phone"
              size="large"
              maxlength="11"
              clearable
              placeholder="请输入手机号"
            >
              <template #prefix>
                <el-icon><Iphone /></el-icon>
              </template>
            </el-input>
          </el-form-item>

          <el-form-item prop="code">
            <div class="flex w-full items-center gap-2">
              <el-input
                v-model="codeForm.code"
                size="large"
                maxlength="6"
                clearable
                placeholder="请输入验证码"
                @keyup.enter="submitCode"
              >
                <template #prefix>
                  <el-icon><ChatDotRound /></el-icon>
                </template>
              </el-input>
              <el-button
                size="large"
                round
                class="shrink-0"
                :loading="sendingCode"
                :disabled="sendingCode || codeCountdown > 0"
                @click="handleSendCode"
              >
                {{ codeCountdown > 0 ? `${codeCountdown}s 后重发` : '获取验证码' }}
              </el-button>
            </div>
          </el-form-item>

          <el-button
            type="primary"
            size="large"
            round
            class="mt-1 w-full"
            :loading="codeLoading"
            @click="submitCode"
          >
            验证码登录
          </el-button>
        </el-form>
      </el-tab-pane>

      <!-- 密码登录 -->
      <el-tab-pane label="密码登录" name="password">
        <el-form
          ref="passwordFormRef"
          :model="passwordForm"
          :rules="passwordRules"
          label-position="top"
          hide-required-asterisk
          @submit.prevent
        >
          <el-form-item prop="phone">
            <el-input
              v-model="passwordForm.phone"
              size="large"
              maxlength="11"
              clearable
              placeholder="请输入手机号"
            >
              <template #prefix>
                <el-icon><Iphone /></el-icon>
              </template>
            </el-input>
          </el-form-item>

          <el-form-item prop="password">
            <el-input
              v-model="passwordForm.password"
              size="large"
              type="password"
              show-password
              maxlength="32"
              placeholder="请输入密码"
              @keyup.enter="submitPassword"
            >
              <template #prefix>
                <el-icon><Lock /></el-icon>
              </template>
            </el-input>
          </el-form-item>

          <el-button
            type="primary"
            size="large"
            round
            class="mt-1 w-full"
            :loading="passwordLoading"
            @click="submitPassword"
          >
            密码登录
          </el-button>
        </el-form>
      </el-tab-pane>
    </el-tabs>

    <!-- 用户协议 -->
    <div class="mt-3">
      <el-checkbox v-model="agreed">
        <span class="text-xs text-ink-muted">
          我已阅读并同意
          <span class="text-brand">《用户协议》</span>
          和
          <span class="text-brand">《隐私政策》</span>
        </span>
      </el-checkbox>
    </div>

    <p v-if="props.redirect" class="mt-2 text-center text-xs text-ink-muted">
      登录后将自动返回刚才访问的页面
    </p>
  </div>
</template>

<script setup lang="ts">
import { onBeforeUnmount, reactive, ref } from 'vue'
import { ElMessage } from 'element-plus'
import type { FormInstance, FormRules } from 'element-plus'
import { ChatDotRound, Iphone, Lock } from '@element-plus/icons-vue'

import { demoLogin, login, sendCode } from '@/api/user'
import { useAuthStore } from '@/stores/auth'
import type { LoginRespData } from '@/types/api'

interface PresetAccount {
  key: string
  label: string
}

interface CodeLoginForm {
  phone: string
  code: string
}

interface PasswordLoginForm {
  phone: string
  password: string
}

const props = withDefaults(defineProps<{ redirect?: string }>(), {
  redirect: '',
})

const emit = defineEmits<{ success: [] }>()

const authStore = useAuthStore()

const PHONE_PATTERN = /^1\d{10}$/

const PRESET_ACCOUNTS: PresetAccount[] = [
  { key: 'xiaoyu', label: '小鱼同学' },
  { key: 'keke', label: '可可今天不吃肉' },
  { key: 'keaiduo', label: '可爱多' },
]

const activeTab = ref('code')
const agreed = ref(false)

const guestLoading = ref(false)
const presetLoadingKey = ref('')
const codeLoading = ref(false)
const passwordLoading = ref(false)
const sendingCode = ref(false)
const codeCountdown = ref(0)

const codeFormRef = ref<FormInstance>()
const passwordFormRef = ref<FormInstance>()

const codeForm = reactive<CodeLoginForm>({ phone: '', code: '' })
const passwordForm = reactive<PasswordLoginForm>({ phone: '', password: '' })

const codeRules: FormRules = {
  phone: [
    { required: true, message: '请输入手机号', trigger: 'blur' },
    { pattern: PHONE_PATTERN, message: '请输入 11 位有效手机号', trigger: 'blur' },
  ],
  code: [{ required: true, message: '请输入验证码', trigger: 'blur' }],
}

const passwordRules: FormRules = {
  phone: [
    { required: true, message: '请输入手机号', trigger: 'blur' },
    { pattern: PHONE_PATTERN, message: '请输入 11 位有效手机号', trigger: 'blur' },
  ],
  password: [{ required: true, message: '请输入密码', trigger: 'blur' }],
}

let countdownTimer: ReturnType<typeof setInterval> | null = null

function ensureAgreed(): boolean {
  if (!agreed.value) {
    ElMessage.warning('请先阅读并同意用户协议')
    return false
  }
  return true
}

function stopCountdown(): void {
  if (countdownTimer !== null) {
    clearInterval(countdownTimer)
    countdownTimer = null
  }
}

function startCountdown(seconds = 60): void {
  stopCountdown()
  codeCountdown.value = seconds
  countdownTimer = setInterval(() => {
    codeCountdown.value -= 1
    if (codeCountdown.value <= 0) {
      codeCountdown.value = 0
      stopCountdown()
    }
  }, 1000)
}

async function validateForm(form: FormInstance | undefined): Promise<boolean> {
  if (!form) {
    return true
  }
  try {
    return await form.validate()
  } catch {
    return false
  }
}

/** 登录成功统一收尾：刷新全局用户态、提示、抛出 success 事件（跳转由父级决定） */
async function finishLogin(data: LoginRespData, message: string): Promise<void> {
  await authStore.afterLogin(data)
  ElMessage.success(message)
  emit('success')
}

async function handleGuest(): Promise<void> {
  // 体验登录不涉及手机号等个人信息，保持「一键进入」，不强制勾选协议；手机号登录仍必须勾选
  if (guestLoading.value || presetLoadingKey.value !== '') {
    return
  }
  guestLoading.value = true
  try {
    const data = await demoLogin({ mode: 'guest' })
    await finishLogin(data, '已进入体验模式')
  } catch {
    // 错误提示已由 axios 拦截器统一处理，这里仅复位 loading
  } finally {
    guestLoading.value = false
  }
}

async function handlePreset(accountKey: string): Promise<void> {
  if (guestLoading.value || presetLoadingKey.value !== '') {
    return
  }
  presetLoadingKey.value = accountKey
  try {
    const data = await demoLogin({ mode: 'preset', accountKey })
    await finishLogin(data, '已切换体验账号')
  } catch {
    // 错误提示已由 axios 拦截器统一处理
  } finally {
    presetLoadingKey.value = ''
  }
}

async function handleSendCode(): Promise<void> {
  if (sendingCode.value || codeCountdown.value > 0) {
    return
  }
  const phone = codeForm.phone.trim()
  if (!PHONE_PATTERN.test(phone)) {
    ElMessage.warning('请输入正确的 11 位手机号')
    return
  }
  sendingCode.value = true
  try {
    await sendCode(phone)
    ElMessage.success('验证码已发送，请注意查收')
    startCountdown()
  } catch {
    // 错误提示已由 axios 拦截器统一处理
  } finally {
    sendingCode.value = false
  }
}

async function submitCode(): Promise<void> {
  if (!ensureAgreed() || codeLoading.value) {
    return
  }
  codeForm.phone = codeForm.phone.trim()
  codeForm.code = codeForm.code.trim()
  if (!(await validateForm(codeFormRef.value))) {
    return
  }
  codeLoading.value = true
  try {
    const data = await login({ phone: codeForm.phone, code: codeForm.code })
    await finishLogin(data, '登录成功')
  } catch {
    // 错误提示已由 axios 拦截器统一处理
  } finally {
    codeLoading.value = false
  }
}

async function submitPassword(): Promise<void> {
  if (!ensureAgreed() || passwordLoading.value) {
    return
  }
  passwordForm.phone = passwordForm.phone.trim()
  passwordForm.password = passwordForm.password.trim()
  if (!(await validateForm(passwordFormRef.value))) {
    return
  }
  passwordLoading.value = true
  try {
    const data = await login({
      phone: passwordForm.phone,
      password: passwordForm.password,
    })
    await finishLogin(data, '登录成功')
  } catch {
    // 错误提示已由 axios 拦截器统一处理
  } finally {
    passwordLoading.value = false
  }
}

onBeforeUnmount(stopCountdown)
</script>
