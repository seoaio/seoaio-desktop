import { FolderTree, Globe, Link2, MessagesSquare, PenLine, type LucideIcon } from 'lucide-react'
import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { AccountGate, EarlierNotice, useAccount, WorkspaceBar } from './account/Account'
import { AccountMenu } from './account/AccountMenu'
import { api, type settings } from './api'
import { DirectoriesPage } from './directories/DirectoriesPage'
import { useLoad } from './hooks'
import { I18nProvider, useI18n, type MessageKey } from './i18n'
import { LinksPage } from './links/LinksPage'
import { PostsPage } from './posts/PostsPage'
import { SettingsDialog } from './settings/SettingsDialog'
import { ShellContext, type Part, type SettingsSection, type Shell } from './shell'
import { TalksPage } from './talks/TalksPage'
import { FaultNotice, Loading } from './ui/basics'
import { Ask } from './ui/dialogs'
import { UpdateBanner, UpdateGate, UpdateProvider } from './update/Update'
import { WebsitesPage } from './websites/WebsitesPage'

const parts: { part: Part; name: MessageKey; icon: LucideIcon }[] = [
  { part: 'posts', name: 'nav.posts', icon: PenLine },
  { part: 'talks', name: 'nav.talks', icon: MessagesSquare },
  { part: 'directories', name: 'nav.directories', icon: FolderTree },
  { part: 'links', name: 'nav.links', icon: Link2 },
  { part: 'websites', name: 'nav.websites', icon: Globe },
]

function useTheme(theme: string) {
  useEffect(() => {
    const system = matchMedia('(prefers-color-scheme: dark)')
    const apply = () => {
      const dark = theme === 'dark' || (theme === 'system' && system.matches)
      document.documentElement.dataset['theme'] = dark ? 'dark' : 'light'
    }
    apply()
    system.addEventListener('change', apply)
    return () => system.removeEventListener('change', apply)
  }, [theme])
}

export function App() {
  const { data, error, reload } = useLoad(api.app.Settings)
  const [chosen, setChosen] = useState<settings.Settings>()
  const current = chosen ?? data
  useTheme(current?.theme ?? 'system')
  useEffect(() => {
    if (current) document.documentElement.lang = current.language
  }, [current])
  if (!current) return <div className="p-8">{error ? <FaultNotice fault={error} retry={() => void reload()} /> : <Loading />}</div>
  return (
    <I18nProvider language={current.language}>
      <UpdateProvider>
        <AccountGate>
          <Frame settings={current} onSettings={setChosen} />
        </AccountGate>
        <UpdateGate />
      </UpdateProvider>
    </I18nProvider>
  )
}

function Frame({ settings, onSettings }: { settings: settings.Settings; onSettings: (s: settings.Settings) => void }) {
  const { t } = useI18n()
  const { site, generation } = useAccount()
  const [part, setPart] = useState<Part>('posts')
  const [settingsAt, setSettingsAt] = useState<SettingsSection>()
  const [waiting, setWaiting] = useState<() => void>()
  const unsaved = useRef(false)
  const main = useRef<HTMLElement>(null)

  const setUnsaved = useCallback((u: boolean) => {
    unsaved.current = u
  }, [])
  const leave = useCallback((next: () => void) => {
    if (unsaved.current) setWaiting(() => next)
    else next()
  }, [])
  const go = useCallback(
    (to: Part) =>
      leave(() => {
        setPart(to)
        main.current?.scrollTo(0, 0)
      }),
    [leave],
  )
  const openSettings = useCallback((at: SettingsSection = 'account') => setSettingsAt(at), [])
  const shell = useMemo<Shell>(() => ({ go, leave, setUnsaved, settings: openSettings }), [go, leave, setUnsaved, openSettings])

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (!(e.metaKey || e.ctrlKey) || e.shiftKey || e.altKey || document.querySelector('dialog[open]')) return
      const target = parts[Number(e.key) - 1]
      if (target) go(target.part)
      else if (e.key === ',') openSettings()
      else return
      e.preventDefault()
    }
    addEventListener('keydown', onKey)
    return () => removeEventListener('keydown', onKey)
  }, [go, openSettings])

  const mac = navigator.userAgent.includes('Mac')
  const entry = (p: (typeof parts)[number], i: number) => (
    <li key={p.part}>
      <button
        type="button"
        aria-current={part === p.part ? 'page' : undefined}
        onClick={() => part !== p.part && go(p.part)}
        className="group flex h-9 w-full items-center gap-2.5 rounded-md px-2.5 text-left font-medium text-soft transition hover:text-text aria-[current]:bg-page aria-[current]:text-text aria-[current]:shadow-[0_0_0_1px_var(--line)]"
      >
        <p.icon aria-hidden className="size-4 shrink-0 group-aria-[current]:text-accent" />
        <span className="flex-1">{t(p.name)}</span>
        <kbd aria-hidden className="font-mono text-[11px] text-faint">
          {mac ? '⌘' : 'Ctrl '}
          {i + 1}
        </kbd>
      </button>
    </li>
  )

  return (
    <ShellContext value={shell}>
      <div className="flex h-full">
        <div className="flex w-60 shrink-0 flex-col border-r border-line bg-plane px-3 pt-5 pb-3">
          <p className="mb-5 px-2.5 text-[15px] font-bold tracking-tight">
            SEOAIO <span className="label-mono ml-1 font-normal text-faint">Desktop</span>
          </p>
          <WorkspaceBar leave={leave} />
          <nav aria-label={t('app.nav')}>
            <p className="label-mono mb-1.5 px-2.5 text-faint">{t('nav.work')}</p>
            <ul className="mb-5 space-y-0.5">{parts.slice(0, 4).map(entry)}</ul>
            <p className="label-mono mb-1.5 px-2.5 text-faint">{t('nav.setup')}</p>
            <ul className="space-y-0.5">{parts.slice(4).map((p, i) => entry(p, i + 4))}</ul>
          </nav>
          <AccountMenu settings={settings} onSettings={onSettings} />
        </div>
        <main ref={main} className="min-w-0 flex-1 overflow-y-auto">
          <div className="mx-auto max-w-6xl p-8">
            <UpdateBanner />
            <EarlierNotice key={site.id} />
            {/* Another website, or data moved to it: every part loads again. */}
            <div key={`${site.id}:${generation}`}>
              {part === 'posts' && <PostsPage />}
              {part === 'talks' && <TalksPage />}
              {part === 'directories' && <DirectoriesPage />}
              {part === 'links' && <LinksPage />}
              {part === 'websites' && <WebsitesPage />}
            </div>
          </div>
        </main>
      </div>
      {settingsAt && <SettingsDialog section={settingsAt} onSection={setSettingsAt} onClose={() => setSettingsAt(undefined)} settings={settings} onChange={onSettings} />}
      {waiting && (
        <Ask
          title={t('app.leave_title')}
          text={t('app.leave_text')}
          yes={t('app.leave_yes')}
          no={t('app.leave_no')}
          onNo={() => setWaiting(undefined)}
          onYes={() => {
            unsaved.current = false
            setWaiting(undefined)
            waiting()
          }}
        />
      )}
    </ShellContext>
  )
}
