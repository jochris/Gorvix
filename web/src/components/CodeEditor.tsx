import { useMemo, useRef } from 'react'
import { highlightCode, languageForPath, languageLabel } from '../lib/highlight'
import { useI18n } from '../lib/i18n'

export default function CodeEditor({
  path,
  content,
  readOnly,
  onChange,
  onSave,
}: {
  path: string
  content: string
  readOnly: boolean
  onChange: (value: string) => void
  onSave: () => void
}) {
  const { t } = useI18n()
  const preRef = useRef<HTMLPreElement>(null)
  const gutterRef = useRef<HTMLDivElement>(null)
  const language = languageForPath(path)
  const highlighted = useMemo(() => highlightCode(content, language), [content, language])
  const lineCount = useMemo(() => content.split('\n').length, [content])
  const gutterWidth = `${String(lineCount).length + 2.5}ch`

  function syncScroll(el: HTMLTextAreaElement) {
    if (preRef.current) {
      preRef.current.scrollTop = el.scrollTop
      preRef.current.scrollLeft = el.scrollLeft
    }
    if (gutterRef.current) gutterRef.current.scrollTop = el.scrollTop
  }

  return (
    <div>
      <div className="flex h-[min(62dvh,34rem)] min-h-72 w-full max-w-full overflow-hidden rounded-b-2xl bg-[#0d1117]">
        <div
          ref={gutterRef}
          aria-hidden="true"
          className="code-editor-text shrink-0 select-none overflow-hidden border-r border-white/[0.06] bg-white/[0.015] py-2.5 pr-2 text-right text-[#52525b]"
          style={{ width: gutterWidth }}
        >
          {Array.from({ length: lineCount }, (_, index) => (
            <div key={index}>{index + 1}</div>
          ))}
        </div>
        <div className="relative min-w-0 flex-1">
          <pre
            ref={preRef}
            aria-hidden="true"
            className="code-editor-text pointer-events-none absolute inset-0 m-0 overflow-hidden whitespace-pre p-2.5 text-[#d6deeb]"
          >
            <code className="code-editor-text">
              {highlighted}
              {'\n'}
            </code>
          </pre>
          <textarea
            value={content}
            onChange={(e) => onChange(e.target.value)}
            onScroll={(e) => syncScroll(e.currentTarget)}
            onKeyDown={(e) => {
              if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 's') {
                e.preventDefault()
                if (!readOnly) onSave()
              }
              if (e.key === 'Tab' && !readOnly) {
                e.preventDefault()
                const el = e.currentTarget
                const { selectionStart, selectionEnd, value } = el
                const next = `${value.slice(0, selectionStart)}  ${value.slice(selectionEnd)}`
                onChange(next)
                requestAnimationFrame(() => {
                  el.selectionStart = el.selectionEnd = selectionStart + 2
                })
              }
            }}
            spellCheck={false}
            readOnly={readOnly}
            wrap="off"
            className="code-editor-text absolute inset-0 h-full w-full resize-none whitespace-pre overflow-auto bg-transparent p-2.5 text-transparent caret-white outline-none selection:bg-white/25 selection:text-transparent"
            aria-label={t('Editor {path}', { path })}
          />
        </div>
      </div>
      <div className="flex items-center gap-2 border-t border-white/[0.06] px-2.5 py-1.5 text-[11px] text-[#71717a] sm:px-4">
        <span>{languageLabel(language)}</span>
        <span aria-hidden="true">|</span>
        <span>{t('{jumlah} baris', { jumlah: lineCount })}</span>
        {readOnly && (
          <>
            <span aria-hidden="true">|</span>
            <span>{t('Hanya baca')}</span>
          </>
        )}
      </div>
    </div>
  )
}
