export type UserRole = 'admin' | 'user'

export interface User {
  id: number
  email: string
  role: UserRole
  max_servers: number
  max_memory_mb: number
  max_cpu_percent: number
  created_at?: string
}

/** User dari GET /api/users, lengkap dengan pemakaian alokasinya. */
export interface AdminUser extends User {
  server_count: number
  allocated_memory_mb: number
  allocated_cpu_percent: number
}

export interface CreateUserInput {
  email: string
  password: string
  role: UserRole
  max_servers: number
  max_memory_mb: number
  max_cpu_percent: number
}

export interface UpdateUserInput {
  role: UserRole
  max_servers: number
  max_memory_mb: number
  max_cpu_percent: number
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

/** Pesan error bawaan mengikuti bahasa UI terpilih (gorvix:lang). */
function errText(id: string, en: string): string {
  try {
    return window.localStorage.getItem('gorvix:lang') === 'en' ? en : id
  } catch {
    return id
  }
}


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
    throw new ApiError(errText('Tidak bisa terhubung ke server. Coba lagi sebentar.', 'Could not connect to the server. Try again in a moment.'), 0)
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
        ? errText('Email atau password salah.', 'Wrong email or password.')
        : errText('Terjadi kesalahan. Coba lagi sebentar.', 'Something went wrong. Try again in a moment.')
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
      const num = (value: unknown) =>
        typeof value === 'number' && Number.isFinite(value) ? value : 0
      return {
        id: num(candidate.id),
        email: candidate.email,
        role: candidate.role === 'admin' ? 'admin' : 'user',
        max_servers: num(candidate.max_servers),
        max_memory_mb: num(candidate.max_memory_mb),
        max_cpu_percent: num(candidate.max_cpu_percent),
        created_at:
          typeof candidate.created_at === 'string' ? candidate.created_at : undefined,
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

export async function updateEmail(email: string, password: string): Promise<User> {
  const data = await request<unknown>('/api/auth/email', {
    method: 'PUT',
    body: JSON.stringify({ email, password }),
  })
  const user = parseUser(data)
  if (!user) throw new ApiError(errText('Email berubah, tapi data user tidak terbaca.', 'Email changed, but the user data could not be read.'), 0)
  return user
}

export async function updatePassword(
  currentPassword: string,
  newPassword: string,
): Promise<void> {
  await request<unknown>('/api/auth/password', {
    method: 'PUT',
    body: JSON.stringify({
      current_password: currentPassword,
      new_password: newPassword,
    }),
  })
}

export async function fetchUsers(): Promise<AdminUser[]> {
  const data = await request<{ users: AdminUser[] }>('/api/users')
  return data.users ?? []
}

export async function createUser(input: CreateUserInput): Promise<User> {
  const data = await request<unknown>('/api/users', {
    method: 'POST',
    body: JSON.stringify(input),
  })
  const user = parseUser(data)
  if (!user) throw new ApiError(errText('User dibuat, tapi datanya tidak terbaca.', 'User created, but its data could not be read.'), 0)
  return user
}

export async function updateUser(id: number, input: UpdateUserInput): Promise<User> {
  const data = await request<unknown>(`/api/users/${id}`, {
    method: 'PATCH',
    body: JSON.stringify(input),
  })
  const user = parseUser(data)
  if (!user) throw new ApiError(errText('User diperbarui, tapi datanya tidak terbaca.', 'User updated, but its data could not be read.'), 0)
  return user
}

export async function resetUserPassword(id: number, password: string): Promise<void> {
  await request<unknown>(`/api/users/${id}/reset-password`, {
    method: 'POST',
    body: JSON.stringify({ password }),
  })
}

export async function deleteUser(id: number): Promise<void> {
  await request<unknown>(`/api/users/${id}`, { method: 'DELETE' })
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
  /** 'builtin' = bawaan Gorvix, 'custom' = hasil import admin. */
  source?: 'builtin' | 'custom'
  custom?: boolean
}

export type ServerPermission =
  | 'console.view'
  | 'console.command'
  | 'power.start'
  | 'power.stop'
  | 'power.restart'
  | 'files.read'
  | 'files.write'
  | 'backup'
  | 'schedule'
  | 'database'

export type ServerAccessRole = 'admin' | 'owner' | 'subuser'

export type ServerStatus = 'running' | 'stopped' | 'error'

export interface ServerUsage {
  pid: number
  memory_mb: number
  cpu_percent: number
  uptime_seconds: number
}

export interface GorvixServer {
  id: string
  user_id?: number
  owner_email?: string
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
  /** Peran user yang lagi login terhadap server ini. */
  access_role?: ServerAccessRole
  /** Permission efektif user yang lagi login; owner/admin dapat semua. */
  permissions?: string[]
}

/**
 * Cek permission efektif di server. Owner/admin selalu boleh semua.
 * Respons lama tanpa access_role/permissions dianggap akses penuh
 * (perilaku sebelum subuser ada).
 */
export function serverHasPermission(
  server: GorvixServer,
  permission: ServerPermission,
): boolean {
  if (server.access_role === 'admin' || server.access_role === 'owner') return true
  if (server.permissions) return server.permissions.includes(permission)
  return server.access_role === undefined
}

export interface RuntimeInfo {
  docker_available: boolean
  process_available: boolean
}

export interface CreateServerInput {
  name: string
  egg: string
  /** Hanya admin: buat server atas nama user lain. */
  owner_id?: number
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

/**
 * Duplikat server (owner/admin saja, subuser ditolak backend).
 * Nama kosong = backend yang menentukan nama salinannya.
 * Balikan null bila respons 201 tidak memuat data server yang terbaca.
 */
export async function cloneServer(id: string, name?: string): Promise<GorvixServer | null> {
  const trimmed = name?.trim()
  const data = await request<unknown>(`/api/servers/${id}/clone`, {
    method: 'POST',
    body: JSON.stringify(trimmed ? { name: trimmed } : {}),
  })
  if (isRecord(data) && isRecord(data.server) && typeof data.server.id === 'string') {
    return data.server as unknown as GorvixServer
  }
  if (isRecord(data) && typeof data.id === 'string') {
    return data as unknown as GorvixServer
  }
  return null
}

/** Boleh duplikat: owner/admin. Respons lama tanpa access_role dianggap owner. */
export function serverCanClone(server: GorvixServer): boolean {
  return server.access_role !== 'subuser'
}

// --- Activity --------------------------------------------------------------

export interface ActivityEntry {
  id: number | string
  email: string
  action: string
  detail: string
  created_at: string
}

/** Admin dapat semua aktivitas, user biasa cuma miliknya sendiri. */
export async function fetchActivity(limit = 100): Promise<ActivityEntry[]> {
  const data = await request<{ activity: ActivityEntry[] }>(`/api/activity?limit=${limit}`)
  return data.activity ?? []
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
    throw new ApiError(errText('Tidak bisa terhubung ke server. Coba lagi sebentar.', 'Could not connect to the server. Try again in a moment.'), 0)
  }
  const data: unknown = await response.json().catch(() => null)
  if (!response.ok) {
    throw new ApiError(readErrorMessage(data, errText('Upload gagal. Coba lagi.', 'Upload failed. Try again.')), response.status)
  }
  if (isRecord(data) && Array.isArray(data.files)) {
    return data.files as { name: string; size: number }[]
  }
  return []
}

export interface ExtractResult {
  path: string
  entries: number
  bytes: number
  skipped: number
}

export async function extractFileEntry(
  id: string,
  path: string,
): Promise<ExtractResult> {
  const data = await request<{ result: ExtractResult }>(`${filesBase(id)}/extract`, {
    method: 'POST',
    body: JSON.stringify({ path }),
  })
  return data.result
}

export interface CompressResult {
  path: string
  size: number
  entries: number
  skipped: number
}

export async function compressFileEntry(
  id: string,
  path: string,
): Promise<CompressResult> {
  const data = await request<{ result: CompressResult }>(`${filesBase(id)}/compress`, {
    method: 'POST',
    body: JSON.stringify({ path }),
  })
  return data.result
}

/** Compress banyak file/folder satu folder jadi satu archive.zip. */
export async function compressFileEntries(
  id: string,
  paths: string[],
): Promise<CompressResult> {
  const data = await request<{ result: CompressResult }>(`${filesBase(id)}/compress`, {
    method: 'POST',
    body: JSON.stringify({ paths }),
  })
  return data.result
}

/** Hapus banyak file/folder sekaligus; backend validasi semua dulu. */
export async function deleteFileEntries(id: string, paths: string[]): Promise<number> {
  const data = await request<{ deleted: number }>(`${filesBase(id)}/delete`, {
    method: 'POST',
    body: JSON.stringify({ paths }),
  })
  return data.deleted ?? paths.length
}

export function fileDownloadUrl(id: string, path: string): string {
  return `${filesBase(id)}/download?path=${encodeURIComponent(path)}`
}

export interface Backup {
  name: string
  size: number
  created_at: string
}

const backupsBase = (id: string) => `/api/servers/${id}/backups`

export async function fetchBackups(id: string): Promise<Backup[]> {
  const data = await request<{ backups: Backup[] }>(backupsBase(id))
  return data.backups ?? []
}

export async function createBackup(id: string, name?: string): Promise<Backup> {
  const data = await request<{ backup: Backup }>(backupsBase(id), {
    method: 'POST',
    body: JSON.stringify(name ? { name } : {}),
  })
  return data.backup
}

/**
 * Download lewat blob supaya cookie sesi ikut terkirim dan error API
 * bisa ditampilkan, bukan jadi halaman error mentah.
 */
async function downloadBlob(path: string, fallbackName: string, fallbackError: string): Promise<void> {
  let response: Response
  try {
    response = await fetch(path, { credentials: 'include' })
  } catch {
    throw new ApiError(errText('Tidak bisa terhubung ke server. Coba lagi sebentar.', 'Could not connect to the server. Try again in a moment.'), 0)
  }
  if (!response.ok) {
    const data: unknown = await response.json().catch(() => null)
    throw new ApiError(readErrorMessage(data, fallbackError), response.status)
  }
  const disposition = response.headers.get('Content-Disposition') ?? ''
  const matched = /filename\*?=(?:UTF-8'')?"?([^";]+)"?/i.exec(disposition)
  const filename = matched ? decodeURIComponent(matched[1]) : fallbackName
  const blob = await response.blob()
  const url = URL.createObjectURL(blob)
  const anchor = document.createElement('a')
  anchor.href = url
  anchor.download = filename
  document.body.appendChild(anchor)
  anchor.click()
  anchor.remove()
  window.setTimeout(() => URL.revokeObjectURL(url), 1000)
}

