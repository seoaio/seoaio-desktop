import { CircleUser, FolderOpen, Palette, RefreshCw, Send, ShieldCheck, Sparkles, X, type LucideIcon } from 'lucide-react'
import { useId, useLayoutEffect, useRef, type KeyboardEvent } from 'react'
import { api, type settings } from '../api'
import { AssistantsCard } from '../assist/tools'
import { useAction, useLoad } from '../hooks'
import { useI18n, type MessageKey } from '../i18n'
import { AccountsCard } from '../publish/AccountsCard'
import type { SettingsSection } from '../shell'
import { Button, Card, CopyButton, FaultNotice, FlatCards, IconButton, Segments } from '../ui/basics'
import { UpdateCard } from '../update/Update'
import { SeoaioCard } from './SeoaioCard'

const groups: { key: SettingsSection; name: MessageKey; icon: LucideIcon }[][] = [
  [{ key: 'account', name: 'settings.account', icon: CircleUser }],
  [
    { key: 'appearance', name: 'settings.appearance', icon: Palette },
    { key: 'assistants', name: 'settings.assistants', icon: Sparkles },
    { key: 'publish', name: 'publish.accounts', icon: Send },
    { key: 'privacy', name: 'settings.privacy', icon: ShieldCheck },
  ],
  [{ key: 'update', name: 'update.title', icon: RefreshCw }],
]

/** Saves the settings of the app and shows them at once. */
export function useSaveSettings(onChange: (s: settings.Settings) => void) {
  return useAction(async (next: settings.Settings) => {
    await api.app.SaveSettings(next)
    onChange(next)
  })
}

/**
 * The settings, in a window above the page, as the account menu opens it. The parts are tabs on
 * the left; the arrow keys go from one to the next.
 */
export function SettingsDialog({
  section,
  onSection,
  onClose,
  settings: s,
  onChange,
}: {
  section: SettingsSection
  onSection: (s: SettingsSection) => void
  onClose: () => void
  settings: settings.Settings
  onChange: (s: settings.Settings) => void
}) {
  const { t } = useI18n()
  const ref = useRef<HTMLDialogElement>(null)
  const id = useId()
  // As in Dialog: a layout effect, so that the focus goes back while the window is still there.
  useLayoutEffect(() => {
    const dialog = ref.current
    dialog?.showModal()
    dialog?.querySelector<HTMLElement>('[role="tab"][aria-selected="true"]')?.focus()
    return () => dialog?.close()
  }, [])
  const all = groups.flat()
  const onKeyDown = (e: KeyboardEvent) => {
    const at = all.findIndex((g) => g.key === section)
    const targets: Record<string, number> = { ArrowDown: at + 1, ArrowUp: at - 1, Home: 0, End: all.length - 1 }
    const to = targets[e.key]
    const next = to === undefined ? undefined : all[(to + all.length) % all.length]
    if (!next) return
    e.preventDefault()
    onSection(next.key)
    document.getElementById(`${id}-${next.key}`)?.focus()
  }
  return (
    <dialog
      ref={ref}
      aria-labelledby={id}
      onCancel={(e) => {
        e.preventDefault()
        onClose()
      }}
      className="h-[min(88vh,46rem)] w-[calc(100vw-4rem)] max-w-5xl flex-col overflow-hidden rounded-xl border border-line bg-page p-0 text-text open:flex"
    >
      <header className="flex shrink-0 items-center justify-between gap-4 border-b border-line px-5 py-3">
        <h2 id={id} className="text-base font-semibold">
          {t('settings.heading')}
        </h2>
        <IconButton label={t('do.close')} icon={X} onClick={onClose} />
      </header>
      <div className="flex min-h-0 flex-1">
        <div
          role="tablist"
          aria-orientation="vertical"
          aria-label={t('settings.sections')}
          onKeyDown={onKeyDown}
          className="w-56 shrink-0 overflow-y-auto border-r border-line p-3"
        >
          {groups.map((group, i) => (
            <div key={i} className={i ? 'mt-2 border-t border-line pt-2' : ''}>
              {group.map((g) => (
                <button
                  key={g.key}
                  id={`${id}-${g.key}`}
                  type="button"
                  role="tab"
                  aria-selected={section === g.key}
                  aria-controls={`${id}-panel`}
                  tabIndex={section === g.key ? 0 : -1}
                  onClick={() => onSection(g.key)}
                  className="group flex h-9 w-full items-center gap-2.5 rounded-md px-2.5 text-left font-medium text-soft transition hover:text-text aria-selected:bg-plane aria-selected:text-text"
                >
                  <g.icon aria-hidden className="size-4 shrink-0 group-aria-selected:text-accent" />
                  <span className="min-w-0 flex-1 truncate">{t(g.name)}</span>
                </button>
              ))}
            </div>
          ))}
        </div>
        <div role="tabpanel" id={`${id}-panel`} aria-labelledby={`${id}-${section}`} className="min-w-0 flex-1 overflow-y-auto px-7 py-6">
          <div className="max-w-2xl">
            <FlatCards>
              {section === 'account' && <SeoaioCard />}
              {section === 'appearance' && <Appearance settings={s} onChange={onChange} />}
              {section === 'assistants' && <AssistantsCard />}
              {section === 'publish' && <AccountsCard />}
              {section === 'privacy' && <Privacy />}
              {section === 'update' && <Version />}
            </FlatCards>
          </div>
        </div>
      </div>
    </dialog>
  )
}

