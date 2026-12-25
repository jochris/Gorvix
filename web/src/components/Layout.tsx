import { LoaderCircle, LogOut } from 'lucide-react'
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

  return (
    <div className="flex min-h-screen">
      <Sidebar page={page} onNavigate={onNavigate} />

      <div className="flex min-w-0 flex-1 flex-col">
        <header className="sticky top-0 z-10 flex items-center gap-3 border-b border-white/10 bg-[#0a0a0a]/90 px-4 py-3.5 backdrop-blur sm:px-6 lg:px-8">
          <div className="lg:hidden">
            <Brand />
          </div>
          <nav className="flex items-center gap-1 lg:hidden" aria-label="Utama">
            {(
              [
                ['dashboard', 'Dashboard'],
                ['servers', 'Servers'],
              ] as [Page, string][]
            ).map(([target, label]) => (
              <button
                key={target}
                type="button"
                onClick={() => onNavigate(target)}
                className={`rounded-full px-3 py-1.5 text-[13px] transition-colors ${
                  page === target
                    ? 'bg-white/10 text-[#ededed]'
                    : 'text-[#a1a1aa] hover:text-[#ededed]'
                }`}
              >
                {label}
              </button>
            ))}
          </nav>
          <p className="hidden text-sm text-[#a1a1aa] lg:block">{title}</p>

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
          <div className="mx-auto w-full max-w-5xl">{children}</div>
        </main>
      </div>
    </div>
  )
}
