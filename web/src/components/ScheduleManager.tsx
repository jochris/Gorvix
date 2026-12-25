import {
  CalendarClock,
  Check,
  LoaderCircle,
  Pencil,
  Plus,
  RefreshCw,
  Trash2,
  X,
} from 'lucide-react'
import { useCallback, useEffect, useState, type FormEvent } from 'react'
import {
  ApiError,
  createSchedule,
  deleteSchedule,
  fetchSchedules,
  updateSchedule,
  type Schedule,
  type ScheduleAction,
  type ScheduleInput,
} from '../lib/api'
import { INPUT_CLASS, LABEL_CLASS, formatDateTime } from './ui'

const ACTION_LABELS: Record<ScheduleAction, string> = {
  restart: 'Restart server',
  start: 'Start server',
  stop: 'Stop server',
  backup: 'Buat backup',
  command: 'Jalankan command',
}

const ACTION_OPTIONS = Object.entries(ACTION_LABELS) as [ScheduleAction, string][]

/** Nilai cron day-of-week: 0 Minggu, 1 Senin, … 6 Sabtu. UI mulai dari Senin. */
const WEEKDAYS: { value: number; label: string }[] = [
  { value: 1, label: 'Senin' },
  { value: 2, label: 'Selasa' },
  { value: 3, label: 'Rabu' },
  { value: 4, label: 'Kamis' },
  { value: 5, label: 'Jumat' },
  { value: 6, label: 'Sabtu' },
  { value: 0, label: 'Minggu' },
]

type Preset = 'hourly' | 'daily' | 'weekly' | 'custom'

const PRESET_OPTIONS: { value: Preset; label: string }[] = [
  { value: 'hourly', label: 'Tiap jam' },
  { value: 'daily', label: 'Tiap hari' },
  { value: 'weekly', label: 'Tiap minggu' },
  { value: 'custom', label: 'Kustom (cron)' },
]

interface FormState {
  name: string
  preset: Preset
  time: string
  weekday: number
  customCron: string
  action: ScheduleAction
  command: string
  enabled: boolean
}

const EMPTY_FORM: FormState = {
  name: '',
  preset: 'daily',
  time: '03:00',
  weekday: 1,
  customCron: '0 3 * * *',
  action: 'restart',
  command: '',
  enabled: true,
}

function pad(value: number): string {
  return String(value).padStart(2, '0')
}

/** "03:00" -> cron, atau null kalau jamnya tidak valid. */
function cronFromForm(form: FormState): string | null {
  if (form.preset === 'hourly') return '0 * * * *'
  if (form.preset === 'custom') {
    const cron = form.customCron.trim().replace(/\s+/g, ' ')
    return cron || null
  }
  const match = /^(\d{1,2}):(\d{2})$/.exec(form.time)
  if (!match) return null
  const hour = Number(match[1])
  const minute = Number(match[2])
  if (hour > 23 || minute > 59) return null
  if (form.preset === 'daily') return `${minute} ${hour} * * *`
  return `${minute} ${hour} * * ${form.weekday}`
}

const CRON_RANGES: [number, number][] = [
  [0, 59],
  [0, 23],
  [1, 31],
  [1, 12],
  [0, 7],
]

/** Validasi dasar cron 5 field: angka, *, rentang a-b, langkah /n, dan daftar koma. */
function validateCron(cron: string): string | null {
  const fields = cron.split(' ')
  if (fields.length !== 5) {
    return 'Cron harus 5 field: menit jam tanggal bulan hari. Contoh: 0 3 * * *'
  }
  for (let i = 0; i < fields.length; i++) {
    const [min, max] = CRON_RANGES[i]
    for (const part of fields[i].split(',')) {
      const match = /^(\*|\d+(?:-\d+)?)(?:\/(\d+))?$/.exec(part)
      if (!match) return `Field cron "${fields[i]}" tidak valid.`
      if (match[2] !== undefined && Number(match[2]) === 0) {
        return 'Langkah cron tidak boleh 0.'
      }
      if (match[1] !== '*') {
        for (const num of match[1].split('-')) {
          const value = Number(num)
          if (value < min || value > max) {
            return `Nilai ${value} di luar rentang ${min}-${max} buat field ke-${i + 1}.`
          }
        }
      }
    }
  }
  return null
}

