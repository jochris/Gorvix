import { useEffect, useRef, useState } from 'react'
import type { GorvixServer } from '../lib/api'
import { useI18n } from '../lib/i18n'
import { LABEL_CLASS, formatUptime } from './ui'

export interface UsagePoint {
  cpu: number
  memory: number
}

interface ChartProps {
  label: string
  values: number[]
  current: string
  limit: string
  maxLabel: string
  color: string
  fill: string
}

function UsageChart({ label, values, current, limit, maxLabel, color, fill }: ChartProps) {
  const peak = Math.max(...values, 0)
  const scale = Math.max(peak * 1.25, 1)
  const width = 100
  const height = 36
  const points = values.map((value, index) => {
    const x = values.length <= 1 ? width : (index / (values.length - 1)) * width
    const y = height - 2 - (Math.min(value, scale) / scale) * (height - 6)
    return `${x.toFixed(2)},${y.toFixed(2)}`
  })
  const line = points.join(' ')
  const area = points.length > 0 ? `0,${height} ${line} ${width},${height}` : ''
  const last = points[points.length - 1]?.split(',') ?? ['100', '34']

  return (
    <div className="min-w-0 rounded-2xl border border-white/10 bg-white/[0.02] p-3 sm:p-4">
      <div className="flex min-w-0 items-baseline justify-between gap-2">
        <p className={LABEL_CLASS}>{label}</p>
        <p className="min-w-0 truncate text-right font-mono text-[12px] text-[#ededed] sm:text-[13px]">
          {current} <span className="text-[#71717a]">/ {limit}</span>
        </p>
      </div>
      <div className="relative mt-2">
        <span className="pointer-events-none absolute right-0 top-0 z-10 font-mono text-[10px] text-[#52525b]">
          {maxLabel}
        </span>
        <svg
          viewBox={`0 0 ${width} ${height}`}
          preserveAspectRatio="none"
          className="h-24 w-full sm:h-28"
          role="img"
          aria-label={`${label} ${current} / ${limit}`}
        >
          {[9, 18, 27].map((y) => (
            <line
              key={y}
              x1="0"
              y1={y}
              x2={width}
              y2={y}
              stroke="rgba(255,255,255,0.06)"
              strokeWidth="0.35"
              vectorEffect="non-scaling-stroke"
            />
          ))}
          {area && <polygon points={area} fill={fill} stroke="none" />}
          {line && (
            <polyline
              points={line}
              fill="none"
              stroke={color}
              strokeWidth="1.6"
              strokeLinejoin="round"
              strokeLinecap="round"
              vectorEffect="non-scaling-stroke"
            />
          )}
          <circle cx={last[0]} cy={last[1]} r="1.4" fill={color} />
        </svg>
      </div>
    </div>
  )
}

interface ServerUsagePanelProps {
  server: GorvixServer
  history: UsagePoint[]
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

export default function ServerUsagePanel({ server, history }: ServerUsagePanelProps) {
  const { t } = useI18n()
  const running = server.status === 'running'
  const liveUptime = useLiveUptime(server)
  const cpu = running && server.usage ? server.usage.cpu_percent : 0
  const memory = running && server.usage ? server.usage.memory_mb : 0
  const cpuValues = history.length > 0 ? history.map((point) => point.cpu) : [0]
  const memoryValues = history.length > 0 ? history.map((point) => point.memory) : [0]
  const cpuPeak = Math.max(...cpuValues, 0)
  const memoryPeak = Math.max(...memoryValues, 0)

  const info: Array<[string, string]> = [
    [t('Egg'), server.egg],
    [t('Port'), `:${server.port}`],
    [t('RAM'), `${memory.toFixed(0)}/${server.memory_limit_mb} MB`],
    [t('CPU'), `${cpu.toFixed(0)}%/${server.cpu_limit_percent}%`],
    [t('Uptime'), liveUptime !== null ? formatUptime(liveUptime, t) : '-'],
    [t('Runtime'), server.runtime_mode === 'docker' ? t('Docker') : t('Proses')],
  ]

  return (
    <div className="mt-3 space-y-3">
      <section
        className="grid grid-cols-3 overflow-hidden rounded-2xl border border-white/10 bg-white/[0.02] sm:grid-cols-6"
        aria-label={t('Info server')}
      >
        {info.map(([label, value], index) => (
          <div
            key={label}
            className={`min-w-0 px-2.5 py-2.5 sm:px-4 ${
              index % 3 !== 0 ? 'border-l border-white/[0.06]' : ''
            } ${index >= 3 ? 'border-t border-white/[0.06] sm:border-t-0' : ''} ${
              index === 3 ? 'sm:border-l' : ''
            }`}
          >
            <p className={LABEL_CLASS}>{label}</p>
            <p className="mt-1 truncate font-mono text-[12px] text-[#ededed] sm:text-[13px]" title={value}>
              {value}
            </p>
          </div>
        ))}
      </section>
      <section className="grid grid-cols-1 gap-3 md:grid-cols-2" aria-label={t('Grafik pemakaian')}>
        <UsageChart
          label={t('Pemakaian CPU')}
          values={cpuValues}
          current={`${cpu.toFixed(1)}%`}
          limit={`${server.cpu_limit_percent}%`}
          maxLabel={`${Math.max(cpuPeak * 1.25, 1).toFixed(0)}%`}
          color="#0a84ff"
          fill="rgba(10,132,255,0.14)"
        />
        <UsageChart
          label={t('Pemakaian RAM')}
          values={memoryValues}
          current={`${memory.toFixed(0)} MB`}
          limit={`${server.memory_limit_mb} MB`}
          maxLabel={`${Math.max(memoryPeak * 1.25, 1).toFixed(0)} MB`}
          color="#00fa9a"
          fill="rgba(0,250,154,0.12)"
        />
      </section>
    </div>
  )
}
