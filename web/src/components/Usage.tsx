import { ArrowDown, ArrowUp } from 'lucide-react'
import { useEffect, useRef, useState } from 'react'
import type { GorvixServer } from '../lib/api'
import { useI18n } from '../lib/i18n'

export interface UsagePoint {
  cpu: number
  memory: number
  rx: number
  tx: number
  at: number
}

const LABEL = 'text-[10px] font-medium uppercase tracking-[0.12em] text-[#71717a]'

function smoothPath(values: number[], scale: number, width: number, height: number): string {
  if (values.length === 0) return ''
  const pts = values.map((value, index) => {
    const x = values.length <= 1 ? width : (index / (values.length - 1)) * width
    const y = height - 2 - (Math.min(value, scale) / scale) * (height - 8)
    return [x, y] as const
  })
  if (pts.length === 1) return `M ${pts[0][0]} ${pts[0][1]}`
  let d = `M ${pts[0][0].toFixed(2)} ${pts[0][1].toFixed(2)}`
  for (let i = 0; i < pts.length - 1; i++) {
    const p0 = pts[Math.max(0, i - 1)]
    const p1 = pts[i]
    const p2 = pts[i + 1]
    const p3 = pts[Math.min(pts.length - 1, i + 2)]
    const c1x = p1[0] + (p2[0] - p0[0]) / 6
    const c1y = p1[1] + (p2[1] - p0[1]) / 6
    const c2x = p2[0] - (p3[0] - p1[0]) / 6
    const c2y = p2[1] - (p3[1] - p1[1]) / 6
    d += ` C ${c1x.toFixed(2)} ${c1y.toFixed(2)}, ${c2x.toFixed(2)} ${c2y.toFixed(2)}, ${p2[0].toFixed(2)} ${p2[1].toFixed(2)}`
  }
  return d
}

interface ChartProps {
  label: string
  values: number[]
  secondValues?: number[]
  current: React.ReactNode
  maxLabel: string
  midLabel: string
}

function UsageChart({ label, values, secondValues, current, maxLabel, midLabel }: ChartProps) {
  const peak = Math.max(...values, ...(secondValues ?? []), 0)
  const scale = Math.max(peak * 1.25, 1)
  const width = 100
  const height = 36
  const line = smoothPath(values, scale, width, height)
  const secondLine = secondValues ? smoothPath(secondValues, scale, width, height) : ''
  const area = line ? `${line} L ${width} ${height} L 0 ${height} Z` : ''
  return (
    <div className="min-w-0 rounded-lg bg-white/[0.035] p-3">
      <div className="flex min-w-0 items-baseline justify-between gap-2">
        <p className={LABEL}>{label}</p>
        <p className="min-w-0 truncate text-right font-mono text-[10.5px] text-[#a1a1aa]">{current}</p>
      </div>
      <div className="relative mt-1">
        <span className="pointer-events-none absolute left-0 top-0 z-10 font-mono text-[9px] text-[#52525b]">
          {maxLabel}
        </span>
        <span className="pointer-events-none absolute left-0 top-1/2 z-10 font-mono text-[9px] text-[#52525b]">
          {midLabel}
        </span>
        <svg
          viewBox={`0 0 ${width} ${height}`}
          preserveAspectRatio="none"
          className="h-24 w-full sm:h-[104px]"
          role="img"
          aria-label={label}
        >
          {area && <path d={area} fill="rgba(34,211,238,0.13)" stroke="none" />}
          {secondLine && (
            <path
              d={secondLine}
              fill="none"
              stroke="#eab308"
              strokeWidth="1.2"
              strokeLinejoin="round"
              strokeLinecap="round"
              vectorEffect="non-scaling-stroke"
              opacity="0.85"
            />
          )}
          {line && (
            <path
              d={line}
              fill="none"
              stroke="#22d3ee"
              strokeWidth="1.6"
              strokeLinejoin="round"
              strokeLinecap="round"
              vectorEffect="non-scaling-stroke"
            />
          )}
        </svg>
      </div>
    </div>
  )
}

function useLiveUptime(server: GorvixServer): number | null {
  const running = server.status === 'running'
  const base = running && server.usage ? server.usage.uptime_seconds : null
  const anchor = useRef<{ value: number; at: number } | null>(null)
  const [now, setNow] = useState(() => Date.now())

  useEffect(() => {
    if (base === null) {
      anchor.current = null
      return
    }
    const at = Date.now()
    const current = anchor.current
    const projected = current ? current.value + (at - current.at) / 1000 : null
    if (projected === null || Math.abs(projected - base) >= 1) {
      anchor.current = { value: base, at }
    }
    setNow(at)
  }, [base, server.pid])

  useEffect(() => {
    if (base === null) return
    const timer = setInterval(() => setNow(Date.now()), 250)
    return () => clearInterval(timer)
  }, [base === null])

  if (base === null || !anchor.current) return base
  return Math.floor(anchor.current.value + (now - anchor.current.at) / 1000)
}

