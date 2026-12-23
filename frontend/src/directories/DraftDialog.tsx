import { Coins, ExternalLink, LogIn, RotateCw, Sparkles } from 'lucide-react'
import { useState } from 'react'
import { isSignedOut, useAccount } from '../account/Account'
import { api, type directory, type seoaio } from '../api'
import { useAction, useLoad } from '../hooks'
import { useI18n, type MessageKey } from '../i18n'
import { Button, CopyButton, FaultNotice, Loading, Notice, Select, TextArea } from '../ui/basics'
import { Dialog } from '../ui/dialogs'

/**
 * The AI of SEOAIO writes one of the person's posts again for one place. The person first sees
 * the price, which costs nothing, then has it written; SEOAIO charges what was written. The
 * token of the price is good for one attempt, for the same post, place and wish.
 */
export function DraftDialog({ place, onClose }: { place: directory.Directory; onClose: () => void }) {
  const { t, language, languageName } = useI18n()
  const { overview, reload, lost } = useAccount()
  const posts = useLoad(api.posts.List)
  const drafts = useLoad(() => api.seoaio.Drafts(place.id), place.id)
  const [chosen, setChosen] = useState('')
  const [wish, setWish] = useState('')
  const [review, setReview] = useState<seoaio.DraftReview>()
  const [latest, setLatest] = useState<seoaio.Draft>()

  const postId = chosen || posts.data?.[0]?.id || ''
  const shown = latest?.postId === postId ? latest : drafts.data?.find((x) => x.postId === postId)
  const number = (n: number) => n.toLocaleString(language)

  const finish = async (d: seoaio.Draft) => {
    setLatest(d)
    setReview(undefined)
    await Promise.all([drafts.reload(), reload()])
  }
  // A token is spent by every attempt, whatever the answer; a new price brings a new one.
  const write = useAction(async (token: string) => {
    setReview(undefined)
    await finish(await api.seoaio.WriteDraft(token, place.id, postId, wish))
  })
  const wait = useAction(async () => finish(await api.seoaio.WaitDraft(place.id, postId)))
  const ask = useAction(async () => {
    setReview(undefined)
    write.clear()
    setReview(await api.seoaio.ReviewDraft(place.id, postId, wish))
  })
  const busy = write.busy || wait.busy
  // A price is for one post and one wish.
  const change = (next: () => void) => {
    next()
    setReview(undefined)
    ask.clear()
    write.clear()
  }

  const gone = [posts.error, drafts.error, ask.error, write.error, wait.error].find(isSignedOut)
  const credits = overview.credits
  const short = review !== undefined && credits !== null && credits !== undefined && credits < review.price.hold

  let action = null
  if (gone) {
    action = (
      <Button kind="primary" icon={LogIn} onClick={() => lost(gone)}>
        {t('account.sign_in_again')}
      </Button>
    )
  } else if (shown?.state === 'writing' && !busy) {
    action = (
      <Button kind="primary" icon={RotateCw} onClick={() => void wait.run()}>
        {t('draft.wait_again')}
      </Button>
    )
  } else if (review) {
    const token = review.token
    action = (
      <Button kind="primary" icon={Sparkles} busy={write.busy} disabled={short} onClick={() => void write.run(token)}>
        {t('draft.write', number(review.price.hold))}
      </Button>
    )
  } else if (postId && !busy) {
    action = (
      <Button kind="primary" icon={Coins} busy={ask.busy} onClick={() => void ask.run()}>
        {shown?.state === 'done' ? t('draft.again') : t('draft.price_ask')}
      </Button>
    )
  }

  return (
    <Dialog
      wide
      title={t('draft.title', place.name)}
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
      <p className="text-soft">{t('draft.intro')}</p>
      <dl className="grid grid-cols-[auto_minmax(0,1fr)] gap-x-5 gap-y-1.5">
        <dt className="text-soft">{t('draft.place')}</dt>
        <dd>
          {[
            place.name,
            t(`dirs.kind.${place.kind}`),
            languageName(place.language),
            t(`dirs.format.${place.format}`),
            ...(place.maxLength > 0 ? [t('dirs.max_length', number(place.maxLength))] : []),
          ].join(' · ')}
        </dd>
      </dl>

      <FaultNotice fault={posts.error ?? drafts.error} retry={() => void Promise.all([posts.reload(), drafts.reload()])} />
      {!posts.data && !posts.error && <Loading />}
      {posts.data?.length === 0 && <Notice tone="warn">{t('draft.no_posts')}</Notice>}
      {posts.data && posts.data.length > 0 && (
        <>
          <Select label={t('draft.post')} value={postId} disabled={busy} onChange={(e) => change(() => setChosen(e.target.value))}>
            {posts.data.map((p) => (
              <option key={p.id} value={p.id}>
                {p.title}
              </option>
            ))}
          </Select>
          <TextArea
            label={t('draft.wish')}
            optional
            hint={t('draft.wish_hint')}
            rows={2}
            maxLength={500}
            value={wish}
            disabled={busy}
            onChange={(e) => change(() => setWish(e.target.value))}
          />
        </>
      )}

      {!review && !shown && postId && !ask.busy && !busy && <p className="text-[13px] text-soft">{t('draft.price_hint')}</p>}
      {ask.busy && <Loading>{t('draft.price_hint')}</Loading>}
      <FaultNotice fault={ask.error ?? wait.error} />
      {review && !busy && (
        <Notice tone={short ? 'warn' : 'plain'}>
          <p className="font-medium">{t('draft.price', number(review.price.expected), number(review.price.hold))}</p>
          <p className="text-[13px]">{t('draft.price_rule')}</p>
          {credits !== null && credits !== undefined && <p className="text-[13px]">{t('draft.balance', number(credits))}</p>}
          {short && <p className="text-[13px]">{t('draft.short')}</p>}
          {shown?.state === 'done' && <p className="text-[13px]">{t('draft.replace')}</p>}
        </Notice>
      )}
      <FaultNotice fault={write.error} />
      {busy && <Loading>{t('draft.writing')}</Loading>}
      {!busy && shown && <Written draft={shown} place={place} />}
    </Dialog>
  )
}

