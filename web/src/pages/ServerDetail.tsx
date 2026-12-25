import { ArrowLeft, Check, LoaderCircle } from 'lucide-react'
import { useEffect, useRef, useState } from 'react'
import BackupManager from '../components/BackupManager'
import { CloneServerDialog } from '../components/CloneServerButton'
import { PowerGroup, ServerMenu, type PowerAction } from '../components/ServerActions'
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
  serverHasPermission,
  type GorvixServer,
  type User,
} from '../lib/api'
import { useI18n } from '../lib/i18n'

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
  const { t } = useI18n()
  const [server, setServer] = useState<GorvixServer | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState<string | null>(null)
  const [notice, setNotice] = useState<string | null>(null)
  const [tab, setTab] = useState<ServerTab>(initialTab)
  const [cloneOpen, setCloneOpen] = useState(false)
  const tabBarRef = useRef<HTMLDivElement>(null)

  // Tab yang boleh dibuka user ini; subuser selalu tampil biar dia bisa
  // lihat permission-nya sendiri. Sebelum server termuat anggap semua boleh.
  const visibleTabs: Array<[ServerTab, string]> = !server
    ? [
        ['console', t('Console')],
        ['files', t('Files')],
        ['backup', t('Backup')],
        ['schedule', t('Schedule')],
        ['database', t('Database')],
        ['subuser', t('Subuser')],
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
          setError(err instanceof ApiError ? err.message : t('Gagal memuat server.'))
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

  async function act(action: PowerAction) {
    if (busy) return
    setBusy(action)
    setError(null)
    try {
      setServer(await serverAction(serverId, action))
    } catch (err) {
      setError(err instanceof ApiError ? err.message : t('Aksi gagal, coba lagi.'))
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
        className="flex items-center gap-1.5 text-sm text-[#a1a1aa] transition-colors hover:text-[#ededed]"
      >
        <ArrowLeft size={15} strokeWidth={1.75} />
        {t('Semua server')}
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
          <div className="mt-4 flex flex-wrap items-center gap-x-3 gap-y-3 rounded-2xl border border-white/10 bg-white/[0.02] px-3 py-3 sm:px-4">
            <div className="min-w-0 flex-1 basis-44">
              <h1 className="flex min-w-0 items-center gap-2.5 text-lg font-medium tracking-tight text-[#ededed] sm:text-xl">
                <StatusDot status={server.status} />
                <span className="min-w-0 truncate">{server.name}</span>
                {server.access_role === 'subuser' && (
                  <span className="shrink-0 rounded-full border border-amber-400/40 px-2 py-0.5 text-[11px] font-medium text-amber-400">
                    {t('Subuser')}
                  </span>
                )}
              </h1>
              <p className="mt-0.5 truncate pl-[1.125rem] text-[13px] text-[#a1a1aa]">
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
                onClone={() => setCloneOpen(true)}
                onDelete={() => void remove()}
              />
            </div>
          </div>

          <section
            className="mt-3 grid grid-cols-3 overflow-hidden rounded-2xl border border-white/10 bg-white/[0.02] sm:grid-cols-6"
            aria-label={t('Info server')}
          >
            {(
              [
                [t('Egg'), server.egg],
                [t('Port'), `:${server.port}`],
                [
                  t('RAM'),
                  server.usage
                    ? `${server.usage.memory_mb.toFixed(0)}/${server.memory_limit_mb} MB`
                    : `—/${server.memory_limit_mb} MB`,
                ],
                [
                  t('CPU'),
                  server.usage
                    ? `${server.usage.cpu_percent.toFixed(0)}%/${server.cpu_limit_percent}%`
                    : `—/${server.cpu_limit_percent}%`,
                ],
                [
                  t('Uptime'),
                  server.usage ? formatUptime(server.usage.uptime_seconds, t) : '—',
                ],
                [t('Runtime'), server.runtime_mode === 'docker' ? t('Docker') : t('Proses')],
              ] as Array<[string, string]>
            ).map(([label, value], index) => (
              <div
                key={label}
                className={`min-w-0 px-2.5 py-2.5 sm:px-4 ${
                  index % 3 !== 0 ? 'border-l border-white/[0.06]' : ''
                } ${index >= 3 ? 'border-t border-white/[0.06] sm:border-t-0' : ''} ${
                  index === 3 ? 'sm:border-l' : ''
                }`}
              >
                <p className={LABEL_CLASS}>{label}</p>
                <p className="mt-1 truncate font-mono text-[12px] text-[#ededed] sm:text-[13px]" title={value}>
                  {value}
                </p>
              </div>
            ))}
          </section>

          <details className="group mt-3 rounded-2xl border border-white/10 bg-white/[0.02] px-3 py-2.5 sm:px-4">
            <summary className="cursor-pointer list-none text-[13px] font-medium text-[#a1a1aa] transition-colors hover:text-[#ededed] [&::-webkit-details-marker]:hidden">
              {t('Detail teknis')}
            </summary>
            <dl className="mt-3 grid grid-cols-1 gap-x-6 gap-y-3 pb-1 sm:grid-cols-2">
              <div className="min-w-0">
                <dt className={LABEL_CLASS}>{t('Startup command')}</dt>
                <dd className="mt-1 break-all font-mono text-[13px] text-[#ededed]">
                  {server.startup_command}
                </dd>
              </div>
              <div>
                <dt className={LABEL_CLASS}>{t('PID')}</dt>
                <dd className="mt-1 font-mono text-[13px] text-[#ededed]">
                  {server.pid || '—'}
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
            className="mt-5 flex max-w-full gap-1 overflow-x-auto border-b border-white/10 [-ms-overflow-style:none] [scrollbar-width:none] [&::-webkit-scrollbar]:hidden"
            role="tablist"
            aria-label={t('Console, files, backup, schedule, database, dan subuser')}
          >
            {visibleTabs.map(([value, label]) => (
              <button
                key={value}
                type="button"
                role="tab"
                aria-selected={effectiveTab === value}
                onClick={() => setTab(value)}
                className={`-mb-px shrink-0 whitespace-nowrap border-b-2 px-3 py-2.5 text-sm font-medium transition-colors sm:px-4 ${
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
          <CloneServerDialog
            server={cloneOpen ? server : null}
            onClose={() => setCloneOpen(false)}
            onCloned={handleCloned}
          />
        </>
      )}
    </Layout>
  )
}
