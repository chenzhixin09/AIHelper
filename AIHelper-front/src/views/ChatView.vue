<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { clearSession, getCurrentUser } from '../api/auth'
import {
  deleteRAGDoc,
  deleteSession,
  fetchRAGDocs,
  fetchSessionMessages,
  fetchSessions,
  renameSession,
  uploadRAGDoc,
  type RAGDoc,
  type ChatSession,
  type ChatHistoryMessage,
} from '../api/chat'
import ChatPanel from '../components/ChatPanel.vue'

const router = useRouter()
const user = ref(getCurrentUser())
const sessions = ref<ChatSession[]>([])
const activeSessionID = ref('')
const loadingSessions = ref(false)
const panelMessages = ref<Array<{ role: 'user' | 'assistant'; content: string; time: string }>>([])
const menuSessionID = ref('')
const deleteModalSession = ref<{ id: string; title: string } | null>(null)
const renameModalSession = ref<{ id: string; oldTitle: string } | null>(null)
const renameInput = ref('')
const modalError = ref('')
const ragDocs = ref<RAGDoc[]>([])
const loadingRAGDocs = ref(false)
const uploadingRAG = ref(false)
const ragError = ref('')
const ragPollingTimer = ref<number | null>(null)

const displayName = computed(() => user.value?.username || '用户')

onMounted(() => {
  user.value = getCurrentUser()
  startNewSession()
  void loadSessions()
  void loadRAGDocs()
  window.addEventListener('click', closeMenu)
})

onBeforeUnmount(() => {
  window.removeEventListener('click', closeMenu)
  stopRAGPolling()
})

function logout() {
  clearSession()
  router.replace({ name: 'login' })
}

function formatTime(text: string) {
  const date = new Date(text)
  if (Number.isNaN(date.getTime())) return ''
  return date.toLocaleTimeString('zh-CN', { hour: '2-digit', minute: '2-digit' })
}

async function loadSessions() {
  loadingSessions.value = true
  try {
    const list = await fetchSessions()
    sessions.value = list
    if (!activeSessionID.value) {
      activeSessionID.value = ''
      panelMessages.value = []
      return
    }

    const exists = list.some((s) => s.id === activeSessionID.value)
    if (!exists) {
      activeSessionID.value = ''
      panelMessages.value = []
    }
  } finally {
    loadingSessions.value = false
  }
}

async function loadRAGDocs() {
  loadingRAGDocs.value = true
  ragError.value = ''
  try {
    const docs = await fetchRAGDocs()
    ragDocs.value = docs.map((doc) => ({
      ...doc,
      status: normalizeRAGStatus(doc.status),
    }))
    if (ragDocs.value.some((doc) => doc.status === 'processing')) {
      startRAGPolling()
    } else {
      stopRAGPolling()
    }
  } catch (error) {
    ragError.value = error instanceof Error ? error.message : '加载知识库失败'
  } finally {
    loadingRAGDocs.value = false
  }
}

function normalizeRAGStatus(status: string): RAGDoc['status'] {
  const value = String(status || '').trim().toLowerCase()
  if (value === 'ready') return 'ready'
  if (value === 'failed') return 'failed'
  return 'processing'
}

function startRAGPolling() {
  if (ragPollingTimer.value !== null) return
  ragPollingTimer.value = window.setInterval(() => {
    void loadRAGDocs()
  }, 3000)
}

function stopRAGPolling() {
  if (ragPollingTimer.value === null) return
  window.clearInterval(ragPollingTimer.value)
  ragPollingTimer.value = null
}

function formatRAGStatus(status: RAGDoc['status']) {
  if (status === 'ready') return '已就绪'
  if (status === 'failed') return '失败'
  return '处理中'
}

function ragStatusClass(status: RAGDoc['status']) {
  return `status-${status}`
}

async function handlePickRAGFile(event: Event) {
  const target = event.target as HTMLInputElement
  const file = target.files?.[0]
  target.value = ''
  if (!file) return

  uploadingRAG.value = true
  ragError.value = ''
  try {
    await uploadRAGDoc(file)
    await loadRAGDocs()
  } catch (error) {
    ragError.value = error instanceof Error ? error.message : '上传失败'
  } finally {
    uploadingRAG.value = false
  }
}

