import { Coins, ExternalLink, Globe, LogIn, LogOut, RefreshCw, WifiOff, X } from 'lucide-react'
import { createContext, use, useCallback, useEffect, useId, useMemo, useRef, useState, type ReactNode } from 'react'
import { api, toFault, type adopt, type Fault, type seoaio } from '../api'
import { useAction, useLoad } from '../hooks'
import { useI18n, type MessageKey } from '../i18n'
import { Button, Checkbox, FaultNotice, IconButton, Loading, Notice, TextField, useFaultText } from '../ui/basics'

// The app works only when signed in to SEOAIO, for one workspace and one of its websites at a
// time. Posts, conversations, links and directories belong to that website.

interface Account {
  overview: seoaio.Overview
  site: seoaio.Site
  /** Reads the workspace, its websites and credits again. */
  reload: () => Promise<void>
  loading: boolean
  choose: (siteId: string) => Promise<void>
  /** Moves what was kept before signing in was required. */
  adopt: () => Promise<adopt.Counts>
  /** Back to the sign-in screen. */
  signedOut: (everywhere: boolean) => void
  /** Back to the sign-in screen, because SEOAIO no longer knows this computer. */
  lost: (f: Fault) => void
  /** Changes when the data of the website changed underneath the pages. */
  generation: number
}

const Context = createContext<Account | undefined>(undefined)

export function useAccount(): Account {
  const account = use(Context)
  if (!account) throw new Error('useAccount outside AccountGate')
  return account
}

/** Whether a fault means the app is no longer signed in to SEOAIO. */
export const isSignedOut = (f: Fault | undefined): f is Fault => f?.code === 'seoaio.signed_out' || f?.code === 'seoaio.not_signed_in'

const signedOutAccount = (a: seoaio.Account): seoaio.Account => ({ ...a, signedIn: false, workspaceId: '', workspaceName: '', device: '', signedInAt: null })

/** Shows the sign-in screen until the app is signed in, then the choice of a website. */
export function AccountGate({ children }: { children: ReactNode }) {
  const status = useLoad(api.seoaio.Status)
  const [account, setAccount] = useState<seoaio.Account>()
  // Why the app is signed out, when it did not happen on purpose.
  const [reason, setReason] = useState<Fault | 'here_only'>()
  const shown = account ?? status.data
  if (!shown) return <Screen>{status.error ? <FaultNotice fault={status.error} retry={() => void status.reload()} /> : <Loading />}</Screen>
  if (!shown.signedIn)
    return (
      <SignInScreen
        account={shown}
        reason={reason}
        onIn={(a) => {
          setReason(undefined)
          setAccount(a)
        }}
      />
    )
  return (
    <Workspace
      account={shown}
      onOut={(why) => {
        setReason(why)
        setAccount(signedOutAccount(shown))
      }}
    >
      {children}
    </Workspace>
  )
}

function Workspace({ account, onOut, children }: { account: seoaio.Account; onOut: (why?: Fault | 'here_only') => void; children: ReactNode }) {
  const [overview, setOverview] = useState<seoaio.Overview>()
  const [error, setError] = useState<Fault>()
  const [loading, setLoading] = useState(true)
  const [generation, setGeneration] = useState(0)
  const out = useRef(onOut)
  useEffect(() => {
    out.current = onOut
  })
  const reload = useCallback(async () => {
    setLoading(true)
    try {
      setOverview(await api.seoaio.Overview())
      setError(undefined)
    } catch (e) {
      const f = toFault(e)
      if (isSignedOut(f)) out.current(f)
      else setError(f)
    } finally {
      setLoading(false)
    }
  }, [])
  useEffect(() => {
    void reload()
  }, [reload])
  const choose = useCallback(async (siteId: string) => {
    const site = await api.seoaio.ChooseSite(siteId)
    setOverview((o) => o && { ...o, site })
  }, [])
  const value = useMemo<Account | undefined>(
    () =>
      overview?.site
        ? {
            overview,
            site: overview.site,
            reload,
            loading,
            choose,
            adopt: async () => {
              const moved = await api.seoaio.Adopt()
              await reload()
              setGeneration((g) => g + 1)
              return moved
            },
            signedOut: (everywhere) => out.current(everywhere ? undefined : 'here_only'),
            lost: (f) => out.current(f),
            generation,
          }
        : undefined,
    [overview, reload, loading, choose, generation],
  )
  if (!overview)
    return (
      <Screen>
        {error ? (
          <div className="space-y-3">
            <FaultNotice fault={error} retry={() => void reload()} />
            <SignOutButton onOut={(everywhere) => onOut(everywhere ? undefined : 'here_only')} />
          </div>
        ) : (
          <Loading>{account.workspaceName}</Loading>
        )}
      </Screen>
    )
  if (!value) return <ChooseSiteScreen overview={overview} onChoose={choose} reload={reload} loading={loading} onOut={onOut} />
  return <Context value={value}>{children}</Context>
}

