import { useEffect, useLayoutEffect, useRef, useState, type ReactNode } from 'react'
import { createPortal } from 'react-dom'

const VIEWPORT_MARGIN = 8
const MENU_GAP = 4

/**
 * Menu dropdown melayang lewat portal ke body dengan posisi fixed dari
 * tombol pemicunya, jadi tidak terpotong overflow kartu/panel induk.
 * Menu rata kanan tombol, membuka ke atas bila ruang di bawah kurang,
 * dan selalu dijepit di dalam viewport. Klik luar, Esc, scroll, dan
 * resize menutupnya. z-index di atas dock mobile (z-30) dan drawer (z-40).
 */
export function FloatingMenu({
  open,
  anchor,
  onClose,
  width = 192,
  children,
}: {
  open: boolean
  /** Tombol titik tiga yang membuka menu ini. */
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
      // Scroll di dalam menu sendiri (menu lebih tinggi dari layar) bukan penutup.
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
      className="fixed z-[60] overflow-y-auto rounded-xl border border-white/10 bg-[#111111] py-1 shadow-2xl shadow-black/60"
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
