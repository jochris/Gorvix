import {
  Egg,
  LayoutDashboard,
  LoaderCircle,
  LogOut,
  Server,
  Settings,
  Users,
  type LucideIcon,
} from 'lucide-react'
import type { User } from '../lib/api'

export type Page = 'dashboard' | 'servers' | 'users' | 'settings'

interface SidebarProps {
  user: User
  page: Page
  onNavigate: (page: Page) => void
  onLogout: () => Promise<void>
  loggingOut: boolean
}

export function Brand() {
  return (
    <div className="flex items-center gap-2.5">
      <span className="flex h-7 w-7 items-center justify-center rounded-lg border border-white/15 bg-white/[0.03] font-mono text-[13px] font-medium text-[#ededed]">
        G
      </span>
      <span className="text-[15px] font-medium tracking-tight text-[#ededed]">Gorvix</span>
    </div>
  )
}

interface NavItem {
  page: Page | null
  label: string
  icon: LucideIcon
  adminOnly?: boolean
}

const NAV: NavItem[] = [
  { page: 'dashboard', label: 'Dashboard', icon: LayoutDashboard },
  { page: 'servers', label: 'Servers', icon: Server },
  { page: 'users', label: 'Users', icon: Users, adminOnly: true },
  { page: null, label: 'Eggs', icon: Egg },
  { page: 'settings', label: 'Settings', icon: Settings },
]

export default function Sidebar({ user, page, onNavigate, onLogout, loggingOut }: SidebarProps) {
  const items = NAV.filter((item) => !item.adminOnly || user.role === 'admin')
  return (
    <aside className="sticky top-0 hidden h-screen w-60 shrink-0 flex-col border-r border-white/10 px-4 py-5 lg:flex">
      <div className="px-2">
        <Brand />
      </div>

      <p className="mt-8 px-2 text-[11px] font-medium uppercase tracking-[0.14em] text-[#71717a]">
        Menu
      </p>
      <nav className="mt-2 flex flex-col gap-0.5" aria-label="Utama">
        {items.map(({ page: target, label, icon: Icon }) => {
          if (target === null) {
            return (
              <button
                key={label}
                type="button"
                disabled
                title="Segera hadir"
                className="flex cursor-not-allowed items-center gap-2.5 rounded-lg px-2.5 py-2 text-left text-sm text-[#71717a]"
              >
                <Icon size={17} strokeWidth={1.75} />
                <span className="flex-1">{label}</span>
                <span className="rounded-full border border-white/10 px-1.5 py-px text-[10px] leading-4 text-[#71717a]">
                  Segera hadir
                </span>
              </button>
            )
          }
          const active = page === target
          return (
            <button
              key={target}
              type="button"
              aria-current={active ? 'page' : undefined}
              onClick={() => onNavigate(target)}
              className={`flex items-center gap-2.5 rounded-lg px-2.5 py-2 text-left text-sm transition-colors ${
                active
                  ? 'bg-white/5 text-[#ededed]'
                  : 'text-[#a1a1aa] hover:bg-white/5 hover:text-[#ededed]'
              }`}
            >
              <Icon size={17} strokeWidth={1.75} />
              {label}
            </button>
          )
        })}
      </nav>

      <div className="mt-auto border-t border-white/10 pt-3">
        <button
          type="button"
          onClick={onLogout}
          disabled={loggingOut}
          className="flex w-full items-center gap-2.5 rounded-lg px-2.5 py-2 text-left text-sm text-[#a1a1aa] transition-colors hover:bg-white/5 hover:text-[#ededed] disabled:cursor-not-allowed disabled:opacity-50"
        >
          {loggingOut ? (
            <LoaderCircle size={17} strokeWidth={1.75} className="animate-spin" />
          ) : (
            <LogOut size={17} strokeWidth={1.75} />
          )}
          Keluar
        </button>
        <p className="mt-2 px-2 font-mono text-[11px] text-[#71717a]">gorvix · tahap 5</p>
      </div>
    </aside>
  )
}
