import { API_BASE_URL } from './config'
import { clearSession, getAccessToken, refreshToken } from './auth'

interface ApiResponse<T> {
  code: number
  message: string
  data?: T
}

class ApiRequestError extends Error {
  status: number

  constructor(message: string, status: number) {
    super(message)
    this.name = 'ApiRequestError'
    this.status = status
  }
}

interface ChatData {
  session_id?: string
  reply: string
}

interface SessionListData {
  sessions: Array<{
    id: string
    title: string
    updated_at: string
  }>
}

interface MessageListData {
  messages: Array<{
    id: number
    session_id: string
    content: string
    is_user: boolean
    created_at: string
  }>
}

interface DeleteSessionData {
  deleted: boolean
}

interface RenameSessionData {
  renamed: boolean
}

interface RAGDocListData {
  docs: RAGDoc[]
}

interface RAGUploadData {
  doc_id: string
  status: string
  message: string
}

interface RAGDeleteData {
  deleted: boolean
  doc_id: string
}

interface StreamSessionData {
  session_id: string
}

interface StreamDeltaData {
  delta: string
}

interface StreamErrorData {
  message: string
}

export interface ChatSession {
  id: string
  title: string
  updated_at: string
}

export interface ChatHistoryMessage {
  id: number
  session_id: string
  content: string
  is_user: boolean
  created_at: string
}

export type RAGMode = 'auto' | 'off'

export interface RAGDoc {
  doc_id: string
  user_id: string
  file_name: string
  ext: string
  status: 'processing' | 'ready' | 'failed'
  error_msg: string
  created_at: string
  updated_at: string
}

function apiURL(path: string): string {
  const base = API_BASE_URL || (typeof window !== 'undefined' ? window.location.origin : '')
  return `${base}${path}`
}

async function requestWithAuth<T>(requestFn: (token: string) => Promise<T>): Promise<T> {
  const token = getAccessToken()
  if (!token) {
    throw new Error('请先登录')
  }

  try {
    return await requestFn(token)
  } catch (error) {
    // 仅在 access_token 过期（401）时触发 refresh，其它错误直接抛出。
    if (!(error instanceof ApiRequestError) || error.status !== 401) {
      throw error
    }

    const refreshed = await refreshToken().catch(() => {
      clearSession()
      throw new Error('登录状态已失效，请重新登录')
    })
    if (!refreshed) {
      throw error
    }
    return requestFn(refreshed)
  }
}

async function requestChat(
  message: string,
  accessToken: string,
  sessionID: string,
  modelType: string,
  ragMode: RAGMode,
): Promise<{ session_id: string; reply: string }> {
  const res = await fetch(apiURL('/api/v1/AI/chat'), {
    method: 'POST',
    headers: {
      'Content-Type': 'application/json',
      Accept: 'application/json',
      Authorization: `Bearer ${accessToken}`,
    },
    body: JSON.stringify({ session_id: sessionID, message, model_type: modelType, rag_mode: ragMode }),
  })
  const data = (await res.json()) as ApiResponse<ChatData>
  if (!res.ok || data.code !== 0 || !data.data) {
    throw new ApiRequestError(data.message || `请求失败: ${res.status}`, res.status)
  }
  if (!data.data.session_id) {
    throw new Error('响应缺少 session_id')
  }
  return { session_id: data.data.session_id, reply: data.data.reply }
}

export async function sendChat(message: string, modelType = 'dashscope', ragMode: RAGMode = 'auto'): Promise<string> {
  const SESSION_ID_KEY = 'aihelper_session_id'
  const sessionID = localStorage.getItem(SESSION_ID_KEY) || ''

  return requestWithAuth(async (token) => {
    const { session_id, reply } = await requestChat(message, token, sessionID, modelType, ragMode)
    localStorage.setItem(SESSION_ID_KEY, session_id)
    return reply
  })
}

export async function sendChatWithSession(
  message: string,
  modelType = 'dashscope',
  sessionID = '',
  ragMode: RAGMode = 'auto',
): Promise<{ session_id: string; reply: string }> {
  return requestWithAuth((token) => requestChat(message, token, sessionID, modelType, ragMode))
}

