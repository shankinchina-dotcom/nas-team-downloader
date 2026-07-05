export interface User {
  id: number
  username: string
  role: 'admin' | 'member'
}

export interface Resource {
  id?: number
  platform: string
  type: string
  url: string
  title: string
  suffix: string
  contentType: string
  sizeBytes: number
  headers?: Record<string, string>
}

export interface Task {
  id: number
  ownerId: number
  resourceId: number
  platform: string
  title: string
  status: string
  progress: number
  error?: string
  fileAssetId?: number
  createdAt: string
}

export interface FileAsset {
  id: number
  ownerId: number
  fileName: string
  sizeBytes: number
  contentType: string
  expiresAt: string
  createdAt: string
}

export interface Quota {
  usedBytes: number
  quotaBytes: number
}

const tokenKey = 'nas-downloader-token'

export function getToken() {
  return localStorage.getItem(tokenKey) || ''
}

export function setToken(token: string) {
  localStorage.setItem(tokenKey, token)
}

export function clearToken() {
  localStorage.removeItem(tokenKey)
}

export async function api<T>(path: string, options: RequestInit = {}): Promise<T> {
  const headers = new Headers(options.headers)
  headers.set('Content-Type', 'application/json')
  const token = getToken()
  if (token) {
    headers.set('Authorization', `Bearer ${token}`)
  }
  const response = await fetch(path, { ...options, headers })
  const text = await response.text()
  let data = null
  if (text) {
    try {
      data = JSON.parse(text)
    } catch {
      if (!response.ok) {
        throw new Error(`HTTP ${response.status}`)
      }
      throw new Error('服务器返回了无效数据')
    }
  }
  if (!response.ok) {
    throw new Error(data?.error || `HTTP ${response.status}`)
  }
  return data as T
}
