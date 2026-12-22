import { CloudUpload, ExternalLink, Link2, Plus, RefreshCw, Square, Trash2 } from 'lucide-react'
import { useEffect, useState } from 'react'
import { api, onProgress, type link } from '../api'
import { useAction, useLoad } from '../hooks'
import { useI18n } from '../i18n'
import { PageHead } from '../shell'
import { Badge, Button, Card, Empty, FaultNotice, IconButton, Loading, Notice, Segments, shortAddress, TextArea, TextField, useFaultText, type Tone } from '../ui/basics'
import { Ask } from '../ui/dialogs'
import { SendToSeoaio } from './SendToSeoaio'

type State = link.Link['state']
const states: State[] = ['dofollow', 'nofollow', 'waiting', 'lost']
const tones: Record<State, Tone> = { dofollow: 'good', nofollow: 'warn', waiting: 'plain', lost: 'bad' }

export function LinksPage() {
  const { t } = useI18n()
  const links = useLoad(api.links.List)
  const [filter, setFilter] = useState<State | 'all'>('all')
  const [progress, setProgress] = useState<{ done: number; total: number }>()
  const [checked, setChecked] = useState<number>()
  const [sending, setSending] = useState(false)
  useEffect(() => onProgress(setProgress), [])

  const checkAll = useAction(async () => {
    setChecked(undefined)
    setProgress(undefined)
    try {
      setChecked(await api.links.CheckAll())
    } finally {
      await links.reload()
    }
  })
  const list = links.data ?? []
  const shown = list.filter((l) => filter === 'all' || l.state === filter)

  return (
    <>
      <PageHead number="04" label={t('nav.links')} heading={t('links.heading')} intro={t('links.intro')} />
      <div className="space-y-6">
        <AddLinks onAdded={links.reload} />
        <Card>
          <FaultNotice fault={links.error} retry={() => void links.reload()} />
          {!links.data && !links.error && <Loading />}
          {links.data && list.length === 0 && <Empty icon={Link2}>{t('links.empty')}</Empty>}
          {list.length > 0 && (
            <>
              <div className="flex flex-wrap items-center justify-between gap-3">
                <Segments
                  label={t('links.state')}
                  value={filter}
                  onChange={setFilter}
                  options={[
                    { value: 'all' as const, label: t('do.all'), count: list.length },
                    ...states.map((s) => ({ value: s, label: t(`links.state.${s}`), count: list.filter((l) => l.state === s).length })),
                  ]}
                />
                <div className="flex items-center gap-3">
                  <span role="status" className="text-soft empty:-mr-3">
                    {checkAll.busy && progress && t('links.checking', progress.done, progress.total)}
                    {!checkAll.busy && checked !== undefined && t('links.checked_n', checked)}
                  </span>
                  {checkAll.busy && (
                    <Button icon={Square} onClick={() => void api.links.StopChecking()}>
                      {t('links.stop')}
                    </Button>
                  )}
                  <Button icon={CloudUpload} onClick={() => setSending(true)}>
                    {t('seoaio.send')}
                  </Button>
                  <Button kind="primary" icon={RefreshCw} busy={checkAll.busy} onClick={() => void checkAll.run()}>
                    {t('links.check_all')}
                  </Button>
                </div>
              </div>
              <div className="mt-4 space-y-3">
                <FaultNotice fault={checkAll.error} />
                {shown.length === 0 && <p className="text-soft">{t('links.none')}</p>}
              </div>
              <ul className="divide-y divide-line">
                {shown.map((l) => (
                  <Row key={l.id} link={l} onChanged={links.reload} />
                ))}
              </ul>
              <p className="mt-4 border-t border-line pt-3 text-[13px] text-faint">{t('links.script_hint')}</p>
            </>
          )}
        </Card>
        {sending && <SendToSeoaio onClose={() => setSending(false)} />}
      </div>
    </>
  )
}

