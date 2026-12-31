import { ArrowLeft, Check } from 'lucide-react'
import { useCallback, useEffect, useRef, useState } from 'react'
import Backups from '../components/Backups'
import { CloneDialog } from '../components/Clone'
import { ConsolePowerBar, PowerGroup, ServerMenu, type PowerAction } from '../components/Actions'
import Console from '../components/Console'
import Databases from '../components/Databases'
import Files from '../components/Files'
import Layout from '../components/Layout'
import Schedules from '../components/Schedules'
import Settings from '../components/Settings'
import Usage, { type UsagePoint } from '../components/Usage'
import Subusers from '../components/Subusers'
import type { Page } from '../components/Sidebar'
import { LABEL_CLASS, StatusDot, statusLabel, ListSkeleton } from '../components/ui'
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
import { useDialog } from '../components/Dialog'

export type ServerTab = 'console' | 'files' | 'backup' | 'schedule' | 'database' | 'subuser' | 'settings'

interface ServerDetailProps {
  user: User
  serverId: string
  tab: ServerTab
  onTabChange: (tab: ServerTab) => void
  onNavigate: (page: Page) => void
  onLogout: () => Promise<void>
  onBack: () => void
  onDeleted?: () => void
  onOpenServer?: (id: string) => void
}

export default function ServerDetail({
  user,
  serverId,
  tab,
  onTabChange,
  onNavigate,
  onLogout,
  onBack,
  onDeleted,
  onOpenServer,
}: ServerDetailProps) {
  const { t } = useI18n()
  const dialog = useDialog()
  const [server, setServer] = useState<GorvixServer | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState<string | null>(null)
  const [notice, setNotice] = useState<string | null>(null)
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

  const load = useCallback(async () => {
    const seq = ++loadSeqRef.current
    try {
      const data = await fetchServer(serverId)
      if (seq !== loadSeqRef.current) return
      setServer(data)
      const point: UsagePoint =
        data.status === 'running' && data.usage
          ? {
              cpu: data.usage.cpu_percent,
              memory: data.usage.memory_mb,
              rx: data.usage.network_rx_bytes ?? 0,
              tx: data.usage.network_tx_bytes ?? 0,
              at: Date.now(),
            }
          : { cpu: 0, memory: 0, rx: 0, tx: 0, at: Date.now() }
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
    if (!await dialog.confirm(t('Hapus server "{nama}"? File server ikut terhapus.', { nama: server.name }))) return
    setBusy('delete')
    setError(null)
    try {
      await deleteServer(serverId)
      if (onDeleted) onDeleted()
      else onBack()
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

  const detailsBlock = server ? (
          <details className="group mt-2 rounded-2xl bg-white/[0.035] px-3 py-1 sm:mt-3 sm:px-4 sm:py-2.5">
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
  ) : null

  return (
    <Layout user={user} page="servers" title={t('Servers')} onNavigate={onNavigate} onLogout={onLogout} filesActive={effectiveTab === 'files'} onOpenFiles={() => onTabChange('files')} activeServerTab={effectiveTab} onOpenServerTab={onTabChange}>
      {effectiveTab !== 'console' && (
        <button
          type="button"
          onClick={onBack}
          className="flex items-center gap-1 text-[13px] leading-5 text-[#a1a1aa] transition-colors hover:text-[#ededed] sm:gap-1.5 sm:text-sm"
        >
          <ArrowLeft size={15} strokeWidth={1.75} />
          {t('Semua server')}
        </button>
      )}

      {error && (
        <p className="mt-3 rounded-2xl bg-[#f51313]/10 px-3 py-2.5 text-[13px] text-[#ededed] sm:mt-4 sm:px-4 sm:py-3">
          {error}
        </p>
      )}

      {notice && (
        <p className="mt-3 flex items-center gap-2 text-sm text-[#ededed] sm:mt-4">
          <Check size={15} strokeWidth={1.75} className="shrink-0 text-[#00fa9a]" />
          <span className="min-w-0 break-words">{notice}</span>
        </p>
      )}

      {!server ? (
        <ListSkeleton rows={3} />
      ) : (
        <>
          {effectiveTab === 'console' ? (
            <div>
              <div className="flex min-w-0 items-center justify-between gap-3">
                <p className="min-w-0 truncate text-[11px] text-[#71717a]">
                  {t('Panel')} <span className="text-[#52525b]">/</span>{' '}
                  <span className="text-[#a1a1aa]">{server.name}</span>{' '}
                  <span className="text-[#52525b]">/</span> {t('Console')}
                </p>
                <div className="flex shrink-0 items-center gap-1">
                  <button
                    type="button"
                    onClick={onBack}
                    className="flex items-center gap-1 rounded-md bg-white px-2.5 py-1 text-[11px] font-medium text-black transition-colors hover:bg-white/85"
                  >
                    <ArrowLeft size={12} strokeWidth={2} />
                    {t('Semua server')}
                  </button>
                  <ServerMenu
                    server={server}
                    busy={busy !== null}
                    canClone={user.role === 'admin'}
                    onClone={() => setCloneOpen(true)}
                    onDelete={() => void remove()}
                  />
                </div>
              </div>
              <p className="mt-4 text-[10px] font-medium uppercase tracking-[0.14em] text-[#71717a]">
                {server.egg} <span className="text-[#52525b]">·</span> Port :{server.port}
              </p>
              <h1 className="mt-0.5 flex min-w-0 items-center gap-2 text-xl font-semibold tracking-tight text-[#ededed]">
                <span className="min-w-0 truncate">{server.name}</span>
                {server.access_role === 'subuser' && (
                  <span className="shrink-0 rounded-full bg-amber-400/10 px-2 py-0.5 text-[11px] font-medium text-amber-400">
                    {t('Subuser')}
                  </span>
                )}
              </h1>
              {server.access_role === 'subuser' && server.owner_email && (
                <p className="mt-0.5 text-xs text-[#a1a1aa]">
                  {t('owner')} {server.owner_email}
                </p>
              )}
            </div>
          ) : (
          <div className="mt-3 flex flex-wrap items-center gap-x-2 gap-y-2.5 rounded-2xl bg-white/[0.035] px-3 py-2.5 sm:mt-4 sm:flex-nowrap sm:gap-x-3 sm:px-4 sm:py-3">
            <div className="order-1 flex min-w-0 flex-1 items-baseline gap-2 sm:block">
              <h1 className="flex min-w-0 items-center gap-2 text-[16px] font-medium tracking-tight text-[#ededed] sm:gap-2.5 sm:text-xl">
                <StatusDot status={server.status} />
                <span className="min-w-0 truncate">{server.name}</span>
                {server.access_role === 'subuser' && (
                  <span className="shrink-0 rounded-full bg-amber-400/10 px-2 py-0.5 text-[11px] font-medium text-amber-400">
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
            <div className="order-3 w-full sm:order-2 sm:ml-auto sm:w-auto">
              <PowerGroup
                server={server}
                labeled
                busyAction={
                  busy === 'start' || busy === 'restart' || busy === 'stop' ? busy : null
                }
                onAction={(action) => void act(action)}
              />
            </div>
            <div className="order-2 shrink-0 sm:order-3">
              <ServerMenu
                server={server}
                busy={busy !== null}
                canClone={user.role === 'admin'}
                onClone={() => setCloneOpen(true)}
                onDelete={() => void remove()}
              />
            </div>
          </div>

          )}

          {effectiveTab !== 'console' && (
          <details className="group mt-2 rounded-2xl bg-white/[0.035] px-3 py-1 sm:mt-3 sm:px-4 sm:py-2.5">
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
          )}

          <div
            ref={tabBarRef}
            className="mt-3 flex max-w-full gap-1 overflow-x-auto rounded-full bg-white/[0.03] p-1 [-ms-overflow-style:none] [scrollbar-width:none] sm:mt-5 [&::-webkit-scrollbar]:hidden"
            role="tablist"
            aria-label={t('Console, files, backup, schedule, database, subuser, dan settings')}
          >
            {visibleTabs.map(([value, label]) => (
              <button
                key={value}
                type="button"
                role="tab"
                aria-selected={effectiveTab === value}
                onClick={() => onTabChange(value)}
                className={`shrink-0 whitespace-nowrap rounded-full px-3 py-1.5 text-[13px] font-medium transition-colors sm:px-4 sm:py-2 sm:text-sm ${
                  effectiveTab === value
                    ? 'bg-white/[0.09] text-[#ededed]'
                    : 'text-[#a1a1aa] hover:bg-white/[0.05] hover:text-[#ededed]'
                }`}
              >
                {label}
              </button>
            ))}
          </div>

          {effectiveTab === 'console' && (
            <>
              <div className="mt-3">
                <ConsolePowerBar
                  server={server}
                  busyAction={
                    busy === 'start' || busy === 'restart' || busy === 'stop' || busy === 'kill'
                      ? busy
                      : null
                  }
                  onAction={(action) => void act(action)}
                />
              </div>
              <Console
                key={server.id}
                serverId={server.id}
                status={server.status}
                runtimeMode={server.runtime_mode}
                canCommand={serverHasPermission(server, 'console.command')}
              />
              <Usage server={server} history={usageHistory} />
              <div className="mt-2">{detailsBlock}</div>
            </>
          )}
          {effectiveTab === 'files' && (
            <Files
              serverId={server.id}
              canWrite={serverHasPermission(server, 'files.write')}
            />
          )}
          {effectiveTab === 'backup' && (
            <Backups serverId={server.id} status={server.status} />
          )}
          {effectiveTab === 'schedule' && <Schedules serverId={server.id} />}
          {effectiveTab === 'database' && <Databases serverId={server.id} />}
          {effectiveTab === 'subuser' && <Subusers serverId={server.id} />}
          {effectiveTab === 'settings' && (
            <Settings server={server} onSaved={setServer} />
          )}
          <CloneDialog
            server={user.role === 'admin' && cloneOpen ? server : null}
            onClose={() => setCloneOpen(false)}
            onCloned={handleCloned}
          />
        </>
      )}
    </Layout>
  )
}
