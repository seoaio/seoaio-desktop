import { ExternalLink, MessagesSquare, Pencil, Plus, Search, Trash2 } from 'lucide-react'
import { useState } from 'react'
import { api, type talk } from '../api'
import { useAction, useLoad } from '../hooks'
import { useI18n, type MessageKey } from '../i18n'
import { PageHead } from '../shell'
import { Badge, Button, Card, Checkbox, CopyButton, Empty, FaultNotice, IconButton, Loading, Segments, Select, shortAddress, TextArea, TextField, type Tone } from '../ui/basics'
import { Ask, Dialog } from '../ui/dialogs'

type State = talk.Thread['state']
const states: State[] = ['to_answer', 'answered', 'skipped']
const tones: Record<State, Tone> = { to_answer: 'warn', answered: 'good', skipped: 'plain' }

export function TalksPage() {
  const { t } = useI18n()
  const [keyword, setKeyword] = useState('')
  return (
    <>
      <PageHead number="02" label={t('nav.talks')} heading={t('talks.heading')} intro={t('talks.intro')} />
      <div className="space-y-6">
        <Searches onKeyword={setKeyword} />
        <Threads keyword={keyword} />
      </div>
    </>
  )
}

function Searches({ onKeyword }: { onKeyword: (keyword: string) => void }) {
  const { t, has, language } = useI18n()
  const languages = useLoad(api.talks.Languages)
  const websites = useLoad(api.websites.List)
  const [q, setQ] = useState<talk.Query>({ keyword: '', language, exact: false, within: 'year', without: '' })
  const [results, setResults] = useState<talk.Search[]>([])
  const [opened, setOpened] = useState<Set<string>>(new Set())
  const set = (part: Partial<talk.Query>) => setQ((old) => ({ ...old, ...part }))

  const build = useAction(async () => {
    setResults(await api.talks.Build(q))
    setOpened(new Set())
    onKeyword(q.keyword.trim())
  })
  const open = useAction(async (url: string) => {
    await api.app.Open(url)
    setOpened((old) => new Set(old).add(url))
  })
  const label = (key: string) => (has(key) ? t(key) : key)

  return (
    <Card>
      <form
        className="grid items-end gap-4 md:grid-cols-6"
        onSubmit={(e) => {
          e.preventDefault()
          void build.run()
        }}
      >
        <TextField
          label={t('talks.keyword')}
          placeholder={t('talks.keyword_example')}
          className="md:col-span-3"
          value={q.keyword}
          onChange={(e) => set({ keyword: e.target.value })}
        />
        <Select label={t('talks.language')} value={q.language} onChange={(e) => set({ language: e.target.value })}>
          {(languages.data ?? [q.language]).map((code) => (
            <option key={code} value={code}>
              {label(`language.${code}`)}
            </option>
          ))}
        </Select>
        <Select label={t('talks.age')} value={q.within} onChange={(e) => set({ within: e.target.value })}>
          {(['', 'week', 'month', 'year'] as const).map((w) => (
            <option key={w} value={w}>
              {t(`talks.age.${w || 'any'}` as MessageKey)}
            </option>
          ))}
        </Select>
        <Select label={t('talks.without')} value={q.without} onChange={(e) => set({ without: e.target.value })}>
          <option value="">{t('talks.without_none')}</option>
          {websites.data?.map((w) => (
            <option key={w.id} value={w.url}>
              {w.name}
            </option>
          ))}
        </Select>
        <div className="flex items-center justify-between gap-4 md:col-span-6">
          <Checkbox label={t('talks.exact')} checked={q.exact} onChange={(e) => set({ exact: e.target.checked })} />
          <Button type="submit" kind="primary" icon={Search} busy={build.busy} disabled={!q.keyword.trim()}>
            {t('talks.build')}
          </Button>
        </div>
      </form>
      <div className="mt-5 space-y-3 border-t border-line pt-5">
        <FaultNotice fault={build.error ?? open.error ?? languages.error} />
        {results.length === 0 ? (
          <p className="text-soft">{t('talks.no_results')}</p>
        ) : (
          <>
            <h2 className="label-mono text-faint">{t('talks.results')}</h2>
            <ul className="grid gap-2 md:grid-cols-2">
              {results.map((s) => (
                <li key={s.url} className="flex items-center gap-3 rounded-md border border-line py-2 pr-2 pl-3">
                  <div className="min-w-0 flex-1">
                    <p className="font-medium">
                      <span className="text-accent">{s.place}</span> · {label(`talks.search.${s.name}`)}
                      {opened.has(s.url) && <span className="ml-2 text-xs font-normal text-good-text">{t('talks.opened')}</span>}
                    </p>
                    <p className="truncate font-mono text-xs text-faint" title={s.query}>
                      {s.query}
                    </p>
                  </div>
                  <IconButton label={`${t('do.open')}: ${s.place}, ${label(`talks.search.${s.name}`)}`} icon={ExternalLink} onClick={() => void open.run(s.url)} />
                </li>
              ))}
            </ul>
          </>
        )}
      </div>
    </Card>
  )
}

