import { ArrowLeft, Check, LoaderCircle } from 'lucide-react'
import { useCallback, useEffect, useRef, useState } from 'react'
import BackupManager from '../components/BackupManager'
import { CloneServerDialog } from '../components/CloneServerButton'
import { PowerGroup, ServerMenu, type PowerAction } from '../components/ServerActions'
import Console from '../components/Console'
import DatabaseManager from '../components/DatabaseManager'
import FileManager from '../components/FileManager'
import Layout from '../components/Layout'
import ScheduleManager from '../components/ScheduleManager'
import ServerSettings from '../components/ServerSettings'
import ServerUsagePanel, { type UsagePoint } from '../components/ServerUsagePanel'
import SubuserManager from '../components/SubuserManager'
import type { Page } from '../components/Sidebar'
import { LABEL_CLASS, StatusDot, statusLabel } from '../components/ui'
import {
  ApiError,
  deleteServer,
  fetchServer,
  serverAction,
  serverHasPermission,
  type GorvixServer,
  type User,
} from '../lib/api'
import { useI18n } from '../lib/i18n'

export type ServerTab = 'console' | 'files' | 'backup' | 'schedule' | 'database' | 'subuser' | 'settings'

interface ServerDetailProps {
  user: User
  serverId: string
  initialTab?: ServerTab
  onNavigate: (page: Page) => void
  onLogout: () => Promise<void>
  onBack: () => void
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
  const { t } = useI18n()
  const [server, setServer] = useState<GorvixServer | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState<string | null>(null)
  const [notice, setNotice] = useState<string | null>(null)
  const [tab, setTab] = useState<ServerTab>(initialTab)
  const [cloneOpen, setCloneOpen] = useState(false)
  const [usageHistory, setUsageHistory] = useState<UsagePoint[]>([])
  const tabBarRef = useRef<HTMLDivElement>(null)
  const loadSeqRef = useRef(0)

  const visibleTabs: Array<[ServerTab, string]> = !server
    ? [
        ['console', t('Console')],
        ['files', t('Files')],
        ['backup', t('Backup')],
        ['schedule', t('Schedule')],
        ['database', t('Database')],
        ['subuser', t('Subuser')],
        ['settings', t('Settings')],
      ]
    : [
        ...(serverHasPermission(server, 'console.view')
          ? [['console', t('Console')] as [ServerTab, string]]
          : []),
        ...(serverHasPermission(server, 'files.read') ||
        serverHasPermission(server, 'files.write')
          ? [['files', t('Files')] as [ServerTab, string]]
          : []),
        ...(serverHasPermission(server, 'backup')
          ? [['backup', t('Backup')] as [ServerTab, string]]
          : []),
        ...(serverHasPermission(server, 'schedule')
          ? [['schedule', t('Schedule')] as [ServerTab, string]]
          : []),
        ...(serverHasPermission(server, 'database')
          ? [['database', t('Database')] as [ServerTab, string]]
          : []),
        ['subuser', t('Subuser')] as [ServerTab, string],
        ...(server.access_role !== 'subuser'
          ? [['settings', t('Settings')] as [ServerTab, string]]
          : []),
      ]
  const effectiveTab: ServerTab = visibleTabs.some(([value]) => value === tab)
    ? tab
    : visibleTabs[0][0]

  useEffect(() => {
    tabBarRef.current
      ?.querySelector('[aria-selected="true"]')
      ?.scrollIntoView({ block: 'nearest', inline: 'nearest' })
  }, [effectiveTab])

  useEffect(() => {
    window.localStorage.setItem('gorvix:lastServerId', serverId)
  }, [serverId])

  const load = useCallback(async () => {
    const seq = ++loadSeqRef.current
    try {
      const data = await fetchServer(serverId)
      if (seq !== loadSeqRef.current) return
      setServer(data)
      const point: UsagePoint =
        data.status === 'running' && data.usage
          ? { cpu: data.usage.cpu_percent, memory: data.usage.memory_mb }
          : { cpu: 0, memory: 0 }
      setUsageHistory((prev) => [...prev, point].slice(-60))
    } catch (err) {
      if (seq === loadSeqRef.current) {
        setError(err instanceof ApiError ? err.message : t('Gagal memuat server.'))
      }
    }
  }, [serverId, t])

