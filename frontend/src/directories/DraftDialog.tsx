import { ExternalLink, LogIn, RotateCw, Sparkles, Square } from 'lucide-react'
import { useEffect, useState } from 'react'
import { isSignedOut, useAccount } from '../account/Account'
import { toolIds, toolNames, ToolNote, usable, useTools, type ToolId } from '../assist/tools'
import { api, type directory, type seoaio } from '../api'
import { useAction, useLoad } from '../hooks'
import { useI18n, type MessageKey } from '../i18n'
import { Button, CopyButton, FaultNotice, Loading, Notice, Segments, Select, TextField } from '../ui/basics'
import { Dialog } from '../ui/dialogs'
import { PlaceLogo } from './PlaceLogo'

/** The post id of a text written from the profile of the website, without a post. */
export const FromProfile = ''

/**
 * The AI of SEOAIO writes for one place: about the website, from its profile, or from one of
 * the person's posts. The price comes first and costs nothing; the person then has it written,
 * and SEOAIO charges what was written. The token of a price is good for one attempt, for the
 * same source, place and wish. Instead of SEOAIO, an AI tool on this computer can write; that
 * has no price and costs no credits.
 */
export function DraftDialog({ place, onClose }: { place: directory.Directory; onClose: () => void }) {
  const { t, language, languageName } = useI18n()
  const { overview, reload, lost } = useAccount()
  const posts = useLoad(api.posts.List)
  const profile = useLoad(api.directories.Profile)
  const drafts = useLoad(() => api.seoaio.Drafts(place.id), place.id)
  const [from, setFrom] = useState<'profile' | 'post'>('profile')
  const [chosen, setChosen] = useState('')
  const [wish, setWish] = useState('')
  const [writer, setWriter] = useState<ToolId | 'seoaio'>('seoaio')
  const tools = useTools(writer !== 'seoaio')
  const [latest, setLatest] = useState<seoaio.Draft>()

  const postId = from === 'profile' ? FromProfile : chosen || posts.data?.[0]?.id || ''
  const ready = from === 'profile' || postId !== ''
  const shown = !ready ? undefined : latest?.postId === postId ? latest : drafts.data?.find((x) => x.postId === postId)
  const number = (n: number) => n.toLocaleString(language)
  // A price holds only for what it was asked for: an answer that comes after a change is old.
  const asked = `${postId}\n${wish}`
  const [priced, setPriced] = useState<{ asked: string; review: seoaio.DraftReview }>()
  const review = priced?.asked === asked ? priced.review : undefined

  const finish = async (d: seoaio.Draft) => {
    setLatest(d)
    setPriced(undefined)
    await Promise.all([drafts.reload(), reload()])
  }
  // A token is spent by every attempt, whatever the answer; a new price brings a new one.
  const write = useAction(async (token: string) => {
    setPriced(undefined)
    await finish(await api.seoaio.WriteDraft(token, place.id, postId, wish))
  })
  const wait = useAction(async () => finish(await api.seoaio.WaitDraft(place.id, postId)))
  // The answer of a refused attempt stays in sight while the next price comes.
  const ask = useAction(async () => setPriced({ asked, review: await api.seoaio.ReviewDraft(place.id, postId, wish) }))
  const make = useAction(async (tool: ToolId) => finish(await api.assistants.WriteDraft(tool, place.id, postId, wish)))
  const busy = write.busy || wait.busy || make.busy

  // The price follows what would be written; a wish is priced once the person stops typing.
  useEffect(() => {
    if (writer !== 'seoaio' || !ready || busy || review || ask.busy || ask.error || shown?.state === 'writing') return
    const timer = setTimeout(() => void ask.run(), 500)
    return () => clearTimeout(timer)
  }, [writer, ready, busy, review, ask, shown?.state])
  const change = (next: () => void) => {
    next()
    ask.clear()
    write.clear()
    make.clear()
  }

  const gone = [posts.error, drafts.error, ask.error, write.error, wait.error].find(isSignedOut)
  const credits = overview.credits
  const short = review !== undefined && credits !== null && credits !== undefined && credits < review.price.hold
  const thin = from === 'profile' && profile.data !== undefined && !profile.data.short.trim() && !profile.data.long.trim()

  let action = null
  if (make.busy) {
    action = (
      <Button icon={Square} onClick={() => void api.assistants.Stop()}>
        {t('assist.stop')}
      </Button>
    )
  } else if (gone) {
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
  } else if (writer !== 'seoaio') {
    action = (
      <Button kind="primary" icon={Sparkles} disabled={!ready || busy || !usable(tools.data?.tools.find((x) => x.id === writer))} onClick={() => void make.run(writer)}>
        {t('assist.write', toolNames[writer])}
      </Button>
    )
  } else if (ready) {
    action = (
      <Button kind="primary" icon={Sparkles} busy={write.busy || (ask.busy && !review)} disabled={!review || short || busy} onClick={() => review && void write.run(review.token)}>
        {review ? t(shown?.state === 'done' ? 'draft.again_for' : 'draft.write', number(review.price.hold)) : t('draft.write_plain')}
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
      <div className="flex items-center gap-3">
        <PlaceLogo place={place} />
        <p className="text-[13px] text-soft">
          {[languageName(place.language), t(`dirs.format.${place.format}`), ...(place.maxLength > 0 ? [t('dirs.max_length', number(place.maxLength))] : [])].join(' · ')}
        </p>
      </div>
      <FaultNotice fault={posts.error ?? drafts.error} retry={() => void Promise.all([posts.reload(), drafts.reload()])} />
      <Segments
        label={t('assist.tool')}
        value={writer}
        onChange={(v) => !busy && change(() => setWriter(v))}
        options={[{ value: 'seoaio' as const, label: t('assist.seoaio') }, ...toolIds.map((value) => ({ value, label: toolNames[value] }))]}
      />
      {writer !== 'seoaio' && <ToolNote id={writer} tools={tools} />}
      <Segments
        label={t('draft.from')}
        value={from}
        onChange={(v) => change(() => setFrom(v))}
        options={[
          { value: 'profile' as const, label: t('draft.from_profile') },
          { value: 'post' as const, label: t('draft.from_post'), ...(posts.data ? { count: posts.data.length } : {}) },
        ]}
      />
      {from === 'post' && !posts.data && !posts.error && <Loading />}
      {from === 'post' && posts.data?.length === 0 && <Notice tone="warn">{t('draft.no_posts')}</Notice>}
      {from === 'post' && posts.data && posts.data.length > 0 && (
        <Select label={t('draft.post')} value={postId} disabled={busy} onChange={(e) => change(() => setChosen(e.target.value))}>
          {posts.data.map((p) => (
            <option key={p.id} value={p.id}>
              {p.title}
            </option>
          ))}
        </Select>
      )}
      {thin && <Notice tone="warn">{t('draft.thin_profile')}</Notice>}
      {ready && (
        <TextField
          label={t('draft.wish')}
          optional
          placeholder={t('draft.wish_hint')}
          maxLength={500}
          value={wish}
          disabled={busy}
          onChange={(e) => change(() => setWish(e.target.value))}
        />
      )}
      {ask.error ? <FaultNotice fault={ask.error} retry={() => void ask.run()} /> : <FaultNotice fault={wait.error} />}
      {writer === 'seoaio' && review && !busy && (
        <p className={`text-[13px] ${short ? 'font-medium text-warn-text' : 'text-soft'}`}>
          {short ? t('draft.short') : t('draft.price', number(review.price.expected), number(review.price.hold))}
        </p>
      )}
      <FaultNotice fault={write.error} />
      {make.error?.code === 'assistant.stopped' ? <Notice>{t('error.assistant.stopped')}</Notice> : <FaultNotice fault={make.error} />}
      {busy && <Loading>{make.busy && writer !== 'seoaio' ? t('draft.writing_tool', toolNames[writer]) : t('draft.writing')}</Loading>}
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
          {t('draft.when', dateTime(d.updatedAt))} · {d.tool ? t('draft.by_tool', toolNames[d.tool]) : t('draft.cost', number(d.credits))}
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
      <p className="text-[13px] text-soft">{t('draft.used_in_form')}</p>
      <Button small icon={ExternalLink} onClick={() => void open.run()}>
        {t('dirs.open')}
      </Button>
      <FaultNotice fault={open.error} />
    </section>
  )
}