async function handleDeleteRAGDoc(doc: RAGDoc) {
  const ok = window.confirm(`确认删除文档「${doc.file_name}」吗？`)
  if (!ok) return
  ragError.value = ''
  try {
    await deleteRAGDoc(doc.doc_id)
    await loadRAGDocs()
  } catch (error) {
    ragError.value = error instanceof Error ? error.message : '删除失败'
  }
}

async function selectSession(sessionID: string) {
  activeSessionID.value = sessionID
  const history = await fetchSessionMessages(sessionID)
  panelMessages.value = history.map((m: ChatHistoryMessage) => ({
    role: m.is_user ? 'user' : 'assistant',
    content: m.content,
    time: formatTime(m.created_at),
  }))
}

async function handleDeleteSession(sessionID: string) {
  menuSessionID.value = ''
  const target = sessions.value.find((s) => s.id === sessionID)
  deleteModalSession.value = {
    id: sessionID,
    title: target?.title || '新会话',
  }
}

function closeDeleteModal() {
  deleteModalSession.value = null
}

async function confirmDeleteSession() {
  if (!deleteModalSession.value) return
  const sessionID = deleteModalSession.value.id
  await deleteSession(sessionID)
  if (activeSessionID.value === sessionID) {
    startNewSession()
  }
  await loadSessions()
  closeDeleteModal()
}

function toggleMenu(sessionID: string) {
  menuSessionID.value = menuSessionID.value === sessionID ? '' : sessionID
}

function closeMenu() {
  menuSessionID.value = ''
}

async function handleRenameSession(sessionID: string, oldTitle: string) {
  menuSessionID.value = ''
  renameModalSession.value = { id: sessionID, oldTitle: oldTitle || '新会话' }
  renameInput.value = oldTitle || ''
  modalError.value = ''
}

function closeRenameModal() {
  renameModalSession.value = null
  renameInput.value = ''
  modalError.value = ''
}

async function confirmRenameSession() {
  if (!renameModalSession.value) return
  const nextTitle = renameInput.value.trim()
  if (!nextTitle) {
    modalError.value = '会话名称不能为空'
    return
  }
  await renameSession(renameModalSession.value.id, nextTitle)
  await loadSessions()
  closeRenameModal()
}

async function handleSessionCreated(sessionID: string) {
  if (sessionID) {
    activeSessionID.value = sessionID
  }
  await loadSessions()
}

function startNewSession() {
  activeSessionID.value = ''
  panelMessages.value = []
  localStorage.removeItem('aihelper_session_id')
}
</script>

