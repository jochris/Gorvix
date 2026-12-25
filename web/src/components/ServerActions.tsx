import {
  Copy,
  LoaderCircle,
  MoreVertical,
  Play,
  RotateCcw,
  Square,
  SquareArrowOutUpRight,
  Trash2,
} from 'lucide-react'
import { useEffect, useState } from 'react'
import {
  serverCanClone,
  serverHasPermission,
  type GorvixServer,
} from '../lib/api'

export type PowerAction = 'start' | 'restart' | 'stop'

const POWER_BUTTONS: Array<{
  action: PowerAction
  label: string
  icon: typeof Play
  permission: 'power.start' | 'power.restart' | 'power.stop'
}> = [
  { action: 'start', label: 'Start', icon: Play, permission: 'power.start' },
  { action: 'restart', label: 'Restart', icon: RotateCcw, permission: 'power.restart' },
  { action: 'stop', label: 'Stop', icon: Square, permission: 'power.stop' },
]

/**
 * Tombol power satu grup segmented ala Pterodactyl: Start/Restart/Stop
 * nempel jadi satu, tidak jauh-jauhan. `labeled` menampilkan teksnya
 * (detail server), tanpa label cuma ikon (daftar server).
 * Permission subuser dihormati: tombol yang tidak diizinkan tidak tampil.
 */
export function PowerGroup({
  server,
  busyAction,
  onAction,
  labeled = false,
}: {
  server: GorvixServer
  /** Aksi yang lagi jalan di server ini, null kalau tidak ada. */
  busyAction: PowerAction | null
  onAction: (action: PowerAction) => void
  labeled?: boolean
}) {
  const running = server.status === 'running'
  const buttons = POWER_BUTTONS.filter((b) => serverHasPermission(server, b.permission))
  if (buttons.length === 0) return null

  return (
    <span
      className="inline-flex shrink-0 items-stretch overflow-hidden rounded-full border border-white/20"
      role="group"
      aria-label={`Power ${server.name}`}
    >
      {buttons.map(({ action, label, icon: Icon }, index) => {
        const disabled =
          busyAction !== null || (action === 'start' ? running : !running)
        const busy = busyAction === action
        return (
          <button
            key={action}
            type="button"
            disabled={disabled}
            onClick={() => onAction(action)}
            aria-label={`${label} ${server.name}`}
            title={label}
            className={`flex ${labeled ? 'h-10' : 'h-9'} items-center justify-center gap-1.5 text-[13px] font-medium text-[#ededed] transition-colors hover:bg-white/10 active:bg-white/15 disabled:cursor-not-allowed disabled:opacity-35 disabled:hover:bg-transparent ${
              labeled ? 'px-3.5 sm:px-4' : 'w-9'
            } ${index > 0 ? 'border-l border-white/10' : ''} ${
              action === 'start' && !running && busyAction === null
                ? 'bg-white text-black hover:bg-white/85'
                : ''
            }`}
          >
            {busy ? (
              <LoaderCircle size={15} strokeWidth={1.75} className="animate-spin" />
            ) : (
              <Icon size={15} strokeWidth={1.75} />
            )}
            {labeled && label}
          </button>
        )
      })}
    </span>
  )
}

const MENU_ITEM =
  'flex w-full items-center gap-2.5 px-3.5 py-2.5 text-left text-[13px] text-[#ededed] transition-colors hover:bg-white/5 disabled:cursor-not-allowed disabled:opacity-40'

/**
 * Menu titik tiga server: Buka (kalau onOpen diisi), Duplikat, Hapus.
 * Duplikat/Hapus cuma owner/admin; subuser cuma dapat Buka.
 * Di detail server onOpen kosong, jadi isinya Duplikat/Hapus saja,
 * dan menu tidak dirender sama sekali buat subuser.
 */
export function ServerMenu({
  server,
  busy = false,
  menuUp = false,
  onOpen,
  onClone,
  onDelete,
}: {
  server: GorvixServer
  busy?: boolean
  /** Buka menu ke atas biar tidak ketutup dock mobile (baris terakhir). */
  menuUp?: boolean
  onOpen?: () => void
  onClone: () => void
  onDelete: () => void
}) {
  const [open, setOpen] = useState(false)
  const canClone = serverCanClone(server)
  const canDelete = server.access_role !== 'subuser'

  useEffect(() => {
    if (!open) return
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') setOpen(false)
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [open])

  if (!onOpen && !canClone && !canDelete) return null

  return (
    <span className="relative shrink-0" onClick={(e) => e.stopPropagation()}>
      <button
        type="button"
        className="flex h-9 w-9 items-center justify-center rounded-full text-[#a1a1aa] transition-colors hover:bg-white/5 hover:text-[#ededed] active:bg-white/10"
        onClick={() => setOpen((v) => !v)}
        aria-label={`Menu ${server.name}`}
        aria-haspopup="menu"
        aria-expanded={open}
      >
        <MoreVertical size={17} strokeWidth={1.75} />
      </button>
      {open && (
        <>
          <button
            type="button"
            className="fixed inset-0 z-20 cursor-default"
            aria-label="Tutup menu"
            onClick={() => setOpen(false)}
          />
          <span
            role="menu"
            className={`absolute right-0 z-30 block w-48 overflow-hidden rounded-xl border border-white/10 bg-[#111111] py-1 shadow-2xl shadow-black/60 ${
              menuUp ? 'bottom-full mb-1' : 'top-full mt-1'
            }`}
          >
            {onOpen && (
              <button
                type="button"
                role="menuitem"
                className={MENU_ITEM}
                onClick={() => {
                  setOpen(false)
                  onOpen()
                }}
              >
                <SquareArrowOutUpRight size={14} strokeWidth={1.75} className="text-[#a1a1aa]" />
                Buka
              </button>
            )}
            {canClone && (
              <button
                type="button"
                role="menuitem"
                className={MENU_ITEM}
                disabled={busy}
                onClick={() => {
                  setOpen(false)
                  onClone()
                }}
              >
                <Copy size={14} strokeWidth={1.75} className="text-[#a1a1aa]" />
                Duplikat
              </button>
            )}
            {canDelete && (
              <>
                {(onOpen || canClone) && (
                  <span className="my-1 block border-t border-white/[0.06]" />
                )}
                <button
                  type="button"
                  role="menuitem"
                  className={`${MENU_ITEM} text-[#f51313] hover:bg-[#f51313]/10`}
                  disabled={busy}
                  onClick={() => {
                    setOpen(false)
                    onDelete()
                  }}
                >
                  <Trash2 size={14} strokeWidth={1.75} />
                  Hapus
                </button>
              </>
            )}
          </span>
        </>
      )}
    </span>
  )
}
