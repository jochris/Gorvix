import { Check, LoaderCircle } from 'lucide-react'
import { useEffect, useState, type FormEvent } from 'react'
import ActivityLog from '../components/ActivityLog'
import ApiKeys from '../components/ApiKeys'
import Layout from '../components/Layout'
import type { Page } from '../components/Sidebar'
import { INPUT_CLASS, LABEL_CLASS, type TranslateFn } from '../components/ui'
import { ApiError, updateEmail, updatePassword, type User } from '../lib/api'
import { useI18n } from '../lib/i18n'
import { RoleBadge } from './Users'

interface SettingsProps {
  initialSection?: 'api-key' | 'activity' | null
  user: User
  onNavigate: (page: Page) => void
  onLogout: () => Promise<void>
  onUserChange: (user: User) => void
}

const fmt = (value: number, locale: string) =>
  new Intl.NumberFormat(locale).format(Math.round(value))

function limitText(value: number, t: TranslateFn, locale: string, unit = ''): string {
  return value === 0 ? t('Tanpa batas') : `${fmt(value, locale)}${unit}`
}

const PRIMARY_BUTTON =
  'mt-5 flex w-full items-center justify-center gap-1.5 rounded-full border border-white px-4 py-2.5 text-sm font-medium text-white transition-colors hover:bg-white hover:text-black disabled:cursor-not-allowed disabled:opacity-50 disabled:hover:bg-transparent disabled:hover:text-white sm:w-auto sm:py-2'

export default function Settings({ initialSection, user, onNavigate, onLogout, onUserChange }: SettingsProps) {
  const { t, locale } = useI18n()
  useEffect(() => {
    if (!initialSection) return
    const timer = window.setTimeout(() => {
      document.getElementById(initialSection)?.scrollIntoView({ behavior: 'smooth', block: 'start' })
    }, 60)
    return () => window.clearTimeout(timer)
  }, [initialSection])

  function scrollToSection(section: 'api-key' | 'activity') {
    document.getElementById(section)?.scrollIntoView({ behavior: 'smooth', block: 'start' })
  }
  return (
    <Layout
      user={user}
      page="settings"
      title={t('Settings')}
      onNavigate={onNavigate}
      onLogout={onLogout}
      onOpenSettingsSection={scrollToSection}
    >
      <p className={LABEL_CLASS}>{t('Akun kamu')}</p>
      <h1 className="mt-2 text-2xl font-medium tracking-tight text-[#ededed]">{t('Settings')}</h1>
      <p className="mt-1.5 text-sm text-[#a1a1aa]">
        {t('Profil, email, password, API key, dan aktivitas akun kamu.')}
      </p>

      <section
        aria-label={t('Profil')}
        className="mt-6 rounded-2xl border border-white/10 bg-white/[0.02] p-4 sm:p-6"
      >
        <div className="flex items-center gap-2.5">
          <span className="min-w-0 flex-1 truncate text-[15px] font-medium text-[#ededed]">
            {user.email}
          </span>
          <RoleBadge role={user.role} />
        </div>
        <dl className="mt-4 grid grid-cols-1 gap-3 min-[420px]:grid-cols-3">
          <LimitItem label={t('Maks server')} value={limitText(user.max_servers, t, locale)} />
          <LimitItem label={t('Maks RAM')} value={limitText(user.max_memory_mb, t, locale, ' MB')} />
          <LimitItem label={t('Maks CPU')} value={limitText(user.max_cpu_percent, t, locale, '%')} />
        </dl>
        <p className="mt-4 text-[13px] text-[#71717a]">
          {user.role === 'admin'
            ? t('Limit 0 artinya tanpa batas buat akun admin.')
            : t('Butuh limit lebih besar? Minta admin buat naikin.')}
        </p>
      </section>

      <div className="mt-3 grid grid-cols-1 gap-3 md:grid-cols-2">
        <ChangeEmailForm user={user} onUserChange={onUserChange} />
        <ChangePasswordForm />
      </div>

      <ApiKeys />

      <ActivityLog isAdmin={user.role === 'admin'} />
    </Layout>
  )
}

function LimitItem({ label, value }: { label: string; value: string }) {
  return (
    <div className="min-w-0 rounded-xl border border-white/10 bg-white/[0.02] px-3.5 py-3">
      <dt className={LABEL_CLASS}>{label}</dt>
      <dd className="mt-1.5 truncate font-mono text-sm text-[#ededed]">{value}</dd>
    </div>
  )
}

function SuccessNote({ message }: { message: string }) {
  return (
    <p className="mt-3 flex items-center gap-2 text-sm text-[#ededed]">
      <Check size={15} strokeWidth={1.75} className="shrink-0 text-emerald-400" />
      <span className="min-w-0">{message}</span>
    </p>
  )
}

