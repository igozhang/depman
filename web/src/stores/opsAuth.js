import { computed, reactive } from 'vue'
import { authApi } from '../api/auth'
import { onWriteAuthLost, setWriteToken } from '../api/http'

const STORAGE_KEY = 'depman.opsWriteAuth'

const state = reactive({
  token: '',
  expiresAt: 0,
  busy: false,
  now: Math.floor(Date.now() / 1000),
  session: null
})

let expiryTimer = 0
let sessionTimer = 0
let authEpoch = 0

export const canWrite = computed(() => {
  if (!state.token || !state.expiresAt) return false
  return state.now < state.expiresAt
})

export const isSuper = computed(() => canWrite.value && state.session?.role === 'super')

/**
 * 超管可编辑任意任务；项目管理仅可编辑签发快照内的任务。
 * 与后端 CanAccessProjectEnv 一致：无 projectEnvIds 或未命中则不可编（勿对空快照放行）。
 */
export function canEditProjectEnv(peId) {
  if (!canWrite.value) return false
  if (isSuper.value) return true
  if (state.session?.role !== 'manager') return false
  const ids = state.session?.projectEnvIds
  if (!Array.isArray(ids) || ids.length === 0) return false
  const id = String(peId || '')
  return ids.some((x) => String(x) === id)
}

export function remainingSec() {
  if (!state.expiresAt) return 0
  return Math.max(0, state.expiresAt - state.now)
}

export function fmtBeijing(ts) {
  const n = Number(ts)
  if (!n) return '—'
  try {
    return new Date(n * 1000).toLocaleString('zh-CN', { timeZone: 'Asia/Shanghai', hour12: false })
  } catch {
    return new Date(n * 1000).toISOString()
  }
}

function stopWatch() {
  window.clearInterval(expiryTimer)
  window.clearInterval(sessionTimer)
  expiryTimer = 0
  sessionTimer = 0
}

function persist() {
  try {
    if (!state.token || !state.expiresAt) {
      sessionStorage.removeItem(STORAGE_KEY)
      return
    }
    sessionStorage.setItem(
      STORAGE_KEY,
      JSON.stringify({ token: state.token, expiresAt: state.expiresAt, session: state.session })
    )
  } catch {
    /* ignore */
  }
}

function clearAuth() {
  authEpoch += 1
  state.token = ''
  state.expiresAt = 0
  state.session = null
  state.now = Math.floor(Date.now() / 1000)
  setWriteToken('')
  persist()
  stopWatch()
}

function normalizeSession(session) {
  if (!session || typeof session !== 'object') return null
  return {
    ...session,
    projectIds: Array.isArray(session.projectIds) ? session.projectIds.map(String) : [],
    envIds: Array.isArray(session.envIds) ? session.envIds.map(String) : [],
    projectEnvIds: Array.isArray(session.projectEnvIds) ? session.projectEnvIds.map(String) : []
  }
}

function setAuth(token, expiresAt, session) {
  const tok = String(token || '').trim()
  const exp = Number(expiresAt) || 0
  const now = Math.floor(Date.now() / 1000)
  if (!tok || exp <= now) {
    clearAuth()
    return false
  }
  authEpoch += 1
  state.token = tok
  state.expiresAt = exp
  state.session = normalizeSession(session)
  state.now = now
  setWriteToken(tok)
  persist()
  return true
}

function applyToken(token, expiresInSec, session) {
  const sec = typeof expiresInSec === 'number' && expiresInSec > 0 ? expiresInSec : 0
  if (!token || !sec) {
    clearAuth()
    return false
  }
  return setAuth(token, Math.floor(Date.now() / 1000) + sec, session)
}

export function logout() {
  clearAuth()
}

async function checkSession() {
  const tok = state.token
  const epoch = authEpoch
  if (!tok) return
  try {
    const data = await authApi.session(tok)
    if (epoch !== authEpoch || state.token !== tok) return
    const sec = typeof data?.expiresInSec === 'number' ? data.expiresInSec : NaN
    if (!Number.isFinite(sec) || sec <= 0) {
      logout()
      return
    }
    state.expiresAt = Math.floor(Date.now() / 1000) + sec
    state.now = Math.floor(Date.now() / 1000)
    if (data?.session) state.session = normalizeSession(data.session)
    persist()
  } catch (e) {
    if (epoch !== authEpoch || state.token !== tok) return
    if (e?.code === 401) logout()
  }
}

/** 拉取服务端会话（含 projectEnvIds 快照）；页面加载前可调用，避免本地缓存缺字段导致无编辑按钮 */
export async function refreshSession() {
  if (!state.token) return
  await checkSession()
}

function tickExpiry() {
  state.now = Math.floor(Date.now() / 1000)
  if (!state.token) return
  if (remainingSec() <= 0) logout()
}

function startWatch() {
  stopWatch()
  tickExpiry()
  if (!state.token) return
  checkSession()
  expiryTimer = window.setInterval(tickExpiry, 1000)
  sessionTimer = window.setInterval(checkSession, 15000)
}

function restore() {
  try {
    const raw = sessionStorage.getItem(STORAGE_KEY)
    if (!raw) return
    const data = JSON.parse(raw)
    const token = String(data?.token || '').trim()
    const expiresAt = Number(data?.expiresAt) || 0
    if (!setAuth(token, expiresAt, data?.session || null)) return
    startWatch()
  } catch {
    clearAuth()
  }
}

export async function login(key) {
  const k = String(key || '').trim()
  if (!k) throw new Error('请输入密钥')
  state.busy = true
  try {
    const data = await authApi.login(k)
    if (!data?.token) throw new Error('验证失败')
    let ok = false
    if (typeof data.expiresInSec === 'number' && data.expiresInSec > 0) {
      ok = applyToken(data.token, data.expiresInSec, data.session)
    } else if (data.expiresAt) {
      ok = setAuth(data.token, data.expiresAt, data.session)
    }
    if (!ok) throw new Error('验证失败')
    startWatch()
    return data
  } finally {
    state.busy = false
  }
}

onWriteAuthLost(() => {
  logout()
})

restore()

export function useOpsAuth() {
  return { state, canWrite, isSuper, canEditProjectEnv, remainingSec, fmtBeijing, login, logout, refreshSession }
}