<template>
  <div class="chat-page">
    <div
      class="ambient"
      aria-hidden="true"
    >
      <div class="blob b1" />
      <div class="blob b2" />
    </div>

    <aside class="sidebar">
      <div class="sidebar-brand">
        <span class="spark">✦</span>
        <div>
          <div class="sidebar-title">AIHelper</div>
          <div class="sidebar-sub">对话工作台</div>
        </div>
      </div>

      <div class="user-card">
        <div class="avatar">{{ displayName.slice(0, 1).toUpperCase() }}</div>
        <div class="user-meta">
          <div class="user-name">{{ displayName }}</div>
          <div class="user-hint">已登录 · JWT 会话</div>
        </div>
      </div>

      <nav class="nav">
        <div class="nav-head">
          <div class="nav-title">会话历史</div>
          <button
            type="button"
            class="new-session-btn"
            @click="startNewSession"
          >
            + 新会话
          </button>
        </div>
        <div
          v-if="loadingSessions"
          class="nav-empty"
        >
          加载中...
        </div>
        <div
          v-else-if="sessions.length === 0"
          class="nav-empty"
        >
          暂无会话，先发一条消息吧
        </div>
        <div
          v-for="s in sessions"
          :key="s.id"
          :class="['session-item', { active: s.id === activeSessionID }]"
        >
          <div class="session-row">
            <button
              type="button"
              class="session-main-btn"
              @click="selectSession(s.id)"
            >
              <div class="session-title">{{ s.title || '新会话' }}</div>
            </button>
            <button
              type="button"
              class="session-more-btn"
              title="更多操作"
              @click.stop="toggleMenu(s.id)"
            >
              ···
            </button>
            <div
              v-if="menuSessionID === s.id"
              class="session-menu"
              @click.stop
            >
              <button
                type="button"
                class="session-menu-item"
                @click="handleRenameSession(s.id, s.title || '')"
              >
                重命名
              </button>
              <button
                type="button"
                class="session-menu-item danger"
                @click="handleDeleteSession(s.id)"
              >
                删除
              </button>
            </div>
          </div>
          <div class="session-time">{{ new Date(s.updated_at).toLocaleString('zh-CN') }}</div>
        </div>
      </nav>

      <section class="rag-box">
        <div class="rag-head">
          <div class="rag-title">知识库文档</div>
          <label
            class="rag-upload-btn"
            :class="{ disabled: uploadingRAG }"
          >
            {{ uploadingRAG ? '上传中...' : '+ 上传' }}
            <input
              type="file"
              accept=".txt,.md,text/plain,text/markdown"
              :disabled="uploadingRAG"
              @change="handlePickRAGFile"
            >
          </label>
        </div>
        <div
          v-if="loadingRAGDocs"
          class="rag-empty"
        >
          文档加载中...
        </div>
        <div
          v-else-if="ragDocs.length === 0"
          class="rag-empty"
        >
          暂无知识库文档
        </div>
        <div
          v-for="doc in ragDocs"
          :key="doc.doc_id"
          class="rag-doc-item"
        >
          <div class="rag-doc-main">
            <div
              class="rag-status"
              :class="ragStatusClass(doc.status)"
            >
              {{ formatRAGStatus(doc.status) }}
            </div>
            <div class="rag-doc-name">{{ doc.file_name }}</div>
          </div>
          <button
            type="button"
            class="rag-delete-btn"
            @click="handleDeleteRAGDoc(doc)"
          >
            删除
          </button>
          <div
            v-if="doc.error_msg"
            class="rag-doc-error"
          >
            {{ doc.error_msg }}
          </div>
        </div>
        <div
          v-if="ragError"
          class="rag-error"
        >
          {{ ragError }}
        </div>
      </section>

      <button
        type="button"
        class="logout"
        @click="logout"
      >
        退出登录
      </button>
    </aside>

    <main class="main">
      <header class="top-bar">
        <h1>智能助手</h1>
        <p>会话接口：<code>/api/v1/AI/sessions</code> · <code>/api/v1/AI/sessions/:session_id/messages</code></p>
      </header>
      <div class="panel-wrap">
        <ChatPanel
          :session-id="activeSessionID"
          :initial-messages="panelMessages"
          @session-created="handleSessionCreated"
        />
      </div>
    </main>

    <div
      v-if="deleteModalSession"
      class="modal-mask"
      @click="closeDeleteModal"
    >
      <div
        class="modal-card"
        @click.stop
      >
        <div class="modal-title">删除会话</div>
        <div class="modal-desc">
          确认删除会话「{{ deleteModalSession.title }}」吗？删除后不可恢复。
        </div>
        <div class="modal-actions">
          <button
            type="button"
            class="modal-btn ghost"
            @click="closeDeleteModal"
          >
            取消
          </button>
          <button
            type="button"
            class="modal-btn danger"
            @click="confirmDeleteSession"
          >
            删除
          </button>
        </div>
      </div>
    </div>

    <div
      v-if="renameModalSession"
      class="modal-mask"
      @click="closeRenameModal"
    >
      <div
        class="modal-card"
        @click.stop
      >
        <div class="modal-title">重命名会话</div>
        <div class="modal-desc">请输入新的会话名称</div>
        <input
          v-model="renameInput"
          class="modal-input"
          placeholder="例如：深圳天气讨论"
          maxlength="100"
          @keydown.enter="confirmRenameSession"
        >
        <div
          v-if="modalError"
          class="modal-error"
        >
          {{ modalError }}
        </div>
        <div class="modal-actions">
          <button
            type="button"
            class="modal-btn ghost"
            @click="closeRenameModal"
          >
            取消
          </button>
          <button
            type="button"
            class="modal-btn primary"
            @click="confirmRenameSession"
          >
            确认
          </button>
        </div>
      </div>
    </div>
  </div>
</template>

<style scoped>
.chat-page {
  min-height: 100vh;
  display: flex;
  background: #0c1222;
  color: #e2e8f0;
  position: relative;
  overflow: hidden;
}

