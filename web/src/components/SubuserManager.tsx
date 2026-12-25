import { Check, LoaderCircle, Pencil, Plus, RefreshCw, Trash2, Users, X } from 'lucide-react'
import { useCallback, useEffect, useState, type FormEvent } from 'react'
import {
  ApiError,
  addSubuser,
  deleteSubuser,
  fetchSubusers,
  updateSubuser,
  type ServerPermission,
  type Subuser,
  type SubusersResponse,
} from '../lib/api'
import { useI18n } from '../lib/i18n'
import { INPUT_CLASS, LABEL_CLASS, formatDateTime, type TranslateFn } from './ui'

export const PERMISSION_OPTIONS: Array<{ value: ServerPermission; label: string }> = [
  { value: 'console.view', label: 'Lihat console' },
  { value: 'console.command', label: 'Kirim command' },
  { value: 'power.start', label: 'Start' },
  { value: 'power.stop', label: 'Stop' },
  { value: 'power.restart', label: 'Restart' },
  { value: 'files.read', label: 'Baca file' },
  { value: 'files.write', label: 'Tulis file' },
  { value: 'backup', label: 'Backup' },
  { value: 'schedule', label: 'Schedule' },
  { value: 'database', label: 'Database' },
]

function permissionLabel(value: string, t: TranslateFn): string {
  const label = PERMISSION_OPTIONS.find((option) => option.value === value)?.label
  return label ? t(label) : value
}

function PermissionCheckboxes({
  selected,
  onChange,
  idPrefix,
}: {
  selected: ServerPermission[]
  onChange: (next: ServerPermission[]) => void
  idPrefix: string
}) {
  const { t } = useI18n()
  function toggle(value: ServerPermission, checked: boolean) {
    onChange(checked ? [...selected, value] : selected.filter((item) => item !== value))
  }
  return (
    <div className="grid grid-cols-1 gap-1.5 min-[420px]:grid-cols-2">
      {PERMISSION_OPTIONS.map(({ value, label }) => (
        <label
          key={value}
          htmlFor={`${idPrefix}-${value}`}
          className="flex min-w-0 cursor-pointer items-center gap-2.5 rounded-xl border border-white/10 bg-white/[0.02] px-3 py-2.5 text-sm text-[#ededed] transition-colors hover:border-white/20"
        >
          <input
            id={`${idPrefix}-${value}`}
            type="checkbox"
            checked={selected.includes(value)}
            onChange={(e) => toggle(value, e.target.checked)}
            className="h-4 w-4 shrink-0 accent-white"
          />
          <span className="min-w-0 truncate">{t(label)}</span>
        </label>
      ))}
    </div>
  )
}

function PermissionChips({ permissions }: { permissions: string[] }) {
  const { t } = useI18n()
  if (permissions.length === 0) {
    return <p className="text-[13px] text-[#71717a]">{t('Belum ada permission.')}</p>
  }
  return (
    <div className="flex flex-wrap gap-1.5">
      {permissions.map((permission) => (
        <span
          key={permission}
          className="rounded-full border border-white/10 px-2 py-0.5 text-[11px] text-[#a1a1aa]"
        >
          {permissionLabel(permission, t)}
        </span>
      ))}
    </div>
  )
}

const TOOL_BUTTON =
  'flex items-center justify-center gap-1.5 rounded-full border border-white/20 px-3.5 py-2 sm:py-1.5 text-[13px] font-medium text-[#ededed] transition-colors hover:border-white/40 disabled:cursor-not-allowed disabled:opacity-40'