export async function downloadBackup(id: string, name: string): Promise<void> {
  await downloadBlob(
    `${backupsBase(id)}/${encodeURIComponent(name)}/download`,
    name,
    errText('Download backup gagal. Coba lagi.', 'Backup download failed. Try again.'),
  )
}

export async function restoreBackup(id: string, name: string): Promise<void> {
  await request<unknown>(`${backupsBase(id)}/${encodeURIComponent(name)}/restore`, {
    method: 'POST',
  })
}

export async function deleteBackup(id: string, name: string): Promise<void> {
  await request<unknown>(`${backupsBase(id)}/${encodeURIComponent(name)}`, {
    method: 'DELETE',
  })
}

export type ScheduleAction = 'restart' | 'start' | 'stop' | 'backup' | 'command'

export interface Schedule {
  id: number | string
  server_id: string
  name: string
  cron: string
  action: ScheduleAction
  command: string
  enabled: boolean
  last_run_at: string | null
  last_status: string | null
  created_at: string
}

export interface ScheduleInput {
  name: string
  cron: string
  action: ScheduleAction
  command: string
  enabled: boolean
}

const schedulesBase = (id: string) => `/api/servers/${id}/schedules`

export async function fetchSchedules(id: string): Promise<Schedule[]> {
  const data = await request<{ schedules: Schedule[] }>(schedulesBase(id))
  return data.schedules ?? []
}