function formatUptimeRef(seconds: number): string {
  const total = Math.max(0, Math.floor(seconds))
  const days = Math.floor(total / 86400)
  const hours = Math.floor((total % 86400) / 3600)
  const minutes = Math.floor((total % 3600) / 60)
  const secs = total % 60
  if (days > 0) return `${days}d ${hours}h ${minutes}m`
  return `${hours}h ${minutes}m ${secs}s`
}

function formatRate(bytesPerSecond: number): string {
  if (bytesPerSecond >= 1024 * 1024) return `${(bytesPerSecond / 1024 / 1024).toFixed(1)} MB/s`
  if (bytesPerSecond >= 1024) return `${(bytesPerSecond / 1024).toFixed(1)} KB/s`
  return `${Math.round(bytesPerSecond)} B/s`
}

function rates(history: UsagePoint[], key: 'rx' | 'tx'): number[] {
  return history.map((point, index) => {
    if (index === 0) return 0
    const prev = history[index - 1]
    const elapsed = (point.at - prev.at) / 1000
    const delta = point[key] - prev[key]
    if (elapsed <= 0 || delta < 0 || prev[key] === 0) return 0
    return delta / elapsed
  })
}

interface UsageProps {
  server: GorvixServer
  history: UsagePoint[]
}

export default function Usage({ server, history }: UsageProps) {
  const { t } = useI18n()
  const running = server.status === 'running'
  const liveUptime = useLiveUptime(server)
  const cpu = running && server.usage ? server.usage.cpu_percent : 0
  const memory = running && server.usage ? server.usage.memory_mb : 0
  const cpuValues = history.length > 0 ? history.map((point) => point.cpu) : [0]
  const memoryValues = history.length > 0 ? history.map((point) => point.memory) : [0]
  const rxRates = history.length > 0 ? rates(history, 'rx') : [0]
  const txRates = history.length > 0 ? rates(history, 'tx') : [0]
  const rxNow = rxRates[rxRates.length - 1] ?? 0
  const txNow = txRates[txRates.length - 1] ?? 0
  const netPeak = Math.max(...rxRates, ...txRates, 0)
  const cpuScale = Math.max(Math.max(...cpuValues, 0) * 1.25, 1)
  const memoryScale = Math.max(Math.max(...memoryValues, 0) * 1.25, 1)

  const stats: Array<[string, string]> = [
    [t('Alamat'), `:${server.port}`],
    ['Uptime', liveUptime !== null ? formatUptimeRef(liveUptime) : '-'],
    [t('Beban CPU'), `${cpu.toFixed(2)}% / ${server.cpu_limit_percent}%`],
    [t('Memori'), `${memory.toFixed(1)} MiB / ${server.memory_limit_mb} MiB`],
  ]

  return (
    <div className="mt-2 space-y-2">
      <section className="grid grid-cols-2 gap-2 lg:grid-cols-4" aria-label={t('Info server')}>
        {stats.map(([label, value]) => (
          <div key={label} className="min-w-0 rounded-lg bg-white/[0.035] px-3 py-2.5">
            <p className={LABEL}>{label}</p>
            <p className="mt-0.5 truncate font-mono text-[12.5px] text-[#ededed]" title={value}>
              {value}
            </p>
          </div>
        ))}
      </section>
      <section className="grid grid-cols-1 gap-2 lg:grid-cols-3" aria-label={t('Grafik pemakaian')}>
        <UsageChart
          label={t('Beban CPU')}
          values={cpuValues}
          current={`${cpu.toFixed(2)}%`}
          maxLabel={`${cpuScale.toFixed(cpuScale < 10 ? 1 : 0)}%`}
          midLabel={`${(cpuScale / 2).toFixed(cpuScale < 10 ? 1 : 0)}%`}
        />
        <UsageChart
          label={t('Memori')}
          values={memoryValues}
          current={`${memory.toFixed(0)} MiB`}
          maxLabel={`${memoryScale.toFixed(0)} MiB`}
          midLabel={`${(memoryScale / 2).toFixed(0)} MiB`}
        />
        <UsageChart
          label={t('Jaringan')}
          values={rxRates}
          secondValues={txRates}
          current={
            <span className="inline-flex items-center gap-2">
              <span className="inline-flex items-center gap-0.5 text-cyan-300">
                <ArrowDown size={10} strokeWidth={2} />
                {formatRate(rxNow)}
              </span>
              <span className="inline-flex items-center gap-0.5 text-yellow-400">
                <ArrowUp size={10} strokeWidth={2} />
                {formatRate(txNow)}
              </span>
            </span>
          }
          maxLabel={formatRate(Math.max(netPeak * 1.25, 1))}
          midLabel={formatRate(Math.max(netPeak * 1.25, 1) / 2)}
        />
      </section>
    </div>
  )
}