function Threads({ keyword }: { keyword: string }) {
  const { t, dateTime } = useI18n()
  const threads = useLoad(api.talks.List)
  const [filter, setFilter] = useState<State | 'all'>('to_answer')
  const [editing, setEditing] = useState<talk.Thread | 'new'>()
  const [deleting, setDeleting] = useState<talk.Thread>()
  const change = useAction(async (thread: talk.Thread, state: State) => {
    await api.talks.Save({ ...thread, state })
    await threads.reload()
  })
  const open = useAction((url: string) => api.app.Open(url))
  const list = threads.data ?? []
  const shown = list.filter((x) => filter === 'all' || x.state === filter)

  return (
    <Card
      title={t('talks.saved')}
      actions={
        <Button icon={Plus} onClick={() => setEditing('new')}>
          {t('talks.add')}
        </Button>
      }
    >
      <FaultNotice fault={threads.error ?? change.error ?? open.error} {...(threads.error && { retry: () => void threads.reload() })} />
      {!threads.data && !threads.error && <Loading />}
      {threads.data && list.length === 0 && <Empty icon={MessagesSquare}>{t('talks.saved_empty')}</Empty>}
      {list.length > 0 && (
        <>
          <Segments
            label={t('talks.state')}
            value={filter}
            onChange={setFilter}
            options={[
              ...states.map((s) => ({ value: s, label: t(`talks.state.${s}`), count: list.filter((x) => x.state === s).length })),
              { value: 'all' as const, label: t('do.all'), count: list.length },
            ]}
          />
          {shown.length === 0 && <p className="mt-4 text-soft">{t('talks.saved_none')}</p>}
          <ul className="mt-3 divide-y divide-line">
            {shown.map((x) => (
              <li key={x.id} className="space-y-2 py-4 last:pb-0">
                <div className="flex flex-wrap items-start gap-x-3 gap-y-2">
                  <div className="min-w-0 flex-1 basis-72">
                    <h3 className="font-semibold break-words">{x.title}</h3>
                    <p className="font-mono text-xs break-all text-faint">{shortAddress(x.url)}</p>
                    <p className="mt-1 flex flex-wrap items-center gap-2 text-[13px] text-faint">
                      <Badge tone={tones[x.state]}>{t(`talks.state.${x.state}`)}</Badge>
                      {x.keyword && <span>{x.keyword}</span>}
                      <span>{dateTime(x.updatedAt)}</span>
                    </p>
                  </div>
                  <div className="flex items-center gap-1.5">
                    <Button small icon={ExternalLink} onClick={() => void open.run(x.url)}>
                      {t('do.open')}
                    </Button>
                    <CopyButton text={x.reply} what={t('talks.copy_reply')} />
                    <IconButton label={`${t('do.edit')}: ${x.title}`} icon={Pencil} onClick={() => setEditing(x)} />
                    <IconButton label={`${t('do.delete')}: ${x.title}`} icon={Trash2} onClick={() => setDeleting(x)} />
                  </div>
                </div>
                <p className={`line-clamp-3 whitespace-pre-wrap ${x.reply ? 'text-soft' : 'text-faint italic'}`}>{x.reply || t('talks.no_reply')}</p>
                <div className="flex flex-wrap gap-1.5">
                  {states
                    .filter((s) => s !== x.state)
                    .map((s) => (
                      <Button key={s} small kind="ghost" disabled={change.busy} onClick={() => void change.run(x, s)}>
                        → {t(`talks.state.${s}`)}
                      </Button>
                    ))}
                </div>
              </li>
            ))}
          </ul>
        </>
      )}
      {editing && (
        <ThreadDialog
          thread={editing === 'new' ? undefined : editing}
          keyword={keyword}
          onClose={() => setEditing(undefined)}
          onSaved={async () => {
            await threads.reload()
            setEditing(undefined)
          }}
        />
      )}
      {deleting && (
        <Ask
          title={t('talks.delete_title')}
          text={t('talks.delete_text', deleting.title)}
          yes={t('do.delete')}
          onNo={() => setDeleting(undefined)}
          onYes={async () => {
            await api.talks.Delete(deleting.id)
            await threads.reload()
            setDeleting(undefined)
          }}
        />
      )}
    </Card>
  )
}

