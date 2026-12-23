import { Eye, ExternalLink, FileText, LogIn, RotateCw, Send, Sparkles, Unplug } from 'lucide-react'
import { useState } from 'react'
import { isSignedOut, useAccount } from '../account/Account'
import { api, type directory, type publish, type seoaio } from '../api'
import { useAction, useLoad } from '../hooks'
import { useI18n, type MessageKey } from '../i18n'
import { Badge, Button, CopyButton, FaultNotice, IconButton, Loading, Notice, Select, TextArea, TextField } from '../ui/basics'
import { Dialog } from '../ui/dialogs'
import { ConnectForm } from './ConnectForm'

interface Edit {
  title: string
  body: string
}

/**
 * Posts one of the person's texts to one place of the catalog through its API. The person
 * connects an account, reads exactly what would go and where, and only then posts. The token of
 * the review is good for that text, place, account and target, once.
 */
export function PublishDialog({ place, onClose, onWrite, onSent }: { place: directory.Directory; onClose: () => void; onWrite: () => void; onSent: () => Promise<void> }) {
  const { t, language, dateTime } = useI18n()
  const { lost } = useAccount()
  const where = useLoad(() => api.publish.Place(place.id), place.id)
  const posts = useLoad(api.posts.List)
  const drafts = useLoad(() => api.seoaio.Drafts(place.id), place.id)
  const history = useLoad(() => api.publish.Publications(place.id), place.id)
  const [chosen, setChosen] = useState('')
  const [target, setTarget] = useState<string>()
  const [edit, setEdit] = useState<Edit>()
  const [review, setReview] = useState<publish.Review>()
  const [sent, setSent] = useState<publish.Publication>()

  const spec = where.data?.spec
  const account = where.data?.account
  const ready = spec !== undefined && (spec.sign === 'none' || account !== undefined)
  const postId = chosen || posts.data?.[0]?.id || ''
  const draft = drafts.data?.find((d) => d.postId === postId)
  const targetId = target ?? where.data?.target ?? ''
  const number = (n: number) => n.toLocaleString(language)

  const own = useAction(async () => {
    await api.seoaio.OwnDraft(place.id, postId)
    await drafts.reload()
  })
  const targets = useAction(async () => {
    await api.publish.Targets(place.id)
    await where.reload()
  })
  // An edit is kept first, so the review shows the text as it is on this computer.
  const look = useAction(async () => {
    setSent(undefined)
    if (edit) {
      await api.seoaio.EditDraft(place.id, postId, edit.title, edit.body)
      setEdit(undefined)
      await drafts.reload()
    }
    setReview(await api.publish.Review(place.id, postId, targetId))
  })
  // A token is spent by every attempt, whatever the answer; the person looks again for a new one.
  const post = useAction(async (token: string) => {
    setReview(undefined)
    try {
      setSent(await api.publish.Send(token, place.id, postId, targetId))
    } finally {
      await Promise.all([history.reload(), onSent()])
    }
  })

  // Whatever changes, the review no longer shows what would go.
  const change = (next: () => void) => {
    next()
    setReview(undefined)
    setSent(undefined)
    look.clear()
    post.clear()
  }
  const disconnect = useAction(async (id: string) => {
    await api.publish.Disconnect(id)
    change(() => setTarget(undefined))
    await where.reload()
  })

  const gone = [posts.error, drafts.error, look.error, own.error].find(isSignedOut)
  const missingTarget = spec?.needChoice === true && !targetId

  let action = null
  if (gone) {
    action = (
      <Button kind="primary" icon={LogIn} onClick={() => lost(gone)}>
        {t('account.sign_in_again')}
      </Button>
    )
  } else if (review) {
    const token = review.token
    action = (
      <Button kind="primary" icon={Send} busy={post.busy} onClick={() => void post.run(token)}>
        {t('publish.send', place.name)}
      </Button>
    )
  } else if (ready && draft?.state === 'done' && !sent) {
    action = (
      <Button kind="primary" icon={Eye} busy={look.busy} disabled={missingTarget} onClick={() => void look.run()}>
        {t('publish.review')}
      </Button>
    )
  }

  return (
    <Dialog
      wide
      title={t('publish.title', place.name)}
      onClose={onClose}
      footer={
        <>
          <Button data-first onClick={onClose}>
            {t('do.close')}
          </Button>
          {action}
        </>
      }
    >
      <p className="text-soft">{t('publish.intro')}</p>
      <FaultNotice fault={where.error} retry={() => void where.reload()} />
      {!where.data && !where.error && <Loading />}

      {spec && (
        <section aria-label={t('publish.account')} className="space-y-2">
          {spec.sign === 'none' && (
            <Notice>
              {t('publish.anonymous', spec.name)}
              {spec.expires > 0 && ` ${t('publish.expires', spec.expires)}`}
            </Notice>
          )}
          {account && (
            <div className="flex flex-wrap items-center gap-2 rounded-md border border-line px-3 py-2">
              <p className="min-w-0 flex-1">{t('publish.connected', account.name, account.host)}</p>
              <Button small icon={Unplug} busy={disconnect.busy} onClick={() => void disconnect.run(account.id)}>
                {t('publish.disconnect')}
              </Button>
            </div>
          )}
          <FaultNotice fault={disconnect.error} />
          {spec.sign !== 'none' && !account && where.data && <ConnectForm place={place} where={where.data} onConnected={where.reload} />}
        </section>
      )}

      {ready && (
        <>
          <FaultNotice fault={posts.error ?? drafts.error} retry={() => void Promise.all([posts.reload(), drafts.reload()])} />
          {!posts.data && !posts.error && <Loading />}
          {posts.data?.length === 0 && <Notice tone="warn">{t('draft.no_posts')}</Notice>}
          {posts.data && posts.data.length > 0 && (
            <div className="grid gap-3 sm:grid-cols-2">
              <Select
                label={t('draft.post')}
                value={postId}
                disabled={post.busy}
                onChange={(e) =>
                  change(() => {
                    setChosen(e.target.value)
                    setEdit(undefined)
                  })
                }
              >
                {posts.data.map((p) => (
                  <option key={p.id} value={p.id}>
                    {p.title}
                  </option>
                ))}
              </Select>
              {spec.choice && account && (
                <div className="flex items-end gap-1">
                  <Select
                    className="min-w-0 flex-1"
                    label={t(`publish.target.${spec.choice}` as MessageKey)}
                    value={targetId}
                    disabled={post.busy}
                    onChange={(e) => change(() => setTarget(e.target.value))}
                  >
                    <option value="">{spec.needChoice ? t('publish.target_choose') : t('publish.target_default')}</option>
                    {account.targets.map((x) => (
                      <option key={x.id} value={x.id}>
                        {x.name}
                      </option>
                    ))}
                  </Select>
                  <IconButton className="mb-1" label={t('publish.reload_targets')} icon={RotateCw} disabled={targets.busy} onClick={() => void targets.run()} />
                </div>
              )}
            </div>
          )}
          <FaultNotice fault={targets.error} />

          {postId && drafts.data && (
            <Text
              spec={spec}
              place={place}
              draft={draft}
              edit={edit}
              busy={own.busy}
              onEdit={(next) => change(() => setEdit(next))}
              onOwn={() => void own.run()}
              onWrite={onWrite}
            />
          )}
          <FaultNotice fault={own.error ?? look.error} />
        </>
      )}

      {review && <Reviewed review={review} spec={spec} />}
      <FaultNotice fault={post.error} />
      {sent && <Posted publication={sent} place={place} />}

      {history.data && history.data.length > 0 && (
        <section aria-label={t('publish.history')} className="space-y-1.5">
          <h3 className="font-semibold">{t('publish.history')}</h3>
          <ul className="divide-y divide-line rounded-md border border-line">
            {history.data.map((h) => (
              <li key={h.postId} className="flex flex-wrap items-center gap-x-2 gap-y-1 px-3 py-2 text-[13px]">
                <span className="min-w-0 flex-1 font-medium">{h.postTitle}</span>
                <Badge tone={h.state === 'sent' ? (h.waiting ? 'warn' : 'good') : 'bad'}>
                  {t(h.state === 'sent' && h.waiting ? 'publish.state.waiting' : `publish.state.${h.state}`)}
                </Badge>
                <span className="text-soft">{dateTime(h.sentAt)}</span>
                {h.url && <OpenButton url={h.url} label={`${t('publish.open_post')}: ${h.postTitle}`} />}
              </li>
            ))}
          </ul>
        </section>
      )}
      {spec && spec.limit > 0 && <p className="text-[13px] text-soft">{t('publish.limit', spec.name, number(spec.limit))}</p>}
    </Dialog>
  )
}

