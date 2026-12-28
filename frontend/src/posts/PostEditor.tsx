import { Globe, Save, Trash2 } from 'lucide-react'
import { useState } from 'react'
import { api, type post, type website } from '../api'
import { useAction } from '../hooks'
import { ChatPanel } from '../chat/ChatPanel'
import { PostWriter } from '../editor/PostWriter'
import { useI18n } from '../i18n'
import { useShell, useUnsaved } from '../shell'
import { Button, Card, Checkbox, Empty, FaultNotice, TextArea, TextField } from '../ui/basics'
import { Ask } from '../ui/dialogs'
import { Versions } from './Versions'

interface Form {
  title: string
  body: string
  link: string
  linkText: string
  tags: string
  intros: Record<string, string> // introduction by website; a missing key means "not chosen"
}

const fill = (p?: post.Post): Form => ({
  title: p?.title ?? '',
  body: p?.body ?? '',
  link: p?.link ?? '',
  linkText: p?.linkText ?? '',
  tags: p?.tags.join(', ') ?? '',
  intros: Object.fromEntries(p?.versions.map((v) => [v.websiteId, v.intro]) ?? []),
})

export function PostEditor(props: {
  post: post.Post | undefined
  websites: website.Website[]
  onSaved: (p: post.Post) => Promise<void>
  onChanged: () => Promise<void>
  onDeleted: () => Promise<void>
}) {
  const { t } = useI18n()
  const { go } = useShell()
  const { post, websites } = props
  const [form, setForm] = useState(() => fill(post))
  const [start, setStart] = useState(form)
  const [asking, setAsking] = useState(false)
  const unsaved = JSON.stringify(form) !== JSON.stringify(start)
  // An answer of an AI tool that is on its way can be lost too.
  const [pending, setPending] = useState(false)
  useUnsaved(unsaved || pending)

  const set = (part: Partial<Form>) => setForm((f) => ({ ...f, ...part }))
  const choose = (id: string, on: boolean) => {
    const intros = { ...form.intros }
    if (on) intros[id] = post?.versions.find((v) => v.websiteId === id)?.intro ?? ''
    else delete intros[id]
    set({ intros })
  }

  const save = useAction(async () => {
    const saved = await api.posts.Save({
      id: post?.id ?? '',
      title: form.title,
      body: form.body,
      link: form.link,
      linkText: form.linkText,
      tags: form.tags.split(','),
      versions: Object.entries(form.intros).map(([websiteId, intro]) => ({ websiteId, intro })),
    })
    const next = fill(saved)
    setForm(next)
    setStart(next)
    await props.onSaved(saved)
  })

  return (
    <div className="space-y-6">
      <form
        className="space-y-6"
        onKeyDown={(e) => {
          if (e.key.toLowerCase() !== 's' || !(e.metaKey || e.ctrlKey) || e.shiftKey || e.altKey) return
          e.preventDefault()
          if (unsaved && !save.busy) void save.run()
        }}
        onSubmit={(e) => {
          e.preventDefault()
          void save.run()
        }}
      >
        <PostWriter
          title={form.title}
          body={form.body}
          onTitle={(title) => set({ title })}
          onBody={(body) => set({ body })}
          chat={(rest) => (
            <ChatPanel
              id={post?.id ?? ''}
              post={{ title: form.title, body: form.body, tags: form.tags }}
              link={form.link}
              linkText={form.linkText}
              onChange={set}
              onBusy={setPending}
              {...rest}
            />
          )}
          save={
            <Button type="submit" small kind="primary" icon={Save} busy={save.busy} disabled={!unsaved}>
              {t('do.save')}
            </Button>
          }
        />
        <Card>
          <div className="space-y-4">
            <div className="grid gap-4 md:grid-cols-2">
              <TextField
                label={t('posts.link')}
                optional
                hint={t('posts.link_hint')}
                inputMode="url"
                placeholder="https://"
                value={form.link}
                onChange={(e) => set({ link: e.target.value })}
              />
              <TextField label={t('posts.link_text')} optional value={form.linkText} onChange={(e) => set({ linkText: e.target.value })} spellCheck />
            </div>
            <TextField label={t('posts.tags')} optional hint={t('posts.tags_hint')} value={form.tags} onChange={(e) => set({ tags: e.target.value })} />
          </div>
        </Card>

        <Card title={t('posts.where')} hint={t('posts.where_hint')}>
          {websites.length === 0 ? (
            <Empty icon={Globe} action={<Button onClick={() => go('websites')}>{t('posts.add_website')}</Button>}>
              {t('posts.no_websites')}
            </Empty>
          ) : (
            <ul className="divide-y divide-line">
              {websites.map((w) => {
                const intro = form.intros[w.id]
                // What was sent stays on record, or a second post there could go unnoticed.
                const fixed = post?.versions.some((v) => v.websiteId === w.id && v.state !== 'open')
                return (
                  <li key={w.id} className="space-y-2 py-3 first:pt-0 last:pb-0">
                    <Checkbox
                      label={
                        <>
                          {w.name} <span className="ml-1 font-mono text-xs font-normal text-faint">{t(`sites.kind_short.${w.kind}`)}</span>
                        </>
                      }
                      checked={intro !== undefined}
                      disabled={fixed}
                      onChange={(e) => choose(w.id, e.target.checked)}
                    />
                    {intro !== undefined && (
                      <TextArea
                        className="pl-6.5"
                        label={t('posts.intro_for', w.name)}
                        optional
                        rows={2}
                        value={intro}
                        onChange={(e) => set({ intros: { ...form.intros, [w.id]: e.target.value } })}
                      />
                    )}
                  </li>
                )
              })}
            </ul>
          )}
        </Card>

        <FaultNotice fault={save.error} />
        <div className="flex flex-wrap items-center gap-3">
          <Button type="submit" kind="primary" icon={Save} busy={save.busy} disabled={!unsaved}>
            {t('do.save')}
          </Button>
          <span role="status" className="text-soft">
            {unsaved ? t('do.unsaved') : post && t('do.saved')}
          </span>
          {post && (
            <Button kind="danger" icon={Trash2} className="ml-auto" onClick={() => setAsking(true)}>
              {t('do.delete')}
            </Button>
          )}
        </div>
      </form>

      {post && <Versions post={post} websites={websites} unsaved={unsaved} onChanged={props.onChanged} />}

      {asking && post && (
        <Ask
          title={t('posts.delete_title')}
          text={t('posts.delete_text', post.title)}
          yes={t('do.delete')}
          onNo={() => setAsking(false)}
          onYes={async () => {
            await api.posts.Delete(post.id)
            setAsking(false)
            await props.onDeleted()
          }}
        />
      )}
    </div>
  )
}
