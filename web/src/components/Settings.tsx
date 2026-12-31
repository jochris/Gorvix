import { Check, LoaderCircle, RefreshCw } from 'lucide-react'
import { useEffect, useRef, useState } from 'react'
import {
  ApiError,
  fetchEggs,
  reinstallServer,
  updateServer,
  type Egg,
  type GorvixServer,
} from '../lib/api'
import { useI18n } from '../lib/i18n'
import { useDialog } from './Dialog'
import {
  CPU_PRESETS,
  INPUT_CLASS,
  LABEL_CLASS,
  LimitSelect,
  RAM_PRESETS,
  Select,
  ramLabel,
} from './ui'

interface SettingsProps {
  server: GorvixServer
  onSaved: (server: GorvixServer) => void
}

export default function Settings({ server, onSaved }: SettingsProps) {
  const { t } = useI18n()
  const { confirm } = useDialog()
  const [name, setName] = useState(server.name)
  const [startup, setStartup] = useState(server.startup_command)
  const [memory, setMemory] = useState(String(server.memory_limit_mb))
  const [cpu, setCpu] = useState(String(server.cpu_limit_percent))
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [saved, setSaved] = useState(false)
  const [eggs, setEggs] = useState<Egg[]>([])
  const [egg, setEgg] = useState(server.egg)
  const [wipeFiles, setWipeFiles] = useState(false)
  const [reinstalling, setReinstalling] = useState(false)
  const [reinstallError, setReinstallError] = useState<string | null>(null)
  const [reinstalled, setReinstalled] = useState(false)
  const loadedId = useRef(server.id)

  useEffect(() => {
    if (loadedId.current === server.id) return
    loadedId.current = server.id
    setName(server.name)
    setStartup(server.startup_command)
    setMemory(String(server.memory_limit_mb))
    setCpu(String(server.cpu_limit_percent))
    setError(null)
    setSaved(false)
    setEgg(server.egg)
    setWipeFiles(false)
    setReinstallError(null)
    setReinstalled(false)
  }, [server])

  useEffect(() => {
    let alive = true
    fetchEggs()
      .then((list) => {
        if (alive) setEggs(list)
      })
      .catch(() => {
        if (alive) setReinstallError(t('Gagal memuat daftar egg.'))
      })
    return () => {
      alive = false
    }
  }, [t])

  async function save() {
    if (saving) return
    const memoryMB = Number(memory)
    const cpuPercent = Number(cpu)
    if (!name.trim()) {
      setError(t('Nama server wajib diisi.'))
      return
    }
    if (!startup.trim()) {
      setError(t('Startup command wajib diisi.'))
      return
    }
    if (!Number.isInteger(memoryMB) || memoryMB <= 0) {
      setError(t('RAM limit harus lebih dari 0.'))
      return
    }
    if (!Number.isInteger(cpuPercent) || cpuPercent <= 0) {
      setError(t('CPU limit harus lebih dari 0.'))
      return
    }
    setSaving(true)
    setError(null)
    setSaved(false)
    try {
      const updated = await updateServer(server.id, {
        name: name.trim(),
        startup_command: startup.trim(),
        memory_limit_mb: memoryMB,
        cpu_limit_percent: cpuPercent,
      })
      setName(updated.name)
      setStartup(updated.startup_command)
      setMemory(String(updated.memory_limit_mb))
      setCpu(String(updated.cpu_limit_percent))
      setSaved(true)
      onSaved(updated)
    } catch (err) {
      setError(err instanceof ApiError ? err.message : t('Gagal menyimpan pengaturan server.'))
    } finally {
      setSaving(false)
    }
  }

  async function reinstall() {
    if (reinstalling) return
    if (!egg) {
      setReinstallError(t('Egg wajib dipilih.'))
      return
    }
    if (server.status === 'running') {
      setReinstallError(t('Server harus berhenti dulu sebelum reinstall.'))
      return
    }
    const message = wipeFiles
      ? t(
          'Reinstall server ini ke egg {egg} dan hapus bersih semua file server? File yang terhapus tidak bisa dikembalikan.',
          { egg },
        )
      : t(
          'Reinstall server ini ke egg {egg}? File tetap disimpan, startup command diganti ke bawaan egg baru.',
          { egg },
        )
    if (!(await confirm(message))) return
    setReinstalling(true)
    setReinstallError(null)
    setReinstalled(false)
    try {
      const updated = await reinstallServer(server.id, egg, wipeFiles)
      setName(updated.name)
      setStartup(updated.startup_command)
      setMemory(String(updated.memory_limit_mb))
      setCpu(String(updated.cpu_limit_percent))
      setEgg(updated.egg)
      setWipeFiles(false)
      setReinstalled(true)
      onSaved(updated)
    } catch (err) {
      setReinstallError(
        err instanceof ApiError ? err.message : t('Gagal reinstall server.'),
      )
    } finally {
      setReinstalling(false)
    }
  }

  const eggOptions = eggs.some((item) => item.name === egg)
    ? eggs
    : [{ name: egg, description: t('Egg saat ini') } as Egg, ...eggs]

  return (
    <div className="mt-3 rounded-2xl bg-white/[0.035] px-3 py-3 sm:mt-4 sm:px-4 sm:py-4">
      <h2 className="text-sm font-medium text-[#ededed]">{t('Pengaturan server')}</h2>
      <p className="mt-1 text-[13px] leading-5 text-[#a1a1aa]">
        {t('Perubahan startup command berlaku pas server di-start berikutnya.')}
      </p>

      <div className="mt-3 grid grid-cols-1 gap-3 sm:grid-cols-2">
        <label className="block min-w-0 sm:col-span-2">
          <span className={LABEL_CLASS}>{t('Nama server')}</span>
          <input
            value={name}
            onChange={(event) => setName(event.target.value)}
            className={`${INPUT_CLASS} mt-1.5`}
            autoComplete="off"
          />
        </label>
        <label className="block min-w-0 sm:col-span-2">
          <span className={LABEL_CLASS}>{t('Startup command')}</span>
          <textarea
            value={startup}
            onChange={(event) => setStartup(event.target.value)}
            rows={3}
            spellCheck={false}
            className={`${INPUT_CLASS} mt-1.5 resize-y font-mono text-[13px] leading-5`}
          />
        </label>
        <LimitSelect
          label={t('Limit RAM')}
          value={memory}
          onChange={setMemory}
          presets={RAM_PRESETS}
          format={ramLabel}
          t={t}
          selectClassName="mt-1.5"
        />
        <LimitSelect
          label={t('Limit CPU')}
          value={cpu}
          onChange={setCpu}
          presets={CPU_PRESETS}
          format={(value) => `${value}%`}
          t={t}
          selectClassName="mt-1.5"
        />
      </div>

      {error && (
        <p className="mt-3 rounded-2xl bg-[#f51313]/10 px-3 py-2.5 text-[13px] text-[#ededed]">
          {error}
        </p>
      )}

      <div className="mt-3 flex flex-wrap items-center gap-3">
        <button
          type="button"
          onClick={() => void save()}
          disabled={saving}
          className="flex min-h-10 items-center gap-2 rounded-full bg-white px-4 py-2 text-sm font-medium text-black transition-opacity hover:opacity-85 disabled:cursor-not-allowed disabled:opacity-50"
        >
          {saving && <LoaderCircle size={15} strokeWidth={1.75} className="animate-spin" />}
          {t('Simpan')}
        </button>
        {saved && (
          <span className="flex items-center gap-1.5 text-[13px] text-[#a1a1aa]">
            <Check size={15} strokeWidth={1.75} className="text-[#00fa9a]" />
            {t('Pengaturan server berhasil disimpan.')}
          </span>
        )}
      </div>

      <div className="mt-6">
        <h3 className="text-sm font-medium text-[#ededed]">{t('Reinstall server')}</h3>
        <p className="mt-1 text-[13px] leading-5 text-[#a1a1aa]">
          {t(
            'Ganti egg server ini. Nama, port, owner, limit, subuser, backup, schedule, dan database tetap. Startup command diganti ke bawaan egg baru.',
          )}
        </p>
        <div className="mt-3 grid grid-cols-1 gap-3 sm:grid-cols-2">
          <div className="block min-w-0">
            <span className={LABEL_CLASS}>{t('Egg baru')}</span>
            <Select
              value={egg}
              onChange={setEgg}
              ariaLabel={t('Egg baru')}
              className="mt-1.5"
              options={eggOptions.map((item) => ({
                value: item.name,
                label:
                  item.name === server.egg
                    ? `${item.name} (${t('saat ini')})`
                    : item.name,
              }))}
            />
          </div>
          <div className="block min-w-0">
            <span className={LABEL_CLASS}>{t('File server')}</span>
            <div className="mt-1.5 grid grid-cols-2 gap-1 rounded-2xl bg-white/[0.035] p-1">
              <button
                type="button"
                aria-pressed={!wipeFiles}
                onClick={() => setWipeFiles(false)}
                className={`min-h-10 rounded-xl px-3 py-2 text-sm transition-colors ${
                  !wipeFiles
                    ? 'bg-white/[0.14] font-medium text-white'
                    : 'text-[#a1a1aa] hover:bg-white/[0.07]'
                }`}
              >
                {t('Tetap disimpan')}
              </button>
              <button
                type="button"
                aria-pressed={wipeFiles}
                onClick={() => setWipeFiles(true)}
                className={`min-h-10 rounded-xl px-3 py-2 text-sm transition-colors ${
                  wipeFiles
                    ? 'bg-[#f51313]/20 font-medium text-white'
                    : 'text-[#a1a1aa] hover:bg-white/[0.07]'
                }`}
              >
                {t('Hapus bersih')}
              </button>
            </div>
          </div>
        </div>
        {server.status === 'running' && (
          <p className="mt-3 rounded-2xl bg-white/[0.05] px-3 py-2.5 text-[13px] text-[#ededed]">
            {t('Server harus berhenti dulu sebelum reinstall.')}
          </p>
        )}
        {reinstallError && (
          <p className="mt-3 rounded-2xl bg-[#f51313]/10 px-3 py-2.5 text-[13px] text-[#ededed]">
            {reinstallError}
          </p>
        )}
        <div className="mt-3 flex flex-wrap items-center gap-3">
          <button
            type="button"
            onClick={() => void reinstall()}
            disabled={reinstalling || server.status === 'running'}
            className={`flex min-h-10 items-center gap-2 rounded-full px-4 py-2 text-sm font-medium transition-opacity hover:opacity-85 disabled:cursor-not-allowed disabled:opacity-50 ${
              wipeFiles ? 'bg-[#f51313] text-white' : 'bg-white text-black'
            }`}
          >
            {reinstalling ? (
              <LoaderCircle size={15} strokeWidth={1.75} className="animate-spin" />
            ) : (
              <RefreshCw size={15} strokeWidth={1.75} />
            )}
            {t('Reinstall')}
          </button>
          {reinstalled && (
            <span className="flex items-center gap-1.5 text-[13px] text-[#a1a1aa]">
              <Check size={15} strokeWidth={1.75} className="text-[#00fa9a]" />
              {t('Server berhasil di-reinstall ke egg {egg}.', { egg: server.egg })}
            </span>
          )}
        </div>
      </div>
    </div>
  )
}
