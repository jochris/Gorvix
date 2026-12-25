import { Egg, LoaderCircle, LogOut, Play, Plus, Server } from 'lucide-react'
import { useEffect, useState } from 'react'
import Sidebar, { Brand } from '../components/Sidebar'
import StatCard from '../components/StatCard'
import { fetchEggCount, type User } from '../lib/api'

interface DashboardProps {
  user: User
  onLogout: () => Promise<void>
}

export default function Dashboard({ user, onLogout }: DashboardProps) {
  const [eggCount, setEggCount] = useState<number | null>(null)
  const [loggingOut, setLoggingOut] = useState(false)

  useEffect(() => {
    let cancelled = false
    fetchEggCount().then((count) => {
      if (!cancelled) setEggCount(count)
    })
    return () => {
      cancelled = true
    }
  }, [])

  async function handleLogout() {
    if (loggingOut) return
    setLoggingOut(true)
    try {
      await onLogout()
    } finally {
      setLoggingOut(false)
    }
  }

  return (
    <div className="flex min-h-screen">
      <Sidebar />

      <div className="flex min-w-0 flex-1 flex-col">
        <header className="sticky top-0 z-10 flex items-center gap-3 border-b border-white/10 bg-[#0a0a0a]/90 px-4 py-3.5 backdrop-blur sm:px-6 lg:px-8">
          <div className="lg:hidden">
            <Brand />
          </div>
          <p className="hidden text-sm text-[#a1a1aa] lg:block">Dashboard</p>

          <div className="ml-auto flex min-w-0 items-center gap-3">
            <span className="hidden truncate font-mono text-[13px] text-[#a1a1aa] sm:block">
              {user.email}
            </span>
            <span
              aria-hidden="true"
              className="flex h-7 w-7 shrink-0 items-center justify-center rounded-full border border-white/10 bg-white/[0.03] text-[12px] font-medium uppercase text-[#ededed]"
            >
              {user.email.charAt(0)}
            </span>
            <button
              type="button"
              onClick={handleLogout}
              disabled={loggingOut}
              className="flex shrink-0 items-center gap-1.5 rounded-full border border-white px-3.5 py-1.5 text-[13px] font-medium text-white transition-colors hover:bg-white hover:text-black disabled:cursor-not-allowed disabled:opacity-50 disabled:hover:bg-transparent disabled:hover:text-white"
            >
              {loggingOut ? (
                <LoaderCircle size={15} strokeWidth={1.75} className="animate-spin" />
              ) : (
                <LogOut size={15} strokeWidth={1.75} />
              )}
              Keluar
            </button>
          </div>
        </header>

        <main className="dot-grid flex-1 px-4 py-6 sm:px-6 lg:px-8 lg:py-8">
          <div className="mx-auto w-full max-w-5xl">
            <p className="text-[11px] font-medium uppercase tracking-[0.14em] text-[#71717a]">
              Ringkasan
            </p>
            <h1 className="mt-2 text-2xl font-medium tracking-tight text-[#ededed]">Dashboard</h1>
            <p className="mt-1.5 text-sm text-[#a1a1aa]">
              Semua server kamu bakal muncul di sini.
            </p>
            <p className="mt-1 truncate font-mono text-[13px] text-[#71717a] sm:hidden">
              {user.email}
            </p>

            <section
              aria-label="Ringkasan server"
              className="mt-6 grid grid-cols-1 gap-3 sm:grid-cols-3"
            >
              <StatCard label="Total server" value="0" hint="Belum ada server dibuat" icon={Server} />
              <StatCard label="Berjalan" value="0" hint="Tidak ada yang aktif" icon={Play} />
              <StatCard
                label="Egg tersedia"
                value={eggCount === null ? '—' : String(eggCount)}
                hint={eggCount === null ? 'Belum bisa dimuat' : 'Siap dipakai buat server'}
                icon={Egg}
              />
            </section>

            <section className="mt-3 flex flex-col items-center rounded-2xl border border-dashed border-white/10 bg-white/[0.02] px-6 py-16 text-center">
              <span className="flex h-11 w-11 items-center justify-center rounded-full border border-white/10 bg-white/[0.03] text-[#a1a1aa]">
                <Server size={18} strokeWidth={1.75} />
              </span>
              <h2 className="mt-4 text-[15px] font-medium text-[#ededed]">Belum ada server</h2>
              <p className="mt-1.5 max-w-sm text-sm leading-relaxed text-[#a1a1aa]">
                Server pertamamu bakal tampil di sini. Fitur buat server lagi disiapkan.
              </p>
              <button
                type="button"
                disabled
                title="Segera hadir di tahap 2"
                className="mt-5 flex cursor-not-allowed items-center gap-1.5 rounded-full border border-white/20 px-4 py-2 text-sm font-medium text-[#71717a]"
              >
                <Plus size={16} strokeWidth={1.75} />
                Buat server
              </button>
              <p className="mt-2.5 text-[12px] text-[#71717a]">Segera hadir di tahap 2</p>
            </section>
          </div>
        </main>
      </div>
    </div>
  )
}
