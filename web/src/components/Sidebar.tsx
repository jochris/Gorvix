import { Egg, LayoutDashboard, Server, Settings, type LucideIcon } from 'lucide-react'

export type Page = 'dashboard' | 'servers'

interface SidebarProps {
  page: Page
  onNavigate: (page: Page) => void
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

const NAV: { page: Page; label: string; icon: LucideIcon }[] = [
  { page: 'dashboard', label: 'Dashboard', icon: LayoutDashboard },
  { page: 'servers', label: 'Servers', icon: Server },
]

const SOON: { label: string; icon: LucideIcon }[] = [
  { label: 'Eggs', icon: Egg },
  { label: 'Settings', icon: Settings },
]

export default function Sidebar({ page, onNavigate }: SidebarProps) {
  return (
    <aside className="sticky top-0 hidden h-screen w-60 shrink-0 flex-col border-r border-white/10 px-4 py-5 lg:flex">
      <div className="px-2">
        <Brand />
      </div>

      <p className="mt-8 px-2 text-[11px] font-medium uppercase tracking-[0.14em] text-[#71717a]">
        Menu
      </p>
      <nav className="mt-2 flex flex-col gap-0.5" aria-label="Utama">
        {NAV.map(({ page: target, label, icon: Icon }) => {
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
        {SOON.map(({ label, icon: Icon }) => (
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
        ))}
      </nav>

      <p className="mt-auto px-2 font-mono text-[11px] text-[#71717a]">gorvix · tahap 2</p>
    </aside>
  )
}
