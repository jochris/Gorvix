import { Check, LoaderCircle, Plus, Server, X } from 'lucide-react'
import { useEffect, useState, type FormEvent } from 'react'
import CloneServerButton from '../components/CloneServerButton'
import Layout from '../components/Layout'
import type { Page } from '../components/Sidebar'
import { INPUT_CLASS, LABEL_CLASS, StatusDot, statusLabel } from '../components/ui'
import {
  ApiError,
  createServer,
  fetchEggs,
  fetchRuntime,
  fetchServers,
  fetchUsers,
  serverCanClone,
  type AdminUser,
  type Egg,
  type GorvixServer,
  type RuntimeInfo,
  type User,
} from '../lib/api'

interface ServersProps {
  user: User
  onNavigate: (page: Page) => void
  onLogout: () => Promise<void>
  onOpenServer: (id: string) => void
}

export default function Servers({ user, onNavigate, onLogout, onOpenServer }: ServersProps) {
  const [servers, setServers] = useState<GorvixServer[] | null>(null)
  const [owners, setOwners] = useState<AdminUser[]>([])
  const [eggs, setEggs] = useState<Egg[]>([])
  const [runtime, setRuntime] = useState<RuntimeInfo | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [notice, setNotice] = useState<string | null>(null)
  const [showForm, setShowForm] = useState(false)
  const [filesHint, setFilesHint] = useState(
    () => window.sessionStorage.getItem('gorvix:filesHint') === '1',
  )

  useEffect(() => {
    function onHint() {
      setFilesHint(true)
    }
    window.addEventListener('gorvix:files-hint', onHint)
    return () => window.removeEventListener('gorvix:files-hint', onHint)
  }, [])

  useEffect(() => {
    if (filesHint) window.sessionStorage.removeItem('gorvix:filesHint')
  }, [filesHint])

  useEffect(() => {
    let cancelled = false
    async function load() {
      try {
        const [list, eggList, runtimeInfo, ownerList] = await Promise.all([
          fetchServers(),
          fetchEggs(),
          fetchRuntime(),
          // Daftar owner cuma buat admin; gagal muat tidak boleh
          // menggagalkan halaman, select-nya cukup berisi diri sendiri.
          user.role === 'admin' ? fetchUsers().catch(() => []) : Promise.resolve([]),
        ])
        if (cancelled) return
        setServers(list)
        setEggs(eggList)
        setRuntime(runtimeInfo)
        setOwners(ownerList)
      } catch (err) {
        if (!cancelled) {
          setError(err instanceof ApiError ? err.message : 'Gagal memuat server.')
          setServers([])
        }
      }
    }
    void load()
    const timer = setInterval(() => {
      fetchServers()
        .then((list) => {
          if (!cancelled) setServers(list)
        })
        .catch(() => {})
    }, 3000)
    return () => {
      cancelled = true
      clearInterval(timer)
    }
  }, [])

  async function handleCloned(cloned: GorvixServer | null) {
    setError(null)
    if (cloned?.id) {
      onOpenServer(cloned.id)
      return
    }
    // Respons tidak memuat salinannya: refresh daftar saja.
    setNotice('Server berhasil diduplikat.')
    try {
      setServers(await fetchServers())
    } catch {
      // Polling 3 detik bakal menyusul refresh-nya.
    }
  }

  return (
    <Layout user={user} page="servers" title="Servers" onNavigate={onNavigate} onLogout={onLogout}>
      {filesHint && (
        <div className="mb-4 flex min-w-0 items-center gap-3 rounded-2xl border border-white/10 bg-white/[0.02] px-4 py-3">
          <p className="min-w-0 flex-1 text-sm text-[#a1a1aa]">
            Pilih server dulu buat buka file managernya.
          </p>
          <button
            type="button"
            aria-label="Tutup petunjuk"
            onClick={() => setFilesHint(false)}
            className="flex h-8 w-8 shrink-0 items-center justify-center rounded-full border border-white/10 text-[#a1a1aa] transition-colors hover:bg-white/5 hover:text-[#ededed]"
          >
            <X size={15} strokeWidth={1.75} />
          </button>
        </div>
      )}
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div className="min-w-0">
          <p className={LABEL_CLASS}>Server kamu</p>
          <h1 className="mt-2 text-2xl font-medium tracking-tight text-[#ededed]">Servers</h1>
          <p className="mt-1.5 text-sm text-[#a1a1aa]">
            Bikin server dari egg, jalanin sebagai proses langsung atau container Docker.
          </p>
        </div>
        <button
          type="button"
          onClick={() => setShowForm((v) => !v)}
          className="flex items-center gap-1.5 rounded-full border border-white px-4 py-2 text-sm font-medium text-white transition-colors hover:bg-white hover:text-black"
        >
          {showForm ? <X size={16} strokeWidth={1.75} /> : <Plus size={16} strokeWidth={1.75} />}
          {showForm ? 'Tutup' : 'Buat server'}
        </button>
      </div>

      {runtime && !runtime.docker_available && (
        <p className="mt-4 rounded-xl border border-white/10 bg-white/[0.02] px-4 py-3 text-[13px] text-[#a1a1aa]">
          Docker tidak tersedia di host ini, jadi mode Docker lagi nonaktif. Mode proses tetap
          jalan normal.
        </p>
      )}
      {error && (
        <p className="mt-4 rounded-xl border border-[#f51313]/40 bg-white/[0.02] px-4 py-3 text-[13px] text-[#ededed]">
          {error}
        </p>
      )}
      {notice && (
        <p className="mt-4 flex items-center gap-2 text-sm text-[#ededed]">
          <Check size={15} strokeWidth={1.75} className="shrink-0 text-emerald-400" />
          <span className="min-w-0">{notice}</span>
        </p>
      )}

      {showForm && (
        <CreateForm
          user={user}
          owners={owners}
          eggs={eggs}
          dockerAvailable={runtime?.docker_available ?? false}
          onCreated={(server) => {
            setServers((prev) => [server, ...(prev ?? [])])
            setShowForm(false)
            onOpenServer(server.id)
          }}
        />
      )}

      {servers === null ? (
        <div className="mt-10 flex justify-center">
          <LoaderCircle size={20} strokeWidth={1.75} className="animate-spin text-[#71717a]" />
        </div>
      ) : servers.length === 0 ? (
        <section className="mt-6 flex flex-col items-center rounded-2xl border border-dashed border-white/10 bg-white/[0.02] px-4 py-10 sm:px-6 sm:py-16 text-center">
          <span className="flex h-11 w-11 items-center justify-center rounded-full border border-white/10 bg-white/[0.03] text-[#a1a1aa]">
            <Server size={18} strokeWidth={1.75} />
          </span>
          <h2 className="mt-4 text-[15px] font-medium text-[#ededed]">Belum ada server</h2>
          <p className="mt-1.5 max-w-sm text-sm leading-relaxed text-[#a1a1aa]">
            Klik Buat server, pilih egg, dan server pertamamu langsung siap dijalanin.
          </p>
        </section>
      ) : (
        <section className="mt-6 grid grid-cols-1 gap-3 sm:grid-cols-2" aria-label="Daftar server">
          {servers.map((server) => (
            <article
              key={server.id}
              className="min-w-0 rounded-2xl border border-white/10 bg-white/[0.02] p-4 sm:p-5 transition-colors hover:border-white/20 hover:bg-white/5"
            >
              <button
                type="button"
                onClick={() => onOpenServer(server.id)}
                aria-label={`Buka server ${server.name}`}
                className="block w-full min-w-0 text-left"
              >
                <span className="flex min-w-0 flex-wrap items-center gap-2.5">
                  <StatusDot status={server.status} />
                  <span className="min-w-0 flex-1 truncate text-[15px] font-medium text-[#ededed]">
                    {server.name}
                  </span>
                  {server.access_role === 'subuser' && (
                    <span className="shrink-0 rounded-full border border-amber-400/40 px-2 py-0.5 text-[11px] font-medium text-amber-400">
                      Subuser
                    </span>
                  )}
                  <span className="max-w-[45%] shrink-0 truncate rounded-full border border-white/10 px-2 py-0.5 font-mono text-[11px] text-[#a1a1aa]">
                    {server.egg}
                  </span>
                </span>
                <span className="mt-2 block truncate font-mono text-[13px] text-[#71717a]">
                  {server.startup_command}
                </span>
                {(user.role === 'admin' || server.access_role === 'subuser') &&
                  server.owner_email && (
                    <span className="mt-2 block truncate text-[13px] text-[#71717a]">
                      Owner: <span className="text-[#a1a1aa]">{server.owner_email}</span>
                    </span>
                  )}
              </button>
              <div className="mt-4 flex min-w-0 flex-wrap items-center justify-between gap-x-3 gap-y-2">
                <div className="flex min-w-0 flex-wrap gap-x-4 gap-y-1 text-[13px] text-[#a1a1aa]">
                  <span>{statusLabel(server.status)}</span>
                  <span className="font-mono">:{server.port}</span>
                  <span>{server.runtime_mode === 'docker' ? 'Docker' : 'Proses'}</span>
                  {server.usage && (
                    <span className="font-mono">
                      {server.usage.memory_mb.toFixed(0)} MB ·{' '}
                      {server.usage.cpu_percent.toFixed(0)}% CPU
                    </span>
                  )}
                </div>
                {serverCanClone(server) && (
                  <CloneServerButton
                    server={server}
                    onCloned={(cloned) => void handleCloned(cloned)}
                  />
                )}
              </div>
            </article>
          ))}
        </section>
      )}
    </Layout>
  )
}

