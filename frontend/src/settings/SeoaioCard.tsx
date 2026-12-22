import { LogIn, LogOut, X } from 'lucide-react'
import { useState } from 'react'
import { api, type seoaio } from '../api'
import { useAction, useLoad } from '../hooks'
import { useI18n } from '../i18n'
import { Button, Card, Checkbox, FaultNotice, Loading, Notice, TextField } from '../ui/basics'
import { Ask } from '../ui/dialogs'

/**
 * Signs the app in to SEOAIO through the person's own browser. The app never sees the
 * password; it receives a key of its own, which stays in the keychain.
 */
export function SeoaioCard() {
  const { t } = useI18n()
  const status = useLoad(api.seoaio.Status)
  const [account, setAccount] = useState<seoaio.Account>()
  const shown = account ?? status.data
  return (
    <Card title={t('seoaio.heading')} hint={t('seoaio.hint')}>
      <FaultNotice fault={status.error} retry={() => void status.reload()} />
      {!shown && !status.error && <Loading />}
      {shown && (shown.signedIn ? <SignedIn account={shown} onOut={setAccount} /> : <SignIn account={shown} onIn={setAccount} />)}
    </Card>
  )
}

function SignIn({ account, onIn }: { account: seoaio.Account; onIn: (a: seoaio.Account) => void }) {
  const { t } = useI18n()
  const [server, setServer] = useState(account.server)
  const [local, setLocal] = useState(account.allowLocal)
  const signIn = useAction(async () => onIn(await api.seoaio.SignIn(server, local)))
  return (
    <form
      className="space-y-4"
      onSubmit={(e) => {
        e.preventDefault()
        void signIn.run()
      }}
    >
      <TextField label={t('seoaio.server')} inputMode="url" placeholder="https://" value={server} disabled={signIn.busy} onChange={(e) => setServer(e.target.value)} />
      <Checkbox label={t('seoaio.local')} hint={t('seoaio.local_hint')} checked={local} disabled={signIn.busy} onChange={(e) => setLocal(e.target.checked)} />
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
    </form>
  )
}

function SignedIn({ account, onOut }: { account: seoaio.Account; onOut: (a: seoaio.Account) => void }) {
  const { t, dateTime } = useI18n()
  const [asking, setAsking] = useState(false)
  const [only, setOnly] = useState(false)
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
      {only && <Notice tone="warn">{t('seoaio.out_here_only')}</Notice>}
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
            setOnly(!out.everywhere)
            if (out.everywhere) onOut({ ...account, signedIn: false, workspaceId: '', workspaceName: '', device: '', signedInAt: null })
          }}
        />
      )}
    </div>
  )
}
