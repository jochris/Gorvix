import { ArrowDownToLine, Eraser, SendHorizontal } from 'lucide-react'
import { useEffect, useLayoutEffect, useRef, useState } from 'react'
import type { ServerStatus } from '../lib/api'
import { translateBackendText } from '../lib/translate'
import { useI18n } from '../lib/i18n'

type LineKind = 'stdout' | 'stderr' | 'system' | 'system-start' | 'system-exit' | 'command'

interface ConsoleLine {
  id: number
  stream: string
  kind: LineKind
  text: string
  at?: string
  backlog?: boolean
}

type ConnectionState = 'menyambung' | 'terhubung' | 'terputus'

const MAX_LINES = 1000

function classifyLine(stream: string, text: string, kind?: string): LineKind {
  if (
    kind === 'stdout' ||
    kind === 'stderr' ||
    kind === 'system' ||
    kind === 'system-start' ||
    kind === 'system-exit' ||
    kind === 'command'
  ) {
    return kind
  }
  if (stream === 'command') return 'command'
  if (stream === 'stderr' || stream === 'error') return 'stderr'
  if (stream === 'system' || text.startsWith('[gorvix]')) {
    if (text.startsWith('[gorvix] start') || text.includes('server dimulai')) return 'system-start'
    if (text.startsWith('[gorvix] exit') || text.includes('server dihentikan')) return 'system-exit'
    return 'system'
  }
  return 'stdout'
}

function lineClass(line: ConsoleLine): string {
  switch (line.kind) {
    case 'stderr':
      return 'text-red-400'
    case 'command':
      return 'font-medium text-[#00fa9a]'
    case 'system-start':
      return 'font-semibold text-cyan-300'
    case 'system-exit':
      return 'font-semibold text-amber-400'
    case 'system':
      return 'text-sky-400'
    default:
      return 'text-zinc-100'
  }
}

const ANSI_COLORS: Record<number, string> = {
  30: '#52525b',
  31: '#f87171',
  32: '#4ade80',
  33: '#facc15',
  34: '#60a5fa',
  35: '#e879f9',
  36: '#22d3ee',
  37: '#e4e4e7',
  90: '#71717a',
  91: '#fca5a5',
  92: '#86efac',
  93: '#fde047',
  94: '#93c5fd',
  95: '#f0abfc',
  96: '#67e8f9',
  97: '#fafafa',
}

interface AnsiSpan {
  text: string
  style: React.CSSProperties
}

function ansi256Color(code: number): string {
  if (code < 16) return ANSI_COLORS[code < 8 ? 30 + code : 90 + code - 8] ?? '#e4e4e7'
  if (code >= 232) {
    const value = 8 + (code - 232) * 10
    return `rgb(${value}, ${value}, ${value})`
  }
  const index = code - 16
  const channel = (value: number) => (value === 0 ? 0 : 55 + value * 40)
  return `rgb(${channel(Math.floor(index / 36))}, ${channel(Math.floor(index / 6) % 6)}, ${channel(index % 6)})`
}