export default function SubuserManager({ serverId }: { serverId: string }) {
  const { t } = useI18n()
  const [data, setData] = useState<SubusersResponse | null>(null)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)
  const [success, setSuccess] = useState<string | null>(null)
  const [email, setEmail] = useState('')
  const [invitePermissions, setInvitePermissions] = useState<ServerPermission[]>([
    'console.view',
  ])
  const [inviting, setInviting] = useState(false)
  const [busyKey, setBusyKey] = useState<string | null>(null)

  const load = useCallback(async () => {
    setLoading(true)
    try {
      setData(await fetchSubusers(serverId))
    } catch (err) {
      setError(err instanceof ApiError ? err.message : t('Gagal memuat subuser.'))
    } finally {
      setLoading(false)
    }
  }, [serverId, t])

  useEffect(() => {
    void load()
  }, [load])

  async function handleInvite(event: FormEvent) {
    event.preventDefault()
    if (inviting) return
    const trimmed = email.trim()
    if (!trimmed) return
    if (invitePermissions.length === 0) {
      setError(t('Pilih minimal satu permission buat subuser ini.'))
      return
    }
    setError(null)
    setSuccess(null)
    setInviting(true)
    try {
      await addSubuser(serverId, trimmed, invitePermissions)
      setEmail('')
      setInvitePermissions(['console.view'])
      setSuccess(t('{email} sekarang jadi subuser server ini.', { email: trimmed }))
      await load()
    } catch (err) {
      setError(err instanceof ApiError ? err.message : t('Gagal mengundang subuser.'))
    } finally {
      setInviting(false)
    }
  }

  async function run(key: string, action: () => Promise<void>, fallback: string) {
    if (busyKey) return
    setError(null)
    setSuccess(null)
    setBusyKey(key)
    try {
      await action()
    } catch (err) {
      setError(err instanceof ApiError ? err.message : fallback)
    } finally {
      setBusyKey(null)
    }
  }

  function handleSave(subuser: Subuser, permissions: ServerPermission[], done: () => void) {
    if (permissions.length === 0) {
      setError(t('Pilih minimal satu permission, atau hapus subusernya sekalian.'))
      return
    }
    void run(
      `save:${subuser.user_id}`,
      async () => {
        await updateSubuser(serverId, subuser.user_id, permissions)
        setSuccess(t('Permission {email} diperbarui.', { email: subuser.email }))
        done()
        await load()
      },
      t('Gagal memperbarui permission.'),
    )
  }

  function handleDelete(subuser: Subuser) {
    const confirmed = window.confirm(
      t('Hapus subuser {email}?\n\nDia langsung kehilangan akses ke server ini.', {
        email: subuser.email,
      }),
    )
    if (!confirmed) return
    void run(
      `delete:${subuser.user_id}`,
      async () => {
        await deleteSubuser(serverId, subuser.user_id)
        setSuccess(t('Subuser {email} dihapus.', { email: subuser.email }))
        await load()
      },
      t('Gagal menghapus subuser.'),
    )
  }

  return (
    <section className="mt-3 rounded-2xl border border-white/10 bg-white/[0.02] p-4 sm:p-6">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="min-w-0">
          <p className={LABEL_CLASS}>{t('Subuser')}</p>
          <p className="mt-2 max-w-xl text-sm text-[#a1a1aa]">
            {data?.can_manage
              ? t(
                  'Undang user lain buat bantu kelola server ini, dengan permission yang kamu tentukan sendiri.',
                )
              : t(
                  'Kamu mengakses server ini sebagai subuser. Permission kamu ditentukan owner server.',
                )}
          </p>
        </div>
        <button
          type="button"
          className={TOOL_BUTTON}
          onClick={() => void load()}
          disabled={loading}
          aria-label={t('Muat ulang daftar subuser')}
        >
          <RefreshCw size={14} strokeWidth={1.75} className={loading ? 'animate-spin' : ''} />
          {t('Muat ulang')}
        </button>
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

      {loading && !data ? (
        <div className="mt-8 flex justify-center pb-4">
          <LoaderCircle size={20} strokeWidth={1.75} className="animate-spin text-[#71717a]" />
        </div>
      ) : !data ? null : !data.can_manage ? (
        <div className="mt-5">
          <p className={LABEL_CLASS}>{t('Permission kamu')}</p>
          <div className="mt-3">
            <PermissionChips permissions={data.my_permissions} />
          </div>
          <p className="mt-3 text-[13px] text-[#71717a]">
            {t('Butuh akses tambahan? Minta owner server buat nambahin permission kamu.')}
          </p>
        </div>
      ) : (
        <>
          <form onSubmit={handleInvite} className="mt-5">
            <label className="block min-w-0">
              <span className={LABEL_CLASS}>{t('Email user yang diundang')}</span>
              <input
                value={email}
                onChange={(e) => setEmail(e.target.value)}
                type="email"
                required
                placeholder={t('teman@contoh.com')}
                className={`mt-2 ${INPUT_CLASS}`}
              />
            </label>
            <p className={`${LABEL_CLASS} mt-4`}>{t('Permission')}</p>
            <div className="mt-2">
              <PermissionCheckboxes
                idPrefix="undang"
                selected={invitePermissions}
                onChange={setInvitePermissions}
              />
            </div>
            <button
              type="submit"
              disabled={inviting || !email.trim()}
              className="mt-4 flex w-full items-center justify-center gap-1.5 rounded-full border border-white px-4 py-2.5 text-sm font-medium text-white transition-colors hover:bg-white hover:text-black disabled:cursor-not-allowed disabled:opacity-50 disabled:hover:bg-transparent disabled:hover:text-white sm:w-auto sm:py-2"
            >
              {inviting ? (
                <LoaderCircle size={15} strokeWidth={1.75} className="animate-spin" />
              ) : (
                <Plus size={15} strokeWidth={1.75} />
              )}
              {inviting ? t('Mengundang…') : t('Undang subuser')}
            </button>
          </form>

          {data.subusers.length === 0 ? (
            <div className="mt-6 rounded-xl border border-dashed border-white/10 px-4 py-8 text-center">
              <Users size={20} strokeWidth={1.75} className="mx-auto text-[#52525b]" />
              <p className="mt-3 text-sm text-[#a1a1aa]">{t('Belum ada subuser.')}</p>
              <p className="mt-1 text-[13px] text-[#71717a]">
                {t('Undang pakai form di atas kalau ada yang bantu kelola server ini.')}
              </p>
            </div>
          ) : (
            <ul className="mt-6 divide-y divide-white/[0.06]">
              {data.subusers.map((subuser) => (
                <SubuserRow
                  key={subuser.user_id}
                  subuser={subuser}
                  busy={busyKey !== null}
                  saving={busyKey === `save:${subuser.user_id}`}
                  deleting={busyKey === `delete:${subuser.user_id}`}
                  onSave={(permissions, done) => handleSave(subuser, permissions, done)}
                  onDelete={() => handleDelete(subuser)}
                />
              ))}
            </ul>
          )}
        </>
      )}
    </section>
  )
}

