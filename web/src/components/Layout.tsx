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
  Menu,
  Server,
  Settings,
  SquareTerminal,
  UserPlus,
  Users,
  X,
  type LucideIcon,
} from 'lucide-react'
import { useEffect, useState, type ReactNode } from 'react'
import type { User } from '../lib/api'
import { useI18n } from '../lib/i18n'
import LanguageSwitcher from './LanguageSwitcher'
import Sidebar, { Brand, type Page } from './Sidebar'

export type ServerMenuTab = 'console' | 'files' | 'backup' | 'schedule' | 'database' | 'subuser' | 'settings'
export type SettingsSection = 'api-key' | 'activity'

interface LayoutProps {
  user: User
  page: Page
  title: string
  onNavigate: (page: Page) => void
  onLogout: () => Promise<void>
  filesActive?: boolean
  onOpenFiles?: () => void
  activeServerTab?: ServerMenuTab
  onOpenServerTab?: (tab: ServerMenuTab) => void
  onOpenSettingsSection?: (section: SettingsSection) => void
  children: ReactNode
}

export default function Layout({ user, page, title, onNavigate, onLogout, filesActive = false, onOpenFiles, activeServerTab, onOpenServerTab, onOpenSettingsSection, children }: LayoutProps) {
  const { t } = useI18n()
  const [loggingOut, setLoggingOut] = useState(false)
  const [menuOpen, setMenuOpen] = useState(false)

  async function handleLogout() {
    if (loggingOut) return
    setLoggingOut(true)
    try {
      await onLogout()
    } finally {
      setLoggingOut(false)
      setMenuOpen(false)
    }
  }

  useEffect(() => {
    if (!menuOpen) return
    function onKey(event: KeyboardEvent) {
      if (event.key === 'Escape') setMenuOpen(false)
    }
    document.addEventListener('keydown', onKey)
    const previousOverflow = document.body.style.overflow
    document.body.style.overflow = 'hidden'
    return () => {
      document.removeEventListener('keydown', onKey)
      document.body.style.overflow = previousOverflow
    }
  }, [menuOpen])

  const isAdmin = user.role === 'admin'

  function openServerTab(tab: ServerMenuTab) {
    setMenuOpen(false)
    if (tab === 'files' && onOpenFiles) {
      onOpenFiles()
      return
    }
    if (onOpenServerTab) {
      onOpenServerTab(tab)
      return
    }
    window.sessionStorage.setItem('gorvix:pendingServerTab', tab)
    window.dispatchEvent(new CustomEvent('gorvix:pick-server', { detail: tab }))
    onNavigate('servers')
  }

  function openFiles() {
    openServerTab('files')
  }

  function openSettingsSection(section: SettingsSection) {
    setMenuOpen(false)
    if (onOpenSettingsSection) {
      onOpenSettingsSection(section)
      return
    }
    window.dispatchEvent(new CustomEvent('gorvix:open-settings-section', { detail: section }))
  }

  const dock = [
    { label: t('Dashboard'), icon: LayoutDashboard, active: page === 'dashboard', action: () => navigate('dashboard') },
    { label: t('Server'), icon: Server, active: page === 'servers' && !filesActive, action: () => navigate('servers') },
    { label: t('File'), icon: FolderOpen, active: filesActive, action: openFiles },
    { label: t('Settings'), icon: Settings, active: page === 'settings', action: () => navigate('settings') },
  ]

  interface DrawerGroup { label: string; hint?: string; items: DrawerItem[] }
  interface DrawerItem {
    label: string
    icon: LucideIcon
    active: boolean
    action: () => void
  }
  const drawerGroups: DrawerGroup[] = [
    {
      label: t('Utama'),
      items: [
        { label: t('Dashboard'), icon: LayoutDashboard, active: page === 'dashboard', action: () => navigate('dashboard') },
        { label: t('Server'), icon: Server, active: page === 'servers' && !activeServerTab, action: () => navigate('servers') },
        { label: t('File'), icon: FolderOpen, active: filesActive, action: openFiles },
      ],
    },
    {
      label: t('Server'),
      hint: activeServerTab ? undefined : t('Pilih server dulu'),
      items: [
        { label: t('Console'), icon: SquareTerminal, active: activeServerTab === 'console', action: () => openServerTab('console') },
        { label: t('Backup'), icon: Archive, active: activeServerTab === 'backup', action: () => openServerTab('backup') },
        { label: t('Schedule'), icon: CalendarClock, active: activeServerTab === 'schedule', action: () => openServerTab('schedule') },
        { label: t('Database'), icon: Database, active: activeServerTab === 'database', action: () => openServerTab('database') },
        { label: t('Subuser'), icon: UserPlus, active: activeServerTab === 'subuser', action: () => openServerTab('subuser') },
        { label: t('Settings'), icon: Settings, active: activeServerTab === 'settings', action: () => openServerTab('settings') },
      ],
    },
    {
      label: t('Panel'),
      items: [
        ...(isAdmin
          ? [{ label: t('Users'), icon: Users, active: page === 'users', action: () => navigate('users') }]
          : []),
        { label: t('Eggs'), icon: Egg, active: page === 'eggs', action: () => navigate('eggs') },
      ],
    },
    {
      label: t('Akun'),
      items: [
        { label: t('API Key'), icon: KeyRound, active: false, action: () => openSettingsSection('api-key') },
        { label: t('Activity'), icon: History, active: false, action: () => openSettingsSection('activity') },
        { label: t('Settings'), icon: Settings, active: page === 'settings', action: () => navigate('settings') },
      ],
    },
  ]

  function navigate(target: Page) {
    setMenuOpen(false)
    onNavigate(target)
  }

  return (
    <div className="flex min-h-dvh w-full max-w-full overflow-x-clip">
      <Sidebar
        user={user}
        page={page}
        onNavigate={onNavigate}
        onLogout={handleLogout}
        loggingOut={loggingOut}
        filesActive={filesActive}
        activeServerTab={activeServerTab}
        onOpenServerTab={openServerTab}
        onOpenSettingsSection={openSettingsSection}
      />

      <div className="flex min-w-0 flex-1 flex-col">
        <header className="sticky top-0 z-20 flex min-w-0 items-center gap-2 border-b border-white/10 bg-[#0a0a0a]/90 px-3.5 py-2 backdrop-blur sm:gap-3 sm:px-6 sm:py-3.5 lg:px-8">
          <button
            type="button"
            aria-label={t('Menu')}
            aria-haspopup="dialog"
            aria-expanded={menuOpen}
            onClick={() => setMenuOpen(true)}
            className="-ml-1.5 flex h-10 w-10 shrink-0 items-center justify-center rounded-xl text-[#ededed] transition-colors hover:bg-white/5 active:bg-white/10 lg:hidden"
          >
            <Menu size={22} strokeWidth={1.75} />
          </button>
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
            <LanguageSwitcher />
          </div>
        </header>

        <main className="dot-grid min-w-0 flex-1 px-3 pb-28 pt-3.5 sm:px-6 sm:py-6 lg:px-8 lg:pb-8 lg:pt-8">
          <div className="mx-auto w-full min-w-0 max-w-5xl">{children}</div>
        </main>
      </div>

      <nav
        aria-label={t('Utama')}
        className="fixed inset-x-3 bottom-[max(0.75rem,env(safe-area-inset-bottom))] z-30 mx-auto flex max-w-md items-stretch gap-1 rounded-full border border-white/10 bg-[#0a0a0a]/90 p-1.5 shadow-[0_14px_36px_rgba(0,0,0,0.45)] backdrop-blur-xl lg:hidden"
      >
        {dock.map(({ label, icon: Icon, active, action }) => (
          <button
            key={label}
            type="button"
            aria-current={active ? 'page' : undefined}
            onClick={action}
            className={`flex min-w-0 flex-1 flex-col items-center gap-0.5 rounded-full px-0.5 py-1.5 text-[11px] font-medium leading-tight tracking-tight transition-colors ${
              active ? 'bg-white/10 text-[#ededed]' : 'text-[#a1a1aa] hover:text-[#ededed]'
            }`}
          >
            <Icon size={19} strokeWidth={1.75} />
            <span className="max-w-full truncate">{label}</span>
          </button>
        ))}
      </nav>

      {menuOpen && (
        <div className="fixed inset-0 z-40 lg:hidden" role="dialog" aria-modal="true" aria-label={t('Menu')}>
          <button
            type="button"
            aria-label={t('Tutup menu')}
            onClick={() => setMenuOpen(false)}
            className="sheet-backdrop absolute inset-0 h-full w-full cursor-default bg-black/60 backdrop-blur-[2px]"
          />
          <div className="drawer-panel absolute inset-y-0 left-0 flex h-full w-[min(85vw,320px)] flex-col overflow-y-auto border-r border-white/10 bg-[#0a0a0a] px-4 pb-[max(1.25rem,env(safe-area-inset-bottom))] pt-[max(1rem,env(safe-area-inset-top))] shadow-[14px_0_36px_rgba(0,0,0,0.45)]">
            <Brand />
            <div className="mt-4 flex min-w-0 items-center gap-3">
              <span
                aria-hidden="true"
                className="flex h-9 w-9 shrink-0 items-center justify-center rounded-full border border-white/10 bg-white/[0.03] text-[13px] font-medium uppercase text-[#ededed]"
              >
                {user.email.charAt(0)}
              </span>
              <div className="min-w-0 flex-1">
                <p className="truncate font-mono text-[13px] text-[#ededed]">{user.email}</p>
                <span className="mt-1 inline-block rounded-full border border-white/10 px-1.5 py-px text-[10px] font-medium uppercase tracking-[0.14em] text-[#a1a1aa]">
                  {isAdmin ? t('Admin') : t('User')}
                </span>
              </div>
              <button
                type="button"
                aria-label={t('Tutup menu')}
                onClick={() => setMenuOpen(false)}
                className="flex h-9 w-9 shrink-0 items-center justify-center rounded-full border border-white/10 text-[#a1a1aa] transition-colors hover:bg-white/5 hover:text-[#ededed]"
              >
                <X size={17} strokeWidth={1.75} />
              </button>
            </div>

            <nav aria-label={t('Semua halaman')} className="mt-1 flex flex-col">
              {drawerGroups.map((group) => (
                <div key={group.label} className="mt-4 first:mt-3">
                  <p className="px-3.5 text-[11px] font-medium uppercase tracking-[0.14em] text-[#71717a]">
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
                        className={`flex min-w-0 items-center gap-3 rounded-full px-3.5 py-2.5 text-left text-sm transition-colors ${
                          active
                            ? 'bg-white/10 text-[#ededed]'
                            : 'text-[#a1a1aa] hover:bg-white/5 hover:text-[#ededed]'
                        }`}
                      >
                        <Icon size={18} strokeWidth={1.75} className="shrink-0" />
                        <span className="min-w-0 flex-1 truncate">{label}</span>
                      </button>
                    ))}
                  </div>
                </div>
              ))}
            </nav>

            <div className="mt-auto border-t border-white/10 pt-3" />

            <button
              type="button"
              onClick={handleLogout}
              disabled={loggingOut}
              className="flex w-full min-w-0 items-center gap-3 rounded-full px-3.5 py-2.5 text-left text-sm text-[#a1a1aa] transition-colors hover:bg-white/5 hover:text-[#ededed] disabled:cursor-not-allowed disabled:opacity-50"
            >
              {loggingOut ? (
                <LoaderCircle size={18} strokeWidth={1.75} className="shrink-0 animate-spin" />
              ) : (
                <LogOut size={18} strokeWidth={1.75} className="shrink-0" />
              )}
              <span className="min-w-0 flex-1 truncate">{t('Keluar')}</span>
            </button>
          </div>
        </div>
      )}
    </div>
  )
}