function parseAnsi(text: string): AnsiSpan[] {
  if (!text.includes('\u001b')) return [{ text, style: {} }]
  const spans: AnsiSpan[] = []
  const pattern = /\u001b\[[0-9;?]*[ -/]*[@-~]|\u001b\][^\u0007\u001b]*(?:\u0007|\u001b\\)|\u001b[@-Z\\-_]/g
  let style: React.CSSProperties = {}
  let last = 0
  let match: RegExpExecArray | null
  while ((match = pattern.exec(text)) !== null) {
    if (match.index > last) spans.push({ text: text.slice(last, match.index), style: { ...style } })
    last = match.index + match[0].length
    if (!match[0].endsWith('m')) continue
    const codes = match[0]
      .slice(2, -1)
      .split(';')
      .map((part) => (part === '' ? 0 : Number(part)))
    for (let i = 0; i < codes.length; i++) {
      const code = codes[i]
      if (code === 0) style = {}
      else if (code === 1) style = { ...style, fontWeight: 700 }
      else if (code === 2) style = { ...style, opacity: 0.65 }
      else if (code === 22) style = { ...style, fontWeight: undefined, opacity: undefined }
      else if (code === 39) style = { ...style, color: undefined }
      else if (code === 49) style = { ...style, backgroundColor: undefined }
      else if (ANSI_COLORS[code]) style = { ...style, color: ANSI_COLORS[code] }
      else if (code >= 40 && code <= 47) style = { ...style, backgroundColor: ANSI_COLORS[code - 10] }
      else if (code >= 100 && code <= 107) style = { ...style, backgroundColor: ANSI_COLORS[code - 10] }
      else if ((code === 38 || code === 48) && codes[i + 1] === 5 && codes[i + 2] !== undefined) {
        const color = ansi256Color(codes[i + 2])
        style = code === 38 ? { ...style, color } : { ...style, backgroundColor: color }
        i += 2
      } else if (
        (code === 38 || code === 48) &&
        codes[i + 1] === 2 &&
        codes[i + 4] !== undefined
      ) {
        const color = `rgb(${codes[i + 2]}, ${codes[i + 3]}, ${codes[i + 4]})`
        style = code === 38 ? { ...style, color } : { ...style, backgroundColor: color }
        i += 4
      }
    }
  }
  if (last < text.length) spans.push({ text: text.slice(last), style: { ...style } })
  return spans.length > 0 ? spans : [{ text: '', style: {} }]
}

function LineText({ text }: { text: string }) {
  return (
    <>
      {parseAnsi(text).map((span, index) => (
        <span key={index} style={span.style}>
          {span.text}
        </span>
      ))}
    </>
  )
}

interface ConsoleProps {
  serverId: string
  status: ServerStatus
  runtimeMode: 'process' | 'docker'
  canCommand?: boolean
}

