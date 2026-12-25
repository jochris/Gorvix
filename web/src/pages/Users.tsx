import { Check, LoaderCircle, Pencil, Plus, Trash2, Users as UsersIcon, X } from 'lucide-react'
import { useEffect, useState, type FormEvent, type ReactNode } from 'react'
import Layout from '../components/Layout'
import type { Page } from '../components/Sidebar'
import { INPUT_CLASS, LABEL_CLASS, type TranslateFn } from '../components/ui'
import {
  ApiError,
  createUser,
  deleteUser,
  fetchUsers,
  resetUserPassword,
  updateUser,
  type AdminUser,
  type User,
  type UserRole,
} from '../lib/api'
import { useI18n } from '../lib/i18n'

interface UsersProps {
  user: User
  onNavigate: (page: Page) => void
  onLogout: () => Promise<void>
}

type PanelKind = 'edit' | 'reset' | 'delete'

const fmt = (value: number, locale: string) =>
  new Intl.NumberFormat(locale).format(Math.round(value))

/** Limit 0 artinya tanpa batas (terutama buat admin). */
function limitText(value: number, t: TranslateFn, locale: string, unit = ''): string {
  return value === 0 ? t('Tanpa batas') : `${fmt(value, locale)}${unit}`
}

export function RoleBadge({ role }: { role: UserRole }) {
  const { t } = useI18n()
  return (
    <span
      className={`shrink-0 rounded-full border px-2 py-0.5 text-[11px] font-medium ${
        role === 'admin'
          ? 'border-white/30 text-[#ededed]'
          : 'border-white/10 text-[#a1a1aa]'
      }`}
    >
      {role === 'admin' ? t('Admin') : t('User')}
    </span>
  )
}