function ChangeEmailForm({
  user,
  onUserChange,
}: {
  user: User
  onUserChange: (user: User) => void
}) {
  const { t } = useI18n()
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const [error, setError] = useState<string | null>(null)
  const [success, setSuccess] = useState<string | null>(null)
  const [submitting, setSubmitting] = useState(false)

  async function handleSubmit(event: FormEvent) {
    event.preventDefault()
    if (submitting) return
    setError(null)
    setSuccess(null)
    setSubmitting(true)
    try {
      const updated = await updateEmail(email.trim(), password)
      onUserChange(updated)
      setEmail('')
      setPassword('')
      setSuccess(t('Email berhasil diubah.'))
    } catch (err) {
      setError(err instanceof ApiError ? err.message : t('Gagal mengubah email.'))
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <form
      onSubmit={handleSubmit}
      className="min-w-0 rounded-2xl border border-white/10 bg-white/[0.02] p-4 sm:p-6"
    >
      <p className={LABEL_CLASS}>{t('Ubah email')}</p>
      <div className="mt-4 flex flex-col gap-4">
        <label className="block min-w-0">
          <span className={LABEL_CLASS}>{t('Email baru')}</span>
          <input
            value={email}
            onChange={(e) => setEmail(e.target.value)}
            type="email"
            required
            autoComplete="email"
            placeholder={user.email}
            className={`mt-2 ${INPUT_CLASS}`}
          />
        </label>
        <label className="block min-w-0">
          <span className={LABEL_CLASS}>{t('Password saat ini')}</span>
          <input
            value={password}
            onChange={(e) => setPassword(e.target.value)}
            type="password"
            required
            autoComplete="current-password"
            placeholder={t('Buat konfirmasi')}
            className={`mt-2 ${INPUT_CLASS}`}
          />
        </label>
      </div>
      {error && <p className="mt-3 text-sm text-[#f51313]">{error}</p>}
      {success && <SuccessNote message={success} />}
      <button type="submit" disabled={submitting} className={PRIMARY_BUTTON}>
        {submitting && <LoaderCircle size={15} strokeWidth={1.75} className="animate-spin" />}
        {t('Simpan email')}
      </button>
    </form>
  )
}

function ChangePasswordForm() {
  const { t } = useI18n()
  const [current, setCurrent] = useState('')
  const [next, setNext] = useState('')
  const [confirm, setConfirm] = useState('')
  const [error, setError] = useState<string | null>(null)
  const [success, setSuccess] = useState<string | null>(null)
  const [submitting, setSubmitting] = useState(false)

  async function handleSubmit(event: FormEvent) {
    event.preventDefault()
    if (submitting) return
    setError(null)
    setSuccess(null)
    if (next !== confirm) {
      setError(t('Password baru dan konfirmasinya tidak sama.'))
      return
    }
    setSubmitting(true)
    try {
      await updatePassword(current, next)
      setCurrent('')
      setNext('')
      setConfirm('')
      setSuccess(t('Password berhasil diubah.'))
    } catch (err) {
      setError(err instanceof ApiError ? err.message : t('Gagal mengubah password.'))
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <form
      onSubmit={handleSubmit}
      className="min-w-0 rounded-2xl border border-white/10 bg-white/[0.02] p-4 sm:p-6"
    >
      <p className={LABEL_CLASS}>{t('Ubah password')}</p>
      <div className="mt-4 flex flex-col gap-4">
        <label className="block min-w-0">
          <span className={LABEL_CLASS}>{t('Password saat ini')}</span>
          <input
            value={current}
            onChange={(e) => setCurrent(e.target.value)}
            type="password"
            required
            autoComplete="current-password"
            className={`mt-2 ${INPUT_CLASS}`}
          />
        </label>
        <label className="block min-w-0">
          <span className={LABEL_CLASS}>{t('Password baru')}</span>
          <input
            value={next}
            onChange={(e) => setNext(e.target.value)}
            type="password"
            required
            autoComplete="new-password"
            className={`mt-2 ${INPUT_CLASS}`}
          />
        </label>
        <label className="block min-w-0">
          <span className={LABEL_CLASS}>{t('Konfirmasi password baru')}</span>
          <input
            value={confirm}
            onChange={(e) => setConfirm(e.target.value)}
            type="password"
            required
            autoComplete="new-password"
            className={`mt-2 ${INPUT_CLASS}`}
          />
        </label>
      </div>
      {error && <p className="mt-3 text-sm text-[#f51313]">{error}</p>}
      {success && <SuccessNote message={success} />}
      <button type="submit" disabled={submitting} className={PRIMARY_BUTTON}>
        {submitting && <LoaderCircle size={15} strokeWidth={1.75} className="animate-spin" />}
        {t('Simpan password')}
      </button>
    </form>
  )
}
