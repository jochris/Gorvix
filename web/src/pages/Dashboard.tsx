import { Egg, Play, Plus, Server } from 'lucide-react'
import { useEffect, useState } from 'react'
import Layout from '../components/Layout'
import type { Page } from '../components/Sidebar'
import StatCard from '../components/StatCard'
import { LABEL_CLASS, StatusDot, statusLabel } from '../components/ui'
import { fetchEggCount, fetchServers, type GorvixServer, type User } from '../lib/api'
import { useI18n } from '../lib/i18n'

interface DashboardProps {
  user: User
  onNavigate: (page: Page) => void
  onLogout: () => Promise<void>
  onOpenServer: (id: string) => void
}

export default function Dashboard({ user, onNavigate, onLogout, onOpenServer }: DashboardProps) {
  const { t } = useI18n()
  const isAdmin = user.role === 'admin'
  const [eggCount, setEggCount] = useState<number | null>(null)
  const [servers, setServers] = useState<GorvixServer[] | null>(null)

  useEffect(() => {
    let cancelled = false
    fetchEggCount().then((count) => {
      if (!cancelled) setEggCount(count)
    })
    fetchServers()
      .then((list) => {
        if (!cancelled) setServers(list)
      })
      .catch(() => {
        if (!cancelled) setServers([])
      })
    return () => {
      cancelled = true
    }
  }, [])

  const total = servers?.length ?? 0
  const running = servers?.filter((s) => s.status === 'running').length ?? 0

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

      <section aria-label={t('Ringkasan server')} className="mt-6 grid grid-cols-1 gap-3 sm:grid-cols-3">
        <StatCard
          label={t('Total server')}
          value={servers === null ? '-' : String(total)}
          hint={total === 0 ? t('Belum ada server dibuat') : t('Server terdaftar')}
          icon={Server}
        />
        <StatCard
          label={t('Berjalan')}
          value={servers === null ? '-' : String(running)}
          hint={running === 0 ? t('Tidak ada yang aktif') : t('Sedang aktif sekarang')}
          icon={Play}
        />
        <StatCard
          label={t('Egg tersedia')}
          value={eggCount === null ? '-' : String(eggCount)}
          hint={eggCount === null ? t('Belum bisa dimuat') : t('Siap dipakai buat server')}
          icon={Egg}
        />
      </section>

      {servers !== null && servers.length === 0 ? (
        <section className="mt-3 flex flex-col items-center rounded-2xl border border-dashed border-white/10 bg-white/[0.02] px-4 py-10 sm:px-6 sm:py-16 text-center">
          <span className="flex h-11 w-11 items-center justify-center rounded-full border border-white/10 bg-white/[0.03] text-[#a1a1aa]">
            <Server size={18} strokeWidth={1.75} />
          </span>
          <h2 className="mt-4 text-[15px] font-medium text-[#ededed]">{t('Belum ada server')}</h2>
          <p className="mt-1.5 max-w-sm text-sm leading-relaxed text-[#a1a1aa]">
            {isAdmin
              ? t('Bikin server pertama dari egg, bisa mode proses langsung tanpa Docker.')
              : t('Belum ada server buat akunmu. Minta admin buat bikinin server.')}
          </p>
          {isAdmin && (
          <button
            type="button"
            onClick={() => onNavigate('servers')}
            className="mt-5 flex items-center gap-1.5 rounded-full border border-white px-4 py-2 text-sm font-medium text-white transition-colors hover:bg-white hover:text-black"
          >
            <Plus size={16} strokeWidth={1.75} />
            {t('Buat server')}
          </button>
          )}
        </section>
      ) : (
        servers !== null && (
          <section className="mt-3 rounded-2xl border border-white/10 bg-white/[0.02] p-4 sm:p-6">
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
            <ul className="mt-4 divide-y divide-white/5">
              {servers.slice(0, 5).map((server) => (
                <li key={server.id}>
                  <button
                    type="button"
                    onClick={() => onOpenServer(server.id)}
                    className="flex w-full min-w-0 items-center gap-3 py-3 text-left"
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
