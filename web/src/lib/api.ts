export interface User {
  id?: string | number
  email: string
  name?: string
  role?: string
}

export class ApiError extends Error {
  status: number

  constructor(message: string, status: number) {
    super(message)
    this.name = 'ApiError'
    this.status = status
  }
}

type JsonRecord = Record<string, unknown>

function isRecord(value: unknown): value is JsonRecord {
  return typeof value === 'object' && value !== null && !Array.isArray(value)
}

function readErrorMessage(data: unknown, fallback: string): string {
  if (isRecord(data)) {
    for (const key of ['error', 'message', 'detail']) {
      const value = data[key]
      if (typeof value === 'string' && value.trim()) return value
      if (isRecord(value) && typeof value.message === 'string' && value.message.trim()) {
        return value.message
      }
    }
  }
  return fallback
}

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  let response: Response
  try {
    response = await fetch(path, {
      ...init,
      credentials: 'include',
      headers: {
        Accept: 'application/json',
        ...(init?.body ? { 'Content-Type': 'application/json' } : {}),
        ...init?.headers,
      },
    })
  } catch {
    throw new ApiError('Tidak bisa terhubung ke server. Coba lagi sebentar.', 0)
  }

  const text = await response.text()
  let data: unknown = null
  if (text) {
    try {
      data = JSON.parse(text)
    } catch {
      data = null
    }
  }

  if (!response.ok) {
    const fallback =
      response.status === 401
        ? 'Email atau password salah.'
        : 'Terjadi kesalahan. Coba lagi sebentar.'
    throw new ApiError(readErrorMessage(data, fallback), response.status)
  }

  return data as T
}

/** Terima beberapa bentuk respons umum: { user }, { data: { user } }, atau user langsung. */
function parseUser(data: unknown): User | null {
  if (!isRecord(data)) return null

  const candidates: unknown[] = [data.user, data]
  if (isRecord(data.data)) {
    candidates.unshift(data.data.user, data.data)
  }

  for (const candidate of candidates) {
    if (isRecord(candidate) && typeof candidate.email === 'string' && candidate.email) {
      return {
        id:
          typeof candidate.id === 'string' || typeof candidate.id === 'number'
            ? candidate.id
            : undefined,
        email: candidate.email,
        name: typeof candidate.name === 'string' ? candidate.name : undefined,
        role: typeof candidate.role === 'string' ? candidate.role : undefined,
      }
    }
  }
  return null
}

export async function fetchMe(): Promise<User | null> {
  try {
    const data = await request<unknown>('/api/auth/me')
    return parseUser(data)
  } catch (error) {
    if (error instanceof ApiError && (error.status === 401 || error.status === 403)) {
      return null
    }
    throw error
  }
}

export async function login(email: string, password: string): Promise<User | null> {
  const data = await request<unknown>('/api/auth/login', {
    method: 'POST',
    body: JSON.stringify({ email, password }),
  })
  return parseUser(data)
}

export async function logout(): Promise<void> {
  await request<unknown>('/api/auth/logout', { method: 'POST' })
}

/** Jumlah egg dari GET /api/eggs; null bila endpoint belum siap / bentuknya tidak dikenal. */
export async function fetchEggCount(): Promise<number | null> {
  try {
    const data = await request<unknown>('/api/eggs')
    if (Array.isArray(data)) return data.length
    if (isRecord(data)) {
      for (const key of ['eggs', 'data', 'items']) {
        const value = data[key]
        if (Array.isArray(value)) return value.length
        if (isRecord(value) && Array.isArray(value.eggs)) return value.eggs.length
      }
      if (typeof data.count === 'number') return data.count
      if (typeof data.total === 'number') return data.total
    }
    return null
  } catch {
    return null
  }
}

export interface Egg {
  name: string
  path: string
  image: string
  description: string
  startup_command: string
  env: Record<string, string>
}

export type ServerStatus = 'running' | 'stopped' | 'error'

export interface ServerUsage {
  pid: number
  memory_mb: number
  cpu_percent: number
  uptime_seconds: number
}

export interface GorvixServer {
  id: string
  name: string
  egg: string
  runtime_mode: 'process' | 'docker'
  status: ServerStatus
  startup_command: string
  env: Record<string, string>
  memory_limit_mb: number
  cpu_limit_percent: number
  port: number
  workdir: string
  pid: number
  created_at: string
  updated_at: string
  usage?: ServerUsage
}