  useEffect(() => {
    setUsageHistory([])
    void load()
    const timer = setInterval(() => void load(), 2000)
    const onVisible = () => {
      if (document.visibilityState === 'visible') void load()
    }
    document.addEventListener('visibilitychange', onVisible)
    window.addEventListener('focus', onVisible)
    return () => {
      loadSeqRef.current++
      clearInterval(timer)
      document.removeEventListener('visibilitychange', onVisible)
      window.removeEventListener('focus', onVisible)
    }
  }, [load])

  async function act(action: PowerAction) {
    if (busy) return
    setBusy(action)
    setError(null)
    try {
      setServer(await serverAction(serverId, action))
    } catch (err) {
      setError(err instanceof ApiError ? err.message : t('Aksi gagal, coba lagi.'))
      if (
        err instanceof ApiError &&
        (err.status === 409 || /sudah berjalan|already running|tidak berjalan|not running/i.test(err.message))
      ) {
        await load()
      }
    } finally {
      setBusy(null)
    }
  }

  async function remove() {
    if (busy || !server) return
    if (!window.confirm(t('Hapus server "{nama}"? File server ikut terhapus.', { nama: server.name }))) return
    setBusy('delete')
    setError(null)
    try {
      await deleteServer(serverId)
      if (window.localStorage.getItem('gorvix:lastServerId') === serverId) {
        window.localStorage.removeItem('gorvix:lastServerId')
      }
      onBack()
    } catch (err) {
      setError(err instanceof ApiError ? err.message : t('Gagal menghapus server.'))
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
        ? t('Server berhasil diduplikat sebagai "{nama}".', { nama: cloned.name })
        : t('Server berhasil diduplikat. Salinannya ada di daftar server.'),
    )
  }

