import { Check, ExternalLink, Eye, EyeOff, KeyRound, LogIn, Pencil, Plus, RefreshCw, Trash2, UserPlus, UserRound, WandSparkles } from 'lucide-react'
import { useEffect, useState } from 'react'
import { useAccount } from '../account/Account'
import { api, type directory, type register } from '../api'
import { useAction, useLoad } from '../hooks'
import { useI18n } from '../i18n'
import { webPage } from '../settings/SeoaioCard'
import { Button, CopyButton, CopyIcon, Empty, FaultNotice, IconButton, Loading, Notice, TextArea, TextField } from '../ui/basics'
import { Ask, Dialog } from '../ui/dialogs'
import { openedText, useRegisterWords } from './words'

/** How many accounts a website keeps at one place on a free plan; Go holds the rule. */
const freeAccounts = 1

/** The name of the plan, also before SEOAIO named it. */
export function usePlanName() {
  const { overview } = useAccount()
  return overview.plan.name || 'Free'
}

/**
 * The accounts that the person made at one place for the website the app works for. Passwords
 * stay in the keychain: the interface sends a new one to Go and never gets it back; Go puts it on
 * the clipboard when asked.
 */
export function AccountsDialog({ place, auto, onClose, onChanged }: { place: directory.Entry; auto: boolean; onClose: () => void; onChanged: () => Promise<void> }) {
  const { t, date } = useI18n()
  const { overview, site } = useAccount()
  const list = useLoad(() => api.directories.Accounts(place.id), place.id)
  const [editing, setEditing] = useState<directory.Account | 'new'>()
  const [deleting, setDeleting] = useState<directory.Account>()
  const open = useAction(() => api.app.Open(place.url))
  const words = useRegisterWords()
  const [opened, setOpened] = useState<{ signIn: boolean; result: register.Result }>()
  // Opens the place in the browser of SEOAIO and fills in its sign-in form with this account, or
  // its sign-up form when the account is not at the place yet.
  const fill = useAction(async (accountId: string, signIn: boolean) => {
    setOpened(undefined)
    setOpened({ signIn, result: await api.directories.Register(place.id, accountId, signIn, words(signIn)) })
  })
  const accounts = list.data ?? []
  const full = !overview.plan.paid && accounts.length >= freeAccounts
  const changed = async () => {
    await list.reload()
    await onChanged()
  }

  if (editing)
    return (
      <AccountForm
        place={place}
        account={editing === 'new' ? undefined : editing}
        onClose={() => setEditing(undefined)}
        onSaved={async () => {
          await changed()
          setEditing(undefined)
        }}
      />
    )
  return (
    <Dialog
      wide
      title={t('accounts.title', place.name)}
      onClose={onClose}
      footer={
        <>
          <Button icon={ExternalLink} onClick={() => void open.run()}>
            {t('dirs.open')}
          </Button>
          <Button data-first kind="primary" icon={Plus} disabled={full || !list.data} onClick={() => setEditing('new')}>
            {t('accounts.add')}
          </Button>
        </>
      }
    >
      <p className="text-soft">{t('accounts.hint', site.name)}</p>
      {full && <PlanNotice />}
      <FaultNotice fault={open.error ?? fill.error} />
      {opened && <Notice tone="good">{t(openedText(opened.signIn, auto), opened.result.browser, opened.result.account.login)}</Notice>}
      {list.error ? (
        <FaultNotice fault={list.error} retry={() => void list.reload()} />
      ) : !list.data ? (
        <Loading />
      ) : accounts.length === 0 ? (
        <Empty icon={UserRound}>{t('accounts.empty')}</Empty>
      ) : (
        <ul className="divide-y divide-line rounded-lg border border-line">
          {accounts.map((a) => (
            <li key={a.id} className="flex items-start gap-3 px-4 py-3">
              <div className="min-w-0 flex-1">
                <p className="flex items-center gap-1">
                  <span className="truncate font-medium">{a.login}</span>
                  <CopyIcon text={a.login} label={t('accounts.copy_login', a.login)} />
                </p>
                {a.email && <p className="truncate text-[13px] text-soft">{a.email}</p>}
                {a.note && <p className="mt-1 text-[13px] break-words text-soft">{a.note}</p>}
                <p className="mt-1 text-xs text-faint">
                  {t('accounts.created', date(a.createdAt))}
                  {!a.joined && ` · ${t('accounts.not_joined')}`}
                  {!a.passwordSet && ` · ${t('accounts.no_password')}`}
                </p>
              </div>
              {a.passwordSet && <CopyPassword account={a} />}
              <IconButton label={`${t('register.sign_in')}: ${a.login}`} icon={LogIn} disabled={fill.busy} onClick={() => void fill.run(a.id, true)} />
              <IconButton label={`${t('register.sign_up')}: ${a.login}`} icon={UserPlus} disabled={fill.busy} onClick={() => void fill.run(a.id, false)} />
              <IconButton label={`${t('do.edit')}: ${a.login}`} icon={Pencil} onClick={() => setEditing(a)} />
              <IconButton label={`${t('do.delete')}: ${a.login}`} icon={Trash2} onClick={() => setDeleting(a)} />
            </li>
          ))}
        </ul>
      )}
      {deleting && (
        <Ask
          title={t('accounts.delete_title')}
          text={t('accounts.delete_text', deleting.login, place.name)}
          yes={t('do.delete')}
          onNo={() => setDeleting(undefined)}
          onYes={async () => {
            await api.directories.DeleteAccount(deleting.id)
            setDeleting(undefined)
            await changed()
          }}
        />
      )}
    </Dialog>
  )
}