export async function createSchedule(id: string, input: ScheduleInput): Promise<Schedule> {
  const data = await request<{ schedule: Schedule }>(schedulesBase(id), {
    method: 'POST',
    body: JSON.stringify(input),
  })
  return data.schedule
}

export async function updateSchedule(
  id: string,
  scheduleId: number | string,
  input: ScheduleInput,
): Promise<Schedule> {
  const data = await request<{ schedule: Schedule }>(`${schedulesBase(id)}/${scheduleId}`, {
    method: 'PATCH',
    body: JSON.stringify(input),
  })
  return data.schedule
}

export async function deleteSchedule(id: string, scheduleId: number | string): Promise<void> {
  await request<unknown>(`${schedulesBase(id)}/${scheduleId}`, { method: 'DELETE' })
}

export interface ApiKey {
  id: number | string
  name: string
  prefix: string
  created_at: string
  last_used_at: string | null
}

export async function fetchApiKeys(): Promise<ApiKey[]> {
  const data = await request<{ api_keys: ApiKey[] }>('/api/auth/api-keys')
  return data.api_keys ?? []
}

/** Key utuh cuma dikembalikan sekali di sini; setelah itu yang tersimpan cuma prefix-nya. */
export async function createApiKey(name: string): Promise<{ apiKey: ApiKey; key: string }> {
  const data = await request<{ api_key: ApiKey; key: string }>('/api/auth/api-keys', {
    method: 'POST',
    body: JSON.stringify({ name }),
  })
  return { apiKey: data.api_key, key: data.key }
}