.ambient {
  position: absolute;
  inset: 0;
  pointer-events: none;
  z-index: 0;
}

.blob {
  position: absolute;
  border-radius: 50%;
  filter: blur(100px);
  opacity: 0.35;
  animation: drift 22s ease-in-out infinite;
}

.b1 {
  width: 520px;
  height: 520px;
  background: #312e81;
  top: -180px;
  right: -100px;
}

.b2 {
  width: 400px;
  height: 400px;
  background: #0e7490;
  bottom: -120px;
  left: 20%;
  animation-delay: -8s;
}

@keyframes drift {
  0%,
  100% {
    transform: translate(0, 0);
  }
  50% {
    transform: translate(-30px, 20px);
  }
}

.sidebar {
  position: relative;
  z-index: 1;
  width: 260px;
  flex-shrink: 0;
  padding: 1.5rem 1.25rem;
  display: flex;
  flex-direction: column;
  gap: 1.5rem;
  background: rgba(15, 23, 42, 0.75);
  border-right: 1px solid rgba(148, 163, 184, 0.1);
  backdrop-filter: blur(16px);
}

.sidebar-brand {
  display: flex;
  align-items: center;
  gap: 0.75rem;
}

.spark {
  width: 44px;
  height: 44px;
  display: flex;
  align-items: center;
  justify-content: center;
  border-radius: 12px;
  background: linear-gradient(135deg, #6366f1, #8b5cf6);
  font-size: 1.25rem;
  box-shadow: 0 8px 28px rgba(99, 102, 241, 0.35);
}

.sidebar-title {
  font-weight: 700;
  font-size: 1.05rem;
}

.sidebar-sub {
  font-size: 0.75rem;
  color: #64748b;
}

.user-card {
  display: flex;
  align-items: center;
  gap: 0.75rem;
  padding: 0.85rem 1rem;
  border-radius: 14px;
  background: rgba(30, 41, 59, 0.6);
  border: 1px solid rgba(148, 163, 184, 0.12);
}

.avatar {
  width: 40px;
  height: 40px;
  border-radius: 12px;
  background: linear-gradient(135deg, #22d3ee, #6366f1);
  display: flex;
  align-items: center;
  justify-content: center;
  font-weight: 700;
  font-size: 1rem;
  color: #0f172a;
}

.user-name {
  font-weight: 600;
  font-size: 0.9rem;
}

.user-hint {
  font-size: 0.7rem;
  color: #64748b;
  margin-top: 0.15rem;
}

.nav {
  flex: 1;
  display: flex;
  flex-direction: column;
  gap: 0.5rem;
  min-height: 0;
  overflow-y: auto;
}

.rag-box {
  display: flex;
  flex-direction: column;
  gap: 0.5rem;
  padding: 0.7rem;
  border-radius: 12px;
  background: rgba(30, 41, 59, 0.55);
  border: 1px solid rgba(148, 163, 184, 0.16);
}

.rag-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 0.5rem;
}

.rag-title {
  font-size: 0.78rem;
  color: #94a3b8;
}

.rag-upload-btn {
  font-size: 0.72rem;
  color: #c7d2fe;
  border: 1px solid rgba(99, 102, 241, 0.45);
  background: rgba(99, 102, 241, 0.18);
  border-radius: 8px;
  padding: 0.2rem 0.5rem;
  cursor: pointer;
}

.rag-upload-btn input {
  display: none;
}

.rag-upload-btn.disabled {
  opacity: 0.6;
  cursor: not-allowed;
}

.rag-empty {
  font-size: 0.76rem;
  color: #94a3b8;
  padding: 0.4rem 0.1rem;
}

.rag-doc-item {
  padding: 0.45rem 0.5rem;
  border-radius: 9px;
  border: 1px solid rgba(148, 163, 184, 0.2);
  background: rgba(15, 23, 42, 0.45);
}

.rag-doc-main {
  display: flex;
  align-items: center;
  gap: 0.4rem;
}

.rag-status {
  font-size: 0.66rem;
  border-radius: 999px;
  padding: 0.1rem 0.36rem;
}

.status-ready {
  color: #bbf7d0;
  background: rgba(22, 101, 52, 0.45);
}

.status-processing {
  color: #bfdbfe;
  background: rgba(30, 64, 175, 0.45);
}

.status-failed {
  color: #fecaca;
  background: rgba(127, 29, 29, 0.5);
}

.rag-doc-name {
  flex: 1;
  min-width: 0;
  font-size: 0.74rem;
  color: #e2e8f0;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.rag-delete-btn {
  margin-top: 0.3rem;
  border: 1px solid rgba(248, 113, 113, 0.35);
  background: rgba(127, 29, 29, 0.2);
  color: #fecaca;
  border-radius: 7px;
  padding: 0.1rem 0.4rem;
  font-size: 0.7rem;
  cursor: pointer;
}

.rag-doc-error {
  margin-top: 0.3rem;
  font-size: 0.7rem;
  color: #fca5a5;
}

.rag-error {
  font-size: 0.72rem;
  color: #fca5a5;
}

.nav-title {
  font-size: 0.78rem;
  color: #94a3b8;
}

.nav-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 0.5rem;
  margin-bottom: 0.2rem;
}

