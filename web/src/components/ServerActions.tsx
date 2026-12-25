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
import { useRef, useState } from 'react'
import {
  serverCanClone,
  serverHasPermission,
  type GorvixServer,
} from '../lib/api'
import { useI18n } from '../lib/i18n'
import { FloatingMenu } from './FloatingMenu'

export type PowerAction = 'start' | 'restart' | 'stop'

interface PowerButton {
  action: PowerAction
  label: string
  icon: typeof Play
  permission: 'power.start' | 'power.restart' | 'power.stop'
}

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
  const { t } = useI18n()
  const running = server.status === 'running'
  const powerButtons: PowerButton[] = [
    { action: 'start', label: t('Start'), icon: Play, permission: 'power.start' },
    { action: 'restart', label: t('Restart'), icon: RotateCcw, permission: 'power.restart' },
    { action: 'stop', label: t('Stop'), icon: Square, permission: 'power.stop' },
  ]
  const buttons = powerButtons.filter((b) => serverHasPermission(server, b.permission))
  if (buttons.length === 0) return null

  return (
    <span
      className="inline-flex shrink-0 items-stretch overflow-hidden rounded-full border border-white/20"
      role="group"
      aria-label={t('Power {nama}', { nama: server.name })}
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
  onOpen,
  onClone,
  onDelete,
}: {
  server: GorvixServer
  busy?: boolean
  onOpen?: () => void
  onClone: () => void
  onDelete: () => void
}) {
  const { t } = useI18n()
  const [open, setOpen] = useState(false)
  const anchorRef = useRef<HTMLButtonElement>(null)
  const canClone = serverCanClone(server)
  const canDelete = server.access_role !== 'subuser'

  if (!onOpen && !canClone && !canDelete) return null

  return (
    <span className="relative shrink-0" onClick={(e) => e.stopPropagation()}>
      <button
        ref={anchorRef}
        type="button"
        className="flex h-9 w-9 items-center justify-center rounded-full text-[#a1a1aa] transition-colors hover:bg-white/5 hover:text-[#ededed] active:bg-white/10"
        onClick={() => setOpen((v) => !v)}
        aria-label={t('Menu {nama}', { nama: server.name })}
        aria-haspopup="menu"
        aria-expanded={open}
      >
        <MoreVertical size={17} strokeWidth={1.75} />
      </button>
      <FloatingMenu open={open} anchor={anchorRef.current} onClose={() => setOpen(false)}>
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
                {t('Buka')}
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
                {t('Duplikat')}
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
                  {t('Hapus')}
                </button>
              </>
            )}
      </FloatingMenu>
    </span>
  )
}