  return (
    <Layout user={user} page="servers" title={t('Servers')} onNavigate={onNavigate} onLogout={onLogout} filesActive={effectiveTab === 'files'} onOpenFiles={() => setTab('files')} activeServerTab={effectiveTab} onOpenServerTab={setTab}>
      <button
        type="button"
        onClick={onBack}
        className="flex items-center gap-1 text-[13px] leading-5 text-[#a1a1aa] transition-colors hover:text-[#ededed] sm:gap-1.5 sm:text-sm"
      >
        <ArrowLeft size={15} strokeWidth={1.75} />
        {t('Semua server')}
      </button>

      {error && (
        <p className="mt-3 rounded-xl border border-[#f51313]/40 bg-white/[0.02] px-3 py-2.5 text-[13px] text-[#ededed] sm:mt-4 sm:px-4 sm:py-3">
          {error}
        </p>
      )}

      {notice && (
        <p className="mt-3 flex items-center gap-2 text-sm text-[#ededed] sm:mt-4">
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
          <div className="mt-3 flex flex-wrap items-center gap-x-2 gap-y-2 rounded-2xl border border-white/10 bg-white/[0.02] px-3 py-2.5 sm:mt-4 sm:gap-x-3 sm:gap-y-3 sm:px-4 sm:py-3">
            <div className="flex min-w-0 flex-1 basis-44 items-baseline gap-2 sm:block">
              <h1 className="flex min-w-0 items-center gap-2 text-[16px] font-medium tracking-tight text-[#ededed] sm:gap-2.5 sm:text-xl">
                <StatusDot status={server.status} />
                <span className="min-w-0 truncate">{server.name}</span>
                {server.access_role === 'subuser' && (
                  <span className="shrink-0 rounded-full border border-amber-400/40 px-2 py-0.5 text-[11px] font-medium text-amber-400">
                    {t('Subuser')}
                  </span>
                )}
              </h1>
              <p className="min-w-0 truncate text-xs leading-5 text-[#a1a1aa] sm:mt-0.5 sm:pl-[1.125rem] sm:text-[13px]">
                {statusLabel(server.status, t)}
                {server.access_role === 'subuser' && server.owner_email && (
                  <>
                    {' · '}
                    {t('owner')} {server.owner_email}
                  </>
                )}
              </p>
            </div>
            <div className="ml-auto flex shrink-0 items-center gap-1">
              <PowerGroup
                server={server}
                labeled
                busyAction={
                  busy === 'start' || busy === 'restart' || busy === 'stop' ? busy : null
                }
                onAction={(action) => void act(action)}
              />
              <ServerMenu
                server={server}
                busy={busy !== null}
                canClone={user.role === 'admin'}
                onClone={() => setCloneOpen(true)}
                onDelete={() => void remove()}
              />
            </div>
          </div>

          <details className="group mt-2 rounded-2xl border border-white/10 bg-white/[0.02] px-3 py-1 sm:mt-3 sm:px-4 sm:py-2.5">
            <summary className="flex min-h-9 cursor-pointer list-none items-center text-[13px] font-medium text-[#a1a1aa] transition-colors hover:text-[#ededed] [&::-webkit-details-marker]:hidden sm:min-h-0">
              {t('Detail teknis')}
            </summary>
            <dl className="mt-2 grid grid-cols-1 gap-x-6 gap-y-2 pb-1 sm:mt-3 sm:grid-cols-2 sm:gap-y-3">
              <div className="min-w-0">
                <dt className={LABEL_CLASS}>{t('Startup command')}</dt>
                <dd className="mt-1 break-all font-mono text-[13px] text-[#ededed]">
                  {server.startup_command}
                </dd>
              </div>
              <div>
                <dt className={LABEL_CLASS}>{t('PID')}</dt>
                <dd className="mt-1 font-mono text-[13px] text-[#ededed]">
                  {server.pid || '-'}
                </dd>
              </div>
              <div className="min-w-0 sm:col-span-2">
                <dt className={LABEL_CLASS}>{t('Folder server')}</dt>
                <dd className="mt-1 break-all font-mono text-[13px] text-[#ededed]">
                  {server.workdir}
                </dd>
              </div>
            </dl>
          </details>

          <div
            ref={tabBarRef}
            className="mt-3 flex max-w-full gap-0.5 overflow-x-auto border-b border-white/10 [-ms-overflow-style:none] [scrollbar-width:none] sm:mt-5 sm:gap-1 [&::-webkit-scrollbar]:hidden"
            role="tablist"
            aria-label={t('Console, files, backup, schedule, database, subuser, dan settings')}
          >
            {visibleTabs.map(([value, label]) => (
              <button
                key={value}
                type="button"
                role="tab"
                aria-selected={effectiveTab === value}
                onClick={() => setTab(value)}
                className={`-mb-px shrink-0 whitespace-nowrap border-b-2 px-2.5 py-2 text-[13px] font-medium transition-colors sm:px-4 sm:py-2.5 sm:text-sm ${
                  effectiveTab === value
                    ? 'border-white text-[#ededed]'
                    : 'border-transparent text-[#a1a1aa] hover:border-white/20 hover:text-[#ededed]'
                }`}
              >
                {label}
              </button>
            ))}
          </div>

          {effectiveTab === 'console' && (
            <>
              <Console
                serverId={server.id}
                status={server.status}
                runtimeMode={server.runtime_mode}
                canCommand={serverHasPermission(server, 'console.command')}
              />
              <ServerUsagePanel server={server} history={usageHistory} />
            </>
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
          {effectiveTab === 'settings' && (
            <ServerSettings server={server} onSaved={setServer} />
          )}
          <CloneServerDialog
            server={user.role === 'admin' && cloneOpen ? server : null}
            onClose={() => setCloneOpen(false)}
            onCloned={handleCloned}
          />
        </>
      )}
    </Layout>
  )
}
