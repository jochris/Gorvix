import { Copy, LoaderCircle, X } from 'lucide-react'
import { useEffect, useRef, useState, type FormEvent } from 'react'
import { ApiError, cloneServer, type GorvixServer } from '../lib/api'
import { useI18n } from '../lib/i18n'
import { INPUT_CLASS, LABEL_CLASS } from './ui'

interface CloneServerButtonProps {
  server: GorvixServer
  /** Dipanggil setelah duplikat berhasil; server null bila respons tidak memuat datanya. */
  onCloned: (cloned: GorvixServer | null) => void
  disabled?: boolean
  /** Kelas tombol pemicu; default gaya tombol sekunder kecil. */
  className?: string
}

const DEFAULT_CLASS =
  'flex shrink-0 items-center justify-center gap-1.5 rounded-full border border-white/20 px-3.5 py-2 text-[13px] font-medium text-[#ededed] transition-colors hover:border-white/40 disabled:cursor-not-allowed disabled:opacity-40'

/**
 * Dialog Duplikat terkontrol dari luar (dipakai menu titik tiga di
 * daftar/detail server). Render hanya buat owner/admin; pemanggil
 * yang mengecek serverCanClone.
 */
export function CloneServerDialog({
  server,
  onClose,
  onCloned,
}: {
  server: GorvixServer | null
  onClose: () => void
  onCloned: (cloned: GorvixServer | null) => void
}) {
  const { t } = useI18n()
  const [name, setName] = useState('')
  const [error, setError] = useState<string | null>(null)
  const [submitting, setSubmitting] = useState(false)
  const inputRef = useRef<HTMLInputElement>(null)
  const open = server !== null

  useEffect(() => {
    if (!server) return
    setName(t('{nama} (salinan)', { nama: server.name }))
    setError(null)
    inputRef.current?.focus()
    inputRef.current?.select()
  }, [server])

  useEffect(() => {
    if (!open) return
    function onKey(event: KeyboardEvent) {
      if (event.key === 'Escape' && !submitting) onClose()
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [open, submitting, onClose])

  if (!server) return null
  const target = server

  async function handleSubmit(event: FormEvent) {
    event.preventDefault()
    if (submitting) return
    setError(null)
    setSubmitting(true)
    try {
      const cloned = await cloneServer(target.id, name)
      onClose()
      onCloned(cloned)
    } catch (err) {
      setError(err instanceof ApiError ? err.message : t('Gagal menduplikat server.'))
    } finally {
      setSubmitting(false)
    }
  }

  return (
        <div
          className="fixed inset-0 z-40 flex items-end justify-center bg-black/70 p-3 pb-[max(0.75rem,env(safe-area-inset-bottom))] sm:items-center sm:p-6"
          onClick={() => {
            if (!submitting) onClose()
          }}
        >
          <form
            role="dialog"
            aria-modal="true"
            aria-label={t('Duplikat server {nama}', { nama: server.name })}
            onSubmit={handleSubmit}
            onClick={(event) => event.stopPropagation()}
            className="w-full min-w-0 max-w-md rounded-2xl border border-white/10 bg-[#0a0a0a] p-4 sm:p-6"
          >
            <div className="flex min-w-0 items-start gap-3">
              <div className="min-w-0 flex-1">
                <p className={LABEL_CLASS}>{t('Duplikat server')}</p>
                <h2 className="mt-2 break-words text-lg font-medium tracking-tight text-[#ededed]">
                  {server.name}
                </h2>
              </div>
              <button
                type="button"
                aria-label={t('Tutup')}
                disabled={submitting}
                onClick={onClose}
                className="flex h-8 w-8 shrink-0 items-center justify-center rounded-full border border-white/10 text-[#a1a1aa] transition-colors hover:bg-white/5 hover:text-[#ededed] disabled:cursor-not-allowed disabled:opacity-40"
              >
                <X size={15} strokeWidth={1.75} />
              </button>
            </div>
            <p className="mt-2 text-sm leading-relaxed text-[#a1a1aa]">
              {t('Salinannya dibuat sebagai server baru. Server aslinya tidak berubah.')}
            </p>
            <label className="mt-4 block min-w-0">
              <span className={LABEL_CLASS}>{t('Nama salinan')}</span>
              <input
                ref={inputRef}
                value={name}
                onChange={(e) => setName(e.target.value)}
                placeholder={t('Kosongkan buat nama default')}
                className={`mt-2 ${INPUT_CLASS}`}
              />
            </label>
            {error && (
              <p className="mt-3 rounded-xl border border-[#f51313]/40 bg-white/[0.02] px-4 py-3 text-[13px] text-[#ededed]">
                {error}
              </p>
            )}
            <div className="mt-5 grid grid-cols-2 gap-2 sm:flex sm:justify-end">
              <button
                type="button"
                disabled={submitting}
                onClick={onClose}
                className="flex items-center justify-center gap-1.5 rounded-full border border-white/20 px-4 py-2.5 text-sm font-medium text-[#ededed] transition-colors hover:border-white/40 disabled:cursor-not-allowed disabled:opacity-40 sm:py-2"
              >
                {t('Batal')}
              </button>
              <button
                type="submit"
                disabled={submitting}
                className="flex items-center justify-center gap-1.5 rounded-full border border-white px-4 py-2.5 text-sm font-medium text-white transition-colors hover:bg-white hover:text-black disabled:cursor-not-allowed disabled:opacity-50 disabled:hover:bg-transparent disabled:hover:text-white sm:py-2"
              >
                {submitting ? (
                  <LoaderCircle size={15} strokeWidth={1.75} className="animate-spin" />
                ) : (
                  <Copy size={15} strokeWidth={1.75} />
                )}
                {submitting ? t('Menduplikat…') : t('Duplikat')}
              </button>
            </div>
          </form>
        </div>
  )
}

/**
 * Tombol Duplikat + dialog konfirmasi (nama salinan bisa diubah,
 * dikosongkan = nama default dari backend).
 */
export default function CloneServerButton({
  server,
  onCloned,
  disabled,
  className,
}: CloneServerButtonProps) {
  const { t } = useI18n()
  const [open, setOpen] = useState(false)
  return (
    <>
      <button
        type="button"
        disabled={disabled}
        onClick={() => setOpen(true)}
        aria-label={t('Duplikat server {nama}', { nama: server.name })}
        className={className ?? DEFAULT_CLASS}
      >
        <Copy size={14} strokeWidth={1.75} />
        {t('Duplikat')}
      </button>
      <CloneServerDialog
        server={open ? server : null}
        onClose={() => setOpen(false)}
        onCloned={onCloned}
      />
    </>
  )
}
