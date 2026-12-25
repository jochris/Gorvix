import { Check, Database, Download, LoaderCircle, Plus, RefreshCw, Trash2 } from 'lucide-react'
import { useCallback, useEffect, useState, type FormEvent } from 'react'
import {
  ApiError,
  createDatabase,
  deleteDatabase,
  downloadDatabase,
  fetchDatabases,
  type ServerDatabase,
} from '../lib/api'
import { useI18n } from '../lib/i18n'
import { INPUT_CLASS, LABEL_CLASS, formatBytes, formatDateTime } from './ui'

const MAX_DATABASES = 5

const TOOL_BUTTON =
  'flex items-center justify-center gap-1.5 rounded-full border border-white/20 px-3.5 py-2 sm:py-1.5 text-[13px] font-medium text-[#ededed] transition-colors hover:border-white/40 disabled:cursor-not-allowed disabled:opacity-40'

export default function DatabaseManager({ serverId }: { serverId: string }) {
  const { t, locale } = useI18n()
  const [databases, setDatabases] = useState<ServerDatabase[]>([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)
  const [success, setSuccess] = useState<string | null>(null)
  const [name, setName] = useState('')
  const [creating, setCreating] = useState(false)
  const [busyKey, setBusyKey] = useState<string | null>(null)

  const load = useCallback(async () => {
    setLoading(true)
    try {
      setDatabases(await fetchDatabases(serverId))
    } catch (err) {
      setError(err instanceof ApiError ? err.message : t('Gagal memuat database.'))
    } finally {
      setLoading(false)
    }
  }, [serverId, t])

  useEffect(() => {
    void load()
  }, [load])

  const full = databases.length >= MAX_DATABASES

  async function handleCreate(event: FormEvent) {
    event.preventDefault()
    if (creating || full) return
    const trimmed = name.trim()
    if (!trimmed) return
    setError(null)
    setSuccess(null)
    setCreating(true)
    try {
      const database = await createDatabase(serverId, trimmed)
      setName('')
      setSuccess(t('Database "{nama}" berhasil dibuat.', { nama: database?.name ?? trimmed }))
      await load()
    } catch (err) {
      setError(err instanceof ApiError ? err.message : t('Gagal membuat database.'))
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

  function handleDownload(database: ServerDatabase) {
    void run(
      `download:${database.id}`,
      () => downloadDatabase(serverId, database),
      t('Download database gagal.'),
    )
  }

  function handleDelete(database: ServerDatabase) {
    const confirmed = window.confirm(
      t(
        'Hapus database "{nama}"?\n\nFile {file} ikut terhapus dan tidak bisa dikembalikan.',
        { nama: database.name, file: database.filename },
      ),
    )
    if (!confirmed) return
    void run(
      `delete:${database.id}`,
      async () => {
        await deleteDatabase(serverId, database.id)
        setSuccess(t('Database "{nama}" dihapus.', { nama: database.name }))
        await load()
      },
      t('Gagal menghapus database.'),
    )
  }

  return (
    <section className="mt-3 rounded-2xl border border-white/10 bg-white/[0.02] p-4 sm:p-6">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="min-w-0">
          <p className={LABEL_CLASS}>{t('Database')}</p>
          <p className="mt-2 max-w-xl text-sm text-[#a1a1aa]">
            {t('Database SQLite lokal, disimpan sebagai file')}{' '}
            <span className="font-mono text-[13px] text-[#ededed]">.db</span> {t('di folder')}{' '}
            <span className="font-mono text-[13px] text-[#ededed]">data/databases</span>{' '}
            {t(
              'di server ini. Bukan MySQL/PostgreSQL eksternal, jadi aplikasi kamu buka filenya langsung. Maksimal {maks} database per server.',
              { maks: MAX_DATABASES },
            )}
          </p>
        </div>
        <button
          type="button"
          className={TOOL_BUTTON}
          onClick={() => void load()}
          disabled={loading}
          aria-label={t('Muat ulang daftar database')}
        >
          <RefreshCw size={14} strokeWidth={1.75} className={loading ? 'animate-spin' : ''} />
          {t('Muat ulang')}
        </button>
      </div>

      <form onSubmit={handleCreate} className="mt-4 flex flex-col gap-2 sm:flex-row sm:items-end">
        <label className="block min-w-0 flex-1">
          <span className={LABEL_CLASS}>
            {t('Nama database ({jumlah}/{maks})', {
              jumlah: databases.length,
              maks: MAX_DATABASES,
            })}
          </span>
          <input
            value={name}
            onChange={(e) => setName(e.target.value)}
            placeholder={t('Contoh: data-bot')}
            maxLength={64}
            disabled={full}
            className={`mt-2 ${INPUT_CLASS}`}
          />
        </label>
        <button
          type="submit"
          disabled={creating || full || !name.trim()}
          className="flex w-full shrink-0 items-center justify-center gap-1.5 rounded-full border border-white px-4 py-2.5 text-sm font-medium text-white transition-colors hover:bg-white hover:text-black disabled:cursor-not-allowed disabled:opacity-50 disabled:hover:bg-transparent disabled:hover:text-white sm:w-auto"
        >
          {creating ? (
            <LoaderCircle size={15} strokeWidth={1.75} className="animate-spin" />
          ) : (
            <Plus size={15} strokeWidth={1.75} />
          )}
          {creating ? t('Membuat…') : t('Buat database')}
        </button>
      </form>
      {full && (
        <p className="mt-3 text-[13px] text-[#71717a]">
          {t(
            'Sudah {maks} database, batas maksimal per server. Hapus salah satu dulu kalau mau buat lagi.',
            { maks: MAX_DATABASES },
          )}
        </p>
      )}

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

      {loading && databases.length === 0 ? (
        <div className="mt-8 flex justify-center pb-4">
          <LoaderCircle size={20} strokeWidth={1.75} className="animate-spin text-[#71717a]" />
        </div>
      ) : databases.length === 0 ? (
        <div className="mt-6 rounded-xl border border-dashed border-white/10 px-4 py-8 text-center">
          <Database size={20} strokeWidth={1.75} className="mx-auto text-[#52525b]" />
          <p className="mt-3 text-sm text-[#a1a1aa]">{t('Belum ada database.')}</p>
          <p className="mt-1 text-[13px] text-[#71717a]">
            {t('Buat database pertama kamu pakai form di atas.')}
          </p>
        </div>
      ) : (
        <ul className="mt-4 divide-y divide-white/[0.06]">
          {databases.map((database) => {
            const downloading = busyKey === `download:${database.id}`
            const deleting = busyKey === `delete:${database.id}`
            return (
              <li
                key={database.id}
                className="flex min-w-0 flex-wrap items-center gap-x-3 gap-y-2 py-3"
              >
                <Database size={16} strokeWidth={1.75} className="shrink-0 text-[#a1a1aa]" />
                <div className="min-w-0 flex-1 basis-40">
                  <p className="break-all text-sm font-medium text-[#ededed]">{database.name}</p>
                  <p className="mt-0.5 break-all font-mono text-[12px] text-[#71717a]">
                    {database.path || database.filename}
                  </p>
                  <p className="mt-0.5 text-[12px] text-[#71717a]">
                    <span className="font-mono">{formatBytes(database.size)}</span>
                    {' · '}
                    {formatDateTime(database.created_at, locale)}
                  </p>
                </div>
                <div className="flex shrink-0 flex-wrap items-center gap-1.5">
                  <button
                    type="button"
                    className={TOOL_BUTTON}
                    disabled={busyKey !== null}
                    onClick={() => handleDownload(database)}
                    aria-label={t('Download database {nama}', { nama: database.name })}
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
                    className="flex items-center justify-center gap-1.5 rounded-full border border-[#f51313]/50 px-3.5 py-2 text-[13px] font-medium text-[#ededed] transition-colors hover:border-[#f51313] disabled:cursor-not-allowed disabled:opacity-40 sm:py-1.5"
                    disabled={busyKey !== null}
                    onClick={() => handleDelete(database)}
                    aria-label={t('Hapus database {nama}', { nama: database.name })}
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
    </section>
  )
}
