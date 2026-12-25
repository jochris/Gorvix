import { ArrowLeft, Check, LoaderCircle, Play, RotateCcw, Square, Trash2 } from 'lucide-react'
import { useEffect, useRef, useState } from 'react'
import BackupManager from '../components/BackupManager'
import CloneServerButton from '../components/CloneServerButton'
import Console from '../components/Console'
import DatabaseManager from '../components/DatabaseManager'
import FileManager from '../components/FileManager'
import Layout from '../components/Layout'
import ScheduleManager from '../components/ScheduleManager'
import SubuserManager from '../components/SubuserManager'
import type { Page } from '../components/Sidebar'
import { LABEL_CLASS, StatusDot, formatUptime, statusLabel } from '../components/ui'
import {
  ApiError,
  deleteServer,
  fetchServer,
  serverAction,
  serverCanClone,
  serverHasPermission,
  type GorvixServer,
  type User,
} from '../lib/api'

export type ServerTab = 'console' | 'files' | 'backup' | 'schedule' | 'database' | 'subuser'

interface ServerDetailProps {
  user: User
  serverId: string
  initialTab?: ServerTab
  onNavigate: (page: Page) => void
  onLogout: () => Promise<void>
  onBack: () => void
  /** Pindah ke detail server lain (hasil duplikat). */
  onOpenServer?: (id: string) => void
}

