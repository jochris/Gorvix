import { Check, Download, Egg as EggIcon, LoaderCircle, RefreshCw, Trash2, Upload } from 'lucide-react'
import { useCallback, useEffect, useRef, useState, type FormEvent } from 'react'
import Layout from '../components/Layout'
import type { Page } from '../components/Sidebar'
import { INPUT_CLASS, LABEL_CLASS } from '../components/ui'
import {
  ApiError,
  deleteEgg,
  exportEgg,
  fetchEggs,
  importEgg,
  type Egg,
  type User,
} from '../lib/api'
import { translateBackendText } from '../lib/backend-text'
import { useI18n } from '../lib/i18n'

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
  'flex items-center justify-center gap-1.5 rounded-full border border-white/20 px-3.5 py-2 sm:py-1.5 text-[13px] font-medium text-[#ededed] transition-colors hover:border-white/40 disabled:cursor-not-allowed disabled:opacity-40'

function isCustom(egg: Egg): boolean {
  return egg.custom === true || egg.source === 'custom'
}

export default function Eggs({ user, onNavigate, onLogout }: EggsProps) {
  const { t, lang } = useI18n()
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

  function handleDelete(egg: Egg) {
    const confirmed = window.confirm(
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
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div className="min-w-0">
          <p className={LABEL_CLASS}>{t('Template server')}</p>
          <h1 className="mt-2 text-2xl font-medium tracking-tight text-[#ededed]">{t('Eggs')}</h1>
          <p className="mt-1.5 max-w-xl text-sm text-[#a1a1aa]">
            {t('Egg itu template buat bikin server: image, startup command, dan env bawaannya.')}{' '}
            {isAdmin
              ? t('Sebagai admin kamu bisa import egg custom juga.')
              : t('Egg custom ditambahin admin.')}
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

      {isAdmin && (
        <form
          onSubmit={handleImport}
          className="mt-6 rounded-2xl border border-white/10 bg-white/[0.02] p-4 sm:p-6"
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
            <pre className="mt-2 max-w-full overflow-x-auto rounded-xl border border-white/10 bg-white/[0.02] px-4 py-3 font-mono text-[12px] leading-relaxed text-[#a1a1aa]">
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
              className="flex w-full items-center justify-center gap-1.5 rounded-full border border-white px-4 py-2.5 text-sm font-medium text-white transition-colors hover:bg-white hover:text-black disabled:cursor-not-allowed disabled:opacity-50 disabled:hover:bg-transparent disabled:hover:text-white sm:w-auto sm:py-2"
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
        <div className="mt-10 flex justify-center">
          <LoaderCircle size={20} strokeWidth={1.75} className="animate-spin text-[#71717a]" />
        </div>
      ) : eggs.length === 0 ? (
        <section className="mt-6 flex flex-col items-center rounded-2xl border border-dashed border-white/10 bg-white/[0.02] px-4 py-10 text-center sm:px-6 sm:py-16">
          <span className="flex h-11 w-11 items-center justify-center rounded-full border border-white/10 bg-white/[0.03] text-[#a1a1aa]">
            <EggIcon size={18} strokeWidth={1.75} />
          </span>
          <h2 className="mt-4 text-[15px] font-medium text-[#ededed]">{t('Belum ada egg')}</h2>
          <p className="mt-1.5 max-w-sm text-sm leading-relaxed text-[#a1a1aa]">
            {isAdmin
              ? t('Import egg pertama kamu pakai form di atas.')
              : t('Egg bakal muncul di sini setelah ditambahin admin.')}
          </p>
        </section>
      ) : (
        <section className="mt-6 grid grid-cols-1 gap-3 sm:grid-cols-2" aria-label={t('Daftar egg')}>
          {eggs.map((egg) => {
            const custom = isCustom(egg)
            const envEntries = Object.entries(egg.env ?? {})
            const exporting = busyKey === `export:${egg.name}`
            const deleting = busyKey === `delete:${egg.name}`
            return (
              <article
                key={egg.name}
                className="flex min-w-0 flex-col rounded-2xl border border-white/10 bg-white/[0.02] p-4 sm:p-5"
              >
                <div className="flex min-w-0 flex-wrap items-center gap-2">
                  <h2 className="min-w-0 flex-1 truncate text-[15px] font-medium text-[#ededed]">
                    {egg.name}
                  </h2>
                  <span
                    className={`shrink-0 rounded-full border px-2 py-0.5 text-[11px] font-medium ${
                      custom
                        ? 'border-amber-400/40 text-amber-400'
                        : 'border-white/10 text-[#a1a1aa]'
                    }`}
                  >
                    {custom ? t('Custom') : t('Bawaan')}
                  </span>
                </div>
                {egg.description && (
                  <p className="mt-1.5 break-words text-sm text-[#a1a1aa]">{translateBackendText(egg.description, lang)}</p>
                )}
                <dl className="mt-4 min-w-0 space-y-3">
                  <div className="min-w-0">
                    <dt className={LABEL_CLASS}>{t('Image')}</dt>
                    <dd className="mt-1 break-all font-mono text-[13px] text-[#ededed]">
                      {egg.image || '-'}
                    </dd>
                  </div>
                  <div className="min-w-0">
                    <dt className={LABEL_CLASS}>{t('Startup command')}</dt>
                    <dd className="mt-1 break-all font-mono text-[13px] text-[#ededed]">
                      {egg.startup_command || '-'}
                    </dd>
                  </div>
                  <div className="min-w-0">
                    <dt className={LABEL_CLASS}>{t('Env bawaan')}</dt>
                    <dd className="mt-1.5">
                      {envEntries.length === 0 ? (
                        <span className="text-[13px] text-[#71717a]">{t('Tidak ada.')}</span>
                      ) : (
                        <span className="flex flex-wrap gap-1.5">
                          {envEntries.map(([key, value]) => (
                            <span
                              key={key}
                              className="max-w-full break-all rounded-full border border-white/10 px-2 py-0.5 font-mono text-[11px] text-[#a1a1aa]"
                            >
                              {key}={value}
                            </span>
                          ))}
                        </span>
                      )}
                    </dd>
                  </div>
                </dl>
                {isAdmin && (
                  <div className="mt-4 flex flex-wrap gap-1.5 pt-1">
                    <button
                      type="button"
                      className={TOOL_BUTTON}
                      disabled={busyKey !== null}
                      onClick={() => handleExport(egg)}
                      aria-label={t('Export egg {nama}', { nama: egg.name })}
                    >
                      {exporting ? (
                        <LoaderCircle size={14} strokeWidth={1.75} className="animate-spin" />
                      ) : (
                        <Download size={14} strokeWidth={1.75} />
                      )}
                      {t('Export')}
                    </button>
                    {custom && (
                      <button
                        type="button"
                        className="flex items-center justify-center gap-1.5 rounded-full border border-[#f51313]/50 px-3.5 py-2 text-[13px] font-medium text-[#ededed] transition-colors hover:border-[#f51313] disabled:cursor-not-allowed disabled:opacity-40 sm:py-1.5"
                        disabled={busyKey !== null}
                        onClick={() => handleDelete(egg)}
                        aria-label={t('Hapus egg {nama}', { nama: egg.name })}
                      >
                        {deleting ? (
                          <LoaderCircle size={14} strokeWidth={1.75} className="animate-spin" />
                        ) : (
                          <Trash2 size={14} strokeWidth={1.75} />
                        )}
                        {t('Hapus')}
                      </button>
                    )}
                  </div>
                )}
              </article>
            )
          })}
        </section>
      )}
    </Layout>
  )
}
