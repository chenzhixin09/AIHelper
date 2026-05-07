import { API_BASE_URL } from './config'

interface ApiResponse<T> {
  code: number
  message: string
  data?: T
}

interface LoginData {
  access_token: string
  refresh_token: string
  token_type: string
  expires_in: number
  user: {
    id: number
    name: string
    email: string
    username: string
  }
}

const ACCESS_TOKEN_KEY = 'aihelper_access_token'
const REFRESH_TOKEN_KEY = 'aihelper_refresh_token'
const USER_KEY = 'aihelper_user'
const SESSION_ID_KEY = 'aihelper_session_id'

function apiURL(path: string): string {
  const base = API_BASE_URL || (typeof window !== 'undefined' ? window.location.origin : '')
  return `${base}${path}`
}

export function getAccessToken(): string {
  return localStorage.getItem(ACCESS_TOKEN_KEY) || ''
}

export function getRefreshToken(): string {
  return localStorage.getItem(REFRESH_TOKEN_KEY) || ''
}

export function getCurrentUser(): LoginData['user'] | null {
  const raw = localStorage.getItem(USER_KEY)
  if (!raw) return null
  try {
    return JSON.parse(raw) as LoginData['user']
  } catch {
    return null
  }
}

function saveSession(data: LoginData) {
  localStorage.setItem(ACCESS_TOKEN_KEY, data.access_token)
  localStorage.setItem(REFRESH_TOKEN_KEY, data.refresh_token)
  localStorage.setItem(USER_KEY, JSON.stringify(data.user))
}

export function clearSession() {
  localStorage.removeItem(ACCESS_TOKEN_KEY)
  localStorage.removeItem(REFRESH_TOKEN_KEY)
  localStorage.removeItem(USER_KEY)
  localStorage.removeItem(SESSION_ID_KEY)
}

export async function login(username: string, password: string): Promise<LoginData['user']> {
  const res = await fetch(apiURL('/api/v1/user/login'), {
    method: 'POST',
    headers: {
      'Content-Type': 'application/json',
      Accept: 'application/json',
    },
    body: JSON.stringify({ username, password }),
  })
  const data = (await res.json()) as ApiResponse<LoginData>
  if (!res.ok || data.code !== 0 || !data.data) {
    throw new Error(data.message || '登录失败')
  }
  saveSession(data.data)
  return data.data.user
}

export async function register(params: {
  username: string
  password: string
  name?: string
  email?: string
}): Promise<LoginData['user']> {
  const res = await fetch(apiURL('/api/v1/user/register'), {
    method: 'POST',
    headers: {
      'Content-Type': 'application/json',
      Accept: 'application/json',
    },
    body: JSON.stringify(params),
  })
  const data = (await res.json()) as ApiResponse<LoginData>
  if (!res.ok || data.code !== 0 || !data.data) {
    throw new Error(data.message || '注册失败')
  }
  saveSession(data.data)
  return data.data.user
}

export async function refreshToken(): Promise<string> {
  const token = getRefreshToken()
  if (!token) {
    throw new Error('未登录')
  }

  const res = await fetch(apiURL('/api/v1/user/refresh'), {
    method: 'POST',
    headers: {
      'Content-Type': 'application/json',
      Accept: 'application/json',
    },
    body: JSON.stringify({ refresh_token: token }),
  })
  const data = (await res.json()) as ApiResponse<LoginData>
  if (!res.ok || data.code !== 0 || !data.data) {
    clearSession()
    throw new Error(data.message || '登录状态已失效，请重新登录')
  }

  saveSession(data.data)
  return data.data.access_token
}
