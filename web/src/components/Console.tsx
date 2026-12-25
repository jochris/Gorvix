import { ArrowDownToLine, Eraser, Pause, Play } from 'lucide-react'
import { useEffect, useRef, useState } from 'react'
import type { ServerStatus } from '../lib/api'
import { LABEL_CLASS } from './ui'

interface ConsoleLine {
  id: number
  stream: string
  text: string
  at?: string
  backlog?: boolean
}

type ConnectionState = 'menyambung' | 'terhubung' | 'terputus'

const MAX_LINES = 1000

function lineClass(line: ConsoleLine): string {
  switch (line.stream) {
    case 'stderr':
    case 'error':
      return 'text-red-300'
    case 'command':
      return 'font-medium text-white'
    case 'system':
      return 'text-[#71717a]'
    case 'log':
      return 'text-[#a1a1aa]'
    default:
      return 'text-[#d4d4d8]'
  }
}

function formatTime(at?: string): string | null {
  if (!at) return null
  const date = new Date(at)
  if (Number.isNaN(date.getTime())) return null
  return date.toLocaleTimeString('id-ID', { hour12: false })
}

interface ConsoleProps {
  serverId: string
  status: ServerStatus
  runtimeMode: 'process' | 'docker'
  /** false buat subuser yang cuma boleh lihat console. */
  canCommand?: boolean
}

export default function Console({ serverId, status, runtimeMode, canCommand = true }: ConsoleProps) {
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
          append({
            stream: msg.stream ?? 'stdout',
            text: msg.text,
            at: msg.at,
            backlog: msg.backlog,
          })
        } else if (msg.type === 'error' && typeof msg.message === 'string') {
          append({ stream: 'error', text: msg.message })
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

  useEffect(() => {
    const el = scrollRef.current
    if (el && following) el.scrollTop = el.scrollHeight
  }, [lines, following])

  function onScroll() {
    const el = scrollRef.current
    if (!el) return
    const nearBottom = el.scrollHeight - el.scrollTop - el.clientHeight < 40
    if (nearBottom !== followingRef.current) setFollowing(nearBottom)
  }

  function jumpToBottom() {
    setFollowing(true)
    const el = scrollRef.current
    if (el) el.scrollTop = el.scrollHeight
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
      className="mt-3 rounded-2xl border border-white/10 bg-white/[0.02] p-4 sm:p-6"
      aria-label="Console"
    >
      <div className="flex flex-wrap items-center justify-between gap-3">
        <p className={LABEL_CLASS}>Console</p>
        <div className="flex flex-wrap items-center gap-2 sm:gap-3">
          <span className="flex items-center gap-1.5 text-[13px] text-[#a1a1aa]">
            <span
              aria-hidden="true"
              className={`h-2 w-2 rounded-full ${
                connected ? 'bg-emerald-400' : connection === 'menyambung' ? 'bg-amber-400' : 'bg-[#f51313]'
              }`}
            />
            {connection === 'terhubung'
              ? 'Terhubung'
              : connection === 'menyambung'
                ? 'Menyambung'
                : 'Terputus, nyambung ulang'}
          </span>
          <button
            type="button"
            onClick={() => setFollowing((v) => !v)}
            className="flex items-center gap-1.5 rounded-full border border-white/20 px-3 py-1.5 text-[13px] font-medium text-[#ededed] transition-colors hover:border-white/40"
          >
            {following ? (
              <Pause size={13} strokeWidth={1.75} />
            ) : (
              <Play size={13} strokeWidth={1.75} />
            )}
            {following ? 'Pause' : 'Lanjut'}
          </button>
          <button
            type="button"
            onClick={() => setLines([])}
            className="flex items-center gap-1.5 rounded-full border border-white/20 px-3 py-1.5 text-[13px] font-medium text-[#ededed] transition-colors hover:border-white/40"
          >
            <Eraser size={13} strokeWidth={1.75} />
            Bersihkan
          </button>
        </div>
      </div>

      <div className="relative mt-4">
        <div
          ref={scrollRef}
          onScroll={onScroll}
          className="h-[52dvh] max-h-96 min-h-56 overflow-x-hidden overflow-y-auto rounded-2xl border border-white/10 bg-white/[0.02] px-3 py-3 sm:h-96 sm:px-4 font-mono text-[13px] leading-relaxed"
        >
          {lines.length === 0 ? (
            <p className="text-[#71717a]">
              {running
                ? 'Belum ada output dari server.'
                : 'Server berhenti. Output terakhir bakal tampil di sini.'}
            </p>
          ) : (
            lines.map((line) => {
              const time = formatTime(line.at)
              return (
                <div key={line.id} className="flex min-w-0 gap-2 sm:gap-3">
                  {time && <span className="hidden shrink-0 text-[#52525b] min-[420px]:block">{time}</span>}
                  <span className={`min-w-0 flex-1 whitespace-pre-wrap break-all ${lineClass(line)}`}>
                    {line.stream === 'command' ? `> ${line.text}` : line.text}
                  </span>
                </div>
              )
            })
          )}
        </div>
        {!following && (
          <button
            type="button"
            onClick={jumpToBottom}
            className="absolute bottom-3 right-3 flex items-center gap-1.5 rounded-full border border-white bg-[#0a0a0a] px-3 py-1.5 text-[13px] font-medium text-white transition-colors hover:bg-white hover:text-black"
          >
            <ArrowDownToLine size={13} strokeWidth={1.75} />
            Ke bawah
          </button>
        )}
      </div>

      {!canCommand ? (
        <p className="mt-3 text-[13px] text-[#71717a]">
          Kamu cuma bisa lihat console server ini, kirim command tidak diizinkan.
        </p>
      ) : (
      <form onSubmit={send} className="mt-3 flex items-center gap-2">
        <span aria-hidden="true" className="font-mono text-sm text-[#71717a]">
          &gt;
        </span>
        <input
          value={input}
          onChange={(event) => setInput(event.target.value)}
          onKeyDown={onInputKeyDown}
          disabled={!canSend}
          placeholder={
            !connected
              ? 'Console belum terhubung'
              : running
                ? 'Ketik command lalu Enter'
                : 'Server berhenti, command tidak bisa dikirim'
          }
          className="min-w-0 flex-1 rounded-xl border border-white/10 bg-white/[0.03] px-3 py-2.5 font-mono sm:px-3.5 text-sm text-[#ededed] outline-none transition-colors placeholder:font-sans placeholder:text-[#71717a] focus:border-white/30 disabled:opacity-50"
          aria-label="Command console"
          autoComplete="off"
          spellCheck={false}
        />
        <button
          type="submit"
          disabled={!canSend || !input.trim()}
          className="shrink-0 rounded-full border border-white px-3.5 py-2.5 sm:px-4 sm:py-2 text-sm font-medium text-white transition-colors hover:bg-white hover:text-black disabled:cursor-not-allowed disabled:opacity-40 disabled:hover:bg-transparent disabled:hover:text-white"
        >
          Kirim
        </button>
      </form>
      )}
      <p className="mt-3 text-[13px] text-[#71717a]">
        {runtimeMode === 'docker'
          ? 'Mode Docker: log dari container, command dikirim ke stdin container.'
          : 'Command dikirim ke stdin proses. Server yang jalan dari sebelum backend restart perlu di-restart dulu biar bisa terima command.'}
      </p>
    </section>
  )
}
