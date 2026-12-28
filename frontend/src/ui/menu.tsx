import { Check, ChevronRight } from 'lucide-react'
import { useEffect, useId, useRef, useState, type ComponentType, type KeyboardEvent, type ReactNode } from 'react'

export interface MenuItem {
  label: string
  icon?: ComponentType<{ className?: string }>
  /** Shown at the end of the row: a shortcut or a number. */
  end?: string
  /** One choice out of several, marked when it is the current one. */
  checked?: boolean
  onSelect?: () => void
  /** A menu of its own, opened to the side. */
  items?: MenuItem[]
}

/** null draws a line between two groups. */
export type MenuEntry = MenuItem | null

/** How the menu was opened: from the keys, the first item gets the focus. */
type Opened = 'keys' | 'mouse'

const itemsOf = (list: HTMLElement | null) =>
  Array.from(list?.children ?? [])
    .map((li) => li.firstElementChild)
    .filter((el): el is HTMLElement => el instanceof HTMLElement && (el.getAttribute('role') ?? '').startsWith('menuitem'))

/**
 * A button that opens a menu above it, as at the foot of the side bar, or below it. The menu closes on a
 * choice, on Escape, on Tab and on a click elsewhere; the focus then goes back to the button.
 */
export function MenuButton({
  label,
  entries,
  header,
  children,
  className,
  below,
  disabled,
}: {
  label: string
  entries: MenuEntry[]
  header?: ReactNode
  children: ReactNode
  className: string
  below?: boolean
  disabled?: boolean
}) {
  const [open, setOpen] = useState<Opened>()
  const wrap = useRef<HTMLDivElement>(null)
  const button = useRef<HTMLButtonElement>(null)
  const id = useId()
  useEffect(() => {
    if (!open) return
    const outside = (e: PointerEvent) => {
      if (!(e.target instanceof Node && wrap.current?.contains(e.target))) setOpen(undefined)
    }
    document.addEventListener('pointerdown', outside)
    return () => document.removeEventListener('pointerdown', outside)
  }, [open])
  const done = (chosen?: () => void, refocus = true) => {
    setOpen(undefined)
    if (refocus) button.current?.focus()
    chosen?.()
  }
  return (
    <div ref={wrap} className="relative">
      <button
        ref={button}
        type="button"
        disabled={disabled}
        aria-haspopup="menu"
        aria-expanded={open !== undefined}
        aria-controls={open ? id : undefined}
        // A click from Enter or Space has no count of clicks.
        onClick={(e) => setOpen(open ? undefined : e.detail === 0 ? 'keys' : 'mouse')}
        onKeyDown={(e) => {
          if (e.key === 'ArrowUp' || e.key === 'ArrowDown') {
            e.preventDefault()
            setOpen('keys')
          }
        }}
        className={className}
      >
        {children}
      </button>
      {open && (
        <div className={`absolute left-0 z-30 w-64 rounded-xl border border-line bg-page p-1.5 shadow-lg ${below ? 'top-full mt-1' : 'bottom-full mb-2'}`}>
          {header}
          <MenuList id={id} label={label} entries={entries} opened={open} onDone={done} />
        </div>
      )}
    </div>
  )
}

function MenuList({
  id,
  label,
  entries,
  opened,
  onDone,
  onBack,
  className = '',
}: {
  id?: string
  label: string
  entries: MenuEntry[]
  opened: Opened | undefined
  /** Closes the whole menu, then runs what was chosen. */
  onDone: (chosen?: () => void, refocus?: boolean) => void
  /** Closes this side menu only. */
  onBack?: () => void
  className?: string
}) {
  const ref = useRef<HTMLUListElement>(null)
  const [side, setSide] = useState<{ at: number; opened: Opened | undefined }>()
  useEffect(() => {
    if (opened === 'keys') itemsOf(ref.current)[0]?.focus()
    else if (opened === 'mouse') ref.current?.focus()
  }, [opened])

  const onKeyDown = (e: KeyboardEvent<HTMLUListElement>) => {
    const items = itemsOf(ref.current)
    const at = items.findIndex((el) => el === document.activeElement)
    const targets: Record<string, number> = { ArrowDown: at + 1, ArrowUp: at < 0 ? -1 : at - 1, Home: 0, End: items.length - 1 }
    const to = targets[e.key]
    if (to !== undefined) items[(to + items.length) % items.length]?.focus()
    else if (e.key === 'Escape' || (e.key === 'ArrowLeft' && onBack)) (onBack ?? onDone)()
    else if (e.key === 'Tab') {
      onDone(undefined, false)
      return
    } else return
    // A side menu sits inside the item that opened it: its keys are its own.
    e.preventDefault()
    e.stopPropagation()
  }

  return (
    <ul ref={ref} id={id} role="menu" aria-label={label} tabIndex={-1} onKeyDown={onKeyDown} className={`outline-none ${className}`}>
      {entries.map((entry, i) => {
        if (!entry) return <li key={i} role="separator" className="mx-1 my-1.5 border-t border-line" />
        const Icon = entry.icon
        const sub = entry.items
        const openSide = (how: Opened | undefined) => setSide({ at: i, opened: how })
        return (
          <li key={i} role="none" className="relative" onMouseEnter={() => (sub ? openSide(undefined) : setSide(undefined))}>
            <button
              type="button"
              tabIndex={-1}
              role={entry.checked === undefined ? 'menuitem' : 'menuitemradio'}
              aria-checked={entry.checked}
              aria-haspopup={sub ? 'menu' : undefined}
              aria-expanded={sub ? side?.at === i : undefined}
              onClick={(e) => (sub ? openSide(e.detail === 0 ? 'keys' : 'mouse') : onDone(entry.onSelect))}
              onKeyDown={(e) => {
                if (sub && e.key === 'ArrowRight') {
                  e.preventDefault()
                  e.stopPropagation()
                  openSide('keys')
                }
              }}
              className="flex h-9 w-full items-center gap-2.5 rounded-md px-2.5 text-left outline-none hover:bg-plane focus:bg-plane"
            >
              {Icon && <Icon className="size-4 shrink-0 text-soft" />}
              <span className="min-w-0 flex-1 truncate">{entry.label}</span>
              {entry.end && <span className="shrink-0 font-mono text-xs text-faint">{entry.end}</span>}
              {entry.checked && <Check aria-hidden className="size-4 shrink-0 text-accent" />}
              {sub && <ChevronRight aria-hidden className="size-4 shrink-0 text-faint" />}
            </button>
            {sub && side?.at === i && (
              <MenuList
                label={entry.label}
                entries={sub}
                opened={side.opened}
                onDone={onDone}
                onBack={() => {
                  setSide(undefined)
                  const item = ref.current?.children[i]?.firstElementChild
                  if (item instanceof HTMLElement) item.focus()
                }}
                // Opens upwards from its item: the menu is at the foot of the window.
                className="absolute bottom-0 left-full z-30 ml-2 w-56 rounded-xl border border-line bg-page p-1.5 shadow-lg"
              />
            )}
          </li>
        )
      })}
    </ul>
  )
}
