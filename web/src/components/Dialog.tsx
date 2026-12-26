import { createContext, useCallback, useContext, useEffect, useRef, useState, type ReactNode } from 'react'
import { createPortal } from 'react-dom'
import { X } from 'lucide-react'
import { useI18n } from '../lib/i18n'

type ConfirmOptions = string
type PromptOptions = { message: string; initial?: string }
type DialogState =
  | { kind: 'confirm'; options: ConfirmOptions; resolve: (value: boolean) => void }
  | { kind: 'prompt'; options: PromptOptions; resolve: (value: string | null) => void }
  | null

const DialogContext = createContext<{
  confirm: (message: string) => Promise<boolean>
  prompt: (message: string, initial?: string) => Promise<string | null>
}>({ confirm: async () => false, prompt: async () => null })

export function useDialog() {
  return useContext(DialogContext)
}

export function DialogProvider({ children }: { children: ReactNode }) {
  const { t } = useI18n()
  const [state, setState] = useState<DialogState>(null)
  const [value, setValue] = useState('')
  const inputRef = useRef<HTMLInputElement>(null)
  const confirmRef = useRef<HTMLButtonElement>(null)

  const confirm = useCallback((message: string) => {
    return new Promise<boolean>((resolve) => setState({ kind: 'confirm', options: message, resolve }))
  }, [])

  const prompt = useCallback((message: string, initial?: string) => {
    setValue(initial ?? '')
    return new Promise<string | null>((resolve) => setState({ kind: 'prompt', options: { message, initial }, resolve }))
  }, [])

  const close = useCallback(() => {
    if (!state) return
    if (state.kind === 'confirm') state.resolve(false)
    else state.resolve(null)
    setState(null)
  }, [state])

  useEffect(() => {
    if (!state) return
    if (state.kind === 'prompt') inputRef.current?.focus()
    else confirmRef.current?.focus()
    function onKey(event: KeyboardEvent) {
      if (event.key === 'Escape') close()
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [state, close])

  function submit() {
    if (!state) return
    if (state.kind === 'confirm') state.resolve(true)
    else state.resolve(value)
    setState(null)
  }

  return (
    <DialogContext.Provider value={{ confirm, prompt }}>
      {children}
      {state &&
        createPortal(
          <div className="fixed inset-0 z-[80] flex items-end justify-center bg-black/70 p-4 sm:items-center" onMouseDown={close}>
            <div
              role="dialog"
              aria-modal="true"
              className="w-full max-w-sm rounded-2xl bg-[#161616] p-5 shadow-2xl"
              onMouseDown={(event) => event.stopPropagation()}
            >
              <div className="flex items-start justify-between gap-4">
                <p className="text-sm leading-relaxed text-white">{state.kind === 'confirm' ? state.options : state.options.message}</p>
                <button type="button" onClick={close} aria-label={t('Batal')} className="shrink-0 text-zinc-400 hover:text-white">
                  <X size={18} strokeWidth={1.75} />
                </button>
              </div>
              {state.kind === 'prompt' && (
                <input
                  ref={inputRef}
                  value={value}
                  onChange={(event) => setValue(event.target.value)}
                  onKeyDown={(event) => {
                    if (event.key === 'Enter') submit()
                  }}
                  className="mt-4 w-full rounded-xl bg-white/[0.06] px-3 py-2.5 text-sm text-white outline-none focus:bg-white/[0.09]"
                />
              )}
              <div className="mt-5 flex justify-end gap-2">
                <button type="button" onClick={close} className="rounded-full bg-white/[0.06] px-4 py-2 text-sm text-zinc-200 hover:bg-white/[0.1]">
                  {t('Batal')}
                </button>
                <button
                  ref={confirmRef}
                  type="button"
                  onClick={submit}
                  className={
                    state.kind === 'confirm' && /hapus|cabut|restore|buang/i.test(state.options)
                      ? 'rounded-full bg-red-500 px-4 py-2 text-sm font-medium text-white hover:bg-red-400'
                      : 'rounded-full bg-white px-4 py-2 text-sm font-medium text-black hover:bg-zinc-200'
                  }
                >
                  {t('Lanjut')}
                </button>
              </div>
            </div>
          </div>,
          document.body,
        )}
    </DialogContext.Provider>
  )
}
