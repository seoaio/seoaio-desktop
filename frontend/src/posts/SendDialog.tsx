import { RotateCw, Send } from 'lucide-react'
import { useState } from 'react'
import { api, type post, type website } from '../api'
import { useAction, useLoad } from '../hooks'
import { useI18n } from '../i18n'
import { Button, FaultNotice, Loading, Notice, Segments } from '../ui/basics'
import { Dialog } from '../ui/dialogs'
import { TwinNotices, WatchButton } from './Versions'

export type Status = 'draft' | 'publish'

/**
 * Shows what goes out and where, and sends it when the person clicks the button. The token
 * comes from the review and is good for one attempt, so after any error the person starts
 * with a new review.
 */
export function SendDialog({
  post,
  site,
  status,
  nameOf,
  onClose,
}: {
  post: post.Post
  site: website.Website
  status: Status
  nameOf: (id: string) => string
  onClose: () => void
}) {
  const { t } = useI18n()
  const [attempt, setAttempt] = useState(0)
  const review = useLoad(() => api.posts.Review(post.id, site.id, status), attempt)
  const [sent, setSent] = useState<post.Version>()
  const send = useAction(async (token: string) => setSent(await api.posts.Send(token, post.id, site.id, status)))

  // Closing has the focus from the start, so that Enter never sends.
  let footer = (
    <Button data-first onClick={onClose}>
      {t('do.close')}
    </Button>
  )
  if (!sent && review.data) {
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
            {send.busy ? t('send.going') : t('send.go', site.name)}
          </Button>
        )}
      </>
    )
  }

  return (
    <Dialog wide title={t('send.title', site.name)} onClose={() => !send.busy && onClose()} footer={footer}>
      <FaultNotice fault={review.error} retry={() => void review.reload()} />
      {!review.data && !review.error && <Loading>{t('send.loading', site.name)}</Loading>}
      {sent ? (
        <>
          <Notice tone="good">{t('send.done', site.name)}</Notice>
          <div className="flex flex-wrap gap-2">
            {sent.remoteUrl && <Button onClick={() => void api.app.Open(sent.remoteUrl)}>{t('posts.view')}</Button>}
            {sent.remoteUrl && post.link && <WatchButton source={sent.remoteUrl} target={post.link} note={post.title} />}
          </div>
        </>
      ) : (
        review.data && (
          <>
            <FaultNotice fault={send.error} />
            <Facts review={review.data} nameOf={nameOf} />
          </>
        )
      )}
    </Dialog>
  )
}

function Facts({ review, nameOf }: { review: post.Review; nameOf: (id: string) => string }) {
  const { t, dateTime } = useI18n()
  const [view, setView] = useState<'preview' | 'source'>('preview')
  const s = review.submission
  const facts: [string, string][] = [
    [t('send.where'), s.postUrl],
    [t('send.account'), review.account && review.account !== s.username ? `${review.account} (${s.username})` : s.username],
    [t('send.status'), t(`posts.status.${s.status}`)],
    [t('send.post_title'), s.title],
    [t('send.tags'), s.tags.map((tag) => (tag.new ? t('send.tag_new', tag.name) : tag.name)).join(', ') || t('send.no_tags')],
  ]
  return (
    <>
      {review.before.state === 'sent' && <Notice tone="warn">{t('send.sent_before', dateTime(review.before.sentAt ?? ''))}</Notice>}
      {review.before.state === 'unsure' && <Notice tone="warn">{t('posts.unsure_hint', dateTime(review.before.sentAt ?? ''))}</Notice>}
      <TwinNotices twins={review.twins} nameOf={nameOf} />
      <dl className="grid grid-cols-[auto_minmax(0,1fr)] gap-x-5 gap-y-2">
        {facts.map(([name, value], i) => (
          <div key={name} className="contents">
            <dt className="text-soft">{name}</dt>
            <dd className={`break-words ${i === 0 ? 'font-mono text-[13px] leading-[1.6]' : 'font-medium'}`}>{value}</dd>
          </div>
        ))}
      </dl>
      <div>
        <div className="mb-2 flex items-center justify-between">
          <h3 className="text-soft">{t('send.content')}</h3>
          <Segments
            label={t('send.content')}
            value={view}
            onChange={setView}
            options={[
              { value: 'preview', label: t('send.preview') },
              { value: 'source', label: t('send.source') },
            ]}
          />
        </div>
        {view === 'preview' ? (
          <iframe title={t('send.preview')} sandbox="" srcDoc={page(s.html)} className="h-64 w-full rounded-md border border-line bg-white" />
        ) : (
          <pre tabIndex={0} aria-label={t('send.source')} className="h-64 overflow-auto rounded-md border border-line bg-plane p-3 font-mono text-[13px] whitespace-pre-wrap">
            {s.html}
          </pre>
        )}
      </div>
      <p className="text-soft">{t('send.once')}</p>
    </>
  )
}

// The frame has no rights at all: no scripts, no links, no connections.
const page = (html: string) =>
  `<!doctype html><meta charset="utf-8"><style>body{font:15px/1.6 system-ui,sans-serif;color:#0a0b0f;margin:16px;overflow-wrap:anywhere}a{color:#1f2ee6}img{max-width:100%}</style>${html}`