export async function deleteApiKey(id: number | string): Promise<void> {
  await request<unknown>(`/api/auth/api-keys/${id}`, { method: 'DELETE' })
}

// --- Subuser ---------------------------------------------------------------

export interface Subuser {
  user_id: number
  email: string
  permissions: string[]
  created_at: string
}

export interface SubusersResponse {
  subusers: Subuser[]
  my_permissions: string[]
  can_manage: boolean
}

const subusersBase = (id: string) => `/api/servers/${id}/subusers`

export async function fetchSubusers(id: string): Promise<SubusersResponse> {
  const data = await request<Partial<SubusersResponse>>(subusersBase(id))
  return {
    subusers: data.subusers ?? [],
    my_permissions: data.my_permissions ?? [],
    can_manage: data.can_manage ?? false,
  }
}

export async function addSubuser(
  id: string,
  email: string,
  permissions: ServerPermission[],
): Promise<void> {
  await request<unknown>(subusersBase(id), {
    method: 'POST',
    body: JSON.stringify({ email, permissions }),
  })
}

export async function updateSubuser(
  id: string,
  userId: number,
  permissions: ServerPermission[],
): Promise<void> {
  await request<unknown>(`${subusersBase(id)}/${userId}`, {
    method: 'PATCH',
    body: JSON.stringify({ permissions }),
  })
}

export async function deleteSubuser(id: string, userId: number): Promise<void> {
  await request<unknown>(`${subusersBase(id)}/${userId}`, { method: 'DELETE' })
}

// --- Database (SQLite lokal) ----------------------------------------------

export interface ServerDatabase {
  id: number | string
  name: string
  filename: string
  path: string
  size: number
  created_at: string
}

const databasesBase = (id: string) => `/api/servers/${id}/databases`

export async function fetchDatabases(id: string): Promise<ServerDatabase[]> {
  const data = await request<{ databases: ServerDatabase[] }>(databasesBase(id))
  return data.databases ?? []
}

export async function createDatabase(id: string, name: string): Promise<ServerDatabase> {
  const data = await request<{ database: ServerDatabase }>(databasesBase(id), {
    method: 'POST',
    body: JSON.stringify({ name }),
  })
  return data.database
}

export async function downloadDatabase(
  id: string,
  database: ServerDatabase,
): Promise<void> {
  await downloadBlob(
    `${databasesBase(id)}/${database.id}/download`,
    database.filename || `${database.name}.db`,
    errText('Download database gagal. Coba lagi.', 'Database download failed. Try again.'),
  )
}

export async function deleteDatabase(id: string, databaseId: number | string): Promise<void> {
  await request<unknown>(`${databasesBase(id)}/${databaseId}`, { method: 'DELETE' })
}

// --- Egg import / export (admin) -------------------------------------------

/**
 * Import egg dari JSON mentah: format egg Gorvix atau egg Pterodactyl.
 * Body dikirim apa adanya, parsing & validasi di backend.
 */
export async function importEgg(rawJson: string): Promise<Egg | null> {
  const data = await request<unknown>('/api/eggs/import', {
    method: 'POST',
    body: rawJson,
  })
  if (isRecord(data) && isRecord(data.egg) && typeof data.egg.name === 'string') {
    return data.egg as unknown as Egg
  }
  if (isRecord(data) && typeof data.name === 'string') {
    return data as unknown as Egg
  }
  return null
}

export async function deleteEgg(name: string): Promise<void> {
  await request<unknown>(`/api/eggs/${encodeURIComponent(name)}`, { method: 'DELETE' })
}

export async function exportEgg(name: string): Promise<void> {
  await downloadBlob(
    `/api/eggs/${encodeURIComponent(name)}/export`,
    `${name}.json`,
    errText('Export egg gagal. Coba lagi.', 'Egg export failed. Try again.'),
  )
}
