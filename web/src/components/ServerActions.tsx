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

export function PowerGroup({
  server,
  busyAction,
  onAction,
  labeled = false,
}: {
  server: GorvixServer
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
      className={`shrink-0 items-stretch overflow-hidden rounded-full border border-white/20 ${
        labeled ? 'flex w-full sm:inline-flex sm:w-auto' : 'inline-flex'
      }`}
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
            className={`flex h-9 items-center justify-center gap-1.5 text-[13px] font-medium text-[#ededed] transition-colors hover:bg-white/10 active:bg-white/15 disabled:cursor-not-allowed disabled:opacity-35 disabled:hover:bg-transparent ${
              labeled ? 'flex-1 px-3 sm:h-10 sm:flex-none sm:px-4' : 'w-9'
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

export function ServerMenu({
  server,
  busy = false,
  onOpen,
  canClone: canCloneProp = false,
  onClone,
  onDelete,
}: {
  server: GorvixServer
  busy?: boolean
  onOpen?: () => void
  canClone?: boolean
  onClone: () => void
  onDelete: () => void
}) {
  const { t } = useI18n()
  const [open, setOpen] = useState(false)
  const anchorRef = useRef<HTMLButtonElement>(null)
  const canClone = canCloneProp && serverCanClone(server)
  const canDelete = server.access_role !== 'subuser'

  if (!onOpen && !canClone && !canDelete) return null

  return (
    <span className="relative shrink-0" onClick={(e) => e.stopPropagation()}>
      <button
        ref={anchorRef}
        type="button"
        className="flex h-9 w-9 items-center justify-center rounded-lg text-[#a1a1aa] transition-colors hover:bg-white/5 hover:text-[#ededed] active:bg-white/10"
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