function Row({ link: l, onChanged }: { link: link.Link; onChanged: () => Promise<void> }) {
  const { t, has, date, dateTime } = useI18n()
  const text = useFaultText()
  const [deleting, setDeleting] = useState(false)
  const check = useAction(async () => {
    await api.links.Check(l.id)
    await onChanged()
  })
  const open = useAction(() => api.app.Open(l.source))
  const problem = l.problem && has(`error.${l.problem}`) ? t('links.kept', text({ code: l.problem, args: [] })) : ''

  return (
    <li className="space-y-2 py-4">
      <div className="flex flex-wrap items-start gap-x-4 gap-y-2">
        <div className="w-24 shrink-0 pt-0.5">
          <Badge tone={tones[l.state]}>{t(`links.state.${l.state}`)}</Badge>
        </div>
        <div className="min-w-0 flex-1 basis-80">
          <p className="font-medium break-all">{shortAddress(l.source)}</p>
          <p className="break-all text-soft">
            <span aria-hidden>→ </span>
            {shortAddress(l.target)}
            {l.checkedAt && l.state !== 'waiting' && <span className="text-faint"> · “{l.anchor || t('links.no_anchor')}”</span>}
          </p>
          <p className="mt-0.5 text-[13px] text-faint">
            {l.checkedAt ? `${t('links.last')}: ${dateTime(l.checkedAt)}` : t('links.never')}
            {l.lostAt && ` · ${t('links.lost_on', date(l.lostAt))}`}
            {l.note && ` · ${l.note}`}
          </p>
        </div>
        <div className="flex items-center gap-1.5">
          <Button small icon={RefreshCw} busy={check.busy} onClick={() => void check.run()} aria-label={`${t('links.check')}: ${shortAddress(l.source)}`}>
            {t('links.check')}
          </Button>
          <IconButton label={`${t('do.open')}: ${shortAddress(l.source)}`} icon={ExternalLink} onClick={() => void open.run()} />
          <IconButton label={`${t('do.delete')}: ${shortAddress(l.source)}`} icon={Trash2} onClick={() => setDeleting(true)} />
        </div>
      </div>
      {(problem || check.error || open.error || (l.misses === 1 && l.state !== 'lost')) && (
        <div className="space-y-2 md:pl-28">
          {problem && <Notice tone="warn">{problem}</Notice>}
          {!problem && l.misses === 1 && l.state !== 'lost' && <Notice tone="warn">{t('links.missed_once')}</Notice>}
          <FaultNotice fault={check.error ?? open.error} />
        </div>
      )}
      {deleting && (
        <Ask
          title={t('links.delete_title')}
          text={t('links.delete_text', shortAddress(l.source))}
          yes={t('do.delete')}
          onNo={() => setDeleting(false)}
          onYes={async () => {
            await api.links.Delete(l.id)
            await onChanged()
          }}
        />
      )}
    </li>
  )
}

/** Splits pasted lines into links. Lines without a second part use the given target. */
export function readLines(text: string, target: string): link.NewLink[] {
  return text
    .split('\n')
    .filter((line) => line.trim())
    .map((line) => {
      const [source = '', own = '', ...note] = line.split(/[\t;,]/).map((part) => part.trim())
      return { source, target: own || target, note: note.join(', ') }
    })
}

function AddLinks({ onAdded }: { onAdded: () => Promise<void> }) {
  const { t } = useI18n()
  const websites = useLoad(api.websites.List)
  const [many, setMany] = useState(false)
  const [form, setForm] = useState({ source: '', target: '', note: '', lines: '' })
  const [result, setResult] = useState<link.Added>()
  const set = (part: Partial<typeof form>) => setForm((f) => ({ ...f, ...part }))
  const add = useAction(async () => {
    setResult(undefined)
    setResult(await api.links.Add(many ? readLines(form.lines, form.target) : [{ source: form.source, target: form.target, note: form.note }]))
    set({ source: '', note: '', lines: '' })
    await onAdded()
  })
  return (
    <Card
      title={t('links.add')}
      actions={
        <Button small kind="ghost" aria-pressed={many} onClick={() => setMany(!many)}>
          {many ? t('links.one') : t('links.many')}
        </Button>
      }
    >
      <form
        className="space-y-4"
        onSubmit={(e) => {
          e.preventDefault()
          void add.run()
        }}
      >
        {many && <TextArea label={t('links.lines')} hint={t('links.lines_hint')} rows={5} spellCheck={false} value={form.lines} onChange={(e) => set({ lines: e.target.value })} />}
        <div className={`grid gap-4 ${many ? 'md:grid-cols-2' : 'md:grid-cols-3'}`}>
          {!many && <TextField label={t('links.source')} inputMode="url" placeholder="https://" value={form.source} onChange={(e) => set({ source: e.target.value })} />}
          <TextField
            label={t('links.target')}
            hint={t('links.target_hint')}
            inputMode="url"
            placeholder="https://"
            list="own-websites"
            value={form.target}
            onChange={(e) => set({ target: e.target.value })}
          />
          <datalist id="own-websites">
            {websites.data?.map((w) => (
              <option key={w.id} value={w.url} label={w.name} />
            ))}
          </datalist>
          {!many && <TextField label={t('links.note')} optional value={form.note} onChange={(e) => set({ note: e.target.value })} />}
        </div>
        <FaultNotice fault={add.error} />
        <div className="flex items-center gap-3">
          <Button type="submit" icon={Plus} busy={add.busy} disabled={many ? !form.lines.trim() : !form.source.trim() || !form.target.trim()}>
            {t('links.add')}
          </Button>
          <span role="status" className="text-soft empty:-mr-3">
            {result && t('links.added', result.added, result.known)}
          </span>
        </div>
      </form>
    </Card>
  )
}