function Written({ draft: d, place }: { draft: seoaio.Draft; place: directory.Directory }) {
  const { t, language, dateTime } = useI18n()
  const open = useAction(() => api.app.Open(place.url))
  if (d.state === 'writing') return <Notice tone="warn">{t('draft.still')}</Notice>
  if (d.state === 'failed') return <Notice tone="bad">{t('draft.failed', d.problem)}</Notice>
  const over = d.maxLength > 0 && d.characters > d.maxLength
  const number = (n: number) => n.toLocaleString(language)
  return (
    <section aria-label={t('draft.result')} className="space-y-3 rounded-md border border-line p-3">
      <header className="flex flex-wrap items-center justify-between gap-2">
        <h3 className="font-semibold">{t('draft.result')}</h3>
        <p className="text-[13px] text-soft">
          {t('draft.when', dateTime(d.updatedAt))} · {t('draft.cost', number(d.credits))}
        </p>
      </header>
      {d.title && (
        <div className="space-y-1">
          <div className="flex items-center justify-between gap-2">
            <span className="text-[13px] font-medium text-soft">{t('draft.title_label')}</span>
            <CopyButton text={d.title} what={t('draft.title_label').toLowerCase()} />
          </div>
          <p lang={place.language} className="font-medium break-words">
            {d.title}
          </p>
        </div>
      )}
      <div className="space-y-1">
        <div className="flex items-center justify-between gap-2">
          <span className="text-[13px] font-medium text-soft">
            {t('draft.body_label')} · {t(`dirs.format.${d.format}` as MessageKey)}
          </span>
          <CopyButton text={d.body} what={t('draft.body_label').toLowerCase()} />
        </div>
        <pre lang={place.language} className="max-h-72 overflow-y-auto rounded-sm bg-plane p-2.5 font-sans text-[13px] leading-relaxed break-words whitespace-pre-wrap">
          {d.body}
        </pre>
        <p className={`text-[13px] ${over ? 'font-medium text-bad-text' : 'text-soft'}`}>
          {d.maxLength > 0 ? t('draft.length_of', number(d.characters), number(d.maxLength)) : t('draft.length', number(d.characters))}
          {over && ` ${t('draft.over')}`}
        </p>
      </div>
      <Button small icon={ExternalLink} onClick={() => void open.run()}>
        {t('dirs.open')}
      </Button>
      <FaultNotice fault={open.error} />
    </section>
  )
}
