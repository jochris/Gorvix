import { Check, Download, Egg as EggIcon, LoaderCircle, RefreshCw, Trash2, Upload } from 'lucide-react'
import { useCallback, useEffect, useRef, useState, type FormEvent } from 'react'
import Layout from '../components/Layout'
import type { Page } from '../components/Sidebar'
import { INPUT_CLASS, EmptyState, LABEL_CLASS, ListSkeleton } from '../components/ui'
import {
  ApiError,
  deleteEgg,
  exportEgg,
  fetchEggs,
  importEgg,
  type Egg,
  type User,
} from '../lib/api'
import { translateBackendText } from '../lib/translate'
import { useI18n } from '../lib/i18n'
import { useDialog } from '../components/Dialog'

interface EggsProps {
  user: User
  onNavigate: (page: Page) => void
  onLogout: () => Promise<void>
}

const EXAMPLE = `{
  "name": "python-bot",
  "description": "Bot Python 3.12",
  "image": "python:3.12-slim",
  "startup_command": "python main.py",
  "env": { "PYTHONUNBUFFERED": "1" }
}`

const TOOL_BUTTON =
  'flex items-center justify-center gap-1.5 rounded-full bg-white/[0.06] px-3.5 py-2 sm:py-1.5 text-[13px] font-medium text-[#ededed] transition-colors hover:bg-white/[0.1] disabled:cursor-not-allowed disabled:opacity-40'

function isCustom(egg: Egg): boolean {
  return egg.custom === true || egg.source === 'custom'
}