/** Kenali cron preset biar bisa ditampilkan ramah dan diedit pakai preset yang sama. */
function parsePreset(cron: string): { preset: Preset; time: string; weekday: number } {
  const fields = cron.trim().split(/\s+/)
  if (fields.length === 5) {
    const [minute, hour, dayOfMonth, month, dayOfWeek] = fields
    if (minute === '0' && hour === '*' && dayOfMonth === '*' && month === '*' && dayOfWeek === '*') {
      return { preset: 'hourly', time: '03:00', weekday: 1 }
    }
    if (/^\d+$/.test(minute) && /^\d+$/.test(hour) && dayOfMonth === '*' && month === '*') {
      const time = `${pad(Number(hour))}:${pad(Number(minute))}`
      if (dayOfWeek === '*') return { preset: 'daily', time, weekday: 1 }
      if (/^[0-6]$/.test(dayOfWeek)) {
        return { preset: 'weekly', time, weekday: Number(dayOfWeek) }
      }
    }
  }
  return { preset: 'custom', time: '03:00', weekday: 1 }
}

function describeCron(cron: string): string {
  const { preset, time, weekday } = parsePreset(cron)
  const jam = time.replace(':', '.')
  if (preset === 'hourly') return 'Tiap jam, di menit 00'
  if (preset === 'daily') return `Tiap hari jam ${jam}`
  if (preset === 'weekly') {
    const label = WEEKDAYS.find((d) => d.value === weekday)?.label ?? ''
    return `Tiap ${label} jam ${jam}`
  }
  return 'Jadwal kustom'
}

function statusLabel(status: string | null): string | null {
  if (!status) return null
  const normalized = status.toLowerCase()
  if (['success', 'ok', 'berhasil', 'done'].includes(normalized)) return 'Berhasil'
  if (['error', 'failed', 'fail', 'gagal'].includes(normalized)) return 'Gagal'
  if (['running', 'jalan'].includes(normalized)) return 'Lagi jalan'
  return status
}

const TOOL_BUTTON =
  'flex items-center justify-center gap-1.5 rounded-full border border-white/20 px-3.5 py-2 sm:py-1.5 text-[13px] font-medium text-[#ededed] transition-colors hover:border-white/40 disabled:cursor-not-allowed disabled:opacity-40'
const ICON_BUTTON =
  'rounded-lg p-2 text-[#71717a] transition-colors hover:bg-white/5 hover:text-[#ededed] disabled:cursor-not-allowed disabled:opacity-40'

