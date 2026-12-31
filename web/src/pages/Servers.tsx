import { Check, LoaderCircle, Plus, Server, X } from 'lucide-react'
import { useCallback, useEffect, useRef, useState, type FormEvent } from 'react'
import { CloneDialog } from '../components/Clone'
import { PowerGroup, ServerMenu, type PowerAction } from '../components/Actions'
import Layout from '../components/Layout'
import type { Page } from '../components/Sidebar'
import type { ServerTab } from './ServerDetail'
import { CPU_PRESETS, INPUT_CLASS, LABEL_CLASS, LimitSelect, RAM_PRESETS, Select, StatusDot, ramLabel, statusLabel, EmptyState, ListSkeleton } from '../components/ui'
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
import { translateBackendText } from '../lib/translate'
import { useI18n } from '../lib/i18n'
import { useDialog } from '../components/Dialog'

interface ServersProps {
  user: User
  onNavigate: (page: Page) => void
  onLogout: () => Promise<void>
  pendingTab: ServerTab | null
  onClearPending: () => void
  onOpenServer: (id: string, tab?: ServerTab) => void
}

export default function Servers({ user, pendingTab, onClearPending, onNavigate, onLogout, onOpenServer }: ServersProps) {
  const { t } = useI18n()
  const dialog = useDialog()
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

  const refreshServers = useCallback(async () => {
    const seq = ++loadSeqRef.current
    try {
      const list = await fetchServers()
      if (seq === loadSeqRef.current) setServers(list)
    } catch {
    }
  }, [])

  function openPicked(server: GorvixServer) {
    onOpenServer(server.id, pendingTab ?? 'console')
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
    if (!await dialog.confirm(t('Hapus server "{nama}"? File server ikut terhapus.', { nama: server.name }))) return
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
        <div className="mb-4 flex min-w-0 items-center gap-3 rounded-2xl bg-white/[0.035] px-4 py-3">
          <p className="min-w-0 flex-1 text-sm text-[#a1a1aa]">
            {t('Pilih server dulu buat buka {menu}-nya.', { menu: pendingLabel ?? '' })}
          </p>
          <button
            type="button"
            aria-label={t('Tutup petunjuk')}
            onClick={onClearPending}
            className="flex h-9 w-9 shrink-0 items-center justify-center rounded-full text-[#a1a1aa] transition-colors hover:bg-white/5 hover:text-[#ededed]"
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
        <button
          type="button"
          onClick={() => setShowForm((v) => !v)}
          className="flex shrink-0 items-center gap-1.5 rounded-full bg-white px-4 py-2 text-sm font-medium text-black transition-colors hover:bg-white/85"
        >
          {showForm ? <X size={16} strokeWidth={1.75} /> : <Plus size={16} strokeWidth={1.75} />}
          {showForm ? t('Tutup') : t('Buat Server')}
        </button>
      </div>

      {runtime && !runtime.docker_available && (
        <p className="mt-4 rounded-2xl bg-white/[0.035] px-4 py-3 text-[13px] text-[#a1a1aa]">
          {t(
            'Docker tidak tersedia di host ini, jadi mode Docker lagi nonaktif. Mode proses tetap jalan normal.',
          )}
        </p>
      )}
      {error && (
        <p className="mt-4 rounded-2xl bg-[#f51313]/10 px-4 py-3 text-[13px] text-[#ededed]">
          {error}
        </p>
      )}
      {notice && (
        <p className="mt-4 flex items-center gap-2 text-sm text-[#ededed]">
          <Check size={15} strokeWidth={1.75} className="shrink-0 text-[#00fa9a]" />
          <span className="min-w-0">{notice}</span>
        </p>
      )}

      {showForm && (
        <CreateForm
          user={user}
          owners={owners}
          servers={servers ?? []}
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
        <ListSkeleton rows={3} />
      ) : servers.length === 0 ? (
        <EmptyState
          icon={Server}
          title={t('Belum ada server')}
          hint={
            isAdmin
              ? t('Klik Buat Server di kanan atas, pilih egg dan owner, atur limit RAM sama CPU, lalu server siap di-start dari daftar ini.')
              : t('Klik Buat Server di kanan atas, pilih egg yang kamu mau, atur limit RAM sama CPU sesuai kuotamu, lalu server siap di-start dari daftar ini.')
          }
        >
          {!showForm && (
            <button
              type="button"
              onClick={() => setShowForm(true)}
              className="mt-5 flex items-center gap-1.5 rounded-full bg-white px-4 py-2 text-sm font-medium text-black transition-colors hover:bg-white/85"
            >
              <Plus size={16} strokeWidth={1.75} />
              {t('Buat Server')}
            </button>
          )}
        </EmptyState>
      ) : (
        <section
          className="mt-6 overflow-hidden rounded-2xl bg-white/[0.035]"
          aria-label={t('Daftar server')}
        >
          <div className="hidden grid-cols-[minmax(0,1fr)_7rem_5rem_9rem_auto] items-center gap-3 bg-white/[0.02] px-4 py-2 text-[11px] font-medium uppercase tracking-[0.14em] text-[#71717a] md:grid">
            <span>{t('Nama')}</span>
            <span>{t('Egg')}</span>
            <span>{t('Port')}</span>
            <span>{t('Pemakaian')}</span>
            <span className="w-[9.5rem] text-right">{t('Aksi')}</span>
          </div>
          <ul className="space-y-1 p-1.5">
            {servers.map((server) => (
              <li key={server.id}>
                <article
                  onClick={() => openPicked(server)}
                  className="grid cursor-pointer rounded-2xl grid-cols-[minmax(0,1fr)_auto] items-center gap-2 px-3 py-2.5 transition-colors hover:bg-white/[0.03] active:bg-white/[0.05] sm:px-4 md:grid-cols-[minmax(0,1fr)_7rem_5rem_9rem_auto] md:gap-3"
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
                          <span className="shrink-0 rounded-full bg-amber-400/10 px-2 py-0.5 text-[11px] font-medium text-amber-400">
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
                    <span className="inline-block max-w-full truncate rounded-full bg-white/[0.06] px-2 py-0.5 align-middle font-mono text-[11px] text-[#a1a1aa]">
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
                      canClone={server.access_role !== 'subuser'}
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
      <CloneDialog
        server={cloneTarget}
        onClose={() => setCloneTarget(null)}
        onCloned={(cloned) => void handleCloned(cloned)}
      />
    </Layout>
  )
}

function CreateForm({
  user,
  owners,
  servers,
  eggs,
  dockerAvailable,
  onCreated,
}: {
  user: User
  owners: AdminUser[]
  servers: GorvixServer[]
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
  const quotaOwner = isAdmin
    ? owners.find((owner) => String(owner.id) === ownerId)
    : undefined
  const ownServers = servers.filter((server) => server.user_id === user.id)
  const quota = quotaOwner
    ? {
        servers: quotaOwner.max_servers - quotaOwner.server_count,
        memory: quotaOwner.max_memory_mb - quotaOwner.allocated_memory_mb,
        cpu: quotaOwner.max_cpu_percent - quotaOwner.allocated_cpu_percent,
        unlimited: quotaOwner.role === 'admin' && quotaOwner.max_servers === 0,
      }
    : {
        servers: user.max_servers - ownServers.length,
        memory:
          user.max_memory_mb -
          ownServers.reduce((sum, server) => sum + server.memory_limit_mb, 0),
        cpu:
          user.max_cpu_percent -
          ownServers.reduce((sum, server) => sum + server.cpu_limit_percent, 0),
        unlimited: isAdmin && user.max_servers === 0,
      }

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
      className="mt-6 rounded-2xl bg-white/[0.035] p-4 sm:p-6"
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
          <div className="block min-w-0">
            <span className={LABEL_CLASS}>{t('Owner')}</span>
            <Select
              value={ownerId}
              onChange={setOwnerId}
              ariaLabel={t('Owner')}
              options={(owners.length > 0
                ? owners
                : [{ id: user.id, email: user.email } as AdminUser]
              ).map((owner) => ({
                value: String(owner.id),
                label: `${owner.email}${owner.id === user.id ? ` (${t('kamu')})` : ''}`,
              }))}
            />
          </div>
        )}
        <div className="block min-w-0">
          <span className={LABEL_CLASS}>{t('Egg')}</span>
          <Select
            value={selectedEgg?.name ?? ''}
            onChange={setEggName}
            ariaLabel={t('Egg')}
            options={eggs.map((egg) => ({
              value: egg.name,
              label: `${egg.name} | ${translateBackendText(egg.description, lang)}`,
            }))}
          />
        </div>
        <div className="block min-w-0">
          <span className={LABEL_CLASS}>{t('Mode runtime')}</span>
          <Select
            value={mode}
            onChange={(value) => setMode(value as 'process' | 'docker')}
            ariaLabel={t('Mode runtime')}
            options={[
              { value: 'process', label: t('Proses langsung (tanpa Docker)') },
              {
                value: 'docker',
                label: `${t('Docker')}${dockerAvailable ? '' : ` (${t('tidak tersedia')})`}`,
                disabled: !dockerAvailable,
              },
            ]}
          />
        </div>
        <label className="block min-w-0">
          <span className={LABEL_CLASS}>{t('Startup command')}</span>
          <input
            value={startup}
            onChange={(e) => setStartup(e.target.value)}
            placeholder={selectedEgg?.startup_command ?? ''}
            className={`mt-2 font-mono ${INPUT_CLASS}`}
          />
        </label>
        <LimitSelect
          label={t('Limit RAM')}
          value={memory}
          onChange={setMemory}
          presets={RAM_PRESETS}
          format={ramLabel}
          t={t}
        />
        <LimitSelect
          label={t('Limit CPU')}
          value={cpu}
          onChange={setCpu}
          presets={CPU_PRESETS}
          format={(value) => `${value}%`}
          t={t}
        />
      </div>
      <p className="mt-3 text-[13px] text-[#71717a]">
        {quota.unlimited
          ? t('Kuota owner ini tidak dibatasi.')
          : t('Sisa kuota: {server} server, RAM {ram} MB, CPU {cpu}%.', {
              server: Math.max(quota.servers, 0),
              ram: Math.max(quota.memory, 0),
              cpu: Math.max(quota.cpu, 0),
            })}
      </p>
      <p className="mt-1 text-[13px] text-[#71717a]">
        {t('Port dialokasikan otomatis dan tersedia sebagai env PORT di server.')}
      </p>
      {error && <p className="mt-3 text-sm text-[#f51313]">{error}</p>}
      <button
        type="submit"
        disabled={submitting || !selectedEgg}
        className="mt-5 flex w-full items-center justify-center gap-1.5 rounded-full bg-white px-4 py-2.5 sm:w-auto sm:py-2 text-sm font-medium text-black transition-colors hover:bg-white/85 disabled:cursor-not-allowed disabled:opacity-50 disabled:hover:bg-white"
      >
        {submitting && <LoaderCircle size={15} strokeWidth={1.75} className="animate-spin" />}
        {t('Buat server')}
      </button>
    </form>
  )
}