export default function Eggs({ user, onNavigate, onLogout }: EggsProps) {
  const { t, lang } = useI18n()
  const dialog = useDialog()
  const isAdmin = user.role === 'admin'
  const [eggs, setEggs] = useState<Egg[] | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [success, setSuccess] = useState<string | null>(null)
  const [rawJson, setRawJson] = useState('')
  const [fileName, setFileName] = useState<string | null>(null)
  const [importing, setImporting] = useState(false)
  const [busyKey, setBusyKey] = useState<string | null>(null)
  const fileRef = useRef<HTMLInputElement>(null)

  const load = useCallback(async () => {
    try {
      setEggs(await fetchEggs())
    } catch (err) {
      setError(err instanceof ApiError ? err.message : t('Gagal memuat egg.'))
      setEggs([])
    }
  }, [t])

  useEffect(() => {
    void load()
  }, [load])

  async function onPickFile(file: File | undefined) {
    if (!file) return
    setError(null)
    try {
      setRawJson(await file.text())
      setFileName(file.name)
    } catch {
      setError(
        t('File tidak bisa dibaca. Coba pilih file .json lain, atau paste isinya langsung.'),
      )
    } finally {
      if (fileRef.current) fileRef.current.value = ''
    }
  }

  async function handleImport(event: FormEvent) {
    event.preventDefault()
    if (importing) return
    const trimmed = rawJson.trim()
    if (!trimmed) return
    try {
      JSON.parse(trimmed)
    } catch {
      setError(
        t('JSON-nya tidak valid. Cek lagi kurung dan koma di isinya, lalu coba import lagi.'),
      )
      return
    }
    setError(null)
    setSuccess(null)
    setImporting(true)
    try {
      const egg = await importEgg(trimmed)
      setRawJson('')
      setFileName(null)
      setSuccess(
        egg
          ? t('Egg "{nama}" berhasil di-import.', { nama: egg.name })
          : t('Egg berhasil di-import.'),
      )
      await load()
    } catch (err) {
      setError(err instanceof ApiError ? err.message : t('Import egg gagal. Coba lagi.'))
    } finally {
      setImporting(false)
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

  function handleExport(egg: Egg) {
    void run(`export:${egg.name}`, () => exportEgg(egg.name), t('Export egg gagal.'))
  }

  async function handleDelete(egg: Egg) {
    const confirmed = await dialog.confirm(
      t(
        'Hapus egg custom "{nama}"?\n\nEgg ini tidak bisa dipakai buat server baru lagi. Server yang sudah jalan tidak ikut terhapus.',
        { nama: egg.name },
      ),
    )
    if (!confirmed) return
    void run(
      `delete:${egg.name}`,
      async () => {
        await deleteEgg(egg.name)
        setSuccess(t('Egg "{nama}" dihapus.', { nama: egg.name }))
        await load()
      },
      t('Gagal menghapus egg.'),
    )
  }

  return (
    <Layout user={user} page="eggs" title={t('Eggs')} onNavigate={onNavigate} onLogout={onLogout}>
      <div className="flex items-center justify-between gap-3">
        <div className="min-w-0">
          <h1 className="truncate text-2xl font-medium tracking-tight text-[#ededed]">{t('Eggs')}</h1>
          <p className="mt-1 truncate text-sm text-[#a1a1aa]">
            {eggs === null
              ? t('Memuat egg…')
              : t('{total} egg · {custom} custom', {
                  total: eggs.length,
                  custom: eggs.filter(isCustom).length,
                })}
          </p>
        </div>
        <button
          type="button"
          className={TOOL_BUTTON}
          onClick={() => void load()}
          aria-label={t('Muat ulang daftar egg')}
        >
          <RefreshCw size={14} strokeWidth={1.75} />
          {t('Muat ulang')}
        </button>
      </div>

      {error && (
        <p className="mt-4 rounded-xl bg-[#f51313]/10 px-4 py-3 text-[13px] text-[#ededed]">
          {error}
        </p>
      )}
      {success && (
        <p className="mt-4 flex items-start gap-2 text-sm text-[#ededed]">
          <Check size={15} strokeWidth={1.75} className="mt-0.5 shrink-0 text-emerald-400" />
          <span className="min-w-0 break-words">{success}</span>
        </p>
      )}

      {isAdmin && (
        <form
          onSubmit={handleImport}
          className="mt-6 rounded-2xl bg-white/[0.04] p-4 sm:p-6"
        >
          <p className={LABEL_CLASS}>{t('Import egg (admin)')}</p>
          <p className="mt-2 max-w-xl text-sm text-[#a1a1aa]">
            {t('Paste JSON egg Gorvix atau egg Pterodactyl, atau pilih file')}{' '}
            <span className="font-mono text-[13px] text-[#ededed]">.json</span>
            {t('-nya. Isi file bakal masuk ke kotak di bawah, cek dulu sebelum import.')}
          </p>
          <label className="mt-4 block min-w-0">
            <span className={LABEL_CLASS}>{t('JSON egg')}</span>
            <textarea
              value={rawJson}
              onChange={(e) => {
                setRawJson(e.target.value)
                setFileName(null)
              }}
              placeholder={EXAMPLE}
              spellCheck={false}
              className={`mt-2 min-h-40 resize-y font-mono text-[13px] leading-relaxed ${INPUT_CLASS}`}
            />
          </label>
          {fileName && (
            <p className="mt-2 break-all text-[13px] text-[#71717a]">
              {t('Dari file:')} <span className="font-mono text-[#a1a1aa]">{fileName}</span>
            </p>
          )}
          <details className="mt-3 min-w-0">
            <summary className="cursor-pointer text-[13px] text-[#a1a1aa] transition-colors hover:text-[#ededed]">
              {t('Contoh format egg Gorvix')}
            </summary>
            <pre className="mt-2 max-w-full overflow-x-auto rounded-xl bg-black/30 px-4 py-3 font-mono text-[12px] leading-relaxed text-[#a1a1aa]">
              {EXAMPLE}
            </pre>
            <p className="mt-2 text-[13px] text-[#71717a]">
              {t('Egg Pterodactyl (yang ada field')} <span className="font-mono">meta</span>,{' '}
              <span className="font-mono">docker_images</span>,{' '}
              <span className="font-mono">startup</span>, {t('dan')}{' '}
              <span className="font-mono">variables</span>
              {t(') juga diterima apa adanya.')}
            </p>
          </details>
          <div className="mt-4 flex flex-col gap-2 sm:flex-row sm:flex-wrap">
            <button
              type="submit"
              disabled={importing || !rawJson.trim()}
              className="flex w-full items-center justify-center gap-1.5 rounded-full bg-white px-4 py-2.5 text-sm font-medium text-black transition-colors hover:bg-white/85 disabled:cursor-not-allowed disabled:opacity-50 disabled:hover:bg-white sm:w-auto sm:py-2"
            >
              {importing ? (
                <LoaderCircle size={15} strokeWidth={1.75} className="animate-spin" />
              ) : (
                <Upload size={15} strokeWidth={1.75} />
              )}
              {importing ? t('Meng-import…') : t('Import egg')}
            </button>
            <button
              type="button"
              className={`${TOOL_BUTTON} w-full py-2.5 sm:w-auto sm:py-2`}
              onClick={() => fileRef.current?.click()}
            >
              {t('Pilih file .json')}
            </button>
            <input
              ref={fileRef}
              type="file"
              accept=".json,application/json"
              className="hidden"
              aria-label={t('Pilih file JSON egg')}
              onChange={(e) => void onPickFile(e.target.files?.[0])}
            />
          </div>
        </form>
      )}

      {eggs === null ? (
        <ListSkeleton rows={3} />
      ) : eggs.length === 0 ? (
        <EmptyState
          icon={EggIcon}
          title={t('Belum ada egg')}
          hint={
            isAdmin
              ? t('Import egg pertama kamu pakai form di atas. Paste JSON-nya atau pilih file .json, cek isinya, lalu klik Import egg.')
              : t('Egg bakal muncul di sini setelah ditambahin admin. Minta admin import egg yang kamu butuhin.')
          }
        />
      ) : (
        <section className="mt-6 overflow-hidden rounded-2xl bg-white/[0.04]" aria-label={t('Daftar egg')}>
          <div className="hidden grid-cols-[minmax(0,1fr)_minmax(0,1.2fr)_auto] items-center gap-3 border-b border-white/[0.06] px-4 py-2 text-[11px] font-medium uppercase tracking-[0.14em] text-[#71717a] md:grid">
            <span>{t('Nama')}</span>
            <span>{t('Image dan startup')}</span>
            <span className="text-right">{t('Aksi')}</span>
          </div>
          <ul className="divide-y divide-white/[0.04]">
            {eggs.map((egg) => {
              const custom = isCustom(egg)
              const envEntries = Object.entries(egg.env ?? {})
              const exporting = busyKey === `export:${egg.name}`
              const deleting = busyKey === `delete:${egg.name}`
              return (
                <li key={egg.name} className="px-3 py-3 transition-colors hover:bg-white/[0.03] sm:px-4">
                  <div className="grid min-w-0 items-start gap-2 md:grid-cols-[minmax(0,1fr)_minmax(0,1.2fr)_auto] md:gap-3">
                    <div className="min-w-0">
                      <p className="flex min-w-0 items-center gap-2">
                        <span className="min-w-0 truncate text-[15px] font-medium text-[#ededed]">{egg.name}</span>
                        <span className={`shrink-0 rounded-full px-2 py-0.5 text-[11px] font-medium ${custom ? 'bg-amber-400/10 text-amber-400' : 'bg-white/[0.06] text-[#a1a1aa]'}`}>
                          {custom ? t('Custom') : t('Bawaan')}
                        </span>
                      </p>
                      {egg.description && (
                        <p className="mt-1 break-words text-[13px] leading-snug text-[#a1a1aa]">
                          {translateBackendText(egg.description, lang)}
                        </p>
                      )}
                      {envEntries.length > 0 && (
                        <span className="mt-2 flex flex-wrap gap-1.5">
                          {envEntries.map(([key, value]) => (
                            <span key={key} className="max-w-full break-all rounded-full bg-white/[0.06] px-2 py-0.5 font-mono text-[11px] text-[#a1a1aa]">
                              {key}={value}
                            </span>
                          ))}
                        </span>
                      )}
                    </div>
                    <div className="min-w-0 font-mono text-[12px] leading-relaxed text-[#71717a]">
                      <p className="break-all">{egg.image || '-'}</p>
                      <p className="break-all text-[#a1a1aa]">{egg.startup_command || '-'}</p>
                    </div>
                    {isAdmin && (
                      <div className="flex shrink-0 flex-wrap gap-1.5">
                        <button
                          type="button"
                          className={TOOL_BUTTON}
                          disabled={busyKey !== null}
                          onClick={() => handleExport(egg)}
                          aria-label={t('Export egg {nama}', { nama: egg.name })}
                        >
                          {exporting ? <LoaderCircle size={14} strokeWidth={1.75} className="animate-spin" /> : <Download size={14} strokeWidth={1.75} />}
                          {t('Export')}
                        </button>
                        {custom && (
                          <button
                            type="button"
                            className="flex items-center justify-center gap-1.5 rounded-full bg-[#f51313]/10 px-3.5 py-2 text-[13px] font-medium text-[#ededed] transition-colors hover:bg-[#f51313]/20 disabled:cursor-not-allowed disabled:opacity-40 sm:py-1.5"
                            disabled={busyKey !== null}
                            onClick={() => handleDelete(egg)}
                            aria-label={t('Hapus egg {nama}', { nama: egg.name })}
                          >
                            {deleting ? <LoaderCircle size={14} strokeWidth={1.75} className="animate-spin" /> : <Trash2 size={14} strokeWidth={1.75} />}
                            {t('Hapus')}
                          </button>
                        )}
                      </div>
                    )}
                  </div>
                </li>
              )
            })}
          </ul>
        </section>
      )}
    </Layout>
  )
}
