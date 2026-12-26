import { Check, ChevronDown, type LucideIcon } from 'lucide-react'
import { useRef, useState, type ReactNode } from 'react'
import type { ServerStatus } from '../lib/api'
import { Menu } from './Menu'

export type TranslateFn = (
  source: string,
  vars?: Record<string, string | number>,
) => string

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
  'w-full min-w-0 rounded-xl border border-white/10 bg-white/[0.04] px-3.5 py-2.5 text-sm text-[#ededed] outline-none transition-colors placeholder:text-[#71717a] focus:border-white/30 disabled:opacity-50'

export const LABEL_CLASS =
  'text-[11px] font-medium uppercase tracking-[0.14em] text-[#71717a]'

export const RAM_PRESETS = [256, 512, 1024, 2048, 4096, 8192]

export const CPU_PRESETS = [50, 100, 200, 300, 400]

export function ramLabel(mb: number): string {
  return mb >= 1024 && mb % 1024 === 0 ? `${mb / 1024} GB` : `${mb} MB`
}

export interface SelectOption {
  value: string
  label: string
  disabled?: boolean
}

export function Select({
  value,
  onChange,
  options,
  className,
  ariaLabel,
}: {
  value: string
  onChange: (value: string) => void
  options: SelectOption[]
  className?: string
  ariaLabel?: string
}) {
  const [open, setOpen] = useState(false)
  const buttonRef = useRef<HTMLButtonElement>(null)
  const selected = options.find((option) => option.value === value)
  return (
    <>
      <button
        ref={buttonRef}
        type="button"
        aria-haspopup="listbox"
        aria-expanded={open}
        aria-label={ariaLabel}
        onClick={() => setOpen((prev) => !prev)}
        className={`${INPUT_CLASS} flex items-center justify-between gap-2 text-left ${open ? 'border-white/30 bg-white/[0.07]' : ''} ${className ?? 'mt-2'}`}
      >
        <span className="min-w-0 flex-1 truncate">{selected?.label ?? value}</span>
        <ChevronDown
          size={16}
          strokeWidth={1.75}
          className={`shrink-0 text-[#a1a1aa] transition-transform ${open ? 'rotate-180' : ''}`}
        />
      </button>
      <Menu
        open={open}
        anchor={buttonRef.current}
        onClose={() => setOpen(false)}
        width={buttonRef.current?.offsetWidth ?? 240}
      >
        <div role="listbox" aria-label={ariaLabel} className="space-y-0.5 px-1.5">
          {options.map((option) => (
            <button
              key={option.value}
              type="button"
              role="option"
              aria-selected={option.value === value}
              disabled={option.disabled}
              onClick={() => {
                onChange(option.value)
                setOpen(false)
                buttonRef.current?.focus()
              }}
              className={`flex w-full items-center justify-between gap-3 rounded-xl px-3 py-2.5 text-left text-sm leading-snug transition-colors ${
                option.disabled
                  ? 'cursor-not-allowed text-[#71717a]'
                  : option.value === value
                    ? 'bg-white/[0.16] font-medium text-white'
                    : 'text-[#e4e4e7] hover:bg-white/[0.09] active:bg-white/[0.13]'
              }`}
            >
              <span className="min-w-0 flex-1">{option.label}</span>
              {option.value === value && (
                <Check size={15} strokeWidth={2} className="shrink-0" />
              )}
            </button>
          ))}
        </div>
      </Menu>
    </>
  )
}

export function LimitSelect({
  label,
  value,
  onChange,
  presets,
  format,
  t,
  selectClassName,
}: {
  label: string
  value: string
  onChange: (value: string) => void
  presets: number[]
  format: (value: number) => string
  t: TranslateFn
  selectClassName?: string
}) {
  const current = Number(value)
  const options =
    Number.isFinite(current) && current > 0 && !presets.includes(current)
      ? [current, ...presets]
      : presets
  return (
    <div className="block min-w-0">
      <span className={LABEL_CLASS}>{label}</span>
      <Select
        value={value}
        onChange={onChange}
        ariaLabel={label}
        className={selectClassName}
        options={options.map((option) => ({
          value: String(option),
          label: `${format(option)}${option === current && !presets.includes(option) ? ` (${t('saat ini')})` : ''}`,
        }))}
      />
    </div>
  )
}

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
  if (!Number.isFinite(bytes) || bytes < 0) return '-'
  if (bytes < 1024) return `${bytes} B`
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`
  if (bytes < 1024 * 1024 * 1024) return `${(bytes / (1024 * 1024)).toFixed(1)} MB`
  return `${(bytes / (1024 * 1024 * 1024)).toFixed(2)} GB`
}

export function formatDateTime(iso: string | null | undefined, locale = 'id-ID'): string {
  if (!iso) return '-'
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return '-'
  return d.toLocaleString(locale, {
    day: 'numeric',
    month: 'short',
    year: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
  })
}

export function formatRelativeTime(
  iso: string | null | undefined,
  locale = 'id-ID',
): string {
  if (!iso) return '-'
  const then = new Date(iso).getTime()
  if (Number.isNaN(then)) return '-'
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
  const total = Math.max(0, Math.floor(seconds))
  const days = Math.floor(total / 86400)
  const hours = Math.floor((total % 86400) / 3600)
  const minutes = Math.floor((total % 3600) / 60)
  const secs = total % 60
  const pad = (value: number) => String(value).padStart(2, '0')
  const clock =
    days > 0 || hours > 0
      ? `${hours}:${pad(minutes)}:${pad(secs)}`
      : `${minutes}:${pad(secs)}`
  if (days > 0) return `${t('{hari} hari', { hari: days })} ${clock}`
  return clock
}

export function Skeleton({ className = '' }: { className?: string }) {
  return <div aria-hidden="true" className={`animate-pulse rounded-lg bg-white/[0.07] ${className}`} />
}

export function ListSkeleton({ rows = 3 }: { rows?: number }) {
  return (
    <section aria-hidden="true" className="mt-6 overflow-hidden rounded-2xl bg-white/[0.04]">
      <ul className="divide-y divide-white/[0.04]">
        {Array.from({ length: rows }).map((_, index) => (
          <li key={index} className="flex items-center gap-3 px-4 py-3.5">
            <Skeleton className="h-2 w-2 shrink-0 rounded-full" />
            <div className="min-w-0 flex-1">
              <Skeleton className="h-4 w-32 max-w-[60%]" />
              <Skeleton className="mt-2 h-3 w-44 max-w-[80%]" />
            </div>
            <Skeleton className="h-8 w-20 shrink-0 rounded-full" />
          </li>
        ))}
      </ul>
    </section>
  )
}

export function EmptyState({
  icon: Icon,
  title,
  hint,
  children,
}: {
  icon: LucideIcon
  title: string
  hint: string
  children?: ReactNode
}) {
  return (
    <section className="mt-6 flex flex-col items-center rounded-2xl bg-white/[0.03] px-4 py-10 text-center sm:px-6 sm:py-14">
      <Icon size={20} strokeWidth={1.75} className="text-[#a1a1aa]" />
      <h2 className="mt-4 text-[15px] font-medium text-[#ededed]">{title}</h2>
      <p className="mt-1.5 max-w-sm text-sm leading-relaxed text-[#a1a1aa]">{hint}</p>
      {children}
    </section>
  )
}
