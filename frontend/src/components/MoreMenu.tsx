import { useEffect, useId, useRef, useState } from 'react'
import { buttonClass, focusRing } from '../lib/ui'

export interface MoreMenuItem {
  label: string
  onSelect: () => void
  danger?: boolean
  disabled?: boolean
}

interface Props {
  items: MoreMenuItem[]
  /** Nome acessível do botão, ex.: 'Mais ações de "Mesa"'. */
  label: string
}

const itemClass = `block w-full text-left px-4 py-2.5 text-sm transition-colors duration-fast hover:bg-neutral-100 disabled:opacity-55 ${focusRing}`

// Menu "Mais ações": abre com Enter/Espaço/seta para baixo, setas e Home/End andam pelos itens,
// Esc e Tab fecham, e o foco volta ao botão ao fechar (inclusive ao escolher um item).
export default function MoreMenu({ items, label }: Props) {
  const [open, setOpen] = useState(false)
  const root = useRef<HTMLDivElement>(null)
  const trigger = useRef<HTMLButtonElement>(null)
  const menuId = useId()

  const close = (restoreFocus: boolean) => {
    setOpen(false)
    if (restoreFocus) trigger.current?.focus()
  }

  useEffect(() => {
    if (!open) return
    root.current?.querySelector<HTMLElement>('[role="menuitem"]:not([disabled])')?.focus()
    const onDown = (e: MouseEvent) => {
      if (!root.current?.contains(e.target as Node)) setOpen(false)
    }
    document.addEventListener('mousedown', onDown)
    return () => document.removeEventListener('mousedown', onDown)
  }, [open])

  const onMenuKey = (e: React.KeyboardEvent) => {
    const els = Array.from(root.current?.querySelectorAll<HTMLElement>('[role="menuitem"]:not([disabled])') ?? [])
    const i = els.indexOf(document.activeElement as HTMLElement)
    if (e.key === 'Escape') { e.preventDefault(); e.stopPropagation(); close(true) }
    // Foco no botão antes de fechar, sem preventDefault: o Tab segue a partir do botão, não do item que some.
    else if (e.key === 'Tab') close(true)
    else if (e.key === 'ArrowDown') { e.preventDefault(); els[(i + 1) % els.length]?.focus() }
    else if (e.key === 'ArrowUp') { e.preventDefault(); els[(i - 1 + els.length) % els.length]?.focus() }
    else if (e.key === 'Home') { e.preventDefault(); els[0]?.focus() }
    else if (e.key === 'End') { e.preventDefault(); els[els.length - 1]?.focus() }
  }

  if (items.length === 0) return null

  return (
    <div ref={root} className="relative">
      <button ref={trigger} type="button" aria-haspopup="menu" aria-expanded={open}
        aria-controls={open ? menuId : undefined} aria-label={label}
        onClick={() => setOpen(o => !o)}
        className={buttonClass('ghost')}>
        Mais ações
        <svg aria-hidden="true" viewBox="0 0 24 24" className={`h-4 w-4 transition-transform duration-fast ${open ? 'rotate-180' : ''}`} fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
          <path d="m6 9 6 6 6-6" />
        </svg>
      </button>
      {open && (
        <div id={menuId} role="menu" aria-label={label} onKeyDown={onMenuKey}
          className="absolute right-0 z-20 mt-2 min-w-48 rounded-card border border-line bg-surface py-1 shadow-md animate-menu-in">
          {items.map(it => (
            <button key={it.label} type="button" role="menuitem" disabled={it.disabled}
              onClick={() => { close(true); it.onSelect() }}
              className={`${itemClass} ${it.danger ? 'text-danger' : 'text-ink'}`}>
              {it.label}
            </button>
          ))}
        </div>
      )}
    </div>
  )
}