export default function ScheduleManager({ serverId }: { serverId: string }) {
  const [schedules, setSchedules] = useState<Schedule[]>([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)
  const [success, setSuccess] = useState<string | null>(null)
  const [formOpen, setFormOpen] = useState(false)
  const [editing, setEditing] = useState<Schedule | null>(null)
  const [form, setForm] = useState<FormState>(EMPTY_FORM)
  const [formError, setFormError] = useState<string | null>(null)
  const [saving, setSaving] = useState(false)
  const [busyId, setBusyId] = useState<string | null>(null)

  const load = useCallback(async () => {
    setLoading(true)
    try {
      setSchedules(await fetchSchedules(serverId))
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Gagal memuat jadwal.')
    } finally {
      setLoading(false)
    }
  }, [serverId])

  useEffect(() => {
    void load()
  }, [load])

  function openCreate() {
    setEditing(null)
    setForm(EMPTY_FORM)
    setFormError(null)
    setFormOpen(true)
  }

  function openEdit(schedule: Schedule) {
    const { preset, time, weekday } = parsePreset(schedule.cron)
    setEditing(schedule)
    setForm({
      name: schedule.name,
      preset,
      time,
      weekday,
      customCron: schedule.cron,
      action: schedule.action,
      command: schedule.command ?? '',
      enabled: schedule.enabled,
    })
    setFormError(null)
    setFormOpen(true)
  }

  function closeForm() {
    setFormOpen(false)
    setEditing(null)
    setFormError(null)
  }

  async function handleSubmit(event: FormEvent) {
    event.preventDefault()
    if (saving) return
    setFormError(null)

    const name = form.name.trim()
    if (!name) {
      setFormError('Nama jadwal wajib diisi.')
      return
    }
    const cron = cronFromForm(form)
    if (!cron) {
      setFormError(
        form.preset === 'custom'
          ? 'Cron wajib diisi.'
          : 'Jamnya tidak valid, pakai format 24 jam ya.',
      )
      return
    }
    const cronError = validateCron(cron)
    if (cronError) {
      setFormError(cronError)
      return
    }
    const command = form.command.trim()
    if (form.action === 'command' && !command) {
      setFormError('Command wajib diisi buat aksi jalankan command.')
      return
    }

    const input: ScheduleInput = {
      name,
      cron,
      action: form.action,
      command: form.action === 'command' ? command : '',
      enabled: form.enabled,
    }

    setSaving(true)
    setError(null)
    setSuccess(null)
    try {
      if (editing) {
        await updateSchedule(serverId, editing.id, input)
        setSuccess(`Jadwal "${name}" diperbarui.`)
      } else {
        await createSchedule(serverId, input)
        setSuccess(`Jadwal "${name}" dibuat.`)
      }
      closeForm()
      await load()
    } catch (err) {
      setFormError(err instanceof ApiError ? err.message : 'Gagal menyimpan jadwal.')
    } finally {
      setSaving(false)
    }
  }

  async function toggleEnabled(schedule: Schedule) {
    if (busyId) return
    setError(null)
    setSuccess(null)
    setBusyId(`toggle:${schedule.id}`)
    try {
      const updated = await updateSchedule(serverId, schedule.id, {
        name: schedule.name,
        cron: schedule.cron,
        action: schedule.action,
        command: schedule.command ?? '',
        enabled: !schedule.enabled,
      })
      setSchedules((prev) =>
        prev.map((item) =>
          item.id === schedule.id
            ? (updated ?? { ...item, enabled: !item.enabled })
            : item,
        ),
      )
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Gagal mengubah jadwal.')
    } finally {
      setBusyId(null)
    }
  }

  async function handleDelete(schedule: Schedule) {
    if (!window.confirm(`Hapus jadwal "${schedule.name}"? Jadwal ini tidak akan jalan lagi.`)) {
      return
    }
    if (busyId) return
    setError(null)
    setSuccess(null)
    setBusyId(`delete:${schedule.id}`)
    try {
      await deleteSchedule(serverId, schedule.id)
      if (editing?.id === schedule.id) closeForm()
      setSuccess(`Jadwal "${schedule.name}" dihapus.`)
      await load()
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Gagal menghapus jadwal.')
    } finally {
      setBusyId(null)
    }
  }

  const previewCron = cronFromForm(form)

  return (
    <section className="mt-3 rounded-2xl border border-white/10 bg-white/[0.02] p-4 sm:p-6">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="min-w-0">
          <p className={LABEL_CLASS}>Schedule</p>
          <p className="mt-2 max-w-xl text-sm text-[#a1a1aa]">
            Jalanin aksi otomatis di jam tertentu, misalnya restart tiap hari atau backup
            tiap minggu.
          </p>
        </div>
        <div className="flex shrink-0 flex-wrap gap-2">
          <button
            type="button"
            className={TOOL_BUTTON}
            onClick={() => void load()}
            disabled={loading}
            aria-label="Muat ulang daftar jadwal"
          >
            <RefreshCw size={14} strokeWidth={1.75} className={loading ? 'animate-spin' : ''} />
            Muat ulang
          </button>
          <button
            type="button"
            className="flex items-center justify-center gap-1.5 rounded-full border border-white px-4 py-2 text-[13px] font-medium text-white transition-colors hover:bg-white hover:text-black sm:py-1.5"
            onClick={openCreate}
          >
            <Plus size={14} strokeWidth={1.75} />
            Jadwal baru
          </button>
        </div>
      </div>

      {error && (
        <p className="mt-4 rounded-xl border border-[#f51313]/40 bg-white/[0.02] px-4 py-3 text-[13px] text-[#ededed]">
          {error}
        </p>
      )}
      {success && (
        <p className="mt-4 flex items-start gap-2 text-sm text-[#ededed]">
          <Check size={15} strokeWidth={1.75} className="mt-0.5 shrink-0 text-emerald-400" />
          <span className="min-w-0 break-words">{success}</span>
        </p>
      )}

      {formOpen && (
        <form
          onSubmit={handleSubmit}
          className="mt-4 rounded-2xl border border-white/10 bg-white/[0.02] p-4 sm:p-5"
        >
          <div className="flex items-center justify-between gap-3">
            <p className={LABEL_CLASS}>{editing ? 'Edit jadwal' : 'Jadwal baru'}</p>
            <button
              type="button"
              className={ICON_BUTTON}
              onClick={closeForm}
              aria-label="Tutup form jadwal"
            >
              <X size={15} strokeWidth={1.75} />
            </button>
          </div>

          <div className="mt-4 grid grid-cols-1 gap-4 sm:grid-cols-2">
            <label className="block min-w-0">
              <span className={LABEL_CLASS}>Nama jadwal</span>
              <input
                value={form.name}
                onChange={(e) => setForm({ ...form, name: e.target.value })}
                placeholder="Contoh: Restart harian"
                maxLength={120}
                className={`mt-2 ${INPUT_CLASS}`}
              />
            </label>
            <label className="block min-w-0">
              <span className={LABEL_CLASS}>Aksi</span>
              <select
                value={form.action}
                onChange={(e) =>
                  setForm({ ...form, action: e.target.value as ScheduleAction })
                }
                className={`mt-2 ${INPUT_CLASS}`}
              >
                {ACTION_OPTIONS.map(([value, label]) => (
                  <option key={value} value={value}>
                    {label}
                  </option>
                ))}
              </select>
            </label>
            <label className="block min-w-0">
              <span className={LABEL_CLASS}>Kapan jalan</span>
              <select
                value={form.preset}
                onChange={(e) => setForm({ ...form, preset: e.target.value as Preset })}
                className={`mt-2 ${INPUT_CLASS}`}
              >
                {PRESET_OPTIONS.map(({ value, label }) => (
                  <option key={value} value={value}>
                    {label}
                  </option>
                ))}
              </select>
            </label>

            {form.preset === 'weekly' && (
              <label className="block min-w-0">
                <span className={LABEL_CLASS}>Hari</span>
                <select
                  value={form.weekday}
                  onChange={(e) => setForm({ ...form, weekday: Number(e.target.value) })}
                  className={`mt-2 ${INPUT_CLASS}`}
                >
                  {WEEKDAYS.map(({ value, label }) => (
                    <option key={value} value={value}>
                      {label}
                    </option>
                  ))}
                </select>
              </label>
            )}

            {(form.preset === 'daily' || form.preset === 'weekly') && (
              <label className="block min-w-0">
                <span className={LABEL_CLASS}>Jam</span>
                <input
                  type="time"
                  value={form.time}
                  onChange={(e) => setForm({ ...form, time: e.target.value })}
                  className={`mt-2 ${INPUT_CLASS}`}
                />
              </label>
            )}

            {form.preset === 'custom' && (
              <label className="block min-w-0 sm:col-span-2">
                <span className={LABEL_CLASS}>Cron (menit jam tanggal bulan hari)</span>
                <input
                  value={form.customCron}
                  onChange={(e) => setForm({ ...form, customCron: e.target.value })}
                  placeholder="0 3 * * *"
                  spellCheck={false}
                  className={`mt-2 ${INPUT_CLASS} font-mono`}
                />
                <span className="mt-1.5 block text-[12px] text-[#71717a]">
                  Contoh: 0 3 * * * jalan tiap hari jam 03.00, */30 * * * * jalan tiap 30
                  menit.
                </span>
              </label>
            )}

            {form.action === 'command' && (
              <label className="block min-w-0 sm:col-span-2">
                <span className={LABEL_CLASS}>Command</span>
                <input
                  value={form.command}
                  onChange={(e) => setForm({ ...form, command: e.target.value })}
                  placeholder="Contoh: say Restart sebentar ya"
                  spellCheck={false}
                  className={`mt-2 ${INPUT_CLASS} font-mono`}
                />
              </label>
            )}
          </div>

          <div className="mt-4 flex flex-wrap items-center justify-between gap-3">
            <label className="flex cursor-pointer items-center gap-2.5 text-sm text-[#ededed]">
              <input
                type="checkbox"
                checked={form.enabled}
                onChange={(e) => setForm({ ...form, enabled: e.target.checked })}
                className="h-4 w-4 shrink-0 accent-white"
              />
              Jadwal aktif
            </label>
            {previewCron && (
              <p className="min-w-0 text-[13px] text-[#a1a1aa]">
                {describeCron(previewCron)}
                {' · '}
                <span className="font-mono text-[#71717a]">{previewCron}</span>
              </p>
            )}
          </div>

          {formError && <p className="mt-3 text-sm text-[#f51313]">{formError}</p>}

          <div className="mt-5 flex flex-col gap-2 sm:flex-row">
            <button
              type="submit"
              disabled={saving}
              className="flex items-center justify-center gap-1.5 rounded-full border border-white px-4 py-2.5 text-sm font-medium text-white transition-colors hover:bg-white hover:text-black disabled:cursor-not-allowed disabled:opacity-50 disabled:hover:bg-transparent disabled:hover:text-white sm:py-2"
            >
              {saving && <LoaderCircle size={15} strokeWidth={1.75} className="animate-spin" />}
              {editing ? 'Simpan jadwal' : 'Buat jadwal'}
            </button>
            <button type="button" className={TOOL_BUTTON} onClick={closeForm} disabled={saving}>
              Batal
            </button>
          </div>
        </form>
      )}

      {loading && schedules.length === 0 ? (
        <div className="mt-8 flex justify-center pb-4">
          <LoaderCircle size={20} strokeWidth={1.75} className="animate-spin text-[#71717a]" />
        </div>
      ) : schedules.length === 0 ? (
        <div className="mt-6 rounded-xl border border-dashed border-white/10 px-4 py-8 text-center">
          <CalendarClock size={20} strokeWidth={1.75} className="mx-auto text-[#52525b]" />
          <p className="mt-3 text-sm text-[#a1a1aa]">Belum ada jadwal.</p>
          <p className="mt-1 text-[13px] text-[#71717a]">
            Buat jadwal pertama kamu pakai tombol Jadwal baru.
          </p>
        </div>
      ) : (
        <ul className="mt-4 divide-y divide-white/[0.06]">
          {schedules.map((schedule) => {
            const lastStatus = statusLabel(schedule.last_status)
            const toggling = busyId === `toggle:${schedule.id}`
            const deleting = busyId === `delete:${schedule.id}`
            return (
              <li
                key={schedule.id}
                className="flex min-w-0 flex-wrap items-center gap-x-3 gap-y-2 py-3"
              >
                <CalendarClock
                  size={16}
                  strokeWidth={1.75}
                  className={`shrink-0 ${schedule.enabled ? 'text-[#a1a1aa]' : 'text-[#52525b]'}`}
                />
                <div className="min-w-0 flex-1 basis-48">
                  <p className="flex min-w-0 flex-wrap items-center gap-2">
                    <span className="break-words text-sm font-medium text-[#ededed]">
                      {schedule.name}
                    </span>
                    <span className="shrink-0 rounded-full border border-white/10 px-2 py-0.5 text-[11px] font-medium text-[#a1a1aa]">
                      {ACTION_LABELS[schedule.action] ?? schedule.action}
                    </span>
                    {!schedule.enabled && (
                      <span className="shrink-0 rounded-full border border-white/10 px-2 py-0.5 text-[11px] font-medium text-[#71717a]">
                        Nonaktif
                      </span>
                    )}
                  </p>
                  <p className="mt-1 text-[12px] text-[#71717a]">
                    {describeCron(schedule.cron)}
                    {' · '}
                    <span className="font-mono">{schedule.cron}</span>
                  </p>
                  {schedule.action === 'command' && schedule.command && (
                    <p className="mt-1 break-all font-mono text-[12px] text-[#a1a1aa]">
                      {schedule.command}
                    </p>
                  )}
                  <p className="mt-1 text-[12px] text-[#71717a]">
                    {schedule.last_run_at
                      ? `Terakhir jalan ${formatDateTime(schedule.last_run_at)}`
                      : 'Belum pernah jalan'}
                    {lastStatus && (
                      <>
                        {' · '}
                        <span
                          className={
                            lastStatus === 'Gagal'
                              ? 'text-[#f51313]'
                              : lastStatus === 'Berhasil'
                                ? 'text-emerald-400'
                                : undefined
                          }
                        >
                          {lastStatus}
                        </span>
                      </>
                    )}
                  </p>
                </div>
                <div className="flex shrink-0 items-center gap-1">
                  <button
                    type="button"
                    role="switch"
                    aria-checked={schedule.enabled}
                    aria-label={`${schedule.enabled ? 'Nonaktifkan' : 'Aktifkan'} jadwal ${schedule.name}`}
                    title={schedule.enabled ? 'Nonaktifkan' : 'Aktifkan'}
                    disabled={busyId !== null}
                    onClick={() => void toggleEnabled(schedule)}
                    className={`relative h-6 w-11 shrink-0 rounded-full border transition-colors disabled:cursor-not-allowed disabled:opacity-40 ${
                      schedule.enabled
                        ? 'border-white bg-white'
                        : 'border-white/20 bg-white/[0.03] hover:border-white/40'
                    }`}
                  >
                    {toggling ? (
                      <LoaderCircle
                        size={13}
                        strokeWidth={2}
                        className={`absolute top-1/2 -translate-y-1/2 animate-spin ${
                          schedule.enabled ? 'right-1.5 text-black' : 'left-1.5 text-[#a1a1aa]'
                        }`}
                      />
                    ) : (
                      <span
                        aria-hidden="true"
                        className={`absolute top-1/2 h-4 w-4 -translate-y-1/2 rounded-full transition-all ${
                          schedule.enabled ? 'right-1 bg-black' : 'left-1 bg-[#71717a]'
                        }`}
                      />
                    )}
                  </button>
                  <button
                    type="button"
                    className={ICON_BUTTON}
                    disabled={busyId !== null}
                    onClick={() => openEdit(schedule)}
                    aria-label={`Edit jadwal ${schedule.name}`}
                    title="Edit"
                  >
                    <Pencil size={15} strokeWidth={1.75} />
                  </button>
                  <button
                    type="button"
                    className={ICON_BUTTON}
                    disabled={busyId !== null}
                    onClick={() => void handleDelete(schedule)}
                    aria-label={`Hapus jadwal ${schedule.name}`}
                    title="Hapus"
                  >
                    {deleting ? (
                      <LoaderCircle size={15} strokeWidth={1.75} className="animate-spin" />
                    ) : (
                      <Trash2 size={15} strokeWidth={1.75} />
                    )}
                  </button>
                </div>
              </li>
            )
          })}
        </ul>
      )}
    </section>
  )
}