function CreateForm({
  user,
  owners,
  eggs,
  dockerAvailable,
  onCreated,
}: {
  user: User
  owners: AdminUser[]
  eggs: Egg[]
  dockerAvailable: boolean
  onCreated: (server: GorvixServer) => void
}) {
  const isAdmin = user.role === 'admin'
  const [ownerId, setOwnerId] = useState(String(user.id))
  const [name, setName] = useState('')
  const [eggName, setEggName] = useState('')
  const [mode, setMode] = useState<'process' | 'docker'>('process')
  const [startup, setStartup] = useState('')
  const [memory, setMemory] = useState('512')
  const [cpu, setCpu] = useState('100')
  const [error, setError] = useState<string | null>(null)
  const [submitting, setSubmitting] = useState(false)

  const selectedEgg = eggs.find((e) => e.name === eggName) ?? eggs[0]

  async function handleSubmit(event: FormEvent) {
    event.preventDefault()
    if (submitting || !selectedEgg) return
    setError(null)
    setSubmitting(true)
    try {
      const server = await createServer({
        name: name.trim(),
        egg: selectedEgg.name,
        ...(isAdmin ? { owner_id: Number(ownerId) || user.id } : {}),
        runtime_mode: mode,
        startup_command: startup.trim() || undefined,
        memory_limit_mb: Number(memory) || undefined,
        cpu_limit_percent: Number(cpu) || undefined,
      })
      onCreated(server)
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Gagal membuat server.')
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <form
      onSubmit={handleSubmit}
      className="mt-6 rounded-2xl border border-white/10 bg-white/[0.02] p-4 sm:p-6"
    >
      <p className={LABEL_CLASS}>Server baru</p>
      <div className="mt-4 grid grid-cols-1 gap-4 sm:grid-cols-2">
        <label className="block min-w-0">
          <span className={LABEL_CLASS}>Nama</span>
          <input
            value={name}
            onChange={(e) => setName(e.target.value)}
            required
            placeholder="bot-wa-ku"
            className={`mt-2 ${INPUT_CLASS}`}
          />
        </label>
        {isAdmin && (
          <label className="block min-w-0">
            <span className={LABEL_CLASS}>Owner</span>
            <select
              value={ownerId}
              onChange={(e) => setOwnerId(e.target.value)}
              className={`mt-2 ${INPUT_CLASS}`}
            >
              {(owners.length > 0
                ? owners
                : [{ id: user.id, email: user.email } as AdminUser]
              ).map((owner) => (
                <option key={owner.id} value={owner.id} className="bg-[#0a0a0a]">
                  {owner.email}
                  {owner.id === user.id ? ' (kamu)' : ''}
                </option>
              ))}
            </select>
          </label>
        )}
        <label className="block min-w-0">
          <span className={LABEL_CLASS}>Egg</span>
          <select
            value={selectedEgg?.name ?? ''}
            onChange={(e) => setEggName(e.target.value)}
            className={`mt-2 ${INPUT_CLASS}`}
          >
            {eggs.map((egg) => (
              <option key={egg.name} value={egg.name} className="bg-[#0a0a0a]">
                {egg.name} — {egg.description}
              </option>
            ))}
          </select>
        </label>
        <label className="block min-w-0">
          <span className={LABEL_CLASS}>Mode runtime</span>
          <select
            value={mode}
            onChange={(e) => setMode(e.target.value as 'process' | 'docker')}
            className={`mt-2 ${INPUT_CLASS}`}
          >
            <option value="process" className="bg-[#0a0a0a]">
              Proses langsung (tanpa Docker)
            </option>
            <option value="docker" disabled={!dockerAvailable} className="bg-[#0a0a0a]">
              Docker{dockerAvailable ? '' : ' (tidak tersedia)'}
            </option>
          </select>
        </label>
        <label className="block min-w-0">
          <span className={LABEL_CLASS}>Startup command</span>
          <input
            value={startup}
            onChange={(e) => setStartup(e.target.value)}
            placeholder={selectedEgg?.startup_command ?? ''}
            className={`mt-2 font-mono ${INPUT_CLASS}`}
          />
        </label>
        <label className="block min-w-0">
          <span className={LABEL_CLASS}>Limit RAM (MB)</span>
          <input
            value={memory}
            onChange={(e) => setMemory(e.target.value)}
            type="number"
            min={16}
            className={`mt-2 font-mono ${INPUT_CLASS}`}
          />
        </label>
        <label className="block min-w-0">
          <span className={LABEL_CLASS}>Limit CPU (%)</span>
          <input
            value={cpu}
            onChange={(e) => setCpu(e.target.value)}
            type="number"
            min={1}
            className={`mt-2 font-mono ${INPUT_CLASS}`}
          />
        </label>
      </div>
      <p className="mt-3 text-[13px] text-[#71717a]">
        Port dialokasikan otomatis dan tersedia sebagai env PORT di server.
      </p>
      {error && <p className="mt-3 text-sm text-[#f51313]">{error}</p>}
      <button
        type="submit"
        disabled={submitting || !selectedEgg}
        className="mt-5 flex w-full items-center justify-center gap-1.5 rounded-full border border-white px-4 py-2.5 sm:w-auto sm:py-2 text-sm font-medium text-white transition-colors hover:bg-white hover:text-black disabled:cursor-not-allowed disabled:opacity-50 disabled:hover:bg-transparent disabled:hover:text-white"
      >
        {submitting && <LoaderCircle size={15} strokeWidth={1.75} className="animate-spin" />}
        Buat server
      </button>
    </form>
  )
}
