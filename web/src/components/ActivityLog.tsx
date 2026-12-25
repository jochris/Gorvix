import { History, LoaderCircle, RefreshCw } from 'lucide-react'
import { useCallback, useEffect, useState } from 'react'
import { ApiError, fetchActivity, type ActivityEntry } from '../lib/api'
import { useI18n } from '../lib/i18n'
import { LABEL_CLASS, formatDateTime, formatRelativeTime, type TranslateFn } from './ui'

/**
 * Label ramah Indonesia buat action string dari backend.
 * Kunci dinormalisasi (huruf kecil, pemisah jadi titik, bentuk lampau
 * dan jamak dilipat), jadi "server_created", "servers.create", dan
 * "create_server" semua kena. Action yang tidak dikenal ditampilkan
 * apa adanya.
 */
const ACTION_LABELS: Record<string, string> = {
  'auth.login': 'Masuk ke akun',
  login: 'Masuk ke akun',
  'auth.logout': 'Keluar dari akun',
  logout: 'Keluar dari akun',
  'auth.register': 'Daftar akun',
  register: 'Daftar akun',
  'auth.email.change': 'Mengubah email',
  'email.change': 'Mengubah email',
  'auth.password.change': 'Mengubah password',
  'password.change': 'Mengubah password',
  'password.reset': 'Reset password',
  'user.create': 'Membuat user',
  'user.update': 'Mengubah user',
  'user.delete': 'Menghapus user',
  'user.password.reset': 'Reset password user',
  'server.create': 'Membuat server',
  'server.update': 'Mengubah server',
  'server.delete': 'Menghapus server',
  'server.clone': 'Menduplikat server',
  'server.start': 'Menyalakan server',
  'server.stop': 'Mematikan server',
  'server.restart': 'Restart server',
  'server.power.start': 'Menyalakan server',
  'server.power.stop': 'Mematikan server',
  'server.power.restart': 'Restart server',
  'power.start': 'Menyalakan server',
  'power.stop': 'Mematikan server',
  'power.restart': 'Restart server',
  'console.command': 'Menjalankan command console',
  'file.create': 'Membuat file',
  'file.update': 'Mengubah file',
  'file.write': 'Menulis file',
  'file.delete': 'Menghapus file',
  'file.upload': 'Upload file',
  'file.download': 'Download file',
  'file.rename': 'Rename file',
  'backup.create': 'Membuat backup',
  'backup.restore': 'Restore backup',
  'backup.delete': 'Menghapus backup',
  'backup.download': 'Download backup',
  'schedule.create': 'Membuat schedule',
  'schedule.update': 'Mengubah schedule',
  'schedule.delete': 'Menghapus schedule',
  'schedule.run': 'Menjalankan schedule',
  'database.create': 'Membuat database',
  'database.delete': 'Menghapus database',
  'database.download': 'Download database',
  'subuser.add': 'Menambah subuser',
  'subuser.create': 'Menambah subuser',
  'subuser.update': 'Mengubah subuser',
  'subuser.remove': 'Menghapus subuser',
  'subuser.delete': 'Menghapus subuser',
  'api.key.create': 'Membuat API key',
  'api.key.delete': 'Mencabut API key',
  'api.key.revoke': 'Mencabut API key',
  'egg.create': 'Membuat egg',
  'egg.import': 'Import egg',
  'egg.export': 'Export egg',
  'egg.delete': 'Menghapus egg',
  'egg.update': 'Mengubah egg',
}

const PAST_TENSE: Record<string, string> = {
  created: 'create',
  updated: 'update',
  deleted: 'delete',
  cloned: 'clone',
  started: 'start',
  stopped: 'stop',
  restarted: 'restart',
  uploaded: 'upload',
  downloaded: 'download',
  restored: 'restore',
  renamed: 'rename',
  imported: 'import',
  exported: 'export',
  added: 'add',
  removed: 'remove',
  revoked: 'revoke',
  changed: 'change',
  written: 'write',
}

const PLURALS: Record<string, string> = {
  users: 'user',
  servers: 'server',
  files: 'file',
  backups: 'backup',
  schedules: 'schedule',
  databases: 'database',
  subusers: 'subuser',
  eggs: 'egg',
  keys: 'key',
}

function normalizeAction(action: string): string {
  return action
    .trim()
    .toLowerCase()
    .split(/[^a-z0-9]+/)
    .filter(Boolean)
    .map((part) => PAST_TENSE[part] ?? PLURALS[part] ?? part)
    .join('.')
}

export function activityLabel(action: string, t?: TranslateFn): string {
  const normalized = normalizeAction(action)
  const direct = ACTION_LABELS[normalized]
  if (direct) return t ? t(direct) : direct
  // Bentuk terbalik dua kata, mis. "create.server" dari "create_server".
  const parts = normalized.split('.')
  if (parts.length === 2) {
    const reversed = ACTION_LABELS[`${parts[1]}.${parts[0]}`]
    if (reversed) return t ? t(reversed) : reversed
  }
  // Awalan server. di depan aksi turunan, mis. "server.backup.create".
  if (parts.length > 2 && parts[0] === 'server') {
    const nested = ACTION_LABELS[parts.slice(1).join('.')]
    if (nested) return t ? t(nested) : nested
  }
  return action
}

