import { Check, LoaderCircle } from 'lucide-react'
import { useEffect, useRef, useState } from 'react'
import { ApiError, updateServer, type GorvixServer } from '../lib/api'
import { useI18n } from '../lib/i18n'
import { INPUT_CLASS, LABEL_CLASS } from './ui'

interface ServerSettingsProps {
  server: GorvixServer
  onSaved: (server: GorvixServer) => void
}

export default function ServerSettings({ server, onSaved }: ServerSettingsProps) {
  const { t } = useI18n()
  const [name, setName] = useState(server.name)
  const [startup, setStartup] = useState(server.startup_command)
  const [memory, setMemory] = useState(String(server.memory_limit_mb))
  const [cpu, setCpu] = useState(String(server.cpu_limit_percent))
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [saved, setSaved] = useState(false)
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
  }, [server])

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

  return (
    <div className="mt-3 rounded-2xl border border-white/10 bg-white/[0.02] px-3 py-3 sm:mt-4 sm:px-4 sm:py-4">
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
        <label className="block min-w-0">
          <span className={LABEL_CLASS}>{t('RAM limit (MB)')}</span>
          <input
            value={memory}
            onChange={(event) => setMemory(event.target.value)}
            type="number"
            min={1}
            inputMode="numeric"
            className={`${INPUT_CLASS} mt-1.5`}
          />
        </label>
        <label className="block min-w-0">
          <span className={LABEL_CLASS}>{t('CPU limit (%)')}</span>
          <input
            value={cpu}
            onChange={(event) => setCpu(event.target.value)}
            type="number"
            min={1}
            inputMode="numeric"
            className={`${INPUT_CLASS} mt-1.5`}
          />
        </label>
      </div>

      {error && (
        <p className="mt-3 rounded-xl border border-[#f51313]/40 bg-white/[0.02] px-3 py-2.5 text-[13px] text-[#ededed]">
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
            <Check size={15} strokeWidth={1.75} className="text-emerald-400" />
            {t('Pengaturan server berhasil disimpan.')}
          </span>
        )}
      </div>
    </div>
  )
}
