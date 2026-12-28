import { createContext, use, useEffect, type ReactNode } from 'react'

export type Part = 'posts' | 'directories' | 'links' | 'websites'

/** The parts of the window of settings. */
export type SettingsSection = 'account' | 'appearance' | 'assistants' | 'publish' | 'privacy' | 'update'

export interface Shell {
  go: (part: Part) => void
  /** Runs next now, or after the person agreed to lose unsaved changes. */
  leave: (next: () => void) => void
  setUnsaved: (unsaved: boolean) => void
  /** Opens the window of settings, above the page, which stays as it is. */
  settings: (at?: SettingsSection) => void
}

export const ShellContext = createContext<Shell>({ go: () => {}, leave: (next) => next(), setUnsaved: () => {}, settings: () => {} })
export const useShell = () => use(ShellContext)

/** Tells the frame of the app that there is something to lose. */
export function useUnsaved(unsaved: boolean) {
  const { setUnsaved } = useShell()
  useEffect(() => {
    setUnsaved(unsaved)
    return () => setUnsaved(false)
  }, [unsaved, setUnsaved])
}

/** The heading of a page. The words between two asterisks carry the accent. */
export function PageHead({ number, label, heading, intro }: { number?: string; label: string; heading: string; intro?: string }) {
  return (
    <header className="relative mb-6">
      <div aria-hidden className="page-grid pointer-events-none absolute -inset-x-8 -top-8 h-40" />
      <div className="relative">
        <p className="label-mono mb-2 text-faint">
          {number && <span className="text-accent">{number} · </span>}
          {label}
        </p>
        <h1 className="text-[26px] leading-tight font-semibold tracking-tight">{accent(heading)}</h1>
        {intro && <p className="mt-1.5 max-w-2xl text-pretty text-soft">{intro}</p>}
      </div>
    </header>
  )
}

function accent(heading: string): ReactNode {
  return heading.split('*').map((part, i) =>
    i % 2 ? (
      <span key={i} className="accent-phrase">
        {part}
      </span>
    ) : (
      part
    ),
  )
}
