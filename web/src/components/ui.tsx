import type { ServerStatus } from '../lib/api'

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

export function statusLabel(status: ServerStatus): string {
  return status === 'running' ? 'Berjalan' : status === 'error' ? 'Error' : 'Berhenti'
}

export function formatUptime(seconds: number): string {
  if (seconds < 60) return `${seconds} dtk`
  if (seconds < 3600) return `${Math.floor(seconds / 60)} mnt`
  if (seconds < 86400) return `${Math.floor(seconds / 3600)} jam`
  return `${Math.floor(seconds / 86400)} hari`
}
