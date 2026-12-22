import { Check, ExternalLink, Eye, Link2, Undo2 } from 'lucide-react'
import { useState } from 'react'
import { api, type post, type website } from '../api'
import { useAction, useLoad } from '../hooks'
import { useI18n } from '../i18n'
import { Badge, Button, Card, CopyButton, FaultNotice, Loading, Notice, Select, TextField, type Tone } from '../ui/basics'
import { SendDialog, type Status } from './SendDialog'

const tones: Record<post.Version['state'], Tone> = { open: 'plain', unsure: 'warn', sent: 'good', placed: 'good' }

/** The post as each website gets it: one card per website, and never a button for all. */
export function Versions({ post, websites, unsaved, onChanged }: { post: post.Post; websites: website.Website[]; unsaved: boolean; onChanged: () => Promise<void> }) {
  const { t } = useI18n()
  const prepared = useLoad(() => api.posts.Prepare(post.id), post.updatedAt)
  const nameOf = (id: string) => websites.find((w) => w.id === id)?.name ?? ''

  return (
    <Card title={t('posts.versions')} hint={t('posts.versions_hint')}>
      <div className="space-y-4">
        {post.versions.length === 0 && <Notice>{t('posts.choose_first')}</Notice>}
        {unsaved && post.versions.length > 0 && <Notice tone="warn">{t('posts.save_first')}</Notice>}
        <FaultNotice fault={prepared.error} retry={() => void prepared.reload()} />
        {!prepared.data && !prepared.error && <Loading />}
        <TwinNotices twins={prepared.data?.twins ?? []} nameOf={nameOf} />
        {post.versions.map((v) => {
          const site = websites.find((w) => w.id === v.websiteId)
          const copy = prepared.data?.copies.find((c) => c.websiteId === v.websiteId)
          return site && copy && <VersionCard key={v.websiteId} post={post} version={v} site={site} copy={copy} locked={unsaved} onChanged={onChanged} nameOf={nameOf} />
        })}
      </div>
    </Card>
  )
}

export function TwinNotices({ twins, nameOf }: { twins: post.Twin[]; nameOf: (id: string) => string }) {
  const { t } = useI18n()
  return twins.map((w) => (
    <Notice key={w.websiteA + w.websiteB} tone="warn">
      {w.percent === 100 ? t('posts.same', nameOf(w.websiteA), nameOf(w.websiteB)) : t('posts.alike', nameOf(w.websiteA), nameOf(w.websiteB), w.percent)}
    </Notice>
  ))
}

function VersionCard({
  post,
  version: v,
  site,
  copy,
  locked,
  onChanged,
  nameOf,
}: {
  post: post.Post
  version: post.Version
  site: website.Website
  copy: post.Copy
  locked: boolean
  onChanged: () => Promise<void>
  nameOf: (id: string) => string
}) {
  const { t, has, dateTime } = useI18n()
  const [status, setStatus] = useState<Status>('draft')
  const [reviewing, setReviewing] = useState(false)
  const [address, setAddress] = useState('')
  const mark = useAction(async (url: string) => {
    await api.posts.MarkPlaced(post.id, site.id, url)
    setAddress('')
    await onChanged()
  })
  const open = useAction((url: string) => api.app.Open(url))
  const statusKey = `posts.status.${v.sentAs}`
  const at = v.sentAt ? dateTime(v.sentAt) : ''

  return (
    <article aria-label={site.name} className="space-y-3 rounded-md border border-line p-4">
      <header className="flex flex-wrap items-center gap-2">
        <h3 className="font-semibold">{site.name}</h3>
        <Badge tone={tones[v.state]}>{t(`posts.state.${v.state}`)}</Badge>
        <span className="text-[13px] text-faint">
          {v.state === 'sent' && t('posts.sent_on', at, has(statusKey) ? t(statusKey) : v.sentAs)}
          {v.state === 'placed' && t('posts.placed_on', at)}
        </span>
      </header>

      {v.state === 'unsure' && <Notice tone="warn">{t('posts.unsure_hint', at)}</Notice>}

      <div className="flex flex-wrap gap-2">
        <CopyButton text={copy.title} what={t('posts.copy.title')} />
        <CopyButton text={copy.text} what={t('posts.copy.text')} />
        <CopyButton text={copy.html} what={t('posts.copy.html')} />
        <CopyButton text={copy.link} what={t('posts.copy.link')} />
        <CopyButton text={copy.tags} what={t('posts.copy.tags')} />
      </div>

      <div className="flex flex-wrap items-end gap-2">
        {site.kind === 'wordpress' ? (
          <>
            <Select label={t('posts.as')} className="w-44" value={status} onChange={(e) => setStatus(e.target.value as Status)}>
              <option value="draft">{t('posts.status.draft')}</option>
              <option value="publish">{t('posts.status.publish')}</option>
            </Select>
            <Button kind={v.state === 'open' ? 'primary' : 'secondary'} icon={Eye} disabled={locked} onClick={() => setReviewing(true)}>
              {t('posts.review')}
            </Button>
          </>
        ) : (
          <>
            <Button kind={v.state === 'open' ? 'primary' : 'secondary'} icon={ExternalLink} disabled={locked} onClick={() => void open.run(site.postUrl || site.url)}>
              {t('posts.open_page')}
            </Button>
            {v.state === 'open' && (
              <form
                className="flex flex-1 items-end gap-2"
                onSubmit={(e) => {
                  e.preventDefault()
                  void mark.run(address)
                }}
              >
                <TextField
                  label={t('posts.placed_label')}
                  className="min-w-52 flex-1"
                  inputMode="url"
                  placeholder="https://"
                  value={address}
                  onChange={(e) => setAddress(e.target.value)}
                />
                <Button type="submit" icon={Check} busy={mark.busy} disabled={!address.trim()}>
                  {t('posts.placed_save')}
                </Button>
              </form>
            )}
          </>
        )}
        {v.remoteUrl && (
          <Button icon={ExternalLink} onClick={() => void open.run(v.remoteUrl)}>
            {t('posts.view')}
          </Button>
        )}
        {v.remoteUrl && post.link && <WatchButton source={v.remoteUrl} target={post.link} note={post.title} />}
        {v.state === 'placed' && (
          <Button kind="ghost" icon={Undo2} busy={mark.busy} onClick={() => void mark.run('')}>
            {t('posts.placed_undo')}
          </Button>
        )}
      </div>
      <FaultNotice fault={mark.error ?? open.error} />

      {reviewing && (
        <SendDialog
          post={post}
          site={site}
          status={status}
          nameOf={nameOf}
          onClose={() => {
            setReviewing(false)
            void onChanged()
          }}
        />
      )}
    </article>
  )
}

/** Adds the link in a published post to the watched links. */
export function WatchButton({ source, target, note }: { source: string; target: string; note: string }) {
  const { t } = useI18n()
  const [done, setDone] = useState(false)
  const add = useAction(async () => {
    await api.links.Add([{ source, target, note }])
    setDone(true)
  })
  if (done)
    return (
      <span role="status" className="flex h-9 items-center gap-1.5 text-good-text">
        <Check aria-hidden className="size-4" />
        {t('posts.watching')}
      </span>
    )
  return (
    <>
      <Button icon={Link2} busy={add.busy} onClick={() => void add.run()}>
        {t('posts.watch')}
      </Button>
      <FaultNotice fault={add.error} />
    </>
  )
}
