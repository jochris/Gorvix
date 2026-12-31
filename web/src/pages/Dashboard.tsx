import { Cpu, Egg, MemoryStick, Play, Plus, Server } from 'lucide-react'
import { useEffect, useState } from 'react'
import Layout from '../components/Layout'
import type { Page } from '../components/Sidebar'
import Stat from '../components/Stat'
import { EmptyState, LABEL_CLASS, Skeleton, StatusDot, statusLabel } from '../components/ui'
import { fetchEggCount, fetchServers, type GorvixServer, type User } from '../lib/api'
import { useI18n } from '../lib/i18n'

interface DashboardProps {
  user: User
  onNavigate: (page: Page) => void
  onLogout: () => Promise<void>
  onOpenServer: (id: string) => void
}

export default function Dashboard({ user, onNavigate, onLogout, onOpenServer }: DashboardProps) {
  const { t, locale } = useI18n()
  const isAdmin = user.role === 'admin'
  const [eggCount, setEggCount] = useState<number | null>(null)
  const [servers, setServers] = useState<GorvixServer[] | null>(null)

  useEffect(() => {
    let cancelled = false
    fetchEggCount().then((count) => {
      if (!cancelled) setEggCount(count)
    })
    const loadServers = () => {
      fetchServers()
        .then((list) => {
          if (!cancelled) setServers(list)
        })
        .catch(() => {
          if (!cancelled) setServers((prev) => prev ?? [])
        })
    }
    loadServers()
    const timer = window.setInterval(loadServers, 3000)
    return () => {
      cancelled = true
      window.clearInterval(timer)
    }
  }, [])

  const total = servers?.length ?? 0
  const running = servers?.filter((s) => s.status === 'running').length ?? 0
  const ramUsed = servers?.reduce((sum, s) => sum + (s.usage?.memory_mb ?? 0), 0) ?? 0
  const ramLimit = servers?.reduce((sum, s) => sum + s.memory_limit_mb, 0) ?? 0
  const cpuUsed = servers?.reduce((sum, s) => sum + (s.usage?.cpu_percent ?? 0), 0) ?? 0
  const cpuLimit = servers?.reduce((sum, s) => sum + s.cpu_limit_percent, 0) ?? 0
  const fmt = (value: number) => new Intl.NumberFormat(locale).format(Math.round(value))

  return (
    <Layout
      user={user}
      page="dashboard"
      title={t('Dashboard')}
      onNavigate={onNavigate}
      onLogout={onLogout}
    >
      <p className={LABEL_CLASS}>{t('Ringkasan')}</p>
      <h1 className="mt-2 text-2xl font-medium tracking-tight text-[#ededed]">{t('Dashboard')}</h1>
      <p className="mt-1.5 text-sm text-[#a1a1aa]">{t('Semua server kamu, ringkas di satu tempat.')}</p>

      {servers === null ? (
        <section aria-hidden="true" className="mt-6 grid grid-cols-2 gap-3 lg:grid-cols-4">
          {Array.from({ length: 4 }).map((_, index) => (
            <div key={index} className="rounded-2xl bg-white/[0.035] p-4 sm:p-5">
              <Skeleton className="h-3 w-20" />
              <Skeleton className="mt-4 h-8 w-16" />
              <Skeleton className="mt-3 h-3 w-28 max-w-full" />
            </div>
          ))}
        </section>
      ) : (
      <section aria-label={t('Ringkasan server')} className="mt-6 grid grid-cols-2 gap-3 lg:grid-cols-4">
        <Stat
          label={t('Total server')}
          value={String(total)}
          hint={total === 0 ? t('Belum ada server dibuat') : t('{berjalan} berjalan sekarang', { berjalan: running })}
          icon={Server}
        />
        <Stat
          label={t('Berjalan')}
          value={String(running)}
          hint={running === 0 ? t('Tidak ada yang aktif') : t('Sedang aktif sekarang')}
          icon={Play}
        />
        <Stat
          label={t('RAM terpakai')}
          value={`${fmt(ramUsed)} MB`}
          hint={t('dari {limit} MB limit total', { limit: fmt(ramLimit) })}
          icon={MemoryStick}
        />
        <Stat
          label={t('CPU terpakai')}
          value={`${fmt(cpuUsed)}%`}
          hint={t('dari {limit}% limit total', { limit: fmt(cpuLimit) })}
          icon={Cpu}
        />
      </section>
      )}
      {eggCount !== null && (
        <p className="mt-3 flex items-center gap-1.5 text-[13px] text-[#71717a]">
          <Egg size={14} strokeWidth={1.75} />
          {t('{jumlah} egg tersedia buat bikin server', { jumlah: eggCount })}
        </p>
      )}

      {servers === null ? (
        <section aria-hidden="true" className="mt-3 rounded-2xl bg-white/[0.035] p-4 sm:p-6">
          <Skeleton className="h-3 w-28" />
          {Array.from({ length: 3 }).map((_, index) => (
            <div key={index} className="flex items-center gap-3 py-3">
              <Skeleton className="h-2 w-2 shrink-0 rounded-full" />
              <Skeleton className="h-4 w-36 max-w-[55%]" />
              <Skeleton className="ml-auto h-3 w-16" />
            </div>
          ))}
        </section>
      ) : servers.length === 0 ? (
        <EmptyState
          icon={Server}
          title={t('Belum ada server')}
          hint={
            isAdmin
              ? t('Bikin server pertama dari egg, bisa mode proses langsung tanpa Docker. Klik tombol di bawah, pilih egg, atur limit, selesai.')
              : t('Belum ada server buat akunmu. Minta admin buat bikinin server, nanti servernya langsung muncul di sini.')
          }
        >
          {isAdmin && (
            <button
              type="button"
              onClick={() => onNavigate('servers')}
              className="mt-5 flex items-center gap-1.5 rounded-full bg-white px-4 py-2 text-sm font-medium text-black transition-colors hover:bg-white/85"
            >
              <Plus size={16} strokeWidth={1.75} />
              {t('Buat server')}
            </button>
          )}
        </EmptyState>
      ) : (
        (
          <section className="mt-3 rounded-2xl bg-white/[0.035] p-4 sm:p-6">
            <div className="flex items-center justify-between">
              <p className={LABEL_CLASS}>{t('Server terbaru')}</p>
              <button
                type="button"
                onClick={() => onNavigate('servers')}
                className="text-[13px] text-[#a1a1aa] transition-colors hover:text-[#ededed]"
              >
                {t('Lihat semua')}
              </button>
            </div>
            <ul className="mt-4 space-y-1 p-1.5">
              {servers.slice(0, 5).map((server) => (
                <li key={server.id}>
                  <button
                    type="button"
                    onClick={() => onOpenServer(server.id)}
                    className="flex w-full min-w-0 items-center gap-3 rounded-2xl px-3 py-3 text-left transition-colors hover:bg-white/[0.03]"
                  >
                    <StatusDot status={server.status} />
                    <span className="min-w-0 flex-1 truncate text-sm font-medium text-[#ededed]">
                      {server.name}
                    </span>
                    <span className="hidden shrink-0 font-mono text-[12px] text-[#71717a] min-[420px]:block">{server.egg}</span>
                    <span className="shrink-0 text-[13px] text-[#a1a1aa]">{statusLabel(server.status, t)}</span>
                  </button>
                </li>
              ))}
            </ul>
          </section>
        )
      )}
    </Layout>
  )
}