export async function sendChatWithSessionStream(
  message: string,
  modelType = 'dashscope',
  sessionID = '',
  ragMode: RAGMode = 'auto',
  onSessionID?: (sessionID: string) => void,
  onChunk?: (chunk: string) => void,
): Promise<{ session_id: string; reply: string }> {
  return requestWithAuth(async (token) => {
    const res = await fetch(apiURL('/api/v1/AI/chat/stream'), {
      method: 'POST',
      headers: {
        'Content-Type': 'application/json',
        Accept: 'text/event-stream',
        Authorization: `Bearer ${token}`,
      },
      body: JSON.stringify({ session_id: sessionID, message, model_type: modelType, rag_mode: ragMode }),
    })

    if (!res.ok) {
      let errMsg = `请求失败: ${res.status}`
      try {
        const errData = (await res.json()) as ApiResponse<unknown>
        errMsg = errData.message || errMsg
      } catch {
        // ignore parse error for non-json body
      }
      throw new ApiRequestError(errMsg, res.status)
    }

    if (!res.body) {
      throw new Error('浏览器不支持流式响应')
    }

    const reader = res.body.getReader()
    const decoder = new TextDecoder()
    let buffer = ''
    let finalSessionID = sessionID
    let finalReply = ''

    const processEvent = (eventBlock: string) => {
      const lines = eventBlock.split('\n')
      let eventName = ''
      const dataLines: string[] = []
      for (const rawLine of lines) {
        const line = rawLine.trimEnd()
        if (line.startsWith('event:')) {
          eventName = line.slice(6).trim()
        } else if (line.startsWith('data:')) {
          dataLines.push(line.slice(5).trim())
        }
      }
      if (!eventName || dataLines.length === 0) return

      const dataText = dataLines.join('\n')
      if (eventName === 'session') {
        const payload = JSON.parse(dataText) as StreamSessionData
        if (payload.session_id) {
          finalSessionID = payload.session_id
          onSessionID?.(payload.session_id)
        }
        return
      }
      if (eventName === 'delta') {
        const payload = JSON.parse(dataText) as StreamDeltaData
        const chunk = payload.delta || ''
        if (!chunk) return
        finalReply += chunk
        onChunk?.(chunk)
        return
      }
      if (eventName === 'error') {
        const payload = JSON.parse(dataText) as StreamErrorData
        throw new Error(payload.message || '流式请求失败')
      }
      if (eventName === 'done') {
        const payload = JSON.parse(dataText) as ChatData
        if (payload.session_id) {
          finalSessionID = payload.session_id
        }
        if (payload.reply !== undefined && payload.reply !== null) {
          finalReply = payload.reply
        }
      }
    }

    while (true) {
      const { value, done } = await reader.read()
      if (done) break
      buffer += decoder.decode(value, { stream: true })

      const blocks = buffer.split(/\r?\n\r?\n/)
      buffer = blocks.pop() || ''
      for (const block of blocks) {
        if (!block.trim()) continue
        processEvent(block)
      }
    }

    if (buffer.trim()) {
      processEvent(buffer)
    }

    if (!finalSessionID) {
      throw new Error('响应缺少 session_id')
    }

    return { session_id: finalSessionID, reply: finalReply }
  })
}

export async function fetchSessions(): Promise<ChatSession[]> {
  return requestWithAuth(async (token) => {
    const res = await fetch(apiURL('/api/v1/AI/sessions'), {
      method: 'GET',
      headers: {
        Accept: 'application/json',
        Authorization: `Bearer ${token}`,
      },
    })
    const data = (await res.json()) as ApiResponse<SessionListData>
    if (!res.ok || data.code !== 0 || !data.data) {
      throw new ApiRequestError(data.message || `请求失败: ${res.status}`, res.status)
    }
    return data.data.sessions || []
  })
}

