import { Eye, EyeOff, LoaderCircle } from 'lucide-react'
import { useState, type FormEvent } from 'react'
import LanguageSwitcher from '../components/LanguageSwitcher'
import { Brand } from '../components/Sidebar'
import { ApiError, fetchMe, login, type User } from '../lib/api'
import { useI18n } from '../lib/i18n'

interface LoginProps {
  onSuccess: (user: User) => void
}

const INPUT_CLASS =
  'w-full rounded-xl border border-white/10 bg-white/[0.03] px-3.5 py-2.5 text-sm text-[#ededed] outline-none transition-colors placeholder:text-[#71717a] focus:border-white/30 disabled:opacity-50'

export default function Login({ onSuccess }: LoginProps) {
  const { t } = useI18n()
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const [showPassword, setShowPassword] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [submitting, setSubmitting] = useState(false)

  async function handleSubmit(event: FormEvent) {
    event.preventDefault()
    if (submitting) return
    setError(null)
    setSubmitting(true)
    try {
      const user = (await login(email.trim(), password)) ?? (await fetchMe())
      if (!user) {
        setError(t('Login berhasil, tapi sesi belum terbaca. Coba muat ulang halaman.'))
        return
      }
      onSuccess(user)
    } catch (err) {
      setError(
        err instanceof ApiError ? err.message : t('Terjadi kesalahan. Coba lagi sebentar.'),
      )
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <main className="relative flex min-h-screen items-center justify-center px-4 py-8 sm:py-10">
      <div className="absolute right-4 top-4">
        <LanguageSwitcher />
      </div>
      <div className="w-full max-w-[380px]">
        <div className="flex justify-center">
          <Brand />
        </div>

        <div className="mt-8 rounded-2xl border border-white/10 bg-white/[0.02] p-4 sm:p-5 sm:p-7">
          <p className="text-[11px] font-medium uppercase tracking-[0.14em] text-[#71717a]">
            {t('Selamat datang')}
          </p>
          <h1 className="mt-2 text-xl font-medium tracking-tight text-[#ededed]">
            {t('Masuk ke Gorvix')}
          </h1>
          <p className="mt-1.5 text-sm text-[#a1a1aa]">
            {t('Pakai email dan password akunmu buat lanjut.')}
          </p>

          <form onSubmit={handleSubmit} className="mt-6 flex flex-col gap-4">
            <div>
              <label
                htmlFor="email"
                className="mb-1.5 block text-[11px] font-medium uppercase tracking-[0.14em] text-[#71717a]"
              >
                {t('Email')}
              </label>
              <input
                id="email"
                type="email"
                autoComplete="email"
                required
                value={email}
                onChange={(event) => setEmail(event.target.value)}
                placeholder={t('nama@email.com')}
                disabled={submitting}
                className={INPUT_CLASS}
              />
            </div>

            <div>
              <label
                htmlFor="password"
                className="mb-1.5 block text-[11px] font-medium uppercase tracking-[0.14em] text-[#71717a]"
              >
                {t('Password')}
              </label>
              <div className="relative">
                <input
                  id="password"
                  type={showPassword ? 'text' : 'password'}
                  autoComplete="current-password"
                  required
                  value={password}
                  onChange={(event) => setPassword(event.target.value)}
                  placeholder={t('Password kamu')}
                  disabled={submitting}
                  className={`${INPUT_CLASS} pr-11`}
                />
                <button
                  type="button"
                  onClick={() => setShowPassword((value) => !value)}
                  aria-label={showPassword ? t('Sembunyikan password') : t('Tampilkan password')}
                  className="absolute inset-y-0 right-0 flex w-11 items-center justify-center text-[#71717a] transition-colors hover:text-[#ededed]"
                >
                  {showPassword ? (
                    <EyeOff size={17} strokeWidth={1.75} />
                  ) : (
                    <Eye size={17} strokeWidth={1.75} />
                  )}
                </button>
              </div>
            </div>

            {error && (
              <p
                role="alert"
                className="rounded-xl border border-red-400/20 bg-red-400/[0.06] px-3.5 py-2.5 text-[13px] leading-relaxed text-red-200"
              >
                {error}
              </p>
            )}

            <button
              type="submit"
              disabled={submitting}
              className="mt-1 flex items-center justify-center gap-2 rounded-full border border-white px-5 py-2.5 text-sm font-medium text-white transition-colors hover:bg-white hover:text-black disabled:cursor-not-allowed disabled:opacity-50 disabled:hover:bg-transparent disabled:hover:text-white"
            >
              {submitting && <LoaderCircle size={16} strokeWidth={1.75} className="animate-spin" />}
              {submitting ? t('Masuk…') : t('Masuk')}
            </button>
          </form>
        </div>

        <p className="mt-5 text-center font-mono text-[11px] text-[#71717a]">
          {t('gorvix · panel server')}
        </p>
      </div>
    </main>
  )
}
