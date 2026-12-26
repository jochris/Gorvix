import { Check, LoaderCircle, Plus, Server, X } from 'lucide-react'
import { useCallback, useEffect, useRef, useState, type FormEvent } from 'react'
import { CloneServerDialog } from '../components/CloneServerButton'
import { PowerGroup, ServerMenu, type PowerAction } from '../components/ServerActions'
import Layout from '../components/Layout'
import type { Page } from '../components/Sidebar'
import { INPUT_CLASS, LABEL_CLASS, StatusDot, statusLabel } from '../components/ui'
import {
  ApiError,
  createServer,
  deleteServer,
  fetchEggs,
  fetchRuntime,
  fetchServers,
  fetchUsers,
  serverAction,
  type AdminUser,
  type Egg,
  type GorvixServer,
  type RuntimeInfo,
  type User,
} from '../lib/api'
import { translateBackendText } from '../lib/backend-text'
import { useI18n } from '../lib/i18n'

interface ServersProps {
  user: User
  onNavigate: (page: Page) => void
  onLogout: () => Promise<void>
  onOpenServer: (id: string) => void
}

export default function Servers({ user, onNavigate, onLogout, onOpenServer }: ServersProps) {
  const { t } = useI18n()
  const isAdmin = user.role === 'admin'
  const [servers, setServers] = useState<GorvixServer[] | null>(null)
  const [owners, setOwners] = useState<AdminUser[]>([])
  const [eggs, setEggs] = useState<Egg[]>([])
  const [runtime, setRuntime] = useState<RuntimeInfo | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [notice, setNotice] = useState<string | null>(null)
  const [showForm, setShowForm] = useState(false)
  const [busy, setBusy] = useState<{ id: string; action: PowerAction | 'delete' } | null>(null)
  const [cloneTarget, setCloneTarget] = useState<GorvixServer | null>(null)
  const loadSeqRef = useRef(0)
  const [pendingTab, setPendingTab] = useState<string | null>(
    () => window.sessionStorage.getItem('gorvix:pendingServerTab'),
  )

  const refreshServers = useCallback(async () => {
    const seq = ++loadSeqRef.current
    try {
      const list = await fetchServers()
      if (seq === loadSeqRef.current) setServers(list)
    } catch {
    }
  }, [])

  useEffect(() => {
    function onPick(event: Event) {
      setPendingTab((event as CustomEvent<string>).detail ?? null)
    }
    window.addEventListener('gorvix:pick-server', onPick)
    return () => window.removeEventListener('gorvix:pick-server', onPick)
  }, [])

  function clearPending() {
    window.sessionStorage.removeItem('gorvix:pendingServerTab')
    setPendingTab(null)
  }

  function openPicked(server: GorvixServer) {
    if (pendingTab) {
      const tab = pendingTab
      clearPending()
      window.dispatchEvent(
        new CustomEvent('gorvix:open-server-tab', { detail: { id: server.id, tab } }),
      )
      return
    }
    onOpenServer(server.id)
  }

  const pendingLabel = pendingTab
    ? t(
        {
          console: 'Console',
          files: 'File',
          backup: 'Backup',
          schedule: 'Schedule',
          database: 'Database',
          subuser: 'Subuser',
          settings: 'Settings',
        }[pendingTab] ?? 'Console',
      )
    : null

  useEffect(() => {
    let cancelled = false
    async function load() {
      try {
        const [list, eggList, runtimeInfo, ownerList] = await Promise.all([
          fetchServers(),
          fetchEggs(),
          fetchRuntime(),
          user.role === 'admin' ? fetchUsers().catch(() => []) : Promise.resolve([]),
        ])
        if (cancelled) return
        setServers(list)
        setEggs(eggList)
        setRuntime(runtimeInfo)
        setOwners(ownerList)
      } catch (err) {
        if (!cancelled) {
          setError(err instanceof ApiError ? err.message : t('Gagal memuat server.'))
          setServers([])
        }
      }
    }
    void load()
    const timer = setInterval(() => void refreshServers(), 3000)
    const onVisible = () => {
      if (document.visibilityState === 'visible') void refreshServers()
    }
    document.addEventListener('visibilitychange', onVisible)
    window.addEventListener('focus', onVisible)
    return () => {
      cancelled = true
      loadSeqRef.current++
      clearInterval(timer)
      document.removeEventListener('visibilitychange', onVisible)
      window.removeEventListener('focus', onVisible)
    }
  }, [refreshServers])

  async function power(server: GorvixServer, action: PowerAction) {
    if (busy) return
    setBusy({ id: server.id, action })
    setError(null)
    try {
      const updated = await serverAction(server.id, action)
      setServers((prev) => prev?.map((item) => (item.id === updated.id ? updated : item)) ?? prev)
    } catch (err) {
      setError(err instanceof ApiError ? err.message : t('Aksi gagal, coba lagi.'))
      if (
        err instanceof ApiError &&
        (err.status === 409 || /sudah berjalan|already running|tidak berjalan|not running/i.test(err.message))
      ) {
        await refreshServers()
      }
    } finally {
      setBusy(null)
    }
  }

  async function remove(server: GorvixServer) {
    if (busy) return
    if (!window.confirm(t('Hapus server "{nama}"? File server ikut terhapus.', { nama: server.name }))) return
    setBusy({ id: server.id, action: 'delete' })
    setError(null)
    try {
      await deleteServer(server.id)
      setServers((prev) => prev?.filter((item) => item.id !== server.id) ?? prev)
      setNotice(t('Server "{nama}" dihapus.', { nama: server.name }))
    } catch (err) {
      setError(err instanceof ApiError ? err.message : t('Gagal menghapus server.'))
    } finally {
      setBusy(null)
    }
  }

  async function handleCloned(cloned: GorvixServer | null) {
    setError(null)
    if (cloned?.id) {
      onOpenServer(cloned.id)
      return
    }
    setNotice(t('Server berhasil diduplikat.'))
    try {
      setServers(await fetchServers())
    } catch {
    }
  }

  return (
    <Layout user={user} page="servers" title={t('Servers')} onNavigate={onNavigate} onLogout={onLogout}>
      {pendingTab && (
        <div className="mb-4 flex min-w-0 items-center gap-3 rounded-2xl border border-white/10 bg-white/[0.02] px-4 py-3">
          <p className="min-w-0 flex-1 text-sm text-[#a1a1aa]">
            {t('Pilih server dulu buat buka {menu}-nya.', { menu: pendingLabel ?? '' })}
          </p>
          <button
            type="button"
            aria-label={t('Tutup petunjuk')}
            onClick={clearPending}
            className="flex h-8 w-8 shrink-0 items-center justify-center rounded-full border border-white/10 text-[#a1a1aa] transition-colors hover:bg-white/5 hover:text-[#ededed]"
          >
            <X size={15} strokeWidth={1.75} />
          </button>
        </div>
      )}
      <div className="flex items-center justify-between gap-3">
        <div className="min-w-0">
          <h1 className="truncate text-2xl font-medium tracking-tight text-[#ededed]">{t('Servers')}</h1>
          <p className="mt-1 truncate text-sm text-[#a1a1aa]">
            {servers === null
              ? t('Memuat server…')
              : t('{total} server · {berjalan} berjalan', {
                  total: servers.length,
                  berjalan: servers.filter((item) => item.status === 'running').length,
                })}
          </p>
        </div>
        {isAdmin && (
        <button
          type="button"
          onClick={() => setShowForm((v) => !v)}
          className="flex shrink-0 items-center gap-1.5 rounded-full border border-white bg-white px-4 py-2 text-sm font-medium text-black transition-colors hover:bg-white/85"
        >
          {showForm ? <X size={16} strokeWidth={1.75} /> : <Plus size={16} strokeWidth={1.75} />}
          {showForm ? t('Tutup') : t('Buat Server')}
        </button>
        )}
      </div>

      {runtime && !runtime.docker_available && (
        <p className="mt-4 rounded-xl border border-white/10 bg-white/[0.02] px-4 py-3 text-[13px] text-[#a1a1aa]">
          {t(
            'Docker tidak tersedia di host ini, jadi mode Docker lagi nonaktif. Mode proses tetap jalan normal.',
          )}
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

      {isAdmin && showForm && (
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
          <h2 className="mt-4 text-[15px] font-medium text-[#ededed]">{t('Belum ada server')}</h2>
          <p className="mt-1.5 max-w-sm text-sm leading-relaxed text-[#a1a1aa]">
            {isAdmin
              ? t('Klik Buat server, pilih egg, dan server pertamamu langsung siap dijalanin.')
              : t('Belum ada server buat akunmu. Minta admin buat bikinin server.')}
          </p>
        </section>
      ) : (
        <section
          className="mt-6 overflow-hidden rounded-2xl border border-white/10 bg-white/[0.02]"
          aria-label={t('Daftar server')}
        >
          <div className="hidden grid-cols-[minmax(0,1fr)_7rem_5rem_9rem_auto] items-center gap-3 border-b border-white/[0.06] px-4 py-2 text-[11px] font-medium uppercase tracking-[0.14em] text-[#71717a] md:grid">
            <span>{t('Nama')}</span>
            <span>{t('Egg')}</span>
            <span>{t('Port')}</span>
            <span>{t('Pemakaian')}</span>
            <span className="w-[9.5rem] text-right">{t('Aksi')}</span>
          </div>
          <ul className="divide-y divide-white/[0.06]">
            {servers.map((server) => (
              <li key={server.id}>
                <article
                  onClick={() => openPicked(server)}
                  className="grid cursor-pointer grid-cols-[minmax(0,1fr)_auto] items-center gap-2 px-3 py-2.5 transition-colors hover:bg-white/[0.03] active:bg-white/[0.05] sm:px-4 md:grid-cols-[minmax(0,1fr)_7rem_5rem_9rem_auto] md:gap-3"
                >
                  <div className="flex min-w-0 items-center gap-2.5">
                    <StatusDot status={server.status} />
                    <div className="min-w-0">
                      <p className="flex min-w-0 items-center gap-2">
                        <button
                          type="button"
                          onClick={(e) => {
                            e.stopPropagation()
                            openPicked(server)
                          }}
                          aria-label={t('Buka server {nama}', { nama: server.name })}
                          className="min-w-0 truncate text-left text-[15px] font-medium text-[#ededed]"
                        >
                          {server.name}
                        </button>
                        {server.access_role === 'subuser' && (
                          <span className="shrink-0 rounded-full border border-amber-400/40 px-2 py-0.5 text-[11px] font-medium text-amber-400">
                            {t('Subuser')}
                          </span>
                        )}
                      </p>
                      <p className="break-words text-[12px] leading-snug text-[#71717a] md:hidden">
                        {server.egg} · :{server.port}
                        {server.usage &&
                          ` · ${t('{memori} MB · {cpu}% CPU', {
                            memori: server.usage.memory_mb.toFixed(0),
                            cpu: server.usage.cpu_percent.toFixed(0),
                          })}`}
                      </p>
                      {(user.role === 'admin' || server.access_role === 'subuser') &&
                        server.owner_email && (
                          <p className="hidden truncate text-[12px] text-[#71717a] md:block">
                            {t('{status} · owner {email}', {
                              status: statusLabel(server.status, t),
                              email: server.owner_email,
                            })}
                          </p>
                        )}
                      {!(
                        (user.role === 'admin' || server.access_role === 'subuser') &&
                        server.owner_email
                      ) && (
                        <p className="hidden truncate text-[12px] text-[#71717a] md:block">
                          {statusLabel(server.status, t)}
                          {server.runtime_mode === 'docker'
                            ? ` · ${t('Docker')}`
                            : ` · ${t('Proses')}`}
                        </p>
                      )}
                    </div>
                  </div>
                  <span className="hidden min-w-0 md:block">
                    <span className="inline-block max-w-full truncate rounded-full border border-white/10 px-2 py-0.5 align-middle font-mono text-[11px] text-[#a1a1aa]">
                      {server.egg}
                    </span>
                  </span>
                  <span className="hidden font-mono text-[13px] text-[#a1a1aa] md:block">
                    :{server.port}
                  </span>
                  <span className="hidden font-mono text-[13px] text-[#a1a1aa] md:block">
                    {server.usage
                      ? t('{memori} MB · {cpu}%', {
                          memori: server.usage.memory_mb.toFixed(0),
                          cpu: server.usage.cpu_percent.toFixed(0),
                        })
                      : '-'}
                  </span>
                  <div
                    className="flex shrink-0 items-center gap-1"
                    onClick={(e) => e.stopPropagation()}
                  >
                    <PowerGroup
                      server={server}
                      busyAction={
                        busy?.id === server.id && busy.action !== 'delete' ? busy.action : null
                      }
                      onAction={(action) => void power(server, action)}
                    />
                    <ServerMenu
                      server={server}
                      busy={busy?.id === server.id}
                      onOpen={() => openPicked(server)}
                      canClone={isAdmin}
                      onClone={() => setCloneTarget(server)}
                      onDelete={() => void remove(server)}
                    />
                  </div>
                </article>
              </li>
            ))}
          </ul>
        </section>
      )}
      <CloneServerDialog
        server={isAdmin ? cloneTarget : null}
        onClose={() => setCloneTarget(null)}
        onCloned={(cloned) => void handleCloned(cloned)}
      />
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
  const { t, lang } = useI18n()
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
      setError(err instanceof ApiError ? err.message : t('Gagal membuat server.'))
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <form
      onSubmit={handleSubmit}
      className="mt-6 rounded-2xl border border-white/10 bg-white/[0.02] p-4 sm:p-6"
    >
      <p className={LABEL_CLASS}>{t('Server baru')}</p>
      <div className="mt-4 grid grid-cols-1 gap-4 sm:grid-cols-2">
        <label className="block min-w-0">
          <span className={LABEL_CLASS}>{t('Nama')}</span>
          <input
            value={name}
            onChange={(e) => setName(e.target.value)}
            required
            placeholder={t('bot-wa-ku')}
            className={`mt-2 ${INPUT_CLASS}`}
          />
        </label>
        {isAdmin && (
          <label className="block min-w-0">
            <span className={LABEL_CLASS}>{t('Owner')}</span>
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
                  {owner.id === user.id ? ` (${t('kamu')})` : ''}
                </option>
              ))}
            </select>
          </label>
        )}
        <label className="block min-w-0">
          <span className={LABEL_CLASS}>{t('Egg')}</span>
          <select
            value={selectedEgg?.name ?? ''}
            onChange={(e) => setEggName(e.target.value)}
            className={`mt-2 ${INPUT_CLASS}`}
          >
            {eggs.map((egg) => (
              <option key={egg.name} value={egg.name} className="bg-[#0a0a0a]">
                {egg.name} | {translateBackendText(egg.description, lang)}
              </option>
            ))}
          </select>
        </label>
        <label className="block min-w-0">
          <span className={LABEL_CLASS}>{t('Mode runtime')}</span>
          <select
            value={mode}
            onChange={(e) => setMode(e.target.value as 'process' | 'docker')}
            className={`mt-2 ${INPUT_CLASS}`}
          >
            <option value="process" className="bg-[#0a0a0a]">
              {t('Proses langsung (tanpa Docker)')}
            </option>
            <option value="docker" disabled={!dockerAvailable} className="bg-[#0a0a0a]">
              {t('Docker')}{dockerAvailable ? '' : ` (${t('tidak tersedia')})`}
            </option>
          </select>
        </label>
        <label className="block min-w-0">
          <span className={LABEL_CLASS}>{t('Startup command')}</span>
          <input
            value={startup}
            onChange={(e) => setStartup(e.target.value)}
            placeholder={selectedEgg?.startup_command ?? ''}
            className={`mt-2 font-mono ${INPUT_CLASS}`}
          />
        </label>
        <label className="block min-w-0">
          <span className={LABEL_CLASS}>{t('Limit RAM (MB)')}</span>
          <input
            value={memory}
            onChange={(e) => setMemory(e.target.value)}
            type="number"
            min={16}
            className={`mt-2 font-mono ${INPUT_CLASS}`}
          />
        </label>
        <label className="block min-w-0">
          <span className={LABEL_CLASS}>{t('Limit CPU (%)')}</span>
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
        {t('Port dialokasikan otomatis dan tersedia sebagai env PORT di server.')}
      </p>
      {error && <p className="mt-3 text-sm text-[#f51313]">{error}</p>}
      <button
        type="submit"
        disabled={submitting || !selectedEgg}
        className="mt-5 flex w-full items-center justify-center gap-1.5 rounded-full border border-white px-4 py-2.5 sm:w-auto sm:py-2 text-sm font-medium text-white transition-colors hover:bg-white hover:text-black disabled:cursor-not-allowed disabled:opacity-50 disabled:hover:bg-transparent disabled:hover:text-white"
      >
        {submitting && <LoaderCircle size={15} strokeWidth={1.75} className="animate-spin" />}
        {t('Buat server')}
      </button>
    </form>
  )
}
