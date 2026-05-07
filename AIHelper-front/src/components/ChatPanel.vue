<script setup lang="ts">
import { nextTick, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { sendChatWithSession, sendChatWithSessionStream, type RAGMode } from '../api/chat'
import { assistantMessageHtml, userMessageParagraphs } from '../utils/messageRender'

interface Message {
  role: 'user' | 'assistant'
  content: string
  time: string
}

const props = defineProps<{
  sessionId: string
  initialMessages: Message[]
}>()

const emit = defineEmits<{
  (e: 'session-created', sessionID: string): void
}>()

const router = useRouter()

const messages = ref<Message[]>([])
const inputText = ref('')
const loading = ref(false)
const errorMsg = ref('')
const listRef = ref<HTMLElement | null>(null)
const selectedModel = ref<'dashscope' | 'openai'>('dashscope')
const replyMode = ref<'stream' | 'normal'>('stream')
const ragMode = ref<RAGMode>('auto')

watch(
  () => props.initialMessages,
  (next) => {
    messages.value = [...next]
    scrollToBottom()
  },
  { immediate: true },
)

watch(
  () => props.sessionId,
  () => {
    errorMsg.value = ''
    inputText.value = ''
  },
)

function formatTime() {
  const now = new Date()
  return now.toLocaleTimeString('zh-CN', {
    hour: '2-digit',
    minute: '2-digit',
  })
}

function scrollToBottom() {
  nextTick(() => {
    listRef.value?.scrollTo({ top: listRef.value.scrollHeight, behavior: 'smooth' })
  })
}

async function handleSend() {
  const text = inputText.value.trim()
  if (!text || loading.value) return

  errorMsg.value = ''
  inputText.value = ''

  messages.value.push({
    role: 'user',
    content: text,
    time: formatTime(),
  })

  loading.value = true
  scrollToBottom()

  try {
    if (replyMode.value === 'stream') {
      messages.value.push({
        role: 'assistant',
        content: '',
        time: formatTime(),
      })
      const assistantMsgIndex = messages.value.length - 1
      scrollToBottom()

      let emittedSessionID = false
      const { session_id, reply } = await sendChatWithSessionStream(
        text,
        selectedModel.value,
        props.sessionId,
        ragMode.value,
        (newSessionID) => {
          if (newSessionID && !emittedSessionID && newSessionID !== props.sessionId) {
            emittedSessionID = true
            emit('session-created', newSessionID)
          }
        },
        (chunk) => {
          const current = messages.value[assistantMsgIndex]
          if (current) {
            current.content += chunk
          }
          scrollToBottom()
        },
      )

      if (session_id && !emittedSessionID && session_id !== props.sessionId) {
        emit('session-created', session_id)
      }
      const current = messages.value[assistantMsgIndex]
      if (current && !current.content && reply) {
        current.content = reply
      }
    } else {
      const { session_id, reply } = await sendChatWithSession(
        text,
        selectedModel.value,
        props.sessionId,
        ragMode.value,
      )
      if (session_id && session_id !== props.sessionId) {
        emit('session-created', session_id)
      }
      messages.value.push({
        role: 'assistant',
        content: reply,
        time: formatTime(),
      })
    }
  } catch (e) {
    const msg = e instanceof Error ? e.message : '请求失败'
    if (msg.includes('登录') || msg.includes('重新登录')) {
      await router.replace({ name: 'login', query: { redirect: '/chat' } })
      return
    }
    errorMsg.value = msg
    messages.value.push({
      role: 'assistant',
      content: `❌ ${msg}`,
      time: formatTime(),
    })
  } finally {
    loading.value = false
    await nextTick()
    scrollToBottom()
  }
}
</script>

<template>
  <div class="chat-shell">
    <div
      ref="listRef"
      class="message-list"
    >
      <div class="msg-stack">
        <div
          v-if="messages.length === 0"
          class="empty"
        >
          <div class="empty-icon">💬</div>
          <p class="empty-title">开始新对话</p>
          <p class="empty-desc">输入问题，AI 将为你解答</p>
        </div>
        <TransitionGroup
          v-else
          name="msg"
          tag="div"
          class="msg-list"
        >
          <div
            v-for="(msg, i) in messages"
            :key="'m-' + i"
            :class="['row', msg.role]"
          >
            <div class="bubble-wrap">
              <div class="bubble">
                <div
                  v-if="msg.role === 'assistant'"
                  class="content assistant-html"
                  v-html="assistantMessageHtml(msg.content)"
                />
                <div
                  v-else
                  class="content user-text"
                >
                  <p
                    v-for="(block, bi) in userMessageParagraphs(msg.content)"
                    :key="bi"
                    class="user-block"
                  >
                    {{ block }}
                  </p>
                </div>
                <div class="time">{{ msg.time }}</div>
              </div>
            </div>
          </div>
        </TransitionGroup>
      </div>

      <div
        v-if="loading"
        class="row assistant"
      >
        <div class="bubble-wrap">
          <div class="bubble loading">
            <span class="dot" />
            <span class="dot" />
            <span class="dot" />
          </div>
        </div>
      </div>
    </div>

    <Transition name="slide-up">
      <div
        v-if="errorMsg"
        class="toast"
        role="status"
      >
        {{ errorMsg }}
      </div>
    </Transition>

    <div class="composer">
      <div class="model-row">
        <label
          class="model-label"
          for="model-select"
        >
          模型
        </label>
        <select
          id="model-select"
          v-model="selectedModel"
          class="model-select"
          :disabled="loading"
        >
          <option value="dashscope">DashScope</option>
          <option value="openai">OpenAI</option>
        </select>
        <label
          class="model-label"
          for="reply-mode-select"
        >
          响应方式
        </label>
        <select
          id="reply-mode-select"
          v-model="replyMode"
          class="model-select"
          :disabled="loading"
        >
          <option value="stream">流式（默认）</option>
          <option value="normal">普通</option>
        </select>
        <label
          class="model-label"
          for="rag-mode-select"
        >
          知识库
        </label>
        <select
          id="rag-mode-select"
          v-model="ragMode"
          class="model-select"
          :disabled="loading"
        >
          <option value="auto">开启检索</option>
          <option value="off">关闭检索</option>
        </select>
      </div>
      <div class="composer-inner">
        <textarea
          v-model="inputText"
          placeholder="输入你的问题，Enter 发送…"
          :disabled="loading"
          rows="2"
          @keydown.enter.exact.prevent="handleSend"
        />
        <button
          type="button"
          class="send"
          :disabled="!inputText.trim() || loading"
          @click="handleSend"
        >
          <span class="send-label">{{ loading ? '…' : '发送' }}</span>
          <span
            v-if="!loading"
            class="send-glow"
            aria-hidden="true"
          />
        </button>
      </div>
    </div>
  </div>
</template>

<style scoped>
.chat-shell {
  display: flex;
  flex-direction: column;
  height: 100%;
  min-height: 420px;
  max-height: calc(100vh - 8rem);
  border-radius: 18px;
  background: rgba(15, 23, 42, 0.55);
  border: 1px solid rgba(148, 163, 184, 0.12);
  backdrop-filter: blur(20px);
  box-shadow:
    0 0 0 1px rgba(255, 255, 255, 0.04) inset,
    0 20px 60px rgba(0, 0, 0, 0.35);
  overflow: hidden;
}

.message-list {
  flex: 1;
  overflow-y: auto;
  padding: 1.25rem 1.25rem 0.5rem;
  scroll-behavior: smooth;
}

.msg-stack {
  display: flex;
  flex-direction: column;
  gap: 1rem;
  min-height: 120px;
}

.msg-list {
  display: flex;
  flex-direction: column;
  gap: 1rem;
}

.empty {
  text-align: center;
  padding: 2.5rem 1rem;
  color: #64748b;
}

.empty-icon {
  font-size: 2.5rem;
  margin-bottom: 0.5rem;
  animation: float-soft 4s ease-in-out infinite;
}

.empty-title {
  margin: 0;
  font-size: 1rem;
  font-weight: 600;
  color: #94a3b8;
}

.empty-desc {
  margin: 0.35rem 0 0;
  font-size: 0.8125rem;
}

@keyframes float-soft {
  0%,
  100% {
    transform: translateY(0);
  }
  50% {
    transform: translateY(-6px);
  }
}

.row {
  display: flex;
}

.row.user {
  justify-content: flex-end;
}

.row.assistant {
  justify-content: flex-start;
}

.bubble-wrap {
  max-width: 82%;
}

.bubble {
  padding: 0.85rem 1.05rem;
  border-radius: 16px;
  font-size: 0.9rem;
  line-height: 1.55;
  position: relative;
}

.row.user .bubble {
  background: linear-gradient(135deg, #4f46e5, #7c3aed);
  color: #f8fafc;
  border-bottom-right-radius: 6px;
  box-shadow: 0 10px 30px rgba(79, 70, 229, 0.25);
}

.row.assistant .bubble {
  background: rgba(30, 41, 59, 0.85);
  color: #e2e8f0;
  border: 1px solid rgba(148, 163, 184, 0.12);
  border-bottom-left-radius: 6px;
}

.user-text .user-block {
  margin: 0 0 0.6em;
  white-space: pre-wrap;
  word-break: break-word;
}

.user-text .user-block:last-child {
  margin-bottom: 0;
}

.assistant-html :deep(p) {
  margin: 0 0 0.65em;
  white-space: pre-wrap;
  word-break: break-word;
}

.assistant-html :deep(p:last-child) {
  margin-bottom: 0;
}

.assistant-html :deep(h1),
.assistant-html :deep(h2),
.assistant-html :deep(h3),
.assistant-html :deep(h4) {
  margin: 0.9em 0 0.45em;
  font-weight: 600;
  line-height: 1.35;
  color: #f1f5f9;
}

.assistant-html :deep(h1) {
  font-size: 1.15em;
}

.assistant-html :deep(h2) {
  font-size: 1.08em;
}

.assistant-html :deep(h3),
.assistant-html :deep(h4) {
  font-size: 1.02em;
}

.assistant-html :deep(h1:first-child),
.assistant-html :deep(h2:first-child),
.assistant-html :deep(h3:first-child),
.assistant-html :deep(h4:first-child) {
  margin-top: 0;
}

.assistant-html :deep(ul),
.assistant-html :deep(ol) {
  margin: 0.35em 0 0.65em;
  padding-left: 1.35em;
}

.assistant-html :deep(li) {
  margin: 0.2em 0;
}

.assistant-html :deep(li > p) {
  margin: 0.15em 0;
}

.assistant-html :deep(blockquote) {
  margin: 0.5em 0;
  padding: 0.35em 0 0.35em 0.85em;
  border-left: 3px solid rgba(99, 102, 241, 0.55);
  color: #cbd5e1;
}

.assistant-html :deep(hr) {
  margin: 0.85em 0;
  border: none;
  border-top: 1px solid rgba(148, 163, 184, 0.2);
}

.assistant-html :deep(pre) {
  margin: 0.55em 0 0.75em;
  padding: 0.75rem 0.9rem;
  border-radius: 10px;
  overflow-x: auto;
  background: rgba(15, 23, 42, 0.92);
  border: 1px solid rgba(148, 163, 184, 0.15);
  font-size: 0.82em;
  line-height: 1.45;
}

.assistant-html :deep(code) {
  font-family: ui-monospace, 'Cascadia Code', 'Consolas', monospace;
  font-size: 0.92em;
}

.assistant-html :deep(pre code) {
  font-size: inherit;
  background: none;
  padding: 0;
}

.assistant-html :deep(p code),
.assistant-html :deep(li code) {
  padding: 0.12em 0.35em;
  border-radius: 6px;
  background: rgba(15, 23, 42, 0.75);
  border: 1px solid rgba(148, 163, 184, 0.12);
}

.assistant-html :deep(table) {
  width: 100%;
  margin: 0.55em 0 0.75em;
  border-collapse: collapse;
  font-size: 0.88em;
}

.assistant-html :deep(th),
.assistant-html :deep(td) {
  border: 1px solid rgba(148, 163, 184, 0.2);
  padding: 0.4em 0.55em;
  text-align: left;
}

.assistant-html :deep(th) {
  background: rgba(15, 23, 42, 0.65);
  font-weight: 600;
}

.assistant-html :deep(a) {
  color: #a5b4fc;
  text-decoration: underline;
  text-underline-offset: 2px;
}

.assistant-html :deep(a:hover) {
  color: #c7d2fe;
}

.time {
  margin-top: 0.35rem;
  font-size: 0.68rem;
  opacity: 0.75;
}

.bubble.loading {
  display: flex;
  gap: 5px;
  padding: 1rem 1.2rem;
}

.dot {
  width: 7px;
  height: 7px;
  border-radius: 50%;
  background: #818cf8;
  animation: bounce 1.2s ease-in-out infinite both;
}

.dot:nth-child(2) {
  animation-delay: 0.15s;
}

.dot:nth-child(3) {
  animation-delay: 0.3s;
}

@keyframes bounce {
  0%,
  80%,
  100% {
    transform: scale(0.7);
    opacity: 0.5;
  }
  40% {
    transform: scale(1);
    opacity: 1;
  }
}

.msg-move,
.msg-enter-active,
.msg-leave-active {
  transition: all 0.35s ease;
}

.msg-enter-from {
  opacity: 0;
  transform: translateY(10px);
}

.msg-leave-to {
  opacity: 0;
}

.toast {
  margin: 0 1.25rem 0.5rem;
  padding: 0.55rem 0.85rem;
  border-radius: 10px;
  font-size: 0.8rem;
  color: #fecaca;
  background: rgba(127, 29, 29, 0.35);
  border: 1px solid rgba(248, 113, 113, 0.2);
}

.slide-up-enter-active,
.slide-up-leave-active {
  transition: all 0.3s ease;
}

.slide-up-enter-from,
.slide-up-leave-to {
  opacity: 0;
  transform: translateY(8px);
}

.composer {
  padding: 1rem 1.25rem 1.25rem;
  background: linear-gradient(180deg, transparent, rgba(15, 23, 42, 0.9));
}

.model-row {
  display: flex;
  align-items: center;
  gap: 0.5rem;
  margin-bottom: 0.75rem;
}

.model-label {
  font-size: 0.78rem;
  color: #94a3b8;
}

.model-select {
  min-width: 140px;
  padding: 0.38rem 0.55rem;
  border-radius: 9px;
  border: 1px solid rgba(148, 163, 184, 0.25);
  background: rgba(15, 23, 42, 0.75);
  color: #e2e8f0;
  font-size: 0.78rem;
}

.model-select:focus {
  outline: none;
  border-color: #6366f1;
}

.model-select:disabled {
  opacity: 0.6;
}

.composer-inner {
  display: flex;
  gap: 0.75rem;
  align-items: flex-end;
}

.composer-inner textarea {
  flex: 1;
  padding: 0.85rem 1rem;
  border-radius: 14px;
  border: 1px solid rgba(148, 163, 184, 0.2);
  background: rgba(15, 23, 42, 0.75);
  color: #f1f5f9;
  font-size: 0.9rem;
  resize: none;
  font-family: inherit;
  transition:
    border-color 0.2s,
    box-shadow 0.2s;
}

.composer-inner textarea::placeholder {
  color: #475569;
}

.composer-inner textarea:focus {
  outline: none;
  border-color: #6366f1;
  box-shadow: 0 0 0 3px rgba(99, 102, 241, 0.2);
}

.composer-inner textarea:disabled {
  opacity: 0.6;
  cursor: not-allowed;
}

.send {
  position: relative;
  flex-shrink: 0;
  padding: 0.85rem 1.35rem;
  border: none;
  border-radius: 14px;
  font-weight: 600;
  font-size: 0.875rem;
  color: #fff;
  cursor: pointer;
  background: linear-gradient(135deg, #4f46e5, #7c3aed);
  overflow: hidden;
  transition: transform 0.2s ease;
}

.send:hover:not(:disabled) {
  transform: translateY(-2px);
}

.send:disabled {
  opacity: 0.45;
  cursor: not-allowed;
  transform: none;
}

.send-label {
  position: relative;
  z-index: 1;
}

.send-glow {
  position: absolute;
  inset: -50%;
  background: conic-gradient(from 180deg, transparent, rgba(255, 255, 255, 0.25), transparent);
  animation: spin-slow 4s linear infinite;
  opacity: 0.6;
}

@keyframes spin-slow {
  to {
    transform: rotate(360deg);
  }
}

@media (prefers-reduced-motion: reduce) {
  .empty-icon,
  .dot,
  .send-glow {
    animation: none;
  }

  .msg-enter-active,
  .msg-leave-active {
    transition: none;
  }
}
</style>
