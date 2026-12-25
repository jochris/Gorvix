import { Check, Copy, KeyRound, LoaderCircle, Plus, Trash2, TriangleAlert, X } from 'lucide-react'
import { useCallback, useEffect, useState, type FormEvent } from 'react'
import {
  ApiError,
  createApiKey,
  deleteApiKey,
  fetchApiKeys,
  type ApiKey,
} from '../lib/api'
import { useI18n } from '../lib/i18n'
import { INPUT_CLASS, LABEL_CLASS, formatDateTime } from './ui'

export default function ApiKeys() {
  const { t, locale } = useI18n()
  const [keys, setKeys] = useState<ApiKey[]>([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)
  const [success, setSuccess] = useState<string | null>(null)
  const [name, setName] = useState('')
  const [creating, setCreating] = useState(false)
  const [freshKey, setFreshKey] = useState<{ name: string; key: string } | null>(null)
  const [copied, setCopied] = useState(false)
  const [revokingId, setRevokingId] = useState<string | null>(null)

  const load = useCallback(async () => {
    setLoading(true)
    try {
      setKeys(await fetchApiKeys())
    } catch (err) {
      setError(err instanceof ApiError ? err.message : t('Gagal memuat API key.'))
    } finally {
      setLoading(false)
    }
  }, [t])

  useEffect(() => {
    void load()
  }, [load])

  async function handleCreate(event: FormEvent) {
    event.preventDefault()
    if (creating) return
    const trimmed = name.trim()
    if (!trimmed) {
      setError(t('Nama API key wajib diisi.'))
      return
    }
    setError(null)
    setSuccess(null)
    setCreating(true)
    try {
      const { apiKey, key } = await createApiKey(trimmed)
      setName('')
      setCopied(false)
      setFreshKey({ name: apiKey?.name ?? trimmed, key })
      await load()
    } catch (err) {
      setError(err instanceof ApiError ? err.message : t('Gagal membuat API key.'))
    } finally {
      setCreating(false)
    }
  }

  async function handleCopy() {
    if (!freshKey) return
    try {
      await navigator.clipboard.writeText(freshKey.key)
      setCopied(true)
    } catch {
      setError(t('Gagal menyalin otomatis. Salin key-nya manual ya.'))
    }
  }

  async function handleRevoke(apiKey: ApiKey) {
    if (
      !window.confirm(
        t(
          'Cabut API key "{nama}"?\n\nKey ini langsung tidak bisa dipakai lagi. Script atau aplikasi yang masih pakai key ini bakal gagal akses.',
          { nama: apiKey.name },
        ),
      )
    ) {
      return
    }
    if (revokingId) return
    setError(null)
    setSuccess(null)
    setRevokingId(String(apiKey.id))
    try {
      await deleteApiKey(apiKey.id)
      setSuccess(t('API key "{nama}" dicabut.', { nama: apiKey.name }))
      await load()
    } catch (err) {
      setError(err instanceof ApiError ? err.message : t('Gagal mencabut API key.'))
    } finally {
      setRevokingId(null)
    }
  }

  return (
    <section
      id="api-key"
      aria-label={t('API key')}
      className="mt-3 scroll-mt-24 rounded-2xl border border-white/10 bg-white/[0.02] p-4 sm:p-6"
    >
      <p className={LABEL_CLASS}>{t('API key')}</p>
      <p className="mt-2 max-w-xl text-sm text-[#a1a1aa]">
        {t(
          'Buat akses API Gorvix dari script atau aplikasi lain. Jaga key-nya kayak password, jangan dibagikan ke orang lain.',
        )}
      </p>

      <form onSubmit={handleCreate} className="mt-4 flex flex-col gap-2 sm:flex-row sm:items-end">
        <label className="block min-w-0 flex-1">
          <span className={LABEL_CLASS}>{t('Nama key')}</span>
          <input
            value={name}
            onChange={(e) => setName(e.target.value)}
            placeholder={t('Contoh: Script deploy')}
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
          {t('Buat key')}
        </button>
      </form>

      {freshKey && (
        <div className="mt-4 rounded-2xl border border-amber-400/40 bg-white/[0.02] p-4">
          <p className="flex items-start gap-2 text-sm font-medium text-[#ededed]">
            <TriangleAlert size={16} strokeWidth={1.75} className="mt-0.5 shrink-0 text-amber-400" />
            <span className="min-w-0 break-words">
              {t(
                'API key "{nama}" berhasil dibuat. Simpan sekarang, key ini cuma ditampilkan sekali dan tidak bisa dilihat lagi.',
                { nama: freshKey.name },
              )}
            </span>
          </p>
          <div className="mt-3 flex flex-col gap-2 sm:flex-row sm:items-center">
            <code className="min-w-0 flex-1 break-all rounded-xl border border-white/10 bg-white/[0.03] px-3.5 py-2.5 font-mono text-[13px] text-[#ededed]">
              {freshKey.key}
            </code>
            <button
              type="button"
              onClick={() => void handleCopy()}
              className="flex shrink-0 items-center justify-center gap-1.5 rounded-full border border-white px-4 py-2.5 text-sm font-medium text-white transition-colors hover:bg-white hover:text-black sm:py-2"
            >
              {copied ? (
                <Check size={15} strokeWidth={1.75} className="text-emerald-400" />
              ) : (
                <Copy size={15} strokeWidth={1.75} />
              )}
              {copied ? t('Tersalin') : t('Salin key')}
            </button>
          </div>
          <button
            type="button"
            onClick={() => setFreshKey(null)}
            className="mt-3 flex items-center gap-1.5 text-[13px] font-medium text-[#a1a1aa] transition-colors hover:text-[#ededed]"
          >
            <X size={14} strokeWidth={1.75} />
            {t('Sudah kusimpan, sembunyikan')}
          </button>
        </div>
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

      {loading && keys.length === 0 ? (
        <div className="mt-8 flex justify-center pb-4">
          <LoaderCircle size={20} strokeWidth={1.75} className="animate-spin text-[#71717a]" />
        </div>
      ) : keys.length === 0 ? (
        <div className="mt-6 rounded-xl border border-dashed border-white/10 px-4 py-8 text-center">
          <KeyRound size={20} strokeWidth={1.75} className="mx-auto text-[#52525b]" />
          <p className="mt-3 text-sm text-[#a1a1aa]">{t('Belum ada API key.')}</p>
          <p className="mt-1 text-[13px] text-[#71717a]">
            {t('Buat key pertama kamu pakai form di atas.')}
          </p>
        </div>
      ) : (
        <ul className="mt-4 divide-y divide-white/[0.06]">
          {keys.map((apiKey) => {
            const revoking = revokingId === String(apiKey.id)
            return (
              <li
                key={apiKey.id}
                className="flex min-w-0 flex-wrap items-center gap-x-3 gap-y-2 py-3"
              >
                <KeyRound size={16} strokeWidth={1.75} className="shrink-0 text-[#a1a1aa]" />
                <div className="min-w-0 flex-1 basis-48">
                  <p className="flex min-w-0 flex-wrap items-center gap-2">
                    <span className="break-words text-sm font-medium text-[#ededed]">
                      {apiKey.name}
                    </span>
                    <span className="shrink-0 rounded-full border border-white/10 px-2 py-0.5 font-mono text-[11px] text-[#a1a1aa]">
                      {apiKey.prefix}…
                    </span>
                  </p>
                  <p className="mt-1 text-[12px] text-[#71717a]">
                    {t('Dibuat {tanggal}', {
                      tanggal: formatDateTime(apiKey.created_at, locale),
                    })}
                    {' · '}
                    {apiKey.last_used_at
                      ? t('Terakhir dipakai {tanggal}', {
                          tanggal: formatDateTime(apiKey.last_used_at, locale),
                        })
                      : t('Belum pernah dipakai')}
                  </p>
                </div>
                <button
                  type="button"
                  disabled={revokingId !== null}
                  onClick={() => void handleRevoke(apiKey)}
                  aria-label={t('Cabut API key {nama}', { nama: apiKey.name })}
                  className="flex shrink-0 items-center justify-center gap-1.5 rounded-full border border-[#f51313]/50 px-3.5 py-2 text-[13px] font-medium text-[#ededed] transition-colors hover:border-[#f51313] disabled:cursor-not-allowed disabled:opacity-40 sm:py-1.5"
                >
                  {revoking ? (
                    <LoaderCircle size={14} strokeWidth={1.75} className="animate-spin" />
                  ) : (
                    <Trash2 size={14} strokeWidth={1.75} />
                  )}
                  {t('Cabut')}
                </button>
              </li>
            )
          })}
        </ul>
      )}
    </section>
  )
}
