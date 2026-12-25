import { Check, ChevronDown } from 'lucide-react'
import { useRef, useState } from 'react'
import { useI18n, type Lang } from '../lib/i18n'
import { FloatingMenu } from './FloatingMenu'

function FlagID() {
  return (
    <svg viewBox="0 0 24 16" className="h-4 w-6 shrink-0 rounded-[3px] ring-1 ring-white/20" aria-hidden="true">
      <rect width="24" height="8" fill="#e70011" />
      <rect y="8" width="24" height="8" fill="#ffffff" />
    </svg>
  )
}

function FlagEN() {
  return (
    <svg viewBox="0 0 24 16" className="h-4 w-6 shrink-0 rounded-[3px] ring-1 ring-white/20" aria-hidden="true">
      <rect width="24" height="16" fill="#012169" />
      <path d="M0 0 L24 16 M24 0 L0 16" stroke="#ffffff" strokeWidth="3.2" />
      <path d="M0 0 L24 16 M24 0 L0 16" stroke="#C8102E" strokeWidth="1.3" />
      <path d="M12 0 V16 M0 8 H24" stroke="#ffffff" strokeWidth="5.2" />
      <path d="M12 0 V16 M0 8 H24" stroke="#C8102E" strokeWidth="3" />
    </svg>
  )
}

const OPTIONS: Array<{ lang: Lang; name: string; Flag: () => React.JSX.Element }> = [
  { lang: 'id', name: 'Indonesia', Flag: FlagID },
  { lang: 'en', name: 'English', Flag: FlagEN },
]

export default function LanguageSwitcher() {
  const { lang, setLang, t } = useI18n()
  const [open, setOpen] = useState(false)
  const buttonRef = useRef<HTMLButtonElement>(null)
  const CurrentFlag = lang === 'en' ? FlagEN : FlagID

  return (
    <>
      <button
        ref={buttonRef}
        type="button"
        aria-label={t('Pilih bahasa')}
        aria-haspopup="menu"
        aria-expanded={open}
        onClick={() => setOpen((v) => !v)}
        className="flex h-9 shrink-0 items-center gap-1 rounded-full border border-white/10 bg-white/[0.03] px-2 text-[#a1a1aa] transition-colors hover:bg-white/5 hover:text-[#ededed]"
      >
        <CurrentFlag />
        <ChevronDown size={14} strokeWidth={1.75} className={open ? 'rotate-180 transition-transform' : 'transition-transform'} />
      </button>
      <FloatingMenu open={open} anchor={buttonRef.current} onClose={() => setOpen(false)} width={176}>
        {OPTIONS.map(({ lang: optionLang, name, Flag }) => (
          <button
            key={optionLang}
            type="button"
            role="menuitemradio"
            aria-checked={lang === optionLang}
            onClick={() => {
              setLang(optionLang)
              setOpen(false)
            }}
            className={`flex w-full items-center gap-2.5 px-3 py-2 text-left text-sm transition-colors hover:bg-white/5 ${
              lang === optionLang ? 'text-[#ededed]' : 'text-[#a1a1aa]'
            }`}
          >
            <Flag />
            <span className="min-w-0 flex-1 truncate">{name}</span>
            {lang === optionLang && <Check size={15} strokeWidth={1.75} className="shrink-0" />}
          </button>
        ))}
      </FloatingMenu>
    </>
  )
}
