import { Check, X } from 'lucide-react'
import { useEffect, useState } from 'react'
import { useI18n } from '../lib/i18n'

type ToastKind = 'success' | 'error'

interface ToastItem {
  id: number
  kind: ToastKind
  message: string
}

let nextId = 1

export function toastSuccess(message: string) {
  window.dispatchEvent(
    new CustomEvent('gorvix:toast', { detail: { kind: 'success', message } }),
  )
}

export function toastError(message: string) {
  window.dispatchEvent(
    new CustomEvent('gorvix:toast', { detail: { kind: 'error', message } }),
  )
}

export default function Toasts() {
  const { t } = useI18n()
  const [items, setItems] = useState<ToastItem[]>([])

  useEffect(() => {
    function onToast(event: Event) {
      const detail = (event as CustomEvent<{ kind: ToastKind; message: string }>).detail
      if (!detail?.message) return
      const item = { id: nextId++, kind: detail.kind, message: detail.message }
      setItems((prev) => [...prev.slice(-3), item])
      window.setTimeout(() => {
        setItems((prev) => prev.filter((entry) => entry.id !== item.id))
      }, 4500)
    }
    window.addEventListener('gorvix:toast', onToast)
    return () => window.removeEventListener('gorvix:toast', onToast)
  }, [])

  if (items.length === 0) return null

  return (
    <div className="pointer-events-none fixed inset-x-3 bottom-24 z-[70] flex flex-col items-center gap-2 sm:inset-x-auto sm:right-5 sm:bottom-5 sm:items-end">
      {items.map((item) => (
        <div
          key={item.id}
          role={item.kind === 'error' ? 'alert' : 'status'}
          className="pointer-events-auto flex w-full max-w-sm items-start gap-2.5 rounded-2xl bg-[#1c1c1f] px-4 py-3 shadow-2xl shadow-black/60"
        >
          {item.kind === 'success' ? (
            <Check size={16} strokeWidth={2} className="mt-0.5 shrink-0 text-emerald-400" />
          ) : (
            <X size={16} strokeWidth={2} className="mt-0.5 shrink-0 text-[#f51313]" />
          )}
          <p className="min-w-0 flex-1 break-words text-sm leading-snug text-[#ededed]">
            {item.message}
          </p>
          <button
            type="button"
            aria-label={t('Tutup notifikasi')}
            onClick={() => setItems((prev) => prev.filter((entry) => entry.id !== item.id))}
            className="flex h-7 w-7 shrink-0 items-center justify-center rounded-lg text-[#a1a1aa] transition-colors hover:bg-white/5 hover:text-[#ededed]"
          >
            <X size={14} strokeWidth={1.75} />
          </button>
        </div>
      ))}
    </div>
  )
}