/** The text for this place: the one the AI wrote, or the person's own post, which they may edit. */
function Text({
  spec,
  place,
  draft,
  edit,
  busy,
  onEdit,
  onOwn,
  onWrite,
}: {
  spec: publish.Spec
  place: directory.Directory
  draft: seoaio.Draft | undefined
  edit: Edit | undefined
  busy: boolean
  onEdit: (e: Edit) => void
  onOwn: () => void
  onWrite: () => void
}) {
  const { t } = useI18n()
  if (draft?.state === 'writing') return <Notice tone="warn">{t('draft.still')}</Notice>
  if (!draft || draft.state === 'failed') {
    return (
      <Notice
        tone={draft ? 'bad' : 'plain'}
        action={
          <div className="flex flex-wrap gap-2">
            <Button small icon={FileText} busy={busy} onClick={onOwn}>
              {t('publish.use_own')}
            </Button>
            <Button small icon={Sparkles} onClick={onWrite}>
              {t('draft.open')}
            </Button>
          </div>
        }
      >
        {draft ? t('draft.failed', draft.problem) : t('publish.no_text')}
      </Notice>
    )
  }
  const shown = edit ?? { title: draft.title, body: draft.body }
  return (
    <section aria-label={t('publish.text')} className="space-y-3">
      <h3 className="font-semibold">{t('publish.text')}</h3>
      {spec.title && (
        <TextField
          label={t('draft.title_label')}
          lang={place.language}
          maxLength={spec.maxTitle || 300}
          value={shown.title}
          onChange={(e) => onEdit({ ...shown, title: e.target.value })}
        />
      )}
      <TextArea
        label={`${t('draft.body_label')} · ${t(`dirs.format.${draft.format}` as MessageKey)}`}
        lang={place.language}
        rows={9}
        value={shown.body}
        onChange={(e) => onEdit({ ...shown, body: e.target.value })}
      />
      <p className="text-[13px] text-soft">{edit ? t('publish.edited') : t('publish.text_hint')}</p>
    </section>
  )
}

