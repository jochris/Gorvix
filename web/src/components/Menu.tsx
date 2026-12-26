import { useEffect, useLayoutEffect, useRef, useState, type ReactNode } from 'react'
import { createPortal } from 'react-dom'

const VIEWPORT_MARGIN = 8
const MENU_GAP = 8

export function Menu({
  open,
  anchor,
  onClose,
  width = 192,
  children,
}: {
  open: boolean
  anchor: HTMLElement | null
  onClose: () => void
  width?: number
  children: ReactNode
}) {
  const menuRef = useRef<HTMLDivElement>(null)
  const [position, setPosition] = useState<{ left: number; top: number; width: number } | null>(
    null,
  )

  useLayoutEffect(() => {
    if (!open || !anchor) {
      setPosition(null)
      return
    }
    const rect = anchor.getBoundingClientRect()
    const menuWidth = Math.min(width, window.innerWidth - VIEWPORT_MARGIN * 2)
    const menuHeight = menuRef.current?.offsetHeight ?? 0
    const left = Math.max(
      VIEWPORT_MARGIN,
      Math.min(rect.right - menuWidth, window.innerWidth - menuWidth - VIEWPORT_MARGIN),
    )
    const spaceBelow = window.innerHeight - rect.bottom - MENU_GAP - VIEWPORT_MARGIN
    const spaceAbove = rect.top - MENU_GAP - VIEWPORT_MARGIN
    let top: number
    if (menuHeight <= spaceBelow || spaceBelow >= spaceAbove) {
      top = rect.bottom + MENU_GAP
    } else {
      top = rect.top - MENU_GAP - menuHeight
    }
    top = Math.max(
      VIEWPORT_MARGIN,
      Math.min(top, window.innerHeight - menuHeight - VIEWPORT_MARGIN),
    )
    setPosition({ left, top, width: menuWidth })
  }, [open, anchor, width])

  useEffect(() => {
    if (!open) return
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') onClose()
    }
    const onPointerDown = (e: PointerEvent) => {
      const target = e.target as Node
      if (menuRef.current?.contains(target)) return
      if (anchor?.contains(target)) return
      onClose()
    }
    const onScrollOrResize = (e: Event) => {
      if (e.type === 'scroll' && menuRef.current?.contains(e.target as Node)) return
      onClose()
    }
    window.addEventListener('keydown', onKey)
    window.addEventListener('pointerdown', onPointerDown, true)
    window.addEventListener('scroll', onScrollOrResize, true)
    window.addEventListener('resize', onScrollOrResize)
    return () => {
      window.removeEventListener('keydown', onKey)
      window.removeEventListener('pointerdown', onPointerDown, true)
      window.removeEventListener('scroll', onScrollOrResize, true)
      window.removeEventListener('resize', onScrollOrResize)
    }
  }, [open, anchor, onClose])

  if (!open || !anchor) return null

  return createPortal(
    <div
      ref={menuRef}
      role="menu"
      onClick={(e) => e.stopPropagation()}
      className="fixed z-[60] overflow-y-auto rounded-2xl border border-white/10 bg-[#262626] py-1.5 shadow-[0_20px_50px_rgba(0,0,0,0.75)] ring-1 ring-black/40"
      style={{
        left: position?.left ?? 0,
        top: position?.top ?? 0,
        width: position?.width ?? width,
        maxHeight: `calc(100dvh - ${VIEWPORT_MARGIN * 2}px)`,
        visibility: position ? 'visible' : 'hidden',
      }}
    >
      {children}
    </div>,
    document.body,
  )
}
