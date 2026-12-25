import { LoaderCircle } from 'lucide-react'
import { useEffect, useState } from 'react'
import { fetchMe, logout, type User } from './lib/api'
import Dashboard from './pages/Dashboard'
import Login from './pages/Login'

type SessionState =
  | { status: 'checking' }
  | { status: 'guest' }
  | { status: 'authenticated'; user: User }

export default function App() {
  const [session, setSession] = useState<SessionState>({ status: 'checking' })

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

  return <Dashboard user={session.user} onLogout={handleLogout} />
}
