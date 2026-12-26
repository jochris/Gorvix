import { LoaderCircle } from 'lucide-react'
import { useCallback, useEffect, useRef, useState } from 'react'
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

type SessionState =
  | { status: 'checking' }
  | { status: 'guest' }
  | { status: 'authenticated'; user: User }

type SettingsSection = 'api-key' | 'activity'

interface Route {
  page: Page
  serverId: string | null
  serverTab: ServerTab
  pickTab: ServerTab | null
  settingsSection: SettingsSection | null
}

const SERVER_TABS: ServerTab[] = [
  'console',
  'files',
  'backup',
  'schedule',
  'database',
  'subuser',
  'settings',
]

const DASHBOARD_ROUTE: Route = {
  page: 'dashboard',
  serverId: null,
  serverTab: 'console',
  pickTab: null,
  settingsSection: null,
}

function isServerTab(value: string | null): value is ServerTab {
  return value !== null && SERVER_TABS.includes(value as ServerTab)
}

function parseRoute(pathname: string, search: string): Route {
  const parts = pathname.split('/').filter(Boolean).map((part) => {
    try {
      return decodeURIComponent(part)
    } catch {
      return part
    }
  })
  if (parts.length === 0) return DASHBOARD_ROUTE
  if (parts[0] === 'servers') {
    if (parts[1]) {
      return {
        page: 'servers',
        serverId: parts[1],
        serverTab: isServerTab(parts[2] ?? null) ? (parts[2] as ServerTab) : 'console',
        pickTab: null,
        settingsSection: null,
      }
    }
    const pick = new URLSearchParams(search).get('pick')
    return {
      page: 'servers',
      serverId: null,
      serverTab: 'console',
      pickTab: isServerTab(pick) ? pick : null,
      settingsSection: null,
    }
  }
  if (parts[0] === 'users' && parts.length === 1) {
    return { ...DASHBOARD_ROUTE, page: 'users' }
  }
  if (parts[0] === 'eggs' && parts.length === 1) {
    return { ...DASHBOARD_ROUTE, page: 'eggs' }
  }
  if (parts[0] === 'settings') {
    return {
      ...DASHBOARD_ROUTE,
      page: 'settings',
      settingsSection:
        parts[1] === 'api-key' || parts[1] === 'activity' ? parts[1] : null,
    }
  }
  return DASHBOARD_ROUTE
}

function routePath(route: Route): string {
  if (route.page === 'dashboard') return '/'
  if (route.page === 'servers') {
    if (route.serverId) {
      return `/servers/${encodeURIComponent(route.serverId)}/${route.serverTab}`
    }
    return route.pickTab ? `/servers?pick=${route.pickTab}` : '/servers'
  }
  if (route.page === 'settings') {
    return route.settingsSection ? `/settings/${route.settingsSection}` : '/settings'
  }
  return `/${route.page}`
}

function currentPath(): string {
  return `${window.location.pathname}${window.location.search}`
}

