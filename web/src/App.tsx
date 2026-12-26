import { LoaderCircle } from 'lucide-react'
import { useEffect, useState } from 'react'
import { fetchMe, logout, type User } from './lib/api'
import { useI18n } from './lib/i18n'
import type { Page } from './components/Sidebar'
import Dashboard from './pages/Dashboard'
import Eggs from './pages/Eggs'
import ServerDetail, { type ServerTab } from './pages/ServerDetail'
import Servers from './pages/Servers'
import Settings from './pages/Settings'
import Users from './pages/Users'
import Login from './pages/Login'
import Toasts from './components/Toast'

type SessionState =
  | { status: 'checking' }
  | { status: 'guest' }
  | { status: 'authenticated'; user: User }

export default function App() {
  const { t } = useI18n()
  const [session, setSession] = useState<SessionState>({ status: 'checking' })
  const [page, setPage] = useState<Page>('dashboard')
  const [openServerId, setOpenServerId] = useState<string | null>(null)
  const [openServerTab, setOpenServerTab] = useState<ServerTab>('console')
  const [settingsSection, setSettingsSection] = useState<'api-key' | 'activity' | null>(null)

  useEffect(() => {
    let cancelled = false
    fetchMe()
      .then((user) => {
        if (cancelled) return
        setSession(user ? { status: 'authenticated', user } : { status: 'guest' })
      })
      .catch(() => {
        if (!cancelled) setSession({ status: 'guest' })
      })
    return () => {
      cancelled = true
    }
  }, [])

  useEffect(() => {
    function onOpenFiles(event: Event) {
      const id = (event as CustomEvent<string>).detail
      if (!id) return
      setOpenServerTab('files')
      setOpenServerId(id)
    }
    function onOpenServerTab(event: Event) {
      const detail = (event as CustomEvent<{ id: string; tab: ServerTab }>).detail
      if (!detail?.id) return
      setOpenServerTab(detail.tab)
      setOpenServerId(detail.id)
    }
    function onOpenSettingsSection(event: Event) {
      const section = (event as CustomEvent<'api-key' | 'activity'>).detail
      if (!section) return
      setSettingsSection(section)
      setOpenServerId(null)
      setPage('settings')
    }
    window.addEventListener('gorvix:open-files', onOpenFiles)
    window.addEventListener('gorvix:open-server-tab', onOpenServerTab)
    window.addEventListener('gorvix:open-settings-section', onOpenSettingsSection)
    return () => {
      window.removeEventListener('gorvix:open-files', onOpenFiles)
      window.removeEventListener('gorvix:open-server-tab', onOpenServerTab)
      window.removeEventListener('gorvix:open-settings-section', onOpenSettingsSection)
    }
  }, [])

  function openServer(id: string) {
    setOpenServerTab('console')
    setOpenServerId(id)
  }

  async function handleLogout() {
    try {
      await logout()
    } catch {
    }
    setSession({ status: 'guest' })
  }

  if (session.status === 'checking') {
    return (
      <main className="flex min-h-screen items-center justify-center">
        <LoaderCircle size={20} strokeWidth={1.75} className="animate-spin text-[#71717a]" />
        <span className="sr-only">{t('Memuat…')}</span>
      </main>
    )
  }

  if (session.status === 'guest') {
    return (
      <>
        <Login onSuccess={(user) => setSession({ status: 'authenticated', user })} />
        <Toasts />
      </>
    )
  }

  function navigate(target: Page) {
    setPage(target)
    setOpenServerId(null)
  }

  if (openServerId) {
    return (
      <>
      <ServerDetail
        key={`${openServerId}:${openServerTab}`}
        user={session.user}
        serverId={openServerId}
        initialTab={openServerTab}
        onNavigate={navigate}
        onLogout={handleLogout}
        onBack={() => {
          setOpenServerId(null)
          setPage('servers')
        }}
        onOpenServer={openServer}
      />
      <Toasts />
      </>
    )
  }

  if (page === 'servers') {
    return (
      <>
      <Servers
        user={session.user}
        onNavigate={navigate}
        onLogout={handleLogout}
        onOpenServer={openServer}
      />
      <Toasts />
      </>
    )
  }

  if (page === 'users' && session.user.role === 'admin') {
    return (<><Users user={session.user} onNavigate={navigate} onLogout={handleLogout} /><Toasts /></>)
  }

  if (page === 'eggs') {
    return (<><Eggs user={session.user} onNavigate={navigate} onLogout={handleLogout} /><Toasts /></>)
  }

  if (page === 'settings') {
    return (
      <>
      <Settings
        initialSection={settingsSection}
        user={session.user}
        onNavigate={navigate}
        onLogout={handleLogout}
        onUserChange={(user) => setSession({ status: 'authenticated', user })}
      />
      <Toasts />
      </>
    )
  }

  return (
    <>
    <Dashboard
      user={session.user}
      onNavigate={navigate}
      onLogout={handleLogout}
      onOpenServer={openServer}
    />
    <Toasts />
    </>
  )
}