export interface RuntimeInfo {
  docker_available: boolean
  process_available: boolean
}

export interface CreateServerInput {
  name: string
  egg: string
  runtime_mode: 'process' | 'docker'
  startup_command?: string
  memory_limit_mb?: number
  cpu_limit_percent?: number
  port?: number
}

export async function fetchEggs(): Promise<Egg[]> {
  const data = await request<{ eggs: Egg[] }>('/api/eggs')
  return data.eggs ?? []
}

export async function fetchRuntime(): Promise<RuntimeInfo> {
  return request<RuntimeInfo>('/api/runtime')
}

export async function fetchServers(): Promise<GorvixServer[]> {
  const data = await request<{ servers: GorvixServer[] }>('/api/servers')
  return data.servers ?? []
}

export async function fetchServer(id: string): Promise<GorvixServer> {
  const data = await request<{ server: GorvixServer }>(`/api/servers/${id}`)
  return data.server
}

export async function createServer(input: CreateServerInput): Promise<GorvixServer> {
  const data = await request<{ server: GorvixServer }>('/api/servers', {
    method: 'POST',
    body: JSON.stringify(input),
  })
  return data.server
}

export async function deleteServer(id: string): Promise<void> {
  await request<unknown>(`/api/servers/${id}`, { method: 'DELETE' })
}

export async function serverAction(
  id: string,
  action: 'start' | 'stop' | 'restart',
): Promise<GorvixServer> {
  const data = await request<{ server: GorvixServer }>(`/api/servers/${id}/${action}`, {
    method: 'POST',
  })
  return data.server
}

export interface FileEntry {
  name: string
  path: string
  is_dir: boolean
  is_symlink?: boolean
  size: number
  mod_time: string
}

const filesBase = (id: string) => `/api/servers/${id}/files`

export async function fetchFiles(
  id: string,
  path: string,
): Promise<{ path: string; entries: FileEntry[] }> {
  const data = await request<{ path: string; entries: FileEntry[] }>(
    `${filesBase(id)}?path=${encodeURIComponent(path)}`,
  )
  return { path: data.path, entries: data.entries ?? [] }
}

export async function fetchFileContent(
  id: string,
  path: string,
): Promise<{ path: string; content: string; size: number }> {
  return request(`${filesBase(id)}/content?path=${encodeURIComponent(path)}`)
}

export async function saveFileContent(id: string, path: string, content: string): Promise<void> {
  await request<unknown>(`${filesBase(id)}/content`, {
    method: 'PUT',
    body: JSON.stringify({ path, content }),
  })
}

export async function createFileEntry(id: string, path: string, isDir: boolean): Promise<void> {
  await request<unknown>(filesBase(id), {
    method: 'POST',
    body: JSON.stringify({ path, is_dir: isDir }),
  })
}

export async function renameFileEntry(id: string, from: string, to: string): Promise<void> {
  await request<unknown>(`${filesBase(id)}/rename`, {
    method: 'POST',
    body: JSON.stringify({ from, to }),
  })
}

export async function deleteFileEntry(id: string, path: string): Promise<void> {
  await request<unknown>(`${filesBase(id)}?path=${encodeURIComponent(path)}`, {
    method: 'DELETE',
  })
}

export async function uploadFiles(
  id: string,
  dir: string,
  files: File[],
): Promise<{ name: string; size: number }[]> {
  const form = new FormData()
  for (const file of files) form.append('file', file)
  let response: Response
  try {
    response = await fetch(`${filesBase(id)}/upload?path=${encodeURIComponent(dir)}`, {
      method: 'POST',
      credentials: 'include',
      body: form,
    })
  } catch {
    throw new ApiError('Tidak bisa terhubung ke server. Coba lagi sebentar.', 0)
  }
  const data: unknown = await response.json().catch(() => null)
  if (!response.ok) {
    throw new ApiError(readErrorMessage(data, 'Upload gagal. Coba lagi.'), response.status)
  }
  if (isRecord(data) && Array.isArray(data.files)) {
    return data.files as { name: string; size: number }[]
  }
  return []
}

export function fileDownloadUrl(id: string, path: string): string {
  return `${filesBase(id)}/download?path=${encodeURIComponent(path)}`
}