export default function App() {
  const { t } = useI18n()
  const [session, setSession] = useState<SessionState>({ status: 'checking' })
  const [route, setRoute] = useState<Route>(() =>
    parseRoute(window.location.pathname, window.location.search),
  )
  const previousPathRef = useRef<string | null>(null)

  const pushRoute = useCallback((next: Route) => {
    const path = routePath(next)
    if (path !== currentPath()) {
      window.history.pushState(null, '', path)
    }
    setRoute(next)
  }, [])

  const replaceRoute = useCallback((next: Route) => {
    const path = routePath(next)
    if (path !== currentPath()) {
      window.history.replaceState(null, '', path)
    }
    setRoute(next)
  }, [])

  useEffect(() => {
    if ('scrollRestoration' in window.history) {
      window.history.scrollRestoration = 'manual'
    }
    const initial = parseRoute(window.location.pathname, window.location.search)
    if (routePath(initial) !== currentPath()) {
      window.history.replaceState(null, '', routePath(initial))
    }
    function onPopState() {
      setRoute(parseRoute(window.location.pathname, window.location.search))
    }
    window.addEventListener('popstate', onPopState)
    return () => window.removeEventListener('popstate', onPopState)
  }, [])

  useEffect(() => {
    const path = routePath(route)
    if (previousPathRef.current !== null && previousPathRef.current !== path) {
      window.scrollTo({ top: 0 })
    }
    previousPathRef.current = path
  }, [route])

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
    if (
      session.status === 'authenticated' &&
      route.page === 'users' &&
      session.user.role !== 'admin'
    ) {
      replaceRoute(DASHBOARD_ROUTE)
    }
  }, [replaceRoute, route.page, session])

  useEffect(() => {
    function onOpenFiles(event: Event) {
      const id = (event as CustomEvent<string>).detail
      if (!id) return
      pushRoute({
        page: 'servers',
        serverId: id,
        serverTab: 'files',
        pickTab: null,
        settingsSection: null,
      })
    }
    function onOpenServerTab(event: Event) {
      const detail = (event as CustomEvent<{ id: string; tab: ServerTab }>).detail
      if (!detail?.id) return
      pushRoute({
        page: 'servers',
        serverId: detail.id,
        serverTab: isServerTab(detail.tab) ? detail.tab : 'console',
        pickTab: null,
        settingsSection: null,
      })
    }
    function onPickServer(event: Event) {
      const tab = (event as CustomEvent<string>).detail
      pushRoute({
        page: 'servers',
        serverId: null,
        serverTab: 'console',
        pickTab: isServerTab(tab) ? tab : null,
        settingsSection: null,
      })
    }
    function onOpenSettingsSection(event: Event) {
      const section = (event as CustomEvent<SettingsSection>).detail
      if (section !== 'api-key' && section !== 'activity') return
      pushRoute({ ...DASHBOARD_ROUTE, page: 'settings', settingsSection: section })
    }
    window.addEventListener('gorvix:open-files', onOpenFiles)
    window.addEventListener('gorvix:open-server-tab', onOpenServerTab)
    window.addEventListener('gorvix:pick-server', onPickServer)
    window.addEventListener('gorvix:open-settings-section', onOpenSettingsSection)
    return () => {
      window.removeEventListener('gorvix:open-files', onOpenFiles)
      window.removeEventListener('gorvix:open-server-tab', onOpenServerTab)
      window.removeEventListener('gorvix:pick-server', onPickServer)
      window.removeEventListener('gorvix:open-settings-section', onOpenSettingsSection)
    }
  }, [pushRoute])

  function navigate(target: Page) {
    pushRoute({ ...DASHBOARD_ROUTE, page: target })
  }

  function openServer(id: string, tab: ServerTab = 'console') {
    pushRoute({
      page: 'servers',
      serverId: id,
      serverTab: tab,
      pickTab: null,
      settingsSection: null,
    })
  }

  function openSettingsSection(section: SettingsSection) {
    pushRoute({ ...DASHBOARD_ROUTE, page: 'settings', settingsSection: section })
  }

  async function handleLogout() {
    try {
      await logout()
    } catch {
    }
    replaceRoute(DASHBOARD_ROUTE)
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
    return <Login onSuccess={(user) => setSession({ status: 'authenticated', user })} />
  }

  if (route.serverId) {
    const serverId = route.serverId
    return (
      <ServerDetail
        key={serverId}
        user={session.user}
        serverId={serverId}
        tab={route.serverTab}
        onTabChange={(tab) => openServer(serverId, tab)}
        onNavigate={navigate}
        onLogout={handleLogout}
        onBack={() => navigate('servers')}
        onDeleted={() => replaceRoute({ ...DASHBOARD_ROUTE, page: 'servers' })}
        onOpenServer={openServer}
      />
    )
  }

  if (route.page === 'servers') {
    return (
      <Servers
        user={session.user}
        pendingTab={route.pickTab}
        onClearPending={() => replaceRoute({ ...DASHBOARD_ROUTE, page: 'servers' })}
        onNavigate={navigate}
        onLogout={handleLogout}
        onOpenServer={openServer}
      />
    )
  }

  if (route.page === 'users' && session.user.role === 'admin') {
    return <Users user={session.user} onNavigate={navigate} onLogout={handleLogout} />
  }

  if (route.page === 'eggs') {
    return <Eggs user={session.user} onNavigate={navigate} onLogout={handleLogout} />
  }

  if (route.page === 'settings') {
    return (
      <Settings
        initialSection={route.settingsSection}
        onOpenSettingsSection={openSettingsSection}
        user={session.user}
        onNavigate={navigate}
        onLogout={handleLogout}
        onUserChange={(user) => setSession({ status: 'authenticated', user })}
      />
    )
  }

  return (
    <Dashboard
      user={session.user}
      onNavigate={navigate}
      onLogout={handleLogout}
      onOpenServer={openServer}
    />
  )
}
