import { X } from 'lucide-react'
import { useId, useLayoutEffect, useRef, type ReactNode } from 'react'
import { useAction } from '../hooks'
import { useI18n } from '../i18n'
import { Button, FaultNotice, IconButton } from './basics'

/**
 * A window above the page. The browser itself keeps the focus inside, closes it with Escape
 * and gives the focus back. The element marked with data-first gets the focus at the start;
 * React's autoFocus comes too early, while the window is still closed.
 */
export function Dialog({ title, onClose, children, footer, wide }: { title: string; onClose: () => void; children: ReactNode; footer?: ReactNode; wide?: boolean }) {
  const { t } = useI18n()
  const ref = useRef<HTMLDialogElement>(null)
  const id = useId()
  // A layout effect, because the browser gives the focus back only while the window is still
  // part of the page.
  useLayoutEffect(() => {
    const dialog = ref.current
    dialog?.showModal()
    dialog?.querySelector<HTMLElement>('[data-first]')?.focus()
    return () => dialog?.close()
  }, [])
  return (
    <dialog
      ref={ref}
      aria-labelledby={id}
      onCancel={(e) => {
        e.preventDefault()
        onClose()
      }}
      className={`max-h-[88vh] w-[calc(100vw-4rem)] flex-col rounded-xl border border-line bg-page p-0 text-text open:flex ${wide ? 'max-w-3xl' : 'max-w-lg'}`}
    >
      <header className="flex shrink-0 items-center justify-between gap-4 border-b border-line px-5 py-3">
        <h2 id={id} className="text-base font-semibold break-words">
          {title}
        </h2>
        <IconButton label={t('do.close')} icon={X} onClick={onClose} />
      </header>
      {/* Not flex-1: Safari's engine would then give the content no height at all. */}
      <div className="min-h-0 space-y-4 overflow-y-auto px-5 py-4">{children}</div>
      {footer && <footer className="flex shrink-0 flex-wrap items-center justify-end gap-2 border-t border-line px-5 py-3">{footer}</footer>}
    </dialog>
  )
}

/** Asks before something is lost or changes for good. The safe answer has the focus. */
export function Ask({
  title,
  text,
  yes,
  no,
  kind = 'danger',
  onYes,
  onNo,
}: {
  title: string
  text: string
  yes: string
  no?: string
  kind?: 'danger' | 'primary'
  onYes: () => Promise<unknown> | void
  onNo: () => void
}) {
  const { t } = useI18n()
  const go = useAction(async () => onYes())
  return (
    <Dialog
      title={title}
      onClose={onNo}
      footer={
        <>
          <Button data-first onClick={onNo}>
            {no ?? t('do.cancel')}
          </Button>
          <Button kind={kind} busy={go.busy} onClick={() => void go.run()}>
            {yes}
          </Button>
        </>
      }
    >
      <p>{text}</p>
      <FaultNotice fault={go.error} />
    </Dialog>
  )
}