export default function Users({ user, onNavigate, onLogout }: UsersProps) {
  const { t, locale } = useI18n()
  const [users, setUsers] = useState<AdminUser[] | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [notice, setNotice] = useState<string | null>(null)
  const [showForm, setShowForm] = useState(false)
  const [panel, setPanel] = useState<{ id: number; kind: PanelKind } | null>(null)

  async function load() {
    try {
      setUsers(await fetchUsers())
    } catch (err) {
      setError(err instanceof ApiError ? err.message : t('Gagal memuat daftar user.'))
      setUsers([])
    }
  }

  useEffect(() => {
    void load()
  }, [])

  function togglePanel(id: number, kind: PanelKind) {
    setNotice(null)
    setPanel((prev) => (prev?.id === id && prev.kind === kind ? null : { id, kind }))
  }

  return (
    <Layout user={user} page="users" title={t('Users')} onNavigate={onNavigate} onLogout={onLogout}>
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div className="min-w-0">
          <p className={LABEL_CLASS}>{t('Admin')}</p>
          <h1 className="mt-2 text-2xl font-medium tracking-tight text-[#ededed]">{t('Users')}</h1>
          <p className="mt-1.5 text-sm text-[#a1a1aa]">
            {t('Kelola akun dan limit server, RAM, sama CPU tiap user.')}
          </p>
        </div>
        <button
          type="button"
          onClick={() => {
            setNotice(null)
            setShowForm((v) => !v)
          }}
          className="flex items-center gap-1.5 rounded-full border border-white px-4 py-2 text-sm font-medium text-white transition-colors hover:bg-white hover:text-black"
        >
          {showForm ? <X size={16} strokeWidth={1.75} /> : <Plus size={16} strokeWidth={1.75} />}
          {showForm ? t('Tutup') : t('Buat user')}
        </button>
      </div>

      {error && (
        <p className="mt-4 rounded-xl border border-[#f51313]/40 bg-white/[0.02] px-4 py-3 text-[13px] text-[#ededed]">
          {error}
        </p>
      )}
      {notice && (
        <p className="mt-4 flex items-center gap-2 rounded-xl border border-white/10 bg-white/[0.02] px-4 py-3 text-[13px] text-[#ededed]">
          <Check size={15} strokeWidth={1.75} className="shrink-0 text-emerald-400" />
          <span className="min-w-0">{notice}</span>
        </p>
      )}

      {showForm && (
        <CreateUserForm
          onCreated={async (email) => {
            setShowForm(false)
            setNotice(t('User {email} berhasil dibuat.', { email }))
            await load()
          }}
        />
      )}

      {users === null ? (
        <div className="mt-10 flex justify-center">
          <LoaderCircle size={20} strokeWidth={1.75} className="animate-spin text-[#71717a]" />
        </div>
      ) : users.length === 0 ? (
        <section className="mt-6 flex flex-col items-center rounded-2xl border border-dashed border-white/10 bg-white/[0.02] px-4 py-10 text-center sm:px-6 sm:py-16">
          <span className="flex h-11 w-11 items-center justify-center rounded-full border border-white/10 bg-white/[0.03] text-[#a1a1aa]">
            <UsersIcon size={18} strokeWidth={1.75} />
          </span>
          <h2 className="mt-4 text-[15px] font-medium text-[#ededed]">{t('Belum ada user')}</h2>
          <p className="mt-1.5 max-w-sm text-sm leading-relaxed text-[#a1a1aa]">
            {t('Klik Buat user buat nambah akun baru.')}
          </p>
        </section>
      ) : (
        <section className="mt-6 grid grid-cols-1 gap-3 sm:grid-cols-2" aria-label={t('Daftar user')}>
          {users.map((entry) => (
            <article
              key={entry.id}
              className="min-w-0 rounded-2xl border border-white/10 bg-white/[0.02] p-4 sm:p-5"
            >
              <div className="flex items-center gap-2.5">
                <span className="min-w-0 flex-1 truncate text-[15px] font-medium text-[#ededed]">
                  {entry.email}
                </span>
                <RoleBadge role={entry.role} />
              </div>
              {entry.id === user.id && (
                <p className="mt-1 text-[12px] text-[#71717a]">{t('Akun kamu sendiri')}</p>
              )}

              <dl className="mt-4 flex flex-col gap-1.5 text-[13px]">
                <UsageRow
                  label={t('Server')}
                  used={fmt(entry.server_count, locale)}
                  limit={limitText(entry.max_servers, t, locale)}
                />
                <UsageRow
                  label={t('RAM')}
                  used={`${fmt(entry.allocated_memory_mb, locale)} MB`}
                  limit={limitText(entry.max_memory_mb, t, locale, ' MB')}
                />
                <UsageRow
                  label={t('CPU')}
                  used={`${fmt(entry.allocated_cpu_percent, locale)}%`}
                  limit={limitText(entry.max_cpu_percent, t, locale, '%')}
                />
              </dl>

              <div className="mt-4 flex flex-wrap gap-1.5">
                <ActionButton
                  active={panel?.id === entry.id && panel.kind === 'edit'}
                  onClick={() => togglePanel(entry.id, 'edit')}
                >
                  <Pencil size={13} strokeWidth={1.75} />
                  {t('Edit')}
                </ActionButton>
                <ActionButton
                  active={panel?.id === entry.id && panel.kind === 'reset'}
                  onClick={() => togglePanel(entry.id, 'reset')}
                >
                  {t('Reset password')}
                </ActionButton>
                <button
                  type="button"
                  disabled={entry.id === user.id}
                  title={
                    entry.id === user.id ? t('Tidak bisa menghapus akun sendiri') : undefined
                  }
                  onClick={() => togglePanel(entry.id, 'delete')}
                  className="flex items-center gap-1 rounded-full border border-[#f51313]/40 px-3 py-1.5 text-[13px] text-[#ededed] transition-colors hover:bg-[#f51313]/10 disabled:cursor-not-allowed disabled:opacity-40 disabled:hover:bg-transparent"
                >
                  <Trash2 size={13} strokeWidth={1.75} />
                  {t('Hapus')}
                </button>
              </div>

              {panel?.id === entry.id && panel.kind === 'edit' && (
                <EditUserForm
                  entry={entry}
                  onCancel={() => setPanel(null)}
                  onSaved={(updated) => {
                    setUsers((prev) =>
                      (prev ?? []).map((u) => (u.id === updated.id ? { ...u, ...updated } : u)),
                    )
                    setPanel(null)
                    setNotice(t('Limit {email} berhasil diperbarui.', { email: updated.email }))
                  }}
                />
              )}
              {panel?.id === entry.id && panel.kind === 'reset' && (
                <ResetPasswordForm
                  entry={entry}
                  onCancel={() => setPanel(null)}
                  onDone={() => {
                    setPanel(null)
                    setNotice(t('Password {email} berhasil direset.', { email: entry.email }))
                  }}
                />
              )}
              {panel?.id === entry.id && panel.kind === 'delete' && (
                <DeleteUserConfirm
                  entry={entry}
                  onCancel={() => setPanel(null)}
                  onDone={() => {
                    setUsers((prev) => (prev ?? []).filter((u) => u.id !== entry.id))
                    setPanel(null)
                    setNotice(t('User {email} berhasil dihapus.', { email: entry.email }))
                  }}
                />
              )}
            </article>
          ))}
        </section>
      )}
    </Layout>
  )
}

