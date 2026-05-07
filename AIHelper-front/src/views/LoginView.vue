<script setup lang="ts">
import { ref, computed } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { login, register } from '../api/auth'

const route = useRoute()
const router = useRouter()

const authMode = ref<'login' | 'register'>('login')
const username = ref('')
const password = ref('')
const name = ref('')
const email = ref('')
const loading = ref(false)
const errorMsg = ref('')
const formVisible = ref(false)

const titleText = computed(() =>
  authMode.value === 'login' ? '欢迎回来' : '创建账号',
)
const subtitleText = computed(() =>
  authMode.value === 'login'
    ? '登录后即可与 AI 助手对话'
    : '注册成功将自动登录并进入对话',
)

function switchMode(mode: 'login' | 'register') {
  authMode.value = mode
  errorMsg.value = ''
}

async function submit() {
  const user = username.value.trim()
  const pass = password.value.trim()
  if (!user || !pass || loading.value) return
  if (authMode.value === 'register' && pass.length < 6) {
    errorMsg.value = '密码至少 6 位'
    return
  }

  errorMsg.value = ''
  loading.value = true
  try {
    if (authMode.value === 'login') {
      await login(user, pass)
    } else {
      await register({
        username: user,
        password: pass,
        name: name.value.trim(),
        email: email.value.trim(),
      })
    }
    password.value = ''
    const redirect = typeof route.query.redirect === 'string' ? route.query.redirect : '/chat'
    await router.replace(redirect || '/chat')
  } catch (e) {
    errorMsg.value = e instanceof Error ? e.message : '操作失败'
  } finally {
    loading.value = false
  }
}

// 首屏表单渐入
requestAnimationFrame(() => {
  formVisible.value = true
})
</script>

<template>
  <div class="login-page">
    <div class="bg-layer" aria-hidden="true">
      <div class="orb orb-1" />
      <div class="orb orb-2" />
      <div class="orb orb-3" />
      <div class="grid-overlay" />
    </div>

    <div class="content">
      <header class="brand">
        <div class="logo-wrap">
          <span class="logo-icon">✦</span>
        </div>
        <h1 class="brand-title">AIHelper</h1>
        <p class="brand-tag">智能对话 · 安全登录</p>
      </header>

      <div
        class="card"
        :class="{ 'card--visible': formVisible }"
      >
        <div class="card-glow" aria-hidden="true" />

        <div class="tabs">
          <button
            type="button"
            :class="['tab', { active: authMode === 'login' }]"
            :disabled="loading"
            @click="switchMode('login')"
          >
            登录
          </button>
          <button
            type="button"
            :class="['tab', { active: authMode === 'register' }]"
            :disabled="loading"
            @click="switchMode('register')"
          >
            注册
          </button>
          <span
            class="tab-indicator"
            :class="{ register: authMode === 'register' }"
          />
        </div>

        <h2 class="card-title">{{ titleText }}</h2>
        <p class="card-sub">{{ subtitleText }}</p>

        <Transition name="shake">
          <div
            v-if="errorMsg"
            class="alert"
            role="alert"
          >
            {{ errorMsg }}
          </div>
        </Transition>

        <form
          class="form"
          @submit.prevent="submit"
        >
          <TransitionGroup
            name="field"
            tag="div"
            class="extra-fields"
          >
            <label
              v-if="authMode === 'register'"
              key="name"
              class="field"
            >
              <span class="label">昵称</span>
              <input
                v-model="name"
                type="text"
                autocomplete="nickname"
                placeholder="选填"
                :disabled="loading"
              >
            </label>
            <label
              v-if="authMode === 'register'"
              key="email"
              class="field"
            >
              <span class="label">邮箱</span>
              <input
                v-model="email"
                type="email"
                autocomplete="email"
                placeholder="选填"
                :disabled="loading"
              >
            </label>
          </TransitionGroup>

          <label class="field">
            <span class="label">用户名</span>
            <input
              v-model="username"
              type="text"
              autocomplete="username"
              placeholder="请输入用户名"
              required
              :disabled="loading"
            >
          </label>

          <label class="field">
            <span class="label">密码</span>
            <input
              v-model="password"
              type="password"
              autocomplete="current-password"
              placeholder="至少 6 位（注册时）"
              required
              :disabled="loading"
            >
          </label>

          <button
            type="submit"
            class="submit-btn"
            :disabled="loading || !username.trim() || !password.trim()"
          >
            <span
              v-if="loading"
              class="btn-spinner"
            />
            <span>{{ loading ? '请稍候…' : authMode === 'login' ? '进入对话' : '注册并登录' }}</span>
          </button>
        </form>
      </div>

      <p class="footer-hint">本地开发请确保后端已启动 · <code>/api/v1</code></p>
    </div>
  </div>
</template>

<style scoped>
.login-page {
  min-height: 100vh;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 2rem 1.25rem;
  position: relative;
  overflow: hidden;
  background: #070b14;
}

