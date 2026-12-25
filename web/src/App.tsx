import { LoaderCircle } from 'lucide-react'
import { useEffect, useState } from 'react'
import { fetchMe, logout, type User } from './lib/api'
import type { Page } from './components/Sidebar'
import Dashboard from './pages/Dashboard'
import Eggs from './pages/Eggs'
import ServerDetail from './pages/ServerDetail'
import Servers from './pages/Servers'
import Settings from './pages/Settings'
import Users from './pages/Users'
import Login from './pages/Login'

type SessionState =
  | { status: 'checking' }
  | { status: 'guest' }
  | { status: 'authenticated'; user: User }

export default function App() {
  const [session, setSession] = useState<SessionState>({ status: 'checking' })
  const [page, setPage] = useState<Page>('dashboard')
  const [openServerId, setOpenServerId] = useState<string | null>(null)
  const [openServerTab, setOpenServerTab] = useState<'console' | 'files'>('console')

  useEffect(() => {
    let cancelled = false
    fetchMe()
      .then((user) => {
        if (cancelled) return
        setSession(user ? { status: 'authenticated', user } : { status: 'guest' })
      })
      .catch(() => {
        // Backend belum siap / tidak terjangkau: tampilkan login, error
        // koneksi akan muncul rapi saat user mencoba masuk.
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
    window.addEventListener('gorvix:open-files', onOpenFiles)
    return () => window.removeEventListener('gorvix:open-files', onOpenFiles)
  }, [])

  function openServer(id: string) {
    setOpenServerTab('console')
    setOpenServerId(id)
  }

  async function handleLogout() {
    try {
      await logout()
    } catch {
      // Sesi lokal tetap dibersihkan walau request logout gagal.
    }
    setSession({ status: 'guest' })
  }

  if (session.status === 'checking') {
    return (
      <main className="flex min-h-screen items-center justify-center">
        <LoaderCircle size={20} strokeWidth={1.75} className="animate-spin text-[#71717a]" />
        <span className="sr-only">Memuat…</span>
      </main>
    )
  }

  if (session.status === 'guest') {
    return <Login onSuccess={(user) => setSession({ status: 'authenticated', user })} />
  }

  function navigate(target: Page) {
    setPage(target)
    setOpenServerId(null)
  }

  if (openServerId) {
    return (
      <ServerDetail
        key={openServerId}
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
    )
  }

  if (page === 'servers') {
    return (
      <Servers
        user={session.user}
        onNavigate={navigate}
        onLogout={handleLogout}
        onOpenServer={openServer}
      />
    )
  }

  // User biasa tidak bisa ke halaman Users, jatuh ke Dashboard.
  if (page === 'users' && session.user.role === 'admin') {
    return <Users user={session.user} onNavigate={navigate} onLogout={handleLogout} />
  }

  if (page === 'eggs') {
    return <Eggs user={session.user} onNavigate={navigate} onLogout={handleLogout} />
  }

  if (page === 'settings') {
    return (
      <Settings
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