function UsageRow({ label, used, limit }: { label: string; used: string; limit: string }) {
  return (
    <div className="flex min-w-0 items-baseline justify-between gap-3">
      <dt className="shrink-0 text-[#71717a]">{label}</dt>
      <dd className="min-w-0 truncate text-right font-mono text-[#a1a1aa]">
        {used} <span className="text-[#52525b]">/</span> {limit}
      </dd>
    </div>
  )
}

function ActionButton({
  active,
  onClick,
  children,
}: {
  active: boolean
  onClick: () => void
  children: ReactNode
}) {
  return (
    <button
      type="button"
      onClick={onClick}
      aria-expanded={active}
      className={`flex items-center gap-1 rounded-full border px-3 py-1.5 text-[13px] transition-colors ${
        active
          ? 'border-white/40 text-[#ededed]'
          : 'border-white/10 text-[#a1a1aa] hover:border-white/20 hover:text-[#ededed]'
      }`}
    >
      {children}
    </button>
  )
}

interface LimitValues {
  role: UserRole
  maxServers: string
  maxMemory: string
  maxCpu: string
}

function LimitFields({
  values,
  onChange,
}: {
  values: LimitValues
  onChange: (patch: Partial<LimitValues>) => void
}) {
  const { t } = useI18n()
  return (
    <>
      <label className="block min-w-0">
        <span className={LABEL_CLASS}>{t('Role')}</span>
        <select
          value={values.role}
          onChange={(e) => onChange({ role: e.target.value as UserRole })}
          className={`mt-2 ${INPUT_CLASS}`}
        >
          <option value="user" className="bg-[#0a0a0a]">
            {t('User')}
          </option>
          <option value="admin" className="bg-[#0a0a0a]">
            {t('Admin')}
          </option>
        </select>
      </label>
      <label className="block min-w-0">
        <span className={LABEL_CLASS}>{t('Maks server')}</span>
        <input
          value={values.maxServers}
          onChange={(e) => onChange({ maxServers: e.target.value })}
          type="number"
          min={0}
          required
          className={`mt-2 font-mono ${INPUT_CLASS}`}
        />
      </label>
      <label className="block min-w-0">
        <span className={LABEL_CLASS}>{t('Maks RAM (MB)')}</span>
        <input
          value={values.maxMemory}
          onChange={(e) => onChange({ maxMemory: e.target.value })}
          type="number"
          min={0}
          required
          className={`mt-2 font-mono ${INPUT_CLASS}`}
        />
      </label>
      <label className="block min-w-0">
        <span className={LABEL_CLASS}>{t('Maks CPU (%)')}</span>
        <input
          value={values.maxCpu}
          onChange={(e) => onChange({ maxCpu: e.target.value })}
          type="number"
          min={0}
          required
          className={`mt-2 font-mono ${INPUT_CLASS}`}
        />
      </label>
    </>
  )
}

function toLimitInput(values: LimitValues) {
  return {
    role: values.role,
    max_servers: Math.max(0, Number(values.maxServers) || 0),
    max_memory_mb: Math.max(0, Number(values.maxMemory) || 0),
    max_cpu_percent: Math.max(0, Number(values.maxCpu) || 0),
  }
}

const PRIMARY_BUTTON =
  'flex w-full items-center justify-center gap-1.5 rounded-full border border-white px-4 py-2.5 text-sm font-medium text-white transition-colors hover:bg-white hover:text-black disabled:cursor-not-allowed disabled:opacity-50 disabled:hover:bg-transparent disabled:hover:text-white sm:w-auto sm:py-2'