function Appearance({ settings: s, onChange }: { settings: settings.Settings; onChange: (s: settings.Settings) => void }) {
  const { t } = useI18n()
  const save = useSaveSettings(onChange)
  return (
    <>
      <Card title={t('settings.language')}>
        <Segments
          label={t('settings.language')}
          value={s.language}
          onChange={(language) => void save.run({ ...s, language })}
          options={[
            { value: 'vi', label: 'Tiếng Việt' },
            { value: 'en', label: 'English' },
          ]}
        />
      </Card>
      <Card title={t('settings.theme')}>
        <Segments
          label={t('settings.theme')}
          value={s.theme}
          onChange={(theme) => void save.run({ ...s, theme })}
          options={(['system', 'light', 'dark'] as const).map((value) => ({ value, label: t(`settings.theme.${value}`) }))}
        />
        <div className="mt-3 empty:hidden">
          <FaultNotice fault={save.error} />
        </div>
      </Card>
    </>
  )
}

function Privacy() {
  const { t } = useI18n()
  const info = useLoad(api.app.Info)
  const open = useAction(api.app.OpenDataDir)
  return (
    <>
      <Card title={t('settings.data')} hint={t('settings.data_text')}>
        <FaultNotice fault={info.error ?? open.error} />
        {info.data && (
          <div className="flex flex-wrap items-center gap-2">
            <code className="min-w-0 flex-1 basis-60 rounded-md border border-line bg-plane px-3 py-1.5 font-mono text-[13px] break-all">{info.data.dataDir}</code>
            <CopyButton small={false} text={info.data.dataDir} />
            <Button icon={FolderOpen} onClick={() => void open.run()}>
              {t('settings.open_folder')}
            </Button>
          </div>
        )}
      </Card>
      <Card title={t('settings.network')}>
        <ul className="list-disc space-y-1.5 pl-5 text-soft marker:text-faint">
          <li>{t('settings.network_seoaio')}</li>
          <li>{t('settings.network_assistants')}</li>
          <li>{t('settings.network_1')}</li>
          <li>{t('settings.network_publish')}</li>
          <li>{t('settings.network_2')}</li>
          <li>{t('settings.network_github')}</li>
          <li>{t('settings.network_3')}</li>
        </ul>
      </Card>
    </>
  )
}

function Version() {
  const info = useLoad(api.app.Info)
  return <UpdateCard version={info.data?.version} />
}
