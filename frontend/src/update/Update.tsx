import { Download, ExternalLink, RefreshCw, RotateCw } from 'lucide-react'
import { createContext, use, useCallback, useEffect, useId, useLayoutEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import { api, toFault, type Fault, type update } from '../api'
import { useAction } from '../hooks'
import { useI18n } from '../i18n'
import { useShell } from '../shell'
import { Button, Card, FaultNotice, Loading, Notice } from '../ui/basics'
import { Ask } from '../ui/dialogs'

// The app asks GitHub for its newest release when it starts and when the person presses
// "Kiểm tra cập nhật", never on a timer. A newer release is offered and can wait; one marked
// "[bắt buộc]" closes the app until it is installed. "Cập nhật ngay" installs a release whose
// checksums SEOAIO signed: the Go side reads the list again, checks the signature (and, on
// macOS, the Developer ID and the notarization), replaces the app and starts it.

interface Updates {
  release: update.Release | undefined
  error: Fault | undefined
  checking: boolean
  check: () => Promise<void>
  later: boolean
  postpone: () => void
}

const Context = createContext<Updates>({ release: undefined, error: undefined, checking: false, check: async () => {}, later: false, postpone: () => {} })

export const useUpdates = () => use(Context)

export function UpdateProvider({ children }: { children: ReactNode }) {
  const [release, setRelease] = useState<update.Release>()
  const [error, setError] = useState<Fault>()
  const [checking, setChecking] = useState(false)
  const [later, setLater] = useState(false)
  const latest = useRef(0)
  const check = useCallback(async () => {
    const mine = ++latest.current
    setChecking(true)
    setError(undefined)
    try {
      const r = await api.app.CheckUpdate()
      if (mine === latest.current) setRelease(r)
    } catch (e) {
      if (mine === latest.current) setError(toFault(e))
    } finally {
      if (mine === latest.current) setChecking(false)
    }
  }, [])
  useEffect(() => {
    void check()
  }, [check])
  const value = useMemo(() => ({ release, error, checking, check, later, postpone: () => setLater(true) }), [release, error, checking, check, later])
  return <Context value={value}>{children}</Context>
}

/** True while a required release is not installed: the rest of the app is out of reach. */
export const useBlocked = () => {
  const { release } = useUpdates()
  return Boolean(release?.newer && release.required)
}

function useOpen() {
  return useAction(api.app.Open)
}

/** Installs the release once the person agreed to lose unsaved changes and to the restart. */
function InstallButton({ release, small = false, first = false }: { release: update.Release; small?: boolean; first?: boolean }) {
  const { t } = useI18n()
  const { leave } = useShell()
  const [asking, setAsking] = useState(false)
  return (
    <>
      <Button small={small} kind="primary" icon={RotateCw} data-first={first || undefined} onClick={() => leave(() => setAsking(true))}>
        {t('update.install')}
      </Button>
      {asking && (
        <Ask
          kind="primary"
          title={t('update.install_title', release.latest)}
          text={t('update.install_text', release.latest)}
          yes={t('update.install_yes')}
          no={t('update.later')}
          // The app quits when the new one is in place; a failure shows in the dialog.
          onYes={() => api.app.InstallUpdate()}
          onNo={() => setAsking(false)}
        />
      )}
    </>
  )
}

/** Offers a newer release at the top of every part, until the person puts it off. */
export function UpdateBanner() {
  const { t } = useI18n()
  const { release, later, postpone } = useUpdates()
  const open = useOpen()
  if (!release?.newer || release.required || later) return null
  return (
    <div className="mb-6 space-y-2">
      <Notice
        tone="good"
        action={
          <div className="flex shrink-0 flex-wrap gap-2">
            {release.installable && <InstallButton small release={release} />}
            <Button small kind={release.installable ? 'secondary' : 'primary'} icon={Download} onClick={() => void open.run(release.download)}>
              {t('update.download')}
            </Button>
            <Button small icon={ExternalLink} onClick={() => void open.run(release.page)}>
              {t('update.changes')}
            </Button>
            <Button small kind="ghost" onClick={postpone}>
              {t('update.later')}
            </Button>
          </div>
        }
      >
        {t('update.available', release.latest, release.current)}
      </Notice>
      <FaultNotice fault={open.error} />
    </div>
  )
}

/**
 * Covers the app while a required release is not installed. A modal dialog: the browser keeps
 * everything behind it out of reach, and Escape does not close it. Nothing behind it is lost.
 */
export function UpdateGate() {
  const blocked = useBlocked()
  return blocked ? <Gate /> : null
}

function Gate() {
  const { t, date } = useI18n()
  const { release, checking, check, error } = useUpdates()
  const open = useOpen()
  const id = useId()
  const ref = useRef<HTMLDialogElement>(null)
  useLayoutEffect(() => {
    const dialog = ref.current
    dialog?.showModal()
    dialog?.querySelector<HTMLElement>('[data-first]')?.focus()
    return () => dialog?.close()
  }, [])
  if (!release) return null
  return (
    <dialog
      ref={ref}
      role="alertdialog"
      aria-labelledby={id}
      onCancel={(e) => e.preventDefault()}
      className="m-auto w-[calc(100vw-4rem)] max-w-xl space-y-4 rounded-xl border border-line bg-page p-6 text-text backdrop:bg-page/95"
    >
      <h1 id={id} className="text-lg font-semibold">
        {t('update.required_title')}
      </h1>
      <p>{t('update.required_text', release.latest, release.current)}</p>
      {release.notes && (
        <div>
          <p className="label-mono mb-1.5 text-faint">{release.published ? t('update.notes_of', release.latest, date(release.published)) : t('update.notes')}</p>
          <pre className="max-h-56 overflow-y-auto rounded-md border border-line bg-plane px-3 py-2 font-sans text-[13px] whitespace-pre-wrap text-soft">{release.notes}</pre>
        </div>
      )}
      <p className="text-soft">{t('update.how')}</p>
      <FaultNotice fault={open.error ?? error} />
      <div className="flex flex-wrap gap-2">
        {release.installable && <InstallButton first release={release} />}
        <Button data-first={!release.installable || undefined} kind={release.installable ? 'secondary' : 'primary'} icon={Download} onClick={() => void open.run(release.download)}>
          {t('update.download_version', release.latest)}
        </Button>
        <Button icon={ExternalLink} onClick={() => void open.run(release.page)}>
          {t('update.changes')}
        </Button>
        <Button kind="ghost" icon={RefreshCw} busy={checking} onClick={() => void check()}>
          {t('update.check_again')}
        </Button>
      </div>
    </dialog>
  )
}

/** The version that runs, and the check on demand. */
export function UpdateCard({ version }: { version: string | undefined }) {
  const { t } = useI18n()
  const { release, error, checking, check } = useUpdates()
  const open = useOpen()
  return (
    <Card
      title={t('update.title')}
      actions={
        <Button small icon={RefreshCw} busy={checking} onClick={() => void check()}>
          {t('update.check')}
        </Button>
      }
    >
      <p className="mb-3 font-mono text-[13px] text-soft">
        {t('settings.version')} {version ?? release?.current}
      </p>
      {checking && !release && <Loading>{t('update.checking')}</Loading>}
      <FaultNotice fault={error ?? open.error} />
      {release && !error && !release.newer && <Notice tone="good">{t('update.current')}</Notice>}
      {release?.newer && !error && (
        <Notice
          tone={release.required ? 'warn' : 'good'}
          action={
            <div className="flex shrink-0 flex-wrap gap-2">
              {release.installable && <InstallButton small release={release} />}
              <Button small kind={release.installable ? 'secondary' : 'primary'} icon={Download} onClick={() => void open.run(release.download)}>
                {t('update.download')}
              </Button>
            </div>
          }
        >
          {t(release.required ? 'update.required_short' : 'update.available', release.latest, release.current)}
        </Notice>
      )}
    </Card>
  )
}