function CreateUserForm({ onCreated }: { onCreated: (email: string) => Promise<void> }) {
  const { t } = useI18n()
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const [limits, setLimits] = useState<LimitValues>({
    role: 'user',
    maxServers: '3',
    maxMemory: '1024',
    maxCpu: '200',
  })
  const [error, setError] = useState<string | null>(null)
  const [submitting, setSubmitting] = useState(false)

  async function handleSubmit(event: FormEvent) {
    event.preventDefault()
    if (submitting) return
    setError(null)
    setSubmitting(true)
    try {
      const created = await createUser({
        email: email.trim(),
        password,
        ...toLimitInput(limits),
      })
      await onCreated(created.email)
    } catch (err) {
      setError(err instanceof ApiError ? err.message : t('Gagal membuat user.'))
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <form
      onSubmit={handleSubmit}
      className="mt-6 rounded-2xl border border-white/10 bg-white/[0.02] p-4 sm:p-6"
    >
      <p className={LABEL_CLASS}>{t('User baru')}</p>
      <div className="mt-4 grid grid-cols-1 gap-4 sm:grid-cols-2">
        <label className="block min-w-0">
          <span className={LABEL_CLASS}>{t('Email')}</span>
          <input
            value={email}
            onChange={(e) => setEmail(e.target.value)}
            type="email"
            required
            autoComplete="off"
            placeholder={t('nama@email.com')}
            className={`mt-2 ${INPUT_CLASS}`}
          />
        </label>
        <label className="block min-w-0">
          <span className={LABEL_CLASS}>{t('Password')}</span>
          <input
            value={password}
            onChange={(e) => setPassword(e.target.value)}
            type="password"
            required
            autoComplete="new-password"
            placeholder={t('Password awal user')}
            className={`mt-2 ${INPUT_CLASS}`}
          />
        </label>
        <LimitFields values={limits} onChange={(patch) => setLimits((v) => ({ ...v, ...patch }))} />
      </div>
      <p className="mt-3 text-[13px] text-[#71717a]">
        {t('Limit 0 artinya tanpa batas, biasanya buat admin.')}
      </p>
      {error && <p className="mt-3 text-sm text-[#f51313]">{error}</p>}
      <button type="submit" disabled={submitting} className={`mt-5 ${PRIMARY_BUTTON}`}>
        {submitting && <LoaderCircle size={15} strokeWidth={1.75} className="animate-spin" />}
        {t('Buat user')}
      </button>
    </form>
  )
}

function EditUserForm({
  entry,
  onCancel,
  onSaved,
}: {
  entry: AdminUser
  onCancel: () => void
  onSaved: (updated: User) => void
}) {
  const { t } = useI18n()
  const [limits, setLimits] = useState<LimitValues>({
    role: entry.role,
    maxServers: String(entry.max_servers),
    maxMemory: String(entry.max_memory_mb),
    maxCpu: String(entry.max_cpu_percent),
  })
  const [error, setError] = useState<string | null>(null)
  const [submitting, setSubmitting] = useState(false)

  async function handleSubmit(event: FormEvent) {
    event.preventDefault()
    if (submitting) return
    setError(null)
    setSubmitting(true)
    try {
      onSaved(await updateUser(entry.id, toLimitInput(limits)))
    } catch (err) {
      setError(err instanceof ApiError ? err.message : t('Gagal memperbarui user.'))
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <form onSubmit={handleSubmit} className="mt-4 border-t border-white/5 pt-4">
      <p className={LABEL_CLASS}>{t('Edit role dan limit')}</p>
      <div className="mt-3 grid grid-cols-1 gap-3 min-[420px]:grid-cols-2">
        <LimitFields values={limits} onChange={(patch) => setLimits((v) => ({ ...v, ...patch }))} />
      </div>
      <p className="mt-3 text-[13px] text-[#71717a]">{t('Limit 0 artinya tanpa batas.')}</p>
      {error && <p className="mt-3 text-sm text-[#f51313]">{error}</p>}
      <div className="mt-4 flex flex-wrap gap-1.5">
        <button type="submit" disabled={submitting} className={PRIMARY_BUTTON}>
          {submitting && <LoaderCircle size={15} strokeWidth={1.75} className="animate-spin" />}
          {t('Simpan')}
        </button>
        <button
          type="button"
          onClick={onCancel}
          className="rounded-full border border-white/10 px-4 py-2.5 text-sm text-[#a1a1aa] transition-colors hover:border-white/20 hover:text-[#ededed] sm:py-2"
        >
          {t('Batal')}
        </button>
      </div>
    </form>
  )
}

function ResetPasswordForm({
  entry,
  onCancel,
  onDone,
}: {
  entry: AdminUser
  onCancel: () => void
  onDone: () => void
}) {
  const { t } = useI18n()
  const [password, setPassword] = useState('')
  const [error, setError] = useState<string | null>(null)
  const [submitting, setSubmitting] = useState(false)

  async function handleSubmit(event: FormEvent) {
    event.preventDefault()
    if (submitting) return
    setError(null)
    setSubmitting(true)
    try {
      await resetUserPassword(entry.id, password)
      onDone()
    } catch (err) {
      setError(err instanceof ApiError ? err.message : t('Gagal mereset password.'))
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <form onSubmit={handleSubmit} className="mt-4 border-t border-white/5 pt-4">
      <label className="block min-w-0">
        <span className={LABEL_CLASS}>{t('Password baru')}</span>
        <input
          value={password}
          onChange={(e) => setPassword(e.target.value)}
          type="password"
          required
          autoComplete="new-password"
          placeholder={t('Password baru buat user ini')}
          className={`mt-2 ${INPUT_CLASS}`}
        />
      </label>
      {error && <p className="mt-3 text-sm text-[#f51313]">{error}</p>}
      <div className="mt-4 flex flex-wrap gap-1.5">
        <button type="submit" disabled={submitting} className={PRIMARY_BUTTON}>
          {submitting && <LoaderCircle size={15} strokeWidth={1.75} className="animate-spin" />}
          {t('Reset password')}
        </button>
        <button
          type="button"
          onClick={onCancel}
          className="rounded-full border border-white/10 px-4 py-2.5 text-sm text-[#a1a1aa] transition-colors hover:border-white/20 hover:text-[#ededed] sm:py-2"
        >
          {t('Batal')}
        </button>
      </div>
    </form>
  )
}

function DeleteUserConfirm({
  entry,
  onCancel,
  onDone,
}: {
  entry: AdminUser
  onCancel: () => void
  onDone: () => void
}) {
  const { t } = useI18n()
  const [error, setError] = useState<string | null>(null)
  const [submitting, setSubmitting] = useState(false)

  async function handleDelete() {
    if (submitting) return
    setError(null)
    setSubmitting(true)
    try {
      await deleteUser(entry.id)
      onDone()
    } catch (err) {
      setError(err instanceof ApiError ? err.message : t('Gagal menghapus user.'))
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <div className="mt-4 border-t border-white/5 pt-4">
      <p className="text-sm leading-relaxed text-[#a1a1aa]">
        {t('Yakin hapus')} <span className="break-all text-[#ededed]">{entry.email}</span>
        {t('? Tindakan ini tidak bisa dibatalkan.')}
      </p>
      {error && <p className="mt-3 text-sm text-[#f51313]">{error}</p>}
      <div className="mt-4 flex flex-wrap gap-1.5">
        <button
          type="button"
          onClick={handleDelete}
          disabled={submitting}
          className="flex w-full items-center justify-center gap-1.5 rounded-full border border-[#f51313]/60 px-4 py-2.5 text-sm font-medium text-[#ededed] transition-colors hover:bg-[#f51313]/10 disabled:cursor-not-allowed disabled:opacity-50 sm:w-auto sm:py-2"
        >
          {submitting && <LoaderCircle size={15} strokeWidth={1.75} className="animate-spin" />}
          {t('Ya, hapus')}
        </button>
        <button
          type="button"
          onClick={onCancel}
          className="rounded-full border border-white/10 px-4 py-2.5 text-sm text-[#a1a1aa] transition-colors hover:border-white/20 hover:text-[#ededed] sm:py-2"
        >
          {t('Batal')}
        </button>
      </div>
    </div>
  )
}