export default function Console({ serverId, status, runtimeMode, canCommand = true }: ConsoleProps) {
  const { t, lang } = useI18n()
  const [lines, setLines] = useState<ConsoleLine[]>([])
  const [connection, setConnection] = useState<ConnectionState>('menyambung')
  const [following, setFollowing] = useState(true)
  const [input, setInput] = useState('')
  const socketRef = useRef<WebSocket | null>(null)
  const scrollRef = useRef<HTMLDivElement | null>(null)
  const nextIdRef = useRef(1)
  const historyRef = useRef<string[]>([])
  const historyIndexRef = useRef(-1)
  const followingRef = useRef(true)
  const autoScrollTopRef = useRef(-1)

  useEffect(() => {
    followingRef.current = following
  }, [following])

  useEffect(() => {
    let closed = false
    let retryTimer: ReturnType<typeof setTimeout> | undefined

    function append(line: Omit<ConsoleLine, 'id'>) {
      const id = nextIdRef.current++
      setLines((prev) => {
        const next = [...prev, { ...line, id }]
        return next.length > MAX_LINES ? next.slice(next.length - MAX_LINES) : next
      })
    }

    function connect() {
      setConnection('menyambung')
      const protocol = window.location.protocol === 'https:' ? 'wss:' : 'ws:'
      const socket = new WebSocket(
        `${protocol}//${window.location.host}/api/servers/${serverId}/console`,
      )
      socketRef.current = socket

      socket.onopen = () => {
        if (!closed) setConnection('terhubung')
      }
      socket.onmessage = (event) => {
        let msg: {
          type?: string
          stream?: string
          kind?: string
          text?: string
          at?: string
          backlog?: boolean
          message?: string
        }
        try {
          msg = JSON.parse(event.data as string)
        } catch {
          return
        }
        if (msg.type === 'line' && typeof msg.text === 'string') {
          const stream = msg.stream ?? 'stdout'
          append({
            stream,
            kind: classifyLine(stream, msg.text, msg.kind),
            text: msg.text,
            at: msg.at,
            backlog: msg.backlog,
          })
        } else if (msg.type === 'error' && typeof msg.message === 'string') {
          append({ stream: 'error', kind: 'stderr', text: msg.message })
        }
      }
      socket.onclose = () => {
        if (closed) return
        setConnection('terputus')
        retryTimer = setTimeout(connect, 3000)
      }
      socket.onerror = () => socket.close()
    }

    connect()
    return () => {
      closed = true
      if (retryTimer) clearTimeout(retryTimer)
      socketRef.current?.close()
      socketRef.current = null
    }
  }, [serverId])

  function scrollToBottom() {
    const el = scrollRef.current
    if (!el) return
    el.scrollTop = el.scrollHeight
    autoScrollTopRef.current = el.scrollTop
  }

  useLayoutEffect(() => {
    if (followingRef.current) scrollToBottom()
  }, [lines])

  useEffect(() => {
    if (!following) return
    const frame = requestAnimationFrame(scrollToBottom)
    return () => cancelAnimationFrame(frame)
  }, [following])

  function onScroll() {
    const el = scrollRef.current
    if (!el) return
    if (Math.abs(el.scrollTop - autoScrollTopRef.current) < 2) return
    const nearBottom = el.scrollHeight - el.scrollTop - el.clientHeight < 80
    if (nearBottom !== followingRef.current) setFollowing(nearBottom)
  }

  function jumpToBottom() {
    setFollowing(true)
    scrollToBottom()
  }

  function send(event: React.FormEvent) {
    event.preventDefault()
    const text = input
    if (!text.trim() || socketRef.current?.readyState !== WebSocket.OPEN) return
    socketRef.current.send(JSON.stringify({ type: 'command', text }))
    historyRef.current = [text, ...historyRef.current].slice(0, 50)
    historyIndexRef.current = -1
    setInput('')
    jumpToBottom()
  }

  function onInputKeyDown(event: React.KeyboardEvent<HTMLInputElement>) {
    if (event.key === 'ArrowUp') {
      event.preventDefault()
      const next = Math.min(historyIndexRef.current + 1, historyRef.current.length - 1)
      if (next >= 0) {
        historyIndexRef.current = next
        setInput(historyRef.current[next])
      }
    } else if (event.key === 'ArrowDown') {
      event.preventDefault()
      const next = historyIndexRef.current - 1
      historyIndexRef.current = next
      setInput(next >= 0 ? historyRef.current[next] : '')
    }
  }

  const running = status === 'running'
  const connected = connection === 'terhubung'
  const canSend = canCommand && connected && running

  return (
    <section
      className="-mx-3 mt-2 bg-black sm:mx-0 sm:rounded-lg"
      aria-label={t('Console')}
    >
      <div className="flex items-center justify-between gap-3 px-3 pb-1 pt-2.5">
        <span
          className={`rounded-sm px-1.5 py-0.5 text-[10px] font-semibold uppercase tracking-[0.08em] ${
            running
              ? 'bg-emerald-500/15 text-emerald-400'
              : status === 'error'
                ? 'bg-red-500/15 text-red-400'
                : 'bg-white/10 text-zinc-400'
          }`}
        >
          {running ? 'Running' : status === 'error' ? 'Error' : 'Stopped'}
        </span>
        <div className="flex items-center gap-3">
          <span className="flex items-center gap-1.5 text-[11px] text-[#71717a]">
            <span
              aria-hidden="true"
              className={`h-1.5 w-1.5 rounded-full ${
                connected ? 'bg-[#00fa9a]' : connection === 'menyambung' ? 'bg-amber-400' : 'bg-[#f51313]'
              }`}
            />
            {connection === 'terhubung'
              ? t('Terhubung')
              : connection === 'menyambung'
                ? t('Menyambung')
                : t('Terputus, nyambung ulang')}
          </span>
          <button
            type="button"
            onClick={() => {
              setLines([])
              setFollowing(true)
            }}
            className="flex items-center gap-1 text-[11px] text-[#a1a1aa] transition-colors hover:text-[#ededed]"
          >
            <Eraser size={11} strokeWidth={1.75} />
            {t('Bersihkan')}
          </button>
        </div>
      </div>

      <div className="relative">
        <div
          ref={scrollRef}
          onScroll={onScroll}
          className="h-[44dvh] max-h-[420px] min-h-64 overflow-x-hidden overflow-y-auto bg-black px-3 py-2 font-mono text-[10.5px] leading-[1.5] sm:h-[380px] sm:text-[12px]"
        >
          {lines.length === 0 ? (
            <p className="text-[#71717a]">
              {running
                ? t('Belum ada output dari server.')
                : t('Server berhenti. Output terakhir bakal tampil di sini.')}
            </p>
          ) : (
            lines.map((line) => (
              <div
                key={line.id}
                data-kind={line.kind}
                className={`min-w-0 whitespace-pre-wrap break-all ${
                  line.kind === 'stderr' ? 'bg-red-500/[0.06]' : ''
                } ${lineClass(line)}`}
              >
                {line.kind === 'command' ? '> ' : ''}
                <LineText
                  text={
                    line.kind.startsWith('system') || line.stream === 'error'
                      ? translateBackendText(line.text, lang)
                      : line.text
                  }
                />
              </div>
            ))
          )}
        </div>
        {!following && (
          <button
            type="button"
            onClick={jumpToBottom}
            className="absolute bottom-3 right-3 flex items-center gap-1.5 rounded-full bg-white px-3 py-1.5 text-[12px] font-medium text-black transition-colors hover:bg-white/85"
          >
            <ArrowDownToLine size={13} strokeWidth={1.75} />
            {t('Ke bawah')}
          </button>
        )}
      </div>

      {!canCommand ? (
        <p className="bg-white/[0.03] px-3 py-2.5 text-[12px] text-[#71717a]">
          {t('Kamu cuma bisa lihat console server ini, kirim command tidak diizinkan.')}
        </p>
      ) : (
        <form onSubmit={send} className="flex items-center gap-2 bg-white/[0.03] px-3 py-2">
          <span aria-hidden="true" className="shrink-0 font-mono text-[11px] text-[#52525b]">
            &gt;&gt;
          </span>
          <input
            value={input}
            onChange={(event) => setInput(event.target.value)}
            onKeyDown={onInputKeyDown}
            disabled={!canSend}
            placeholder={
              !connected
                ? t('Console belum terhubung')
                : running
                  ? t('Ketik command lalu Enter')
                  : t('Server berhenti, command tidak bisa dikirim')
            }
            className="min-w-0 flex-1 bg-transparent font-mono text-[11px] text-[#ededed] outline-none placeholder:font-mono placeholder:text-[11px] placeholder:text-[#52525b] disabled:opacity-50 sm:text-[12px]"
            aria-label={t('Command console')}
            autoComplete="off"
            spellCheck={false}
          />
          <button
            type="submit"
            disabled={!canSend || !input.trim()}
            aria-label={t('Kirim')}
            className="shrink-0 rounded-md p-1.5 text-[#a1a1aa] transition-colors hover:bg-white/[0.07] hover:text-[#ededed] disabled:cursor-not-allowed disabled:opacity-30"
          >
            <SendHorizontal size={14} strokeWidth={1.75} />
          </button>
        </form>
      )}
      <p className="px-3 py-2 text-[11px] leading-4 text-[#52525b]">
        {runtimeMode === 'docker'
          ? t('Mode Docker: log dari container, command dikirim ke stdin container.')
          : t('Command dikirim ke stdin proses. Server yang jalan dari sebelum backend restart perlu di-restart dulu biar bisa terima command.')}
      </p>
    </section>
  )
}