.new-session-btn {
  padding: 0.25rem 0.5rem;
  border-radius: 8px;
  border: 1px solid rgba(99, 102, 241, 0.45);
  background: rgba(99, 102, 241, 0.18);
  color: #c7d2fe;
  font-size: 0.72rem;
  cursor: pointer;
}

.new-session-btn:hover {
  background: rgba(99, 102, 241, 0.3);
}

.nav-empty {
  padding: 0.75rem;
  border-radius: 10px;
  font-size: 0.8rem;
  color: #94a3b8;
  background: rgba(30, 41, 59, 0.55);
  border: 1px dashed rgba(148, 163, 184, 0.3);
}

.session-item {
  text-align: left;
  padding: 0.62rem 0.7rem;
  border-radius: 10px;
  border: 1px solid rgba(148, 163, 184, 0.2);
  background: rgba(30, 41, 59, 0.55);
  color: #cbd5e1;
  position: relative;
}

.session-item.active {
  border-color: rgba(99, 102, 241, 0.65);
  background: rgba(79, 70, 229, 0.25);
}

.session-title {
  font-size: 0.84rem;
  font-weight: 600;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.session-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 0.5rem;
}

.session-main-btn {
  border: none;
  background: transparent;
  color: inherit;
  text-align: left;
  width: 100%;
  flex: 1;
  min-width: 0;
  cursor: pointer;
  padding: 0;
}

.session-more-btn {
  border: 1px solid rgba(148, 163, 184, 0.35);
  background: rgba(15, 23, 42, 0.65);
  color: #cbd5e1;
  border-radius: 7px;
  font-size: 0.78rem;
  line-height: 1;
  min-width: 30px;
  height: 24px;
  flex-shrink: 0;
  cursor: pointer;
}

.session-more-btn:hover {
  background: rgba(51, 65, 85, 0.85);
}

.session-menu {
  position: absolute;
  right: 0.45rem;
  top: 1.95rem;
  z-index: 5;
  min-width: 92px;
  padding: 0.3rem;
  border-radius: 8px;
  border: 1px solid rgba(148, 163, 184, 0.25);
  background: rgba(15, 23, 42, 0.98);
  box-shadow: 0 10px 24px rgba(0, 0, 0, 0.3);
}

.session-menu-item {
  width: 100%;
  border: none;
  background: transparent;
  color: #e2e8f0;
  text-align: left;
  padding: 0.36rem 0.45rem;
  border-radius: 6px;
  font-size: 0.76rem;
  cursor: pointer;
}

.session-menu-item:hover {
  background: rgba(51, 65, 85, 0.85);
}

.session-menu-item.danger {
  color: #fecaca;
}

.session-menu-item.danger:hover {
  background: rgba(127, 29, 29, 0.5);
}

.session-time {
  margin-top: 0.2rem;
  font-size: 0.7rem;
  color: #94a3b8;
}

.logout {
  margin-top: auto;
  padding: 0.65rem 1rem;
  border-radius: 10px;
  border: 1px solid rgba(248, 113, 113, 0.35);
  background: rgba(127, 29, 29, 0.2);
  color: #fecaca;
  font-size: 0.875rem;
  cursor: pointer;
  transition:
    background 0.2s,
    transform 0.15s;
}

.logout:hover {
  background: rgba(127, 29, 29, 0.35);
}