/** Exactly what goes, field by field. */
function Reviewed({ review: r, spec }: { review: publish.Review; spec: publish.Spec | undefined }) {
  const { t, language, dateTime } = useI18n()
  const s = r.submission
  const number = (n: number) => n.toLocaleString(language)
  const over = r.limit > 0 && r.characters > r.limit
  const rows: [string, string][] = [
    [t('publish.endpoint'), s.endpoint],
    [t('publish.account'), s.account || t('publish.anonymous_account')],
    ...(s.target.id && spec?.choice ? [[t(`publish.target.${spec.choice}` as MessageKey), s.target.name] as [string, string]] : []),
    ...(s.title ? [[t('draft.title_label'), s.title] as [string, string]] : []),
    ...(s.tags.length > 0 ? [[t('publish.tags'), s.tags.join(', ')] as [string, string]] : []),
  ]
  return (
    <section aria-label={t('publish.review_title')} className="space-y-3 rounded-md border border-line-strong p-3">
      <h3 className="font-semibold">{t('publish.review_title')}</h3>
      {r.before?.state === 'sent' && <Notice tone="warn">{t('publish.before_sent', dateTime(r.before.sentAt), r.before.url)}</Notice>}
      {r.before?.state === 'unsure' && <Notice tone="bad">{t('publish.before_unsure', dateTime(r.before.sentAt), r.place)}</Notice>}
      <dl className="grid grid-cols-[auto_minmax(0,1fr)] gap-x-5 gap-y-1.5 text-[13px]">
        {rows.map(([k, v]) => (
          <div key={k} className="contents">
            <dt className="text-soft">{k}</dt>
            <dd className="break-words">{v}</dd>
          </div>
        ))}
      </dl>
      <pre lang={s.language} className="max-h-60 overflow-y-auto rounded-sm bg-plane p-2.5 font-sans text-[13px] leading-relaxed break-words whitespace-pre-wrap">
        {s.body}
      </pre>
      <p className={`text-[13px] ${over ? 'font-medium text-bad-text' : 'text-soft'}`}>
        {r.limit > 0 ? t('draft.length_of', number(r.characters), number(r.limit)) : t('draft.length', number(r.characters))}
      </p>
    </section>
  )
}

function Posted({ publication: p, place }: { publication: publish.Publication; place: directory.Directory }) {
  const { t, date } = useI18n()
  return (
    <Notice tone={p.waiting ? 'warn' : 'good'}>
      <div className="space-y-2">
        <p className="font-medium">{t(p.waiting ? 'publish.waiting' : 'publish.sent', place.name)}</p>
        {p.url && (
          <div className="flex flex-wrap items-center gap-2">
            <code className="min-w-0 flex-1 basis-60 font-mono text-[13px] break-all">{p.url}</code>
            <OpenButton url={p.url} label={t('publish.open_post')} />
            <CopyButton text={p.url} what={t('publish.address')} />
          </div>
        )}
        {p.note && (
          <div className="flex flex-wrap items-center gap-2 text-[13px]">
            <span className="min-w-0 flex-1">{t('publish.note', p.note)}</span>
            <CopyButton text={p.note} what={t('publish.code')} />
          </div>
        )}
        {p.expires && <p className="text-[13px]">{t('publish.expires_on', date(p.expires))}</p>}
      </div>
    </Notice>
  )
}

function OpenButton({ url, label }: { url: string; label: string }) {
  const { t } = useI18n()
  const open = useAction(() => api.app.Open(url))
  return (
    <Button small icon={ExternalLink} aria-label={label} onClick={() => void open.run()}>
      {t('publish.open_post')}
    </Button>
  )
}
