import { Unplug } from 'lucide-react'
import { useState } from 'react'
import { api, type publish } from '../api'
import { useLoad } from '../hooks'
import { useI18n } from '../i18n'
import { Card, FaultNotice, IconButton, Loading } from '../ui/basics'
import { Ask } from '../ui/dialogs'

/** The accounts the app posts with. Their keys are in the keychain of this computer. */
export function AccountsCard() {
  const { t, date } = useI18n()
  const accounts = useLoad(api.publish.Accounts)
  const kinds = useLoad(api.publish.Kinds)
  const [leaving, setLeaving] = useState<publish.Account>()
  const name = (kind: string) => kinds.data?.find((k) => k.kind === kind)?.name ?? kind
  return (
    <Card title={t('publish.accounts')} hint={t('publish.accounts_hint')}>
      <FaultNotice fault={accounts.error ?? kinds.error} retry={() => void Promise.all([accounts.reload(), kinds.reload()])} />
      {(!accounts.data || !kinds.data) && !accounts.error && !kinds.error && <Loading />}
      {kinds.data && accounts.data?.length === 0 && <p className="text-[13px] text-soft">{t('publish.no_accounts')}</p>}
      {kinds.data && accounts.data && accounts.data.length > 0 && (
        <ul className="divide-y divide-line rounded-md border border-line">
          {accounts.data.map((a) => (
            <li key={a.id} className="flex items-center gap-3 px-3 py-2">
              <div className="min-w-0 flex-1">
                <p className="font-medium break-words">{a.name}</p>
                <p className="text-[13px] text-soft">
                  {name(a.kind)} · {a.host} · {t('publish.since', date(a.createdAt))}
                </p>
              </div>
              <IconButton label={`${t('publish.disconnect')}: ${a.name} (${a.host})`} icon={Unplug} onClick={() => setLeaving(a)} />
            </li>
          ))}
        </ul>
      )}
      {leaving && (
        <Ask
          title={t('publish.disconnect_title', leaving.name)}
          text={t('publish.disconnect_text', leaving.host)}
          yes={t('publish.disconnect')}
          onNo={() => setLeaving(undefined)}
          onYes={async () => {
            await api.publish.Disconnect(leaving.id)
            setLeaving(undefined)
            await accounts.reload()
          }}
        />
      )}
    </Card>
  )
}
