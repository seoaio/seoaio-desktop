import { ExternalLink, LogOut, RefreshCw, WifiOff } from 'lucide-react'
import { useState } from 'react'
import { useAccount } from '../account/Account'
import { usePlanName } from '../directories/AccountsDialog'
import { api } from '../api'
import { useAction } from '../hooks'
import { useI18n } from '../i18n'
import { useShell } from '../shell'
import { Button, Card, FaultNotice, Notice, useFaultText } from '../ui/basics'
import { Ask } from '../ui/dialogs'

/** The page of the workspace on the website of SEOAIO, in the language of the app. */
export function webPage(server: string, workspaceId: string, language: string, path = '') {
  return `${server}${language === 'en' ? '/en' : ''}/app/${workspaceId}${path}`
}

/**
 * The SEOAIO account of this app and the credits of its workspace. Signing in happens before the
 * app opens; the app never sees the password, and its own key stays in the keychain.
 */
export function SeoaioCard() {
  const { t, language, dateTime } = useI18n()
  const text = useFaultText()
  const { overview, reload, loading } = useAccount()
  const open = useAction(api.app.Open)
  const account = overview.account
  const credits = overview.credits
  const plan = usePlanName()
  return (
    <>
      <Card title={t('seoaio.heading')} hint={t('seoaio.hint')}>
        <dl className="grid grid-cols-[auto_minmax(0,1fr)] gap-x-5 gap-y-2">
          <dt className="text-soft">{t('seoaio.workspace')}</dt>
          <dd className="font-medium break-words">{account.workspaceName}</dd>
          <dt className="text-soft">{t('account.plan')}</dt>
          <dd>
            {plan}
            <span className="text-soft"> · {overview.plan.paid ? t('account.plan_paid') : t('account.plan_free')}</span>
          </dd>
          <dt className="text-soft">{t('seoaio.server')}</dt>
          <dd className="font-mono text-[13px] break-all">{account.server}</dd>
          <dt className="text-soft">{t('seoaio.device')}</dt>
          <dd className="break-words">{account.device}</dd>
          {account.signedInAt && (
            <>
              <dt className="text-soft">{t('seoaio.since')}</dt>
              <dd>{dateTime(account.signedInAt)}</dd>
            </>
          )}
        </dl>
      </Card>
      <Card title={t('account.credits_title')} hint={t('account.credits_hint')}>
        <div className="space-y-3">
          {credits !== null && credits !== undefined ? (
            <p className="text-2xl font-semibold tracking-tight">{t('account.credits', credits.toLocaleString(language))}</p>
          ) : (
            <Notice tone="warn">
              <span className="inline-flex items-center gap-1.5">
                <WifiOff aria-hidden className="size-3.5 shrink-0" />
                {overview.problem ? text({ code: overview.problem, args: [] }) : t('account.offline')}
              </span>
            </Notice>
          )}
          <div className="flex flex-wrap gap-2">
            <Button icon={RefreshCw} busy={loading} onClick={() => void reload()}>
              {t('account.reload')}
            </Button>
            <Button icon={ExternalLink} onClick={() => void open.run(webPage(account.server, account.workspaceId, language, '/billing'))}>
              {t('account.buy')}
            </Button>
          </div>
          <FaultNotice fault={open.error} />
        </div>
      </Card>
      <Card title={t('seoaio.sign_out')} hint={t('seoaio.other_workspace')}>
        <SignOut />
      </Card>
    </>
  )
}

/** Signs out after asking, and after the page let go of what is not saved. */
export function useSignOut() {
  const { signedOut } = useAccount()
  const { leave } = useShell()
  const [asking, setAsking] = useState(false)
  const { t } = useI18n()
  const ask = () => leave(() => setAsking(true))
  const dialog = asking && (
    <Ask
      title={t('seoaio.sign_out_title')}
      text={t('seoaio.sign_out_text')}
      yes={t('seoaio.sign_out')}
      onNo={() => setAsking(false)}
      onYes={async () => {
        const out = await api.seoaio.SignOut()
        setAsking(false)
        signedOut(out.everywhere)
      }}
    />
  )
  return { ask, dialog }
}

function SignOut() {
  const { t } = useI18n()
  const { ask, dialog } = useSignOut()
  return (
    <>
      <Button icon={LogOut} onClick={ask}>
        {t('seoaio.sign_out')}
      </Button>
      {dialog}
    </>
  )
}
