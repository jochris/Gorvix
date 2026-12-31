import {
  Archive,
  CalendarClock,
  Database,
  Egg,
  FolderOpen,
  History,
  KeyRound,
  LayoutDashboard,
  LoaderCircle,
  LogOut,
  Server,
  Settings,
  SquareTerminal,
  UserPlus,
  Users,
  type LucideIcon,
} from 'lucide-react'
import type { User } from '../lib/api'
import { useI18n } from '../lib/i18n'

export type Page = 'dashboard' | 'servers' | 'users' | 'eggs' | 'settings'

export type ServerMenuTab = 'console' | 'files' | 'backup' | 'schedule' | 'database' | 'subuser' | 'settings'
export type SettingsSection = 'api-key' | 'activity'

interface SidebarProps {
  user: User
  page: Page
  onNavigate: (page: Page) => void
  onLogout: () => Promise<void>
  loggingOut: boolean
  filesActive?: boolean
  activeServerTab?: ServerMenuTab
  onOpenServerTab?: (tab: ServerMenuTab) => void
  onOpenSettingsSection?: (section: SettingsSection) => void
}

export function Brand() {
  return (
    <div className="flex items-center gap-2.5">
      <img src="/logo-g.svg" alt="" className="h-7 w-7 shrink-0" />
      <span className="text-[15px] font-medium tracking-tight text-[#ededed]">Gorvix</span>
    </div>
  )
}

interface NavItem {
  label: string
  icon: LucideIcon
  active: boolean
  action: () => void
}

export default function Sidebar({ user, page, onNavigate, onLogout, loggingOut, filesActive = false, activeServerTab, onOpenServerTab, onOpenSettingsSection }: SidebarProps) {
  const { t } = useI18n()
  const isAdmin = user.role === 'admin'
  const groups: Array<{ label: string; hint?: string; items: NavItem[] }> = [
    {
      label: t('Utama'),
      items: [
        { label: t('Dashboard'), icon: LayoutDashboard, active: page === 'dashboard', action: () => onNavigate('dashboard') },
        { label: t('Servers'), icon: Server, active: page === 'servers' && !activeServerTab, action: () => onNavigate('servers') },
        { label: t('File'), icon: FolderOpen, active: filesActive, action: () => onOpenServerTab?.('files') },
      ],
    },
    {
      label: t('Server'),
      hint: activeServerTab ? undefined : t('Pilih server dulu'),
      items: [
        { label: t('Console'), icon: SquareTerminal, active: activeServerTab === 'console', action: () => onOpenServerTab?.('console') },
        { label: t('Backup'), icon: Archive, active: activeServerTab === 'backup', action: () => onOpenServerTab?.('backup') },
        { label: t('Schedule'), icon: CalendarClock, active: activeServerTab === 'schedule', action: () => onOpenServerTab?.('schedule') },
        { label: t('Database'), icon: Database, active: activeServerTab === 'database', action: () => onOpenServerTab?.('database') },
        { label: t('Subuser'), icon: UserPlus, active: activeServerTab === 'subuser', action: () => onOpenServerTab?.('subuser') },
        { label: t('Settings'), icon: Settings, active: activeServerTab === 'settings', action: () => onOpenServerTab?.('settings') },
      ],
    },
    {
      label: t('Panel'),
      items: [
        ...(isAdmin ? [{ label: t('Users'), icon: Users, active: page === 'users', action: () => onNavigate('users') }] : []),
        { label: t('Eggs'), icon: Egg, active: page === 'eggs', action: () => onNavigate('eggs') },
      ],
    },
    {
      label: t('Akun'),
      items: [
        { label: t('API Key'), icon: KeyRound, active: false, action: () => onOpenSettingsSection?.('api-key') },
        { label: t('Activity'), icon: History, active: false, action: () => onOpenSettingsSection?.('activity') },
        { label: t('Settings'), icon: Settings, active: page === 'settings', action: () => onNavigate('settings') },
      ],
    },
  ]
  return (
    <aside className="sticky top-3 m-3 mr-0 hidden h-[calc(100dvh-1.5rem)] w-60 shrink-0 flex-col overflow-y-auto rounded-3xl bg-white/[0.03] px-3.5 py-5 lg:flex">
      <div className="px-2">
        <Brand />
      </div>

      <nav className="mt-4 flex flex-col" aria-label={t('Utama')}>
        {groups.map((group) => (
          <div key={group.label} className="mt-5 first:mt-2">
            <p className="px-2.5 text-[11px] font-medium uppercase tracking-[0.14em] text-[#71717a]">
              {group.label}
              {group.hint && <span className="ml-2 normal-case tracking-normal text-[#52525b]">{group.hint}</span>}
            </p>
            <div className="mt-1.5 flex flex-col gap-0.5">
              {group.items.map(({ label, icon: Icon, active, action }) => (
                <button
                  key={label}
                  type="button"
                  aria-current={active ? 'page' : undefined}
                  onClick={action}
                  className={`flex items-center gap-2.5 rounded-full px-3.5 py-2 text-left text-sm transition-colors ${
                    active
                      ? 'bg-white/[0.09] text-[#ededed]'
                      : 'text-[#a1a1aa] hover:bg-white/5 hover:text-[#ededed]'
                  }`}
                >
                  <Icon size={17} strokeWidth={1.75} className="shrink-0" />
                  <span className="min-w-0 truncate">{label}</span>
                </button>
              ))}
            </div>
          </div>
        ))}
      </nav>

      <div className="mt-auto pt-3">
        <button
          type="button"
          onClick={onLogout}
          disabled={loggingOut}
          className="flex w-full items-center gap-2.5 rounded-full px-3.5 py-2 text-left text-sm text-[#a1a1aa] transition-colors hover:bg-white/5 hover:text-[#ededed] disabled:cursor-not-allowed disabled:opacity-50"
        >
          {loggingOut ? (
            <LoaderCircle size={17} strokeWidth={1.75} className="animate-spin" />
          ) : (
            <LogOut size={17} strokeWidth={1.75} />
          )}
          {t('Keluar')}
        </button>
        <p className="mt-2 px-2 font-mono text-[11px] text-[#71717a]">{t('gorvix · tahap 8')}</p>
      </div>
    </aside>
  )
}