function SubuserRow({
  subuser,
  busy,
  saving,
  deleting,
  onSave,
  onDelete,
}: {
  subuser: Subuser
  busy: boolean
  saving: boolean
  deleting: boolean
  onSave: (permissions: ServerPermission[], done: () => void) => void
  onDelete: () => void
}) {
  const { t, locale } = useI18n()
  const [editing, setEditing] = useState(false)
  const [draft, setDraft] = useState<ServerPermission[]>(
    subuser.permissions as ServerPermission[],
  )

  function startEditing() {
    setDraft(subuser.permissions as ServerPermission[])
    setEditing(true)
  }

  return (
    <li className="min-w-0 py-4">
      <div className="flex min-w-0 flex-wrap items-start gap-x-3 gap-y-2">
        <div className="min-w-0 flex-1 basis-48">
          <p className="break-all text-sm font-medium text-[#ededed]">{subuser.email}</p>
          <p className="mt-0.5 text-[12px] text-[#71717a]">
            {t('Sejak {tanggal}', {
              tanggal: formatDateTime(subuser.created_at, locale),
            })}
          </p>
          {!editing && (
            <div className="mt-2.5">
              <PermissionChips permissions={subuser.permissions} />
            </div>
          )}
        </div>
        <div className="flex shrink-0 flex-wrap items-center gap-1.5">
          {!editing && (
            <button
              type="button"
              className={TOOL_BUTTON}
              disabled={busy}
              onClick={startEditing}
              aria-label={t('Edit permission {email}', { email: subuser.email })}
            >
              <Pencil size={14} strokeWidth={1.75} />
              {t('Edit permission')}
            </button>
          )}
          <button
            type="button"
            className="flex items-center justify-center gap-1.5 rounded-full border border-[#f51313]/50 px-3.5 py-2 text-[13px] font-medium text-[#ededed] transition-colors hover:border-[#f51313] disabled:cursor-not-allowed disabled:opacity-40 sm:py-1.5"
            disabled={busy}
            onClick={onDelete}
            aria-label={t('Hapus subuser {email}', { email: subuser.email })}
          >
            {deleting ? (
              <LoaderCircle size={14} strokeWidth={1.75} className="animate-spin" />
            ) : (
              <Trash2 size={14} strokeWidth={1.75} />
            )}
            {t('Hapus')}
          </button>
        </div>
      </div>

      {editing && (
        <div className="mt-3">
          <PermissionCheckboxes
            idPrefix={`edit-${subuser.user_id}`}
            selected={draft}
            onChange={setDraft}
          />
          <div className="mt-3 flex flex-wrap gap-2">
            <button
              type="button"
              disabled={busy}
              onClick={() => onSave(draft, () => setEditing(false))}
              className="flex items-center justify-center gap-1.5 rounded-full border border-white px-4 py-2 text-sm font-medium text-white transition-colors hover:bg-white hover:text-black disabled:cursor-not-allowed disabled:opacity-50 disabled:hover:bg-transparent disabled:hover:text-white"
            >
              {saving ? (
                <LoaderCircle size={15} strokeWidth={1.75} className="animate-spin" />
              ) : (
                <Check size={15} strokeWidth={1.75} />
              )}
              {t('Simpan permission')}
            </button>
            <button
              type="button"
              disabled={busy}
              onClick={() => setEditing(false)}
              className={TOOL_BUTTON}
            >
              <X size={14} strokeWidth={1.75} />
              {t('Batal')}
            </button>
          </div>
        </div>
      )}
    </li>
  )
}
