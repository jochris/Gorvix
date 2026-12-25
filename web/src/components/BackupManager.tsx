import {
  Archive,
  Check,
  Download,
  History,
  LoaderCircle,
  Plus,
  RefreshCw,
  Trash2,
} from 'lucide-react'
import { useCallback, useEffect, useState, type FormEvent } from 'react'
import {
  ApiError,
  createBackup,
  deleteBackup,
  downloadBackup,
  fetchBackups,
  restoreBackup,
  type Backup,
  type ServerStatus,
} from '../lib/api'
import { useI18n } from '../lib/i18n'
import { INPUT_CLASS, LABEL_CLASS, formatBytes, formatDateTime } from './ui'

const TOOL_BUTTON =
  'flex items-center justify-center gap-1.5 rounded-full border border-white/20 px-3.5 py-2 sm:py-1.5 text-[13px] font-medium text-[#ededed] transition-colors hover:border-white/40 disabled:cursor-not-allowed disabled:opacity-40'

interface BackupManagerProps {
  serverId: string
  status: ServerStatus
}

export default function BackupManager({ serverId, status }: BackupManagerProps) {
  const { t, locale } = useI18n()
  const [backups, setBackups] = useState<Backup[]>([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)
  const [success, setSuccess] = useState<string | null>(null)
  const [name, setName] = useState('')
  const [creating, setCreating] = useState(false)
  const [busyKey, setBusyKey] = useState<string | null>(null)

  const load = useCallback(async () => {
    setLoading(true)
    try {
      setBackups(await fetchBackups(serverId))
    } catch (err) {
      setError(err instanceof ApiError ? err.message : t('Gagal memuat backup.'))
    } finally {
      setLoading(false)
    }
  }, [serverId, t])

  useEffect(() => {
    void load()
  }, [load])

  async function handleCreate(event: FormEvent) {
    event.preventDefault()
    if (creating) return
    setError(null)
    setSuccess(null)
    setCreating(true)
    try {
      const backup = await createBackup(serverId, name.trim() || undefined)
      setName('')
      setSuccess(t('Backup "{nama}" berhasil dibuat.', { nama: backup.name }))
      await load()
    } catch (err) {
      setError(err instanceof ApiError ? err.message : t('Gagal membuat backup.'))
    } finally {
      setCreating(false)
    }
  }

  async function run(key: string, action: () => Promise<void>, fallback: string) {
    if (busyKey) return
    setError(null)
    setSuccess(null)
    setBusyKey(key)
    try {
      await action()
    } catch (err) {
      setError(err instanceof ApiError ? err.message : fallback)
    } finally {
      setBusyKey(null)
    }
  }

  function handleDownload(backup: Backup) {
    void run(
      `download:${backup.name}`,
      () => downloadBackup(serverId, backup.name),
      t('Download backup gagal.'),
    )
  }

  function handleRestore(backup: Backup) {
    const confirmed = window.confirm(
      t(
        'Restore backup "{nama}"?\n\nIsi server sekarang bakal ditimpa sama isi backup ini dan tidak bisa dibatalkan. Server harus dalam keadaan berhenti selama restore.',
        { nama: backup.name },
      ),
    )
    if (!confirmed) return
    void run(
      `restore:${backup.name}`,
      async () => {
        await restoreBackup(serverId, backup.name)
        setSuccess(
          t('Backup "{nama}" berhasil di-restore. Server bisa di-start lagi.', {
            nama: backup.name,
          }),
        )
        await load()
      },
      t('Restore backup gagal.'),
    )
  }

  function handleDelete(backup: Backup) {
    if (
      !window.confirm(
        t('Hapus backup "{nama}"? Backup yang sudah dihapus tidak bisa dikembalikan.', {
          nama: backup.name,
        }),
      )
    ) {
      return
    }
    void run(
      `delete:${backup.name}`,
      async () => {
        await deleteBackup(serverId, backup.name)
        setSuccess(t('Backup "{nama}" dihapus.', { nama: backup.name }))
        await load()
      },
      t('Gagal menghapus backup.'),
    )
  }

  const running = status === 'running'

  return (
    <section className="mt-3 rounded-2xl border border-white/10 bg-white/[0.02] p-4 sm:p-6">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="min-w-0">
          <p className={LABEL_CLASS}>{t('Backup')}</p>
          <p className="mt-2 max-w-xl text-sm text-[#a1a1aa]">
            {t('Simpan salinan isi server buat jaga-jaga. Restore cuma bisa pas server berhenti, dan isi server sekarang bakal ditimpa.')}
          </p>
        </div>
        <button
          type="button"
          className={TOOL_BUTTON}
          onClick={() => void load()}
          disabled={loading}
          aria-label={t('Muat ulang daftar backup')}
        >
          <RefreshCw size={14} strokeWidth={1.75} className={loading ? 'animate-spin' : ''} />
          {t('Muat ulang')}
        </button>
      </div>

      <form
        onSubmit={handleCreate}
        className="mt-4 flex flex-col gap-2 sm:flex-row sm:items-end"
      >
        <label className="block min-w-0 flex-1">
          <span className={LABEL_CLASS}>{t('Nama backup (opsional)')}</span>
          <input
            value={name}
            onChange={(e) => setName(e.target.value)}
            placeholder={t('Kosongkan biar dibuat otomatis')}
            maxLength={120}
            className={`mt-2 ${INPUT_CLASS}`}
          />
        </label>
        <button
          type="submit"
          disabled={creating}
          className="flex w-full shrink-0 items-center justify-center gap-1.5 rounded-full border border-white px-4 py-2.5 text-sm font-medium text-white transition-colors hover:bg-white hover:text-black disabled:cursor-not-allowed disabled:opacity-50 disabled:hover:bg-transparent disabled:hover:text-white sm:w-auto"
        >
          {creating ? (
            <LoaderCircle size={15} strokeWidth={1.75} className="animate-spin" />
          ) : (
            <Plus size={15} strokeWidth={1.75} />
          )}
          {creating ? t('Membuat backup…') : t('Buat backup')}
        </button>
      </form>

      {error && (
        <p className="mt-4 rounded-xl border border-[#f51313]/40 bg-white/[0.02] px-4 py-3 text-[13px] text-[#ededed]">
          {error}
        </p>
      )}
      {success && (
        <p className="mt-4 flex items-start gap-2 text-sm text-[#ededed]">
          <Check size={15} strokeWidth={1.75} className="mt-0.5 shrink-0 text-emerald-400" />
          <span className="min-w-0 break-words">{success}</span>
        </p>
      )}

      {loading && backups.length === 0 ? (
        <div className="mt-8 flex justify-center pb-4">
          <LoaderCircle size={20} strokeWidth={1.75} className="animate-spin text-[#71717a]" />
        </div>
      ) : backups.length === 0 ? (
        <div className="mt-6 rounded-xl border border-dashed border-white/10 px-4 py-8 text-center">
          <Archive size={20} strokeWidth={1.75} className="mx-auto text-[#52525b]" />
          <p className="mt-3 text-sm text-[#a1a1aa]">{t('Belum ada backup.')}</p>
          <p className="mt-1 text-[13px] text-[#71717a]">
            {t('Buat backup pertama kamu pakai tombol di atas.')}
          </p>
        </div>
      ) : (
        <ul className="mt-4 divide-y divide-white/[0.06]">
          {backups.map((backup) => {
            const downloading = busyKey === `download:${backup.name}`
            const restoring = busyKey === `restore:${backup.name}`
            const deleting = busyKey === `delete:${backup.name}`
            return (
              <li key={backup.name} className="flex min-w-0 flex-wrap items-center gap-x-3 gap-y-2 py-3">
                <Archive size={16} strokeWidth={1.75} className="shrink-0 text-[#a1a1aa]" />
                <div className="min-w-0 flex-1 basis-40">
                  <p className="break-all text-sm font-medium text-[#ededed]">{backup.name}</p>
                  <p className="mt-0.5 text-[12px] text-[#71717a]">
                    <span className="font-mono">{formatBytes(backup.size)}</span>
                    {' · '}
                    {formatDateTime(backup.created_at, locale)}
                  </p>
                </div>
                <div className="flex shrink-0 flex-wrap items-center gap-1.5">
                  <button
                    type="button"
                    className={TOOL_BUTTON}
                    disabled={busyKey !== null}
                    onClick={() => handleDownload(backup)}
                    aria-label={t('Download backup {nama}', { nama: backup.name })}
                  >
                    {downloading ? (
                      <LoaderCircle size={14} strokeWidth={1.75} className="animate-spin" />
                    ) : (
                      <Download size={14} strokeWidth={1.75} />
                    )}
                    {t('Download')}
                  </button>
                  <button
                    type="button"
                    className={TOOL_BUTTON}
                    disabled={busyKey !== null || running}
                    onClick={() => handleRestore(backup)}
                    aria-label={t('Restore backup {nama}', { nama: backup.name })}
                    title={running ? t('Stop server dulu buat restore') : t('Restore backup ini')}
                  >
                    {restoring ? (
                      <LoaderCircle size={14} strokeWidth={1.75} className="animate-spin" />
                    ) : (
                      <History size={14} strokeWidth={1.75} />
                    )}
                    {t('Restore')}
                  </button>
                  <button
                    type="button"
                    className="flex items-center justify-center gap-1.5 rounded-full border border-[#f51313]/50 px-3.5 py-2 text-[13px] font-medium text-[#ededed] transition-colors hover:border-[#f51313] disabled:cursor-not-allowed disabled:opacity-40 sm:py-1.5"
                    disabled={busyKey !== null}
                    onClick={() => handleDelete(backup)}
                    aria-label={t('Hapus backup {nama}', { nama: backup.name })}
                  >
                    {deleting ? (
                      <LoaderCircle size={14} strokeWidth={1.75} className="animate-spin" />
                    ) : (
                      <Trash2 size={14} strokeWidth={1.75} />
                    )}
                    {t('Hapus')}
                  </button>
                </div>
              </li>
            )
          })}
        </ul>
      )}

      {running && backups.length > 0 && (
        <p className="mt-3 text-[13px] text-[#71717a]">
          {t('Server lagi jalan, jadi restore dimatikan. Stop server dulu kalau mau restore.')}
        </p>
      )}
    </section>
  )
}
