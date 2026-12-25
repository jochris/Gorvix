import type { ServerStatus } from '../lib/api'

/** Fungsi terjemahan dari useI18n().t, diteruskan ke helper non-komponen. */
export type TranslateFn = (
  source: string,
  vars?: Record<string, string | number>,
) => string

/** Default tanpa i18n: string sumber apa adanya, placeholder tetap diisi. */
const identityT: TranslateFn = (source, vars) => {
  let text = source
  if (vars) {
    for (const [key, val] of Object.entries(vars)) {
      text = text.split(`{${key}}`).join(String(val))
    }
  }
  return text
}

export const INPUT_CLASS =
  'w-full min-w-0 rounded-xl border border-white/10 bg-white/[0.03] px-3.5 py-2.5 text-sm text-[#ededed] outline-none transition-colors placeholder:text-[#71717a] focus:border-white/30 disabled:opacity-50'

export const LABEL_CLASS =
  'text-[11px] font-medium uppercase tracking-[0.14em] text-[#71717a]'

export function StatusDot({ status }: { status: ServerStatus }) {
  const color =
    status === 'running'
      ? 'bg-emerald-400'
      : status === 'error'
        ? 'bg-[#f51313]'
        : 'bg-[#52525b]'
  return <span aria-hidden="true" className={`h-2 w-2 shrink-0 rounded-full ${color}`} />
}

export function statusLabel(status: ServerStatus, t: TranslateFn = identityT): string {
  return status === 'running' ? t('Berjalan') : status === 'error' ? t('Error') : t('Berhenti')
}

export function formatBytes(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes < 0) return '—'
  if (bytes < 1024) return `${bytes} B`
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`
  if (bytes < 1024 * 1024 * 1024) return `${(bytes / (1024 * 1024)).toFixed(1)} MB`
  return `${(bytes / (1024 * 1024 * 1024)).toFixed(2)} GB`
}

export function formatDateTime(iso: string | null | undefined, locale = 'id-ID'): string {
  if (!iso) return '—'
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return '—'
  return d.toLocaleString(locale, {
    day: 'numeric',
    month: 'short',
    year: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
  })
}

/** Waktu relatif sesuai locale, mis. "5 menit yang lalu" / "kemarin". */
export function formatRelativeTime(
  iso: string | null | undefined,
  locale = 'id-ID',
): string {
  if (!iso) return '—'
  const then = new Date(iso).getTime()
  if (Number.isNaN(then)) return '—'
  const diffSeconds = Math.round((then - Date.now()) / 1000)
  const abs = Math.abs(diffSeconds)
  const rtf = new Intl.RelativeTimeFormat(locale, { numeric: 'auto' })
  if (abs < 60) return rtf.format(diffSeconds, 'second')
  if (abs < 3600) return rtf.format(Math.round(diffSeconds / 60), 'minute')
  if (abs < 86400) return rtf.format(Math.round(diffSeconds / 3600), 'hour')
  if (abs < 86400 * 30) return rtf.format(Math.round(diffSeconds / 86400), 'day')
  if (abs < 86400 * 365) return rtf.format(Math.round(diffSeconds / (86400 * 30)), 'month')
  return rtf.format(Math.round(diffSeconds / (86400 * 365)), 'year')
}

export function formatUptime(seconds: number, t: TranslateFn = identityT): string {
  if (seconds < 60) return t('{detik} dtk', { detik: seconds })
  if (seconds < 3600) return t('{menit} mnt', { menit: Math.floor(seconds / 60) })
  if (seconds < 86400) return t('{jam} jam', { jam: Math.floor(seconds / 3600) })
  return t('{hari} hari', { hari: Math.floor(seconds / 86400) })
}
