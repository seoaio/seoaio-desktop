import { LogIn, RotateCw, Send } from 'lucide-react'
import { useState } from 'react'
import { isSignedOut, useAccount } from '../account/Account'
import { api, type seoaio } from '../api'
import { useAction, useLoad } from '../hooks'
import { useI18n } from '../i18n'
import { Button, FaultNotice, Loading, Notice, shortAddress } from '../ui/basics'
import { Dialog } from '../ui/dialogs'

/**
 * Shows which watched links would go to which website on SEOAIO, and sends them when the
 * person clicks. The token is good for one attempt; after an error the person looks again.
 */
export function SendToSeoaio({ onClose }: { onClose: () => void }) {
  const { t } = useI18n()
  const { lost } = useAccount()
  const [attempt, setAttempt] = useState(0)
  const review = useLoad(api.seoaio.ReviewLinks, attempt)
  const [sent, setSent] = useState<seoaio.Sent>()
  const send = useAction(async (token: string) => setSent(await api.seoaio.SendLinks(token)))
  const count = review.data?.batch.groups.reduce((n, g) => n + g.links.length, 0) ?? 0

  const gone = [review.error, send.error].find(isSignedOut)

  let footer = (
    <Button data-first onClick={onClose}>
      {t('do.close')}
    </Button>
  )
  if (gone) {
    footer = (
      <>
        {footer}
        <Button kind="primary" icon={LogIn} onClick={() => lost(gone)}>
          {t('account.sign_in_again')}
        </Button>
      </>
    )
  } else if (!sent && review.data && count > 0) {
    const token = review.data.token
    footer = (
      <>
        <Button data-first disabled={send.busy} onClick={onClose}>
          {t('do.cancel')}
        </Button>
        {send.error ? (
          <Button
            icon={RotateCw}
            onClick={() => {
              send.clear()
              setAttempt(attempt + 1)
            }}
          >
            {t('send.again')}
          </Button>
        ) : (
          <Button kind="primary" icon={Send} busy={send.busy} onClick={() => void send.run(token)}>
            {send.busy ? t('send.going') : t('seoaio.send_go', count)}
          </Button>
        )}
      </>
    )
  }

  return (
    <Dialog wide title={t('seoaio.send_title')} onClose={() => !send.busy && onClose()} footer={footer}>
      <FaultNotice fault={review.error} retry={() => void review.reload()} />
      {!review.data && !review.error && <Loading>{t('seoaio.send_loading')}</Loading>}
      {sent && <Notice tone="good">{t('seoaio.sent', sent.added, sent.known)}</Notice>}
      {!sent && review.data && (
        <>
          <FaultNotice fault={send.error} />
          <Batch review={review.data} count={count} />
        </>
      )}
    </Dialog>
  )
}

function Batch({ review, count }: { review: seoaio.Review; count: number }) {
  const { t } = useI18n()
  return (
    <>
      <dl className="grid grid-cols-[auto_minmax(0,1fr)] gap-x-5 gap-y-2">
        <dt className="text-soft">{t('send.where')}</dt>
        <dd className="font-mono text-[13px] break-all">{review.batch.server}</dd>
        <dt className="text-soft">{t('seoaio.workspace')}</dt>
        <dd className="font-medium break-words">{review.workspace}</dd>
      </dl>
      {count === 0 && <Notice tone="warn">{t('seoaio.nothing', review.skipped)}</Notice>}
      {review.batch.groups.map((g) => (
        <section key={g.siteId} aria-label={g.siteName} className="rounded-md border border-line">
          <h3 className="border-b border-line px-3 py-2 font-medium">{t('seoaio.group', g.siteName, g.domain, g.links.length)}</h3>
          <ul className="max-h-48 divide-y divide-line overflow-y-auto text-[13px]">
            {g.links.map((l) => (
              <li key={`${l.source} ${l.target}`} className="px-3 py-1.5 break-all">
                {shortAddress(l.source)} <span className="text-faint">→ {shortAddress(l.target)}</span>
              </li>
            ))}
          </ul>
        </section>
      ))}
      {count > 0 && review.skipped > 0 && <p className="text-soft">{t('seoaio.skipped', review.skipped)}</p>}
      {count > 0 && <p className="text-soft">{t('seoaio.send_once')}</p>}
    </>
  )
}