export async function fetchSessionMessages(sessionID: string): Promise<ChatHistoryMessage[]> {
  if (!sessionID) return []
  return requestWithAuth(async (token) => {
    const res = await fetch(apiURL(`/api/v1/AI/sessions/${encodeURIComponent(sessionID)}/messages`), {
      method: 'GET',
      headers: {
        Accept: 'application/json',
        Authorization: `Bearer ${token}`,
      },
    })
    const data = (await res.json()) as ApiResponse<MessageListData>
    if (!res.ok || data.code !== 0 || !data.data) {
      throw new ApiRequestError(data.message || `请求失败: ${res.status}`, res.status)
    }
    return data.data.messages || []
  })
}

export async function deleteSession(sessionID: string): Promise<boolean> {
  if (!sessionID) return false
  return requestWithAuth(async (token) => {
    const res = await fetch(apiURL(`/api/v1/AI/sessions/${encodeURIComponent(sessionID)}`), {
      method: 'DELETE',
      headers: {
        Accept: 'application/json',
        Authorization: `Bearer ${token}`,
      },
    })
    const data = (await res.json()) as ApiResponse<DeleteSessionData>
    if (!res.ok || data.code !== 0 || !data.data) {
      throw new ApiRequestError(data.message || `请求失败: ${res.status}`, res.status)
    }
    return !!data.data.deleted
  })
}

export async function renameSession(sessionID: string, title: string): Promise<boolean> {
  if (!sessionID) return false
  const trimmed = title.trim()
  if (!trimmed) return false

  return requestWithAuth(async (token) => {
    const res = await fetch(apiURL(`/api/v1/AI/sessions/${encodeURIComponent(sessionID)}/title`), {
      method: 'PATCH',
      headers: {
        'Content-Type': 'application/json',
        Accept: 'application/json',
        Authorization: `Bearer ${token}`,
      },
      body: JSON.stringify({ title: trimmed }),
    })
    const data = (await res.json()) as ApiResponse<RenameSessionData>
    if (!res.ok || data.code !== 0 || !data.data) {
      throw new ApiRequestError(data.message || `请求失败: ${res.status}`, res.status)
    }
    return !!data.data.renamed
  })
}

export async function uploadRAGDoc(file: File): Promise<RAGUploadData> {
  if (!file) {
    throw new Error('请选择要上传的文件')
  }
  const formData = new FormData()
  formData.append('file', file)
  return requestWithAuth(async (token) => {
    const res = await fetch(apiURL('/api/v1/AI/rag/upload'), {
      method: 'POST',
      headers: {
        Authorization: `Bearer ${token}`,
      },
      body: formData,
    })
    const data = (await res.json()) as ApiResponse<RAGUploadData>
    if (!res.ok || data.code !== 0 || !data.data) {
      throw new ApiRequestError(data.message || `请求失败: ${res.status}`, res.status)
    }
    return data.data
  })
}

export async function fetchRAGDocs(): Promise<RAGDoc[]> {
  return requestWithAuth(async (token) => {
    const res = await fetch(apiURL('/api/v1/AI/rag/docs'), {
      method: 'GET',
      headers: {
        Accept: 'application/json',
        Authorization: `Bearer ${token}`,
      },
    })
    const data = (await res.json()) as ApiResponse<RAGDocListData>
    if (!res.ok || data.code !== 0 || !data.data) {
      throw new ApiRequestError(data.message || `请求失败: ${res.status}`, res.status)
    }
    return data.data.docs || []
  })
}

export async function deleteRAGDoc(docID: string): Promise<boolean> {
  if (!docID) return false
  return requestWithAuth(async (token) => {
    const res = await fetch(apiURL(`/api/v1/AI/rag/docs/${encodeURIComponent(docID)}`), {
      method: 'DELETE',
      headers: {
        Accept: 'application/json',
        Authorization: `Bearer ${token}`,
      },
    })
    const data = (await res.json()) as ApiResponse<RAGDeleteData>
    if (!res.ok || data.code !== 0 || !data.data) {
      throw new ApiRequestError(data.message || `请求失败: ${res.status}`, res.status)
    }
    return !!data.data.deleted
  })
}