/** A page of its own, for what comes before the app. */
function Screen({ children, title, intro }: { children: ReactNode; title?: string; intro?: string }) {
  const id = useId()
  return (
    <main aria-labelledby={title ? id : undefined} className="flex min-h-full items-center justify-center bg-plane p-8">
      <div className="w-full max-w-lg space-y-5 rounded-xl border border-line bg-page p-7">
        <p className="text-[15px] font-bold tracking-tight">
          SEOAIO <span className="label-mono ml-1 font-normal text-faint">Desktop</span>
        </p>
        {title && (
          <div className="space-y-1.5">
            <h1 id={id} className="text-xl font-semibold tracking-tight">
              {title}
            </h1>
            {intro && <p className="text-pretty text-soft">{intro}</p>}
          </div>
        )}
        {children}
      </div>
    </main>
  )
}

function SignInScreen({ account, reason, onIn }: { account: seoaio.Account; reason: Fault | 'here_only' | undefined; onIn: (a: seoaio.Account) => void }) {
  const { t } = useI18n()
  const text = useFaultText()
  const [server, setServer] = useState(account.server)
  const [local, setLocal] = useState(account.allowLocal)
  const signIn = useAction(async () => onIn(await api.seoaio.SignIn(server, local)))
  return (
    <Screen title={t('account.title')} intro={t('account.intro')}>
      {reason === 'here_only' && <Notice tone="warn">{t('seoaio.out_here_only')}</Notice>}
      {reason && reason !== 'here_only' && <Notice tone="warn">{text(reason)}</Notice>}
      <form
        className="space-y-4"
        onSubmit={(e) => {
          e.preventDefault()
          void signIn.run()
        }}
      >
        <ul className="list-disc space-y-1 pl-5 text-soft marker:text-faint">
          <li>{t('account.why_1')}</li>
          <li>{t('account.why_2')}</li>
          <li>{t('account.why_3')}</li>
        </ul>
        <details className="group rounded-md border border-line px-3 py-2 open:pb-3">
          <summary className="cursor-pointer text-[13px] text-soft">
            {t('seoaio.server')}: <span className="font-mono">{server || '—'}</span>
          </summary>
          <div className="mt-3 space-y-3">
            <TextField label={t('seoaio.server')} inputMode="url" placeholder="https://" value={server} disabled={signIn.busy} onChange={(e) => setServer(e.target.value)} />
            <Checkbox label={t('seoaio.local')} hint={t('seoaio.local_hint')} checked={local} disabled={signIn.busy} onChange={(e) => setLocal(e.target.checked)} />
          </div>
        </details>
        <FaultNotice fault={signIn.error} />
        {signIn.busy && <Notice>{t('seoaio.waiting')}</Notice>}
        <div className="flex flex-wrap items-center gap-2">
          <Button type="submit" kind="primary" icon={LogIn} busy={signIn.busy} disabled={!server.trim()}>
            {t('seoaio.sign_in')}
          </Button>
          {signIn.busy && (
            <Button icon={X} onClick={() => void api.seoaio.CancelSignIn()}>
              {t('do.cancel')}
            </Button>
          )}
        </div>
        <p className="text-[13px] text-faint">{t('account.no_password')}</p>
      </form>
    </Screen>
  )
}

function ChooseSiteScreen({
  overview,
  onChoose,
  reload,
  loading,
  onOut,
}: {
  overview: seoaio.Overview
  onChoose: (id: string) => Promise<void>
  reload: () => Promise<void>
  loading: boolean
  onOut: (why?: 'here_only') => void
}) {
  const { t, language } = useI18n()
  const text = useFaultText()
  const choose = useAction(onChoose)
  const open = useAction(api.app.Open)
  const none = overview.sites.length === 0
  return (
    <Screen title={t(none ? 'account.no_sites_title' : 'account.choose_title')} intro={t(none ? 'account.no_sites' : 'account.choose_intro', overview.account.workspaceName)}>
      {overview.problem && <Notice tone="warn">{text({ code: overview.problem, args: [] })}</Notice>}
      {!none && (
        <ul className="space-y-2">
          {overview.sites.map((s) => (
            <li key={s.id}>
              <button
                type="button"
                disabled={choose.busy}
                onClick={() => void choose.run(s.id)}
                className="flex w-full items-center gap-3 rounded-lg border border-line px-4 py-3 text-left transition hover:border-line-strong disabled:opacity-60"
              >
                <Globe aria-hidden className="size-4 shrink-0 text-accent" />
                <span className="min-w-0 flex-1">
                  <span className="block font-medium break-words">{s.name || s.domain}</span>
                  <span className="block font-mono text-xs text-faint">{s.domain}</span>
                </span>
              </button>
            </li>
          ))}
        </ul>
      )}
      <FaultNotice fault={choose.error ?? open.error} />
      <div className="flex flex-wrap items-center gap-2">
        {none && (
          <Button
            kind="primary"
            icon={ExternalLink}
            onClick={() => void open.run(`${overview.account.server}${language === 'en' ? '/en' : ''}/app/${overview.account.workspaceId}/sites/new`)}
          >
            {t('account.add_site')}
          </Button>
        )}
        <Button icon={RefreshCw} busy={loading} onClick={() => void reload()}>
          {t('account.reload')}
        </Button>
        <SignOutButton onOut={(everywhere) => onOut(everywhere ? undefined : 'here_only')} />
      </div>
    </Screen>
  )
}

