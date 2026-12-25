import {
  Egg,
  LayoutDashboard,
  LoaderCircle,
  LogOut,
  Server,
  Settings,
  Users,
} from 'lucide-react'
import { useState, type ReactNode } from 'react'
import type { User } from '../lib/api'
import Sidebar, { Brand, type Page } from './Sidebar'

interface LayoutProps {
  user: User
  page: Page
  title: string
  onNavigate: (page: Page) => void
  onLogout: () => Promise<void>
  children: ReactNode
}

export default function Layout({ user, page, title, onNavigate, onLogout, children }: LayoutProps) {
  const [loggingOut, setLoggingOut] = useState(false)

  async function handleLogout() {
    if (loggingOut) return
    setLoggingOut(true)
    try {
      await onLogout()
    } finally {
      setLoggingOut(false)
    }
  }

  const isAdmin = user.role === 'admin'
  const dock = [
    { target: 'dashboard' as Page, label: 'Dashboard', icon: LayoutDashboard, disabled: false },
    { target: 'servers' as Page, label: 'Servers', icon: Server, disabled: false },
    ...(isAdmin
      ? [{ target: 'users' as Page, label: 'Users', icon: Users, disabled: false }]
      : []),
    { target: null, label: 'Eggs', icon: Egg, disabled: true },
    { target: 'settings' as Page, label: 'Settings', icon: Settings, disabled: false },
  ]

  return (
    <div className="flex min-h-dvh w-full max-w-full overflow-x-clip">
      <Sidebar user={user} page={page} onNavigate={onNavigate} />

      <div className="flex min-w-0 flex-1 flex-col">
        <header className="sticky top-0 z-20 flex min-w-0 items-center gap-3 border-b border-white/10 bg-[#0a0a0a]/90 px-4 py-3 backdrop-blur sm:px-6 sm:py-3.5 lg:px-8">
          <div className="min-w-0 shrink lg:hidden">
            <Brand />
          </div>
          <p className="hidden text-sm text-[#a1a1aa] lg:block">{title}</p>

          <div className="ml-auto flex min-w-0 items-center gap-2 sm:gap-3">
            <span className="hidden max-w-56 truncate font-mono text-[13px] text-[#a1a1aa] md:block">
              {user.email}
            </span>
            <span
              aria-hidden="true"
              className="hidden h-7 w-7 shrink-0 items-center justify-center rounded-full border border-white/10 bg-white/[0.03] text-[12px] font-medium uppercase text-[#ededed] min-[420px]:flex"
            >
              {user.email.charAt(0)}
            </span>
            <button
              type="button"
              onClick={handleLogout}
              disabled={loggingOut}
              aria-label="Keluar"
              className="flex shrink-0 items-center gap-1.5 rounded-full border border-white px-3 py-1.5 text-[13px] font-medium text-white transition-colors hover:bg-white hover:text-black disabled:cursor-not-allowed disabled:opacity-50 disabled:hover:bg-transparent disabled:hover:text-white sm:px-3.5"
            >
              {loggingOut ? (
                <LoaderCircle size={15} strokeWidth={1.75} className="animate-spin" />
              ) : (
                <LogOut size={15} strokeWidth={1.75} />
              )}
              <span className="hidden min-[360px]:inline">Keluar</span>
            </button>
          </div>
        </header>

        <main className="dot-grid min-w-0 flex-1 px-3.5 pb-28 pt-5 sm:px-6 sm:py-6 lg:px-8 lg:pb-8 lg:pt-8">
          <div className="mx-auto w-full min-w-0 max-w-5xl">{children}</div>
        </main>
      </div>

      <nav
        aria-label="Utama"
        className="fixed inset-x-3 bottom-[max(0.75rem,env(safe-area-inset-bottom))] z-30 mx-auto flex max-w-md items-stretch gap-1 rounded-full border border-white/10 bg-[#0a0a0a]/90 p-1.5 shadow-[0_14px_36px_rgba(0,0,0,0.45)] backdrop-blur-xl lg:hidden"
      >
        {dock.map(({ target, label, icon: Icon, disabled }) => {
          const active = target !== null && page === target
          return (
            <button
              key={label}
              type="button"
              disabled={disabled}
              title={disabled ? 'Segera hadir' : undefined}
              aria-current={active ? 'page' : undefined}
              onClick={() => target && onNavigate(target)}
              className={`flex min-w-0 flex-1 flex-col items-center gap-0.5 rounded-full px-0.5 py-1.5 text-[11px] font-medium leading-tight tracking-tight transition-colors ${
                active
                  ? 'bg-white/10 text-[#ededed]'
                  : disabled
                    ? 'cursor-not-allowed text-[#52525b]'
                    : 'text-[#a1a1aa] hover:text-[#ededed]'
              }`}
            >
              <Icon size={19} strokeWidth={1.75} />
              <span className="max-w-full truncate">{label}</span>
            </button>
          )
        })}
      </nav>
    </div>
  )
}