.logout:active {
  transform: scale(0.98);
}

.main {
  position: relative;
  z-index: 1;
  flex: 1;
  display: flex;
  flex-direction: column;
  min-width: 0;
  padding: 1.25rem 1.5rem 1.5rem;
}

.top-bar {
  margin-bottom: 1rem;
  animation: fade-in 0.5s ease both;
}

.top-bar h1 {
  margin: 0;
  font-size: 1.35rem;
  font-weight: 700;
  letter-spacing: -0.02em;
}

.top-bar p {
  margin: 0.35rem 0 0;
  font-size: 0.8rem;
  color: #64748b;
}

.top-bar code {
  font-size: 0.72rem;
  padding: 0.15rem 0.4rem;
  border-radius: 6px;
  background: rgba(30, 41, 59, 0.9);
  color: #94a3b8;
}

.panel-wrap {
  flex: 1;
  min-height: 0;
  animation: rise 0.55s cubic-bezier(0.22, 1, 0.36, 1) 0.08s both;
}

.modal-mask {
  position: fixed;
  inset: 0;
  background: rgba(2, 6, 23, 0.68);
  backdrop-filter: blur(3px);
  display: flex;
  align-items: center;
  justify-content: center;
  z-index: 30;
}

.modal-card {
  width: min(92vw, 420px);
  border-radius: 14px;
  border: 1px solid rgba(148, 163, 184, 0.28);
  background: rgba(15, 23, 42, 0.96);
  box-shadow: 0 18px 45px rgba(0, 0, 0, 0.4);
  padding: 1rem;
}

.modal-title {
  font-size: 1rem;
  font-weight: 700;
  color: #f8fafc;
}

.modal-desc {
  margin-top: 0.55rem;
  font-size: 0.84rem;
  line-height: 1.6;
  color: #cbd5e1;
}

.modal-input {
  margin-top: 0.75rem;
  width: 100%;
  box-sizing: border-box;
  border-radius: 10px;
  border: 1px solid rgba(148, 163, 184, 0.36);
  background: rgba(15, 23, 42, 0.75);
  color: #e2e8f0;
  padding: 0.58rem 0.72rem;
  outline: none;
}

.modal-input:focus {
  border-color: rgba(99, 102, 241, 0.75);
  box-shadow: 0 0 0 2px rgba(99, 102, 241, 0.22);
}

.modal-error {
  margin-top: 0.45rem;
  font-size: 0.75rem;
  color: #fca5a5;
}

.modal-actions {
  margin-top: 0.9rem;
  display: flex;
  justify-content: flex-end;
  gap: 0.55rem;
}

.modal-btn {
  border: 1px solid transparent;
  border-radius: 9px;
  padding: 0.4rem 0.8rem;
  font-size: 0.78rem;
  cursor: pointer;
}

.modal-btn.ghost {
  border-color: rgba(148, 163, 184, 0.36);
  background: rgba(30, 41, 59, 0.5);
  color: #e2e8f0;
}

.modal-btn.primary {
  border-color: rgba(99, 102, 241, 0.5);
  background: rgba(99, 102, 241, 0.3);
  color: #e0e7ff;
}

.modal-btn.danger {
  border-color: rgba(248, 113, 113, 0.42);
  background: rgba(127, 29, 29, 0.3);
  color: #fecaca;
}

@keyframes fade-in {
  from {
    opacity: 0;
  }
  to {
    opacity: 1;
  }
}

@keyframes rise {
  from {
    opacity: 0;
    transform: translateY(12px);
  }
  to {
    opacity: 1;
    transform: translateY(0);
  }
}

@media (max-width: 900px) {
  .chat-page {
    flex-direction: column;
  }

  .sidebar {
    width: 100%;
    flex-direction: row;
    flex-wrap: wrap;
    align-items: center;
    border-right: none;
    border-bottom: 1px solid rgba(148, 163, 184, 0.1);
  }

  .nav {
    flex: 1 1 auto;
    min-width: 120px;
  }

  .logout {
    margin-top: 0;
    width: auto;
  }
}

@media (prefers-reduced-motion: reduce) {
  .blob,
  .session-item {
    animation: none;
  }

  .panel-wrap,
  .top-bar {
    animation: none;
  }
}
</style>