/** Signs out after asking, from the screens before the app. */
function SignOutButton({ onOut }: { onOut: (everywhere: boolean) => void }) {
  const { t } = useI18n()
  const out = useAction(async () => onOut((await api.seoaio.SignOut()).everywhere))
  return (
    <>
      <Button kind="ghost" icon={LogOut} busy={out.busy} onClick={() => void out.run()}>
        {t('seoaio.sign_out')}
      </Button>
      <FaultNotice fault={out.error} />
    </>
  )
}

/** The workspace, the website to work on and the credits, at the top of the side bar. */
export function WorkspaceBar({ leave }: { leave: (next: () => void) => void }) {
  const { t, language } = useI18n()
  const text = useFaultText()
  const { overview, site, choose, reload, loading } = useAccount()
  const [error, setError] = useState<Fault>()
  const id = useId()
  const credits = overview.credits
  return (
    <div className="mb-5 space-y-2 px-1">
      <p className="label-mono truncate px-1.5 text-faint" title={overview.account.workspaceName}>
        {overview.account.workspaceName}
      </p>
      <label htmlFor={id} className="sr-only">
        {t('account.site')}
      </label>
      <select
        id={id}
        value={site.id}
        onChange={(e) => {
          const next = e.target.value
          leave(() => {
            setError(undefined)
            choose(next).catch((err: unknown) => setError(toFault(err)))
          })
        }}
        className="h-9 w-full truncate rounded-md border border-line bg-page px-2.5 font-medium transition hover:border-line-strong"
      >
        {overview.sites.map((s) => (
          <option key={s.id} value={s.id}>
            {s.name || s.domain}
          </option>
        ))}
      </select>
      <div className="flex items-center gap-2 px-1.5 text-[13px]">
        {credits !== null && credits !== undefined ? (
          <span className="flex min-w-0 flex-1 items-center gap-1.5 text-soft">
            <Coins aria-hidden className="size-3.5 shrink-0 text-accent" />
            <span className="truncate">{t('account.credits', credits.toLocaleString(language))}</span>
          </span>
        ) : (
          <span className="flex min-w-0 flex-1 items-start gap-1.5 leading-snug text-warn-text" title={overview.problem ? text({ code: overview.problem, args: [] }) : undefined}>
            <WifiOff aria-hidden className="mt-0.5 size-3.5 shrink-0" />
            <span>{t('account.offline')}</span>
          </span>
        )}
        <IconButton label={t('account.reload')} icon={RefreshCw} disabled={loading} className={loading ? 'animate-spin' : ''} onClick={() => void reload()} />
      </div>
      <FaultNotice fault={error} />
    </div>
  )
}

const earlierParts: [keyof adopt.Counts, MessageKey][] = [
  ['posts', 'account.earlier_posts'],
  ['threads', 'account.earlier_threads'],
  ['links', 'account.earlier_links'],
  ['websites', 'account.earlier_websites'],
]

/** Offers to move what was kept before signing in was required. Nothing moves by itself. */
export function EarlierNotice() {
  const { t } = useI18n()
  const { overview, site, adopt } = useAccount()
  // The website the data went to, remembered when it moved.
  const [movedTo, setMovedTo] = useState<string>()
  const run = useAction(async () => {
    const to = site.name || site.domain
    await adopt()
    setMovedTo(to)
  })
  const e = overview.earlier
  const parts = earlierParts.filter(([key]) => e[key] > 0).map(([key, name]) => t(name, e[key]))
  if (movedTo && parts.length === 0)
    return (
      <div className="mb-6">
        <Notice tone="good">{t('account.moved', movedTo)}</Notice>
      </div>
    )
  if (parts.length === 0) return null
  return (
    <div className="mb-6 space-y-2">
      <Notice
        action={
          <Button small kind="primary" busy={run.busy} onClick={() => void run.run()}>
            {t('account.move', site.name || site.domain)}
          </Button>
        }
      >
        {t('account.earlier', parts.join(', '))}
      </Notice>
      <FaultNotice fault={run.error} />
    </div>
  )
}