function ThreadDialog({ thread, keyword, onClose, onSaved }: { thread: talk.Thread | undefined; keyword: string; onClose: () => void; onSaved: () => Promise<void> }) {
  const { t } = useI18n()
  const [form, setForm] = useState<talk.Input>({
    id: thread?.id ?? '',
    url: thread?.url ?? '',
    title: thread?.title ?? '',
    keyword: thread?.keyword ?? keyword,
    state: thread?.state ?? 'to_answer',
    reply: thread?.reply ?? '',
  })
  const set = (part: Partial<talk.Input>) => setForm((f) => ({ ...f, ...part }))
  const save = useAction(async () => {
    await api.talks.Save(form)
    await onSaved()
  })
  return (
    <Dialog wide title={thread ? t('talks.edit') : t('talks.add')} onClose={onClose}>
      <form
        className="space-y-4"
        onSubmit={(e) => {
          e.preventDefault()
          void save.run()
        }}
      >
        <TextField data-first={thread ? undefined : true} label={t('talks.url')} inputMode="url" placeholder="https://" value={form.url} onChange={(e) => set({ url: e.target.value })} />
        <TextField label={t('talks.name')} hint={t('talks.name_hint')} optional value={form.title} onChange={(e) => set({ title: e.target.value })} />
        <div className="grid gap-4 md:grid-cols-2">
          <TextField label={t('talks.keyword')} optional value={form.keyword} onChange={(e) => set({ keyword: e.target.value })} />
          <Select label={t('talks.state')} value={form.state} onChange={(e) => set({ state: e.target.value as State })}>
            {states.map((s) => (
              <option key={s} value={s}>
                {t(`talks.state.${s}`)}
              </option>
            ))}
          </Select>
        </div>
        <TextArea
          data-first={thread ? true : undefined}
          label={t('talks.reply')}
          hint={t('talks.reply_hint')}
          optional
          rows={7}
          value={form.reply}
          onChange={(e) => set({ reply: e.target.value })}
        />
        <FaultNotice fault={save.error} />
        <div className="flex justify-end gap-2">
          <Button onClick={onClose}>{t('do.cancel')}</Button>
          <Button type="submit" kind="primary" busy={save.busy} disabled={!form.url.trim()}>
            {t('do.save')}
          </Button>
        </div>
      </form>
    </Dialog>
  )
}