/** Says why a second account needs a paid plan, with the way to one and back. */
function PlanNotice() {
  const { t, language } = useI18n()
  const { overview, reload, loading } = useAccount()
  const plan = usePlanName()
  const open = useAction(() => api.app.Open(webPage(overview.account.server, overview.account.workspaceId, language, '/billing')))
  return (
    <div className="space-y-2">
      <Notice tone="warn">
        <p>{t('accounts.free_limit', plan)}</p>
        <div className="mt-2 flex flex-wrap gap-2">
          <Button small icon={ExternalLink} onClick={() => void open.run()}>
            {t('accounts.plans')}
          </Button>
          <Button small icon={RefreshCw} busy={loading} onClick={() => void reload()}>
            {t('accounts.check_again')}
          </Button>
        </div>
      </Notice>
      <FaultNotice fault={open.error} />
    </div>
  )
}

/** Go puts the password on the clipboard; the interface only learns that it worked. */
function CopyPassword({ account }: { account: directory.Account }) {
  const { t } = useI18n()
  const [done, setDone] = useState(false)
  const copy = useAction(async () => {
    await api.directories.CopyPassword(account.id)
    setDone(true)
  })
  useEffect(() => {
    if (!done) return
    const timer = setTimeout(() => setDone(false), 1600)
    return () => clearTimeout(timer)
  }, [done])
  return (
    <div className="flex flex-col items-end gap-1">
      <Button small icon={done ? Check : KeyRound} busy={copy.busy} aria-label={`${t('accounts.copy_password')}: ${account.login}`} onClick={() => void copy.run()}>
        <span aria-live="polite">{done ? t('accounts.password_copied') : t('accounts.copy_password')}</span>
      </Button>
      <FaultNotice fault={copy.error} />
    </div>
  )
}

function AccountForm({ place, account, onClose, onSaved }: { place: directory.Entry; account: directory.Account | undefined; onClose: () => void; onSaved: () => Promise<void> }) {
  const { t } = useI18n()
  const [form, setForm] = useState<directory.AccountInput>({
    id: account?.id ?? '',
    directoryId: place.id,
    login: account?.login ?? '',
    email: account?.email ?? '',
    note: account?.note ?? '',
    password: '',
  })
  const [shown, setShown] = useState(false)
  const set = (part: Partial<directory.AccountInput>) => setForm((f) => ({ ...f, ...part }))
  // A new account starts with the email that the website gives to places.
  const profile = useLoad(() => (account ? Promise.resolve(undefined) : api.directories.Profile()))
  const [prefilled, setPrefilled] = useState(false)
  if (!prefilled && profile.data) {
    setPrefilled(true)
    if (!form.email) set({ email: profile.data.email })
  }
  const generate = useAction(async () => {
    set({ password: await api.directories.NewPassword() })
    setShown(true)
  })
  const save = useAction(async () => {
    await api.directories.SaveAccount(form)
    await onSaved()
  })
  return (
    <Dialog title={account ? t('accounts.edit', place.name) : t('accounts.new', place.name)} onClose={onClose}>
      <form
        className="space-y-4"
        onSubmit={(e) => {
          e.preventDefault()
          void save.run()
        }}
      >
        <TextField data-first label={t('accounts.login')} autoComplete="off" value={form.login} onChange={(e) => set({ login: e.target.value })} />
        <TextField label={t('accounts.email')} optional type="email" autoComplete="off" value={form.email} onChange={(e) => set({ email: e.target.value })} />
        <div className="space-y-2">
          <TextField
            label={t('accounts.password')}
            optional
            type={shown ? 'text' : 'password'}
            autoComplete="new-password"
            hint={account?.passwordSet ? t('accounts.password_kept') : t('accounts.password_hint')}
            placeholder={account?.passwordSet ? '••••••••' : ''}
            value={form.password}
            onChange={(e) => set({ password: e.target.value })}
          />
          <div className="flex flex-wrap gap-2">
            <Button small icon={WandSparkles} busy={generate.busy} onClick={() => void generate.run()}>
              {t('accounts.generate')}
            </Button>
            <Button small icon={shown ? EyeOff : Eye} disabled={!form.password} aria-pressed={shown} onClick={() => setShown((s) => !s)}>
              {shown ? t('accounts.hide') : t('accounts.show')}
            </Button>
            {form.password && <CopyButton text={form.password} label={t('accounts.copy_new_password')} />}
          </div>
          <FaultNotice fault={generate.error} />
        </div>
        <TextArea label={t('accounts.note')} optional rows={2} value={form.note} onChange={(e) => set({ note: e.target.value })} />
        <FaultNotice fault={save.error} />
        <div className="flex justify-end gap-2">
          <Button onClick={onClose}>{t('do.cancel')}</Button>
          <Button type="submit" kind="primary" busy={save.busy} disabled={!form.login.trim()}>
            {t('do.save')}
          </Button>
        </div>
      </form>
    </Dialog>
  )
}
