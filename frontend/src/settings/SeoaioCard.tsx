import { LogOut } from 'lucide-react'
import { useState } from 'react'
import { useAccount } from '../account/Account'
import { api, type seoaio } from '../api'
import { useI18n } from '../i18n'
import { Button, Card } from '../ui/basics'
import { Ask } from '../ui/dialogs'

/**
 * The SEOAIO account of this app. Signing in happens before the app opens; the app never sees
 * the password, and its own key stays in the keychain.
 */
export function SeoaioCard() {
  const { t } = useI18n()
  const { overview, signedOut } = useAccount()
  return (
    <Card title={t('seoaio.heading')} hint={t('seoaio.hint')}>
      <SignedIn account={overview.account} onOut={signedOut} />
    </Card>
  )
}

function SignedIn({ account, onOut }: { account: seoaio.Account; onOut: (everywhere: boolean) => void }) {
  const { t, dateTime } = useI18n()
  const [asking, setAsking] = useState(false)
  return (
    <div className="space-y-4">
      <dl className="grid grid-cols-[auto_minmax(0,1fr)] gap-x-5 gap-y-2">
        <dt className="text-soft">{t('seoaio.workspace')}</dt>
        <dd className="font-medium break-words">{account.workspaceName}</dd>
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
      <p className="text-[13px] text-soft">{t('seoaio.other_workspace')}</p>
      <Button icon={LogOut} onClick={() => setAsking(true)}>
        {t('seoaio.sign_out')}
      </Button>
      {asking && (
        <Ask
          title={t('seoaio.sign_out_title')}
          text={t('seoaio.sign_out_text')}
          yes={t('seoaio.sign_out')}
          onNo={() => setAsking(false)}
          onYes={async () => {
            const out = await api.seoaio.SignOut()
            setAsking(false)
            onOut(out.everywhere)
          }}
        />
      )}
    </div>
  )
}