.bg-layer {
  position: absolute;
  inset: 0;
  pointer-events: none;
}

.orb {
  position: absolute;
  border-radius: 50%;
  filter: blur(80px);
  opacity: 0.55;
  animation: float 18s ease-in-out infinite;
}

.orb-1 {
  width: 420px;
  height: 420px;
  background: radial-gradient(circle, #6366f1 0%, transparent 70%);
  top: -120px;
  left: -80px;
  animation-delay: 0s;
}

.orb-2 {
  width: 360px;
  height: 360px;
  background: radial-gradient(circle, #22d3ee 0%, transparent 70%);
  bottom: -100px;
  right: -60px;
  animation-delay: -6s;
}

.orb-3 {
  width: 280px;
  height: 280px;
  background: radial-gradient(circle, #a855f7 0%, transparent 70%);
  top: 40%;
  left: 50%;
  transform: translate(-50%, -50%);
  animation-delay: -12s;
}

.grid-overlay {
  position: absolute;
  inset: 0;
  background-image:
    linear-gradient(rgba(255, 255, 255, 0.03) 1px, transparent 1px),
    linear-gradient(90deg, rgba(255, 255, 255, 0.03) 1px, transparent 1px);
  background-size: 48px 48px;
  mask-image: radial-gradient(ellipse 80% 60% at 50% 40%, black 20%, transparent 100%);
}

@keyframes float {
  0%,
  100% {
    transform: translate(0, 0) scale(1);
  }
  33% {
    transform: translate(30px, -20px) scale(1.05);
  }
  66% {
    transform: translate(-20px, 15px) scale(0.95);
  }
}

.content {
  position: relative;
  z-index: 1;
  width: 100%;
  max-width: 440px;
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 1.75rem;
}

.brand {
  text-align: center;
  animation: fade-down 0.8s ease-out both;
}

.logo-wrap {
  width: 56px;
  height: 56px;
  margin: 0 auto 0.75rem;
  border-radius: 16px;
  background: linear-gradient(135deg, #6366f1, #8b5cf6);
  display: flex;
  align-items: center;
  justify-content: center;
  box-shadow: 0 12px 40px rgba(99, 102, 241, 0.45);
  animation: pulse-glow 3s ease-in-out infinite;
}

.logo-icon {
  font-size: 1.5rem;
  color: #fff;
}

.brand-title {
  margin: 0;
  font-size: 1.75rem;
  font-weight: 700;
  letter-spacing: -0.02em;
  background: linear-gradient(90deg, #e2e8f0, #94a3b8);
  -webkit-background-clip: text;
  background-clip: text;
  color: transparent;
}

.brand-tag {
  margin: 0.35rem 0 0;
  font-size: 0.875rem;
  color: #64748b;
}

.card {
  width: 100%;
  padding: 2rem 1.75rem;
  border-radius: 20px;
  background: rgba(15, 23, 42, 0.65);
  border: 1px solid rgba(148, 163, 184, 0.12);
  backdrop-filter: blur(20px);
  box-shadow:
    0 0 0 1px rgba(255, 255, 255, 0.04) inset,
    0 24px 80px rgba(0, 0, 0, 0.45);
  position: relative;
  opacity: 0;
  transform: translateY(16px) scale(0.98);
  transition:
    opacity 0.55s cubic-bezier(0.22, 1, 0.36, 1),
    transform 0.55s cubic-bezier(0.22, 1, 0.36, 1);
}

.card--visible {
  opacity: 1;
  transform: translateY(0) scale(1);
}

.card-glow {
  position: absolute;
  top: -1px;
  left: 50%;
  width: 60%;
  height: 2px;
  transform: translateX(-50%);
  background: linear-gradient(90deg, transparent, #6366f4, #22d3ee, transparent);
  border-radius: 2px;
  opacity: 0.9;
  animation: shimmer 4s ease-in-out infinite;
}

@keyframes shimmer {
  0%,
  100% {
    opacity: 0.5;
    filter: blur(1px);
  }
  50% {
    opacity: 1;
    filter: blur(0);
  }
}

.tabs {
  display: flex;
  position: relative;
  gap: 0.25rem;
  padding: 0.25rem;
  margin-bottom: 1.5rem;
  background: rgba(30, 41, 59, 0.8);
  border-radius: 12px;
}

.tab {
  flex: 1;
  position: relative;
  z-index: 1;
  border: none;
  background: transparent;
  color: #94a3b8;
  font-size: 0.9rem;
  font-weight: 500;
  padding: 0.55rem 0.75rem;
  border-radius: 10px;
  cursor: pointer;
  transition: color 0.25s ease;
}

.tab.active {
  color: #f8fafc;
}

.tab-indicator {
  position: absolute;
  top: 0.25rem;
  bottom: 0.25rem;
  left: 0.25rem;
  width: calc(50% - 0.375rem);
  background: linear-gradient(135deg, #4f46e5, #7c3aed);
  border-radius: 10px;
  transition: left 0.35s cubic-bezier(0.22, 1, 0.36, 1);
  box-shadow: 0 4px 20px rgba(79, 70, 229, 0.35);
}

.tab-indicator.register {
  left: calc(50% + 0.125rem);
}

.card-title {
  margin: 0;
  font-size: 1.25rem;
  font-weight: 600;
  color: #f1f5f9;
}

.card-sub {
  margin: 0.35rem 0 1.25rem;
  font-size: 0.8125rem;
  color: #64748b;
  line-height: 1.5;
}

.alert {
  padding: 0.65rem 0.85rem;
  margin-bottom: 1rem;
  border-radius: 10px;
  font-size: 0.8125rem;
  color: #fecaca;
  background: rgba(127, 29, 29, 0.35);
  border: 1px solid rgba(248, 113, 113, 0.25);
}

.form {
  display: flex;
  flex-direction: column;
  gap: 1rem;
}

.extra-fields {
  display: flex;
  flex-direction: column;
  gap: 1rem;
}

.field {
  display: flex;
  flex-direction: column;
  gap: 0.35rem;
}

.label {
  font-size: 0.75rem;
  font-weight: 500;
  color: #94a3b8;
  text-transform: uppercase;
  letter-spacing: 0.06em;
}

.field input {
  width: 100%;
  padding: 0.75rem 1rem;
  border-radius: 12px;
  border: 1px solid rgba(148, 163, 184, 0.2);
  background: rgba(15, 23, 42, 0.6);
  color: #f8fafc;
  font-size: 0.9375rem;
  transition:
    border-color 0.2s,
    box-shadow 0.2s;
}

.field input::placeholder {
  color: #475569;
}

.field input:focus {
  outline: none;
  border-color: #6366f1;
  box-shadow: 0 0 0 3px rgba(99, 102, 241, 0.2);
}

.field input:disabled {
  opacity: 0.6;
  cursor: not-allowed;
}

.submit-btn {
  margin-top: 0.5rem;
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 0.5rem;
  width: 100%;
  padding: 0.9rem 1rem;
  border: none;
  border-radius: 12px;
  font-size: 0.9375rem;
  font-weight: 600;
  color: #fff;
  cursor: pointer;
  background: linear-gradient(135deg, #4f46e5, #7c3aed);
  box-shadow: 0 8px 32px rgba(79, 70, 229, 0.35);
  transition:
    transform 0.2s ease,
    box-shadow 0.2s ease;
}

.submit-btn:hover:not(:disabled) {
  transform: translateY(-1px);
  box-shadow: 0 12px 40px rgba(79, 70, 229, 0.45);
}

.submit-btn:active:not(:disabled) {
  transform: translateY(0);
}

.submit-btn:disabled {
  opacity: 0.5;
  cursor: not-allowed;
  transform: none;
}

.btn-spinner {
  width: 18px;
  height: 18px;
  border: 2px solid rgba(255, 255, 255, 0.3);
  border-top-color: #fff;
  border-radius: 50%;
  animation: spin 0.7s linear infinite;
}

@keyframes spin {
  to {
    transform: rotate(360deg);
  }
}

.footer-hint {
  margin: 0;
  font-size: 0.75rem;
  color: #475569;
  text-align: center;
}

.footer-hint code {
  font-size: 0.7rem;
  padding: 0.15rem 0.4rem;
  border-radius: 6px;
  background: rgba(30, 41, 59, 0.8);
  color: #94a3b8;
}

.field-enter-active,
.field-leave-active {
  transition: all 0.3s ease;
}

.field-enter-from,
.field-leave-to {
  opacity: 0;
  transform: translateY(-8px);
}

.shake-enter-active {
  animation: shake-in 0.4s ease;
}

@keyframes shake-in {
  0% {
    opacity: 0;
    transform: translateX(-6px);
  }
  25% {
    transform: translateX(6px);
  }
  50% {
    transform: translateX(-4px);
  }
  75% {
    transform: translateX(4px);
  }
  100% {
    opacity: 1;
    transform: translateX(0);
  }
}

@keyframes fade-down {
  from {
    opacity: 0;
    transform: translateY(-12px);
  }
  to {
    opacity: 1;
    transform: translateY(0);
  }
}

@keyframes pulse-glow {
  0%,
  100% {
    box-shadow: 0 12px 40px rgba(99, 102, 241, 0.45);
  }
  50% {
    box-shadow: 0 12px 48px rgba(34, 211, 238, 0.35);
  }
}

@media (prefers-reduced-motion: reduce) {
  .orb,
  .logo-wrap,
  .card-glow,
  .btn-spinner {
    animation: none;
  }

  .card {
    opacity: 1;
    transform: none;
  }
}
</style>