/**
 * Section Activity di Settings. Admin melihat aktivitas semua user
 * (email ditampilkan), user biasa cuma miliknya sendiri.
 */
export default function ActivityLog({ isAdmin }: { isAdmin: boolean }) {
  const { t, locale } = useI18n()
  const [entries, setEntries] = useState<ActivityEntry[] | null>(null)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)
  // Biar waktu relatif ikut segar tanpa reload data.
  const [, setTick] = useState(0)

  const load = useCallback(async () => {
    setLoading(true)
    try {
      setEntries(await fetchActivity(100))
      setError(null)
    } catch (err) {
      setError(err instanceof ApiError ? err.message : t('Gagal memuat aktivitas.'))
      setEntries((prev) => prev ?? [])
    } finally {
      setLoading(false)
    }
  }, [t])

  useEffect(() => {
    void load()
  }, [load])

  useEffect(() => {
    const timer = setInterval(() => setTick((v) => v + 1), 60_000)
    return () => clearInterval(timer)
  }, [])

  return (
    <section
      id="activity"
      aria-label={t('Activity')}
      className="mt-3 scroll-mt-24 rounded-2xl border border-white/10 bg-white/[0.02] p-4 sm:p-6"
    >
      <div className="flex min-w-0 flex-wrap items-start justify-between gap-3">
        <div className="min-w-0">
          <p className={LABEL_CLASS}>{t('Activity')}</p>
          <p className="mt-2 max-w-xl text-sm text-[#a1a1aa]">
            {isAdmin
              ? t('Aktivitas terakhir semua user di Gorvix.')
              : t('Aktivitas terakhir di akun kamu.')}
          </p>
        </div>
        <button
          type="button"
          disabled={loading}
          onClick={() => void load()}
          className="flex shrink-0 items-center justify-center gap-1.5 rounded-full border border-white/20 px-3.5 py-2 text-[13px] font-medium text-[#ededed] transition-colors hover:border-white/40 disabled:cursor-not-allowed disabled:opacity-40 sm:py-1.5"
        >
          <RefreshCw size={14} strokeWidth={1.75} className={loading ? 'animate-spin' : ''} />
          {t('Refresh')}
        </button>
      </div>

      {error && (
        <p className="mt-4 rounded-xl border border-[#f51313]/40 bg-white/[0.02] px-4 py-3 text-[13px] text-[#ededed]">
          {error}
        </p>
      )}

      {entries === null ? (
        <div className="mt-8 flex justify-center pb-4">
          <LoaderCircle size={20} strokeWidth={1.75} className="animate-spin text-[#71717a]" />
        </div>
      ) : entries.length === 0 ? (
        <div className="mt-6 rounded-xl border border-dashed border-white/10 px-4 py-8 text-center">
          <History size={20} strokeWidth={1.75} className="mx-auto text-[#52525b]" />
          <p className="mt-3 text-sm text-[#a1a1aa]">{t('Belum ada aktivitas.')}</p>
          <p className="mt-1 text-[13px] text-[#71717a]">
            {t('Aksi seperti membuat atau menyalakan server bakal muncul di sini.')}
          </p>
        </div>
      ) : (
        <ul className="mt-4 max-h-[32rem] divide-y divide-white/[0.06] overflow-y-auto overflow-x-hidden pr-1">
          {entries.map((entry) => (
            <li key={entry.id} className="flex min-w-0 items-start gap-3 py-3">
              <span className="mt-0.5 flex h-7 w-7 shrink-0 items-center justify-center rounded-full border border-white/10 bg-white/[0.03] text-[#a1a1aa]">
                <History size={14} strokeWidth={1.75} />
              </span>
              <div className="min-w-0 flex-1">
                <p className="break-words text-sm font-medium text-[#ededed] [overflow-wrap:anywhere]">
                  {activityLabel(entry.action, t)}
                </p>
                {entry.detail && (
                  <p className="mt-0.5 break-words text-[13px] text-[#a1a1aa] [overflow-wrap:anywhere]">
                    {entry.detail}
                  </p>
                )}
                <p className="mt-1 flex min-w-0 flex-wrap gap-x-2 text-[12px] text-[#71717a]">
                  {isAdmin && entry.email && (
                    <span className="min-w-0 max-w-full truncate">{entry.email}</span>
                  )}
                  <span
                    className="shrink-0"
                    title={formatDateTime(entry.created_at, locale)}
                  >
                    {formatRelativeTime(entry.created_at, locale)}
                    {' · '}
                    {formatDateTime(entry.created_at, locale)}
                  </span>
                </p>
              </div>
            </li>
          ))}
        </ul>
      )}
    </section>
  )
}