export default function ServerDetail({
  user,
  serverId,
  initialTab = 'console',
  onNavigate,
  onLogout,
  onBack,
  onOpenServer,
}: ServerDetailProps) {
  const [server, setServer] = useState<GorvixServer | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState<string | null>(null)
  const [notice, setNotice] = useState<string | null>(null)
  const [tab, setTab] = useState<ServerTab>(initialTab)
  const tabBarRef = useRef<HTMLDivElement>(null)

  // Tab yang boleh dibuka user ini; subuser selalu tampil biar dia bisa
  // lihat permission-nya sendiri. Sebelum server termuat anggap semua boleh.
  const visibleTabs: Array<[ServerTab, string]> = !server
    ? [
        ['console', 'Console'],
        ['files', 'Files'],
        ['backup', 'Backup'],
        ['schedule', 'Schedule'],
        ['database', 'Database'],
        ['subuser', 'Subuser'],
      ]
    : [
        ...(serverHasPermission(server, 'console.view')
          ? [['console', 'Console'] as [ServerTab, string]]
          : []),
        ...(serverHasPermission(server, 'files.read') ||
        serverHasPermission(server, 'files.write')
          ? [['files', 'Files'] as [ServerTab, string]]
          : []),
        ...(serverHasPermission(server, 'backup')
          ? [['backup', 'Backup'] as [ServerTab, string]]
          : []),
        ...(serverHasPermission(server, 'schedule')
          ? [['schedule', 'Schedule'] as [ServerTab, string]]
          : []),
        ...(serverHasPermission(server, 'database')
          ? [['database', 'Database'] as [ServerTab, string]]
          : []),
        ['subuser', 'Subuser'] as [ServerTab, string],
      ]
  // Tab awal / tab aktif yang tidak diizinkan jatuh ke tab pertama yang boleh.
  const effectiveTab: ServerTab = visibleTabs.some(([value]) => value === tab)
    ? tab
    : visibleTabs[0][0]

  // Tab aktif (mis. Files dari dock mobile) selalu kelihatan walau tab bar-nya scroll.
  useEffect(() => {
    tabBarRef.current
      ?.querySelector('[aria-selected="true"]')
      ?.scrollIntoView({ block: 'nearest', inline: 'nearest' })
  }, [effectiveTab])

  useEffect(() => {
    window.localStorage.setItem('gorvix:lastServerId', serverId)
  }, [serverId])

  useEffect(() => {
    let cancelled = false
    async function load() {
      try {
        const data = await fetchServer(serverId)
        if (!cancelled) setServer(data)
      } catch (err) {
        if (!cancelled) {
          setError(err instanceof ApiError ? err.message : 'Gagal memuat server.')
        }
      }
    }
    void load()
    const timer = setInterval(() => void load(), 3000)
    return () => {
      cancelled = true
      clearInterval(timer)
    }
  }, [serverId])

  async function act(action: 'start' | 'stop' | 'restart') {
    if (busy) return
    setBusy(action)
    setError(null)
    try {
      setServer(await serverAction(serverId, action))
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Aksi gagal, coba lagi.')
    } finally {
      setBusy(null)
    }
  }

  async function remove() {
    if (busy || !server) return
    if (!window.confirm(`Hapus server "${server.name}"? File server ikut terhapus.`)) return
    setBusy('delete')
    setError(null)
    try {
      await deleteServer(serverId)
      if (window.localStorage.getItem('gorvix:lastServerId') === serverId) {
        window.localStorage.removeItem('gorvix:lastServerId')
      }
      onBack()
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Gagal menghapus server.')
      setBusy(null)
    }
  }

  function handleCloned(cloned: GorvixServer | null) {
    setError(null)
    if (cloned?.id && onOpenServer) {
      onOpenServer(cloned.id)
      return
    }
    setNotice(
      cloned?.name
        ? `Server berhasil diduplikat sebagai "${cloned.name}".`
        : 'Server berhasil diduplikat. Salinannya ada di daftar server.',
    )
  }

  const running = server?.status === 'running'

  return (
    <Layout user={user} page="servers" title="Servers" onNavigate={onNavigate} onLogout={onLogout} filesActive={effectiveTab === 'files'} onOpenFiles={() => setTab('files')} activeServerTab={effectiveTab} onOpenServerTab={setTab}>
      <button
        type="button"
        onClick={onBack}
        className="flex items-center gap-1.5 text-sm text-[#a1a1aa] transition-colors hover:text-[#ededed]"
      >
        <ArrowLeft size={15} strokeWidth={1.75} />
        Semua server
      </button>

      {error && (
        <p className="mt-4 rounded-xl border border-[#f51313]/40 bg-white/[0.02] px-4 py-3 text-[13px] text-[#ededed]">
          {error}
        </p>
      )}

      {notice && (
        <p className="mt-4 flex items-center gap-2 text-sm text-[#ededed]">
          <Check size={15} strokeWidth={1.75} className="shrink-0 text-emerald-400" />
          <span className="min-w-0 break-words">{notice}</span>
        </p>
      )}

      {!server ? (
        <div className="mt-10 flex justify-center">
          <LoaderCircle size={20} strokeWidth={1.75} className="animate-spin text-[#71717a]" />
        </div>
      ) : (
        <>
          <div className="mt-4 flex flex-wrap items-end justify-between gap-3">
            <div className="min-w-0 max-w-full">
              <p className={LABEL_CLASS}>
                {server.egg} · {server.runtime_mode === 'docker' ? 'Docker' : 'Proses'}
              </p>
              <h1 className="mt-2 flex min-w-0 flex-wrap items-center gap-x-3 gap-y-1.5 break-words text-xl sm:text-2xl font-medium tracking-tight text-[#ededed]">
                <StatusDot status={server.status} />
                <span className="min-w-0 break-words">{server.name}</span>
                {server.access_role === 'subuser' && (
                  <span className="shrink-0 rounded-full border border-amber-400/40 px-2 py-0.5 text-[11px] font-medium text-amber-400">
                    Subuser
                  </span>
                )}
              </h1>
              <p className="mt-1.5 break-words text-sm text-[#a1a1aa]">
                {statusLabel(server.status)}
                {server.usage && ` · jalan ${formatUptime(server.usage.uptime_seconds)}`}
                {server.access_role === 'subuser' &&
                  server.owner_email &&
                  ` · owner ${server.owner_email}`}
              </p>
            </div>
            <div className="grid w-full grid-cols-2 gap-2 sm:flex sm:w-auto sm:flex-wrap">
              {serverHasPermission(server, 'power.start') && (
              <button
                type="button"
                disabled={running || busy !== null}
                onClick={() => void act('start')}
                className="flex items-center justify-center gap-1.5 rounded-full border border-white px-3 py-2.5 sm:px-4 sm:py-2 text-sm font-medium text-white transition-colors hover:bg-white hover:text-black disabled:cursor-not-allowed disabled:opacity-40 disabled:hover:bg-transparent disabled:hover:text-white"
              >
                {busy === 'start' ? (
                  <LoaderCircle size={15} strokeWidth={1.75} className="animate-spin" />
                ) : (
                  <Play size={15} strokeWidth={1.75} />
                )}
                Start
              </button>
              )}
              {serverHasPermission(server, 'power.restart') && (
              <button
                type="button"
                disabled={!running || busy !== null}
                onClick={() => void act('restart')}
                className="flex items-center justify-center gap-1.5 rounded-full border border-white/20 px-3 py-2.5 sm:px-4 sm:py-2 text-sm font-medium text-[#ededed] transition-colors hover:border-white/40 disabled:cursor-not-allowed disabled:opacity-40"
              >
                {busy === 'restart' ? (
                  <LoaderCircle size={15} strokeWidth={1.75} className="animate-spin" />
                ) : (
                  <RotateCcw size={15} strokeWidth={1.75} />
                )}
                Restart
              </button>
              )}
              {serverHasPermission(server, 'power.stop') && (
              <button
                type="button"
                disabled={!running || busy !== null}
                onClick={() => void act('stop')}
                className="flex items-center justify-center gap-1.5 rounded-full border border-white/20 px-3 py-2.5 sm:px-4 sm:py-2 text-sm font-medium text-[#ededed] transition-colors hover:border-white/40 disabled:cursor-not-allowed disabled:opacity-40"
              >
                {busy === 'stop' ? (
                  <LoaderCircle size={15} strokeWidth={1.75} className="animate-spin" />
                ) : (
                  <Square size={15} strokeWidth={1.75} />
                )}
                Stop
              </button>
              )}
              {serverCanClone(server) && (
              <CloneServerButton
                server={server}
                disabled={busy !== null}
                onCloned={handleCloned}
                className="flex items-center justify-center gap-1.5 rounded-full border border-white/20 px-3 py-2.5 sm:px-4 sm:py-2 text-sm font-medium text-[#ededed] transition-colors hover:border-white/40 disabled:cursor-not-allowed disabled:opacity-40"
              />
              )}
              {server.access_role !== 'subuser' && (
              <button
                type="button"
                disabled={busy !== null}
                onClick={() => void remove()}
                className="flex items-center justify-center gap-1.5 rounded-full border border-[#f51313]/50 px-3 py-2.5 sm:px-4 sm:py-2 text-sm font-medium text-[#ededed] transition-colors hover:border-[#f51313] disabled:cursor-not-allowed disabled:opacity-40"
              >
                {busy === 'delete' ? (
                  <LoaderCircle size={15} strokeWidth={1.75} className="animate-spin" />
                ) : (
                  <Trash2 size={15} strokeWidth={1.75} />
                )}
                Hapus
              </button>
              )}
            </div>
          </div>

          <section className="mt-6 grid grid-cols-1 gap-3 sm:grid-cols-3" aria-label="Resource">
            <div className="min-w-0 rounded-2xl border border-white/10 bg-white/[0.02] p-4 sm:p-5">
              <p className={LABEL_CLASS}>RAM</p>
              <p className="mt-3 font-mono text-2xl font-medium text-[#ededed]">
                {server.usage ? `${server.usage.memory_mb.toFixed(0)} MB` : '—'}
              </p>
              <p className="mt-1.5 text-[13px] text-[#a1a1aa]">Limit {server.memory_limit_mb} MB</p>
            </div>
            <div className="min-w-0 rounded-2xl border border-white/10 bg-white/[0.02] p-4 sm:p-5">
              <p className={LABEL_CLASS}>CPU</p>
              <p className="mt-3 font-mono text-2xl font-medium text-[#ededed]">
                {server.usage ? `${server.usage.cpu_percent.toFixed(0)}%` : '—'}
              </p>
              <p className="mt-1.5 text-[13px] text-[#a1a1aa]">Limit {server.cpu_limit_percent}%</p>
            </div>
            <div className="min-w-0 rounded-2xl border border-white/10 bg-white/[0.02] p-4 sm:p-5">
              <p className={LABEL_CLASS}>Port</p>
              <p className="mt-3 font-mono text-2xl font-medium text-[#ededed]">{server.port}</p>
              <p className="mt-1.5 text-[13px] text-[#a1a1aa]">Env PORT di server</p>
            </div>
          </section>

          <section className="mt-3 rounded-2xl border border-white/10 bg-white/[0.02] p-4 sm:p-6">
            <p className={LABEL_CLASS}>Detail</p>
            <dl className="mt-4 grid grid-cols-1 gap-x-6 gap-y-4 sm:grid-cols-2">
              <div className="min-w-0">
                <dt className={LABEL_CLASS}>Startup command</dt>
                <dd className="mt-1.5 break-all font-mono text-sm text-[#ededed]">
                  {server.startup_command}
                </dd>
              </div>
              <div>
                <dt className={LABEL_CLASS}>PID</dt>
                <dd className="mt-1.5 font-mono text-sm text-[#ededed]">
                  {server.pid || '—'}
                </dd>
              </div>
              <div className="min-w-0 sm:col-span-2">
                <dt className={LABEL_CLASS}>Folder server</dt>
                <dd className="mt-1.5 break-all font-mono text-sm text-[#ededed]">
                  {server.workdir}
                </dd>
              </div>
            </dl>
          </section>

          <div
            ref={tabBarRef}
            className="mt-6 flex max-w-full gap-2 overflow-x-auto pb-1 [-ms-overflow-style:none] [scrollbar-width:none] [&::-webkit-scrollbar]:hidden"
            role="tablist"
            aria-label="Console, files, backup, schedule, database, dan subuser"
          >
            {visibleTabs.map(([value, label]) => (
              <button
                key={value}
                type="button"
                role="tab"
                aria-selected={effectiveTab === value}
                onClick={() => setTab(value)}
                className={`shrink-0 whitespace-nowrap rounded-full border px-4 py-1.5 text-sm font-medium transition-colors ${
                  effectiveTab === value
                    ? 'border-white bg-white text-black'
                    : 'border-white/20 text-[#ededed] hover:border-white/40'
                }`}
              >
                {label}
              </button>
            ))}
          </div>

          {effectiveTab === 'console' && (
            <Console
              serverId={server.id}
              status={server.status}
              runtimeMode={server.runtime_mode}
              canCommand={serverHasPermission(server, 'console.command')}
            />
          )}
          {effectiveTab === 'files' && (
            <FileManager
              serverId={server.id}
              canWrite={serverHasPermission(server, 'files.write')}
            />
          )}
          {effectiveTab === 'backup' && (
            <BackupManager serverId={server.id} status={server.status} />
          )}
          {effectiveTab === 'schedule' && <ScheduleManager serverId={server.id} />}
          {effectiveTab === 'database' && <DatabaseManager serverId={server.id} />}
          {effectiveTab === 'subuser' && <SubuserManager serverId={server.id} />}
        </>
      )}
    </Layout>
  )
}
