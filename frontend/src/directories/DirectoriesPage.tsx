import { Download, FolderTree, Plus, SlidersHorizontal, Upload } from 'lucide-react'
import { useEffect, useMemo, useState } from 'react'
import { api, onPlacesChanged, type directory, type settings } from '../api'
import { useAction, useLoad } from '../hooks'
import { useI18n, type MessageKey } from '../i18n'
import { PageHead } from '../shell'
import { Button, Card, Checkbox, Empty, FaultNotice, Loading, Notice, Segments, Select, TextField, useFaultText } from '../ui/basics'
import { useSaveSettings } from '../settings/SettingsDialog'
import { DirectoryDialog, kinds } from './DirectoryDialog'
import { DirectoryRow, FromCatalog, states, type MarkState } from './DirectoryRow'
import { ProfilePanel } from './ProfilePanel'

const none = { text: '', kind: '', category: '', country: '', price: '', how: '' as '' | 'api' | 'hand', state: 'all' as MarkState | 'all' }
// So many places do not fit on one page: they come in steps.
const step = 50

export function DirectoriesPage({ settings: s, onSettings }: { settings: settings.Settings; onSettings: (s: settings.Settings) => void }) {
  const { t, country, language } = useI18n()
  const entries = useLoad(api.directories.List)
  // The places that take a post through their API; the rest take it by hand.
  const specs = useLoad(api.publish.Kinds)
  const byApi = useMemo(() => new Set(specs.data?.map((s) => s.kind)), [specs.data])
  const [filter, setFilter] = useState(none)
  const [editing, setEditing] = useState<directory.Entry | 'new'>()
  const [limit, setLimit] = useState(step)
  const [more, setMore] = useState(false)
  // The browser of SEOAIO marks a place as sent when the person sends its form there.
  const { reload } = entries
  useEffect(() => onPlacesChanged(() => void reload()), [reload])
  const set = (part: Partial<typeof none>) => {
    setFilter((f) => ({ ...f, ...part }))
    setLimit(step)
  }

  const list = useMemo(() => entries.data ?? [], [entries.data])
  const matching = useMemo(() => {
    const text = plain(filter.text)
    return list.filter(
      (d) =>
        (!text || plain(`${d.name} ${d.url} ${d.rules} ${d.topics.join(' ')}`).includes(text)) &&
        (!filter.kind || d.kind === filter.kind) &&
        (!filter.category || d.category === filter.category) &&
        (!filter.country || d.country === filter.country) &&
        (!filter.price || d.price === filter.price) &&
        (!filter.how || byApi.has(d.publisher) === (filter.how === 'api')),
    )
  }, [list, filter, byApi])
  const shown = matching.filter((d) => filter.state === 'all' || d.mark.state === filter.state)
  const categories = [...new Set(list.map((d) => d.category))]
    .map((value) => ({ value, label: t(`dirs.category.${value}` as MessageKey) }))
    .sort((a, b) => a.label.localeCompare(b.label, language))
  const fromCatalog = list.filter((d) => d.source === FromCatalog).length
  const extra = [filter.how, filter.category, filter.country, filter.price].filter(Boolean).length
  const countries = [...new Set(list.map((d) => d.country))].map((value) => ({ value, label: country(value) })).sort((a, b) => a.label.localeCompare(b.label, language))

  return (
    <>
      <PageHead number="02" label={t('nav.directories')} heading={t('dirs.heading')} intro={t('dirs.intro')} />
      <FaultNotice fault={entries.error} retry={() => void entries.reload()} />
      <div className="grid items-start gap-6 lg:grid-cols-[minmax(0,1fr)_270px]">
        <div className="order-2 min-w-0 space-y-4 lg:order-1">
          <Card>
            <div className="flex flex-wrap items-end gap-3">
              <TextField label={t('dirs.search')} type="search" className="min-w-48 flex-1" value={filter.text} onChange={(e) => set({ text: e.target.value })} />
              <Select label={t('dirs.kind')} value={filter.kind} onChange={(e) => set({ kind: e.target.value })}>
                <option value="">{t('do.all')}</option>
                {kinds.map((k) => (
                  <option key={k} value={k}>
                    {t('dirs.kind_count', t(`dirs.kind.${k}`), list.filter((d) => d.kind === k).length)}
                  </option>
                ))}
              </Select>
              <Button icon={SlidersHorizontal} aria-expanded={more} onClick={() => setMore(!more)}>
                {extra > 0 ? t('dirs.filters_count', extra) : t('dirs.filters')}
              </Button>
            </div>
            {more && (
              <div className="mt-3 grid grid-cols-2 gap-3">
                <Select label={t('publish.how')} value={filter.how} onChange={(e) => set({ how: e.target.value as typeof none.how })}>
                  <option value="">{t('do.all')}</option>
                  <option value="api">{t('publish.how.api', list.filter((d) => byApi.has(d.publisher)).length)}</option>
                  <option value="hand">{t('publish.how.hand', list.filter((d) => !byApi.has(d.publisher)).length)}</option>
                </Select>
                <Select label={t('dirs.category')} value={filter.category} onChange={(e) => set({ category: e.target.value })}>
                  <option value="">{t('do.all')}</option>
                  {categories.map((c) => (
                    <option key={c.value} value={c.value}>
                      {c.label}
                    </option>
                  ))}
                </Select>
                <Select label={t('dirs.country')} value={filter.country} onChange={(e) => set({ country: e.target.value })}>
                  <option value="">{t('do.all')}</option>
                  {countries.map((c) => (
                    <option key={c.value} value={c.value}>
                      {c.label}
                    </option>
                  ))}
                </Select>
                <Select label={t('dirs.price')} value={filter.price} onChange={(e) => set({ price: e.target.value })}>
                  <option value="">{t('do.all')}</option>
                  {(['free', 'both', 'paid', 'unknown'] as const).map((p) => (
                    <option key={p} value={p}>
                      {t(`dirs.price.${p}`)}
                    </option>
                  ))}
                </Select>
              </div>
            )}
            <div className="mt-4 flex flex-wrap items-center justify-between gap-3">
              <Segments
                label={t('dirs.state')}
                value={filter.state}
                onChange={(state) => {
                  setFilter((f) => ({ ...f, state }))
                  setLimit(step)
                }}
                options={[
                  { value: 'all' as const, label: t('do.all'), count: matching.length },
                  ...states.map((s) => ({ value: s, label: t(`dirs.state.${s}`), count: matching.filter((d) => d.mark.state === s).length })),
                ]}
              />
              <Button small icon={Plus} onClick={() => setEditing('new')}>
                {t('dirs.add')}
              </Button>
            </div>
          </Card>
          {!entries.data && !entries.error && <Loading />}
          {entries.data && shown.length === 0 && (
            <Empty icon={FolderTree} action={<Button onClick={() => set(none)}>{t('dirs.clear')}</Button>}>
              {t('dirs.none')}
            </Empty>
          )}
          {shown.length > 0 && (
            <ul className="divide-y divide-line rounded-lg border border-line">
              {shown.slice(0, limit).map((d) => (
                <DirectoryRow key={d.id} entry={d} api={byApi.has(d.publisher)} auto={s.autoSend} onChanged={entries.reload} onEdit={() => setEditing(d)} />
              ))}
            </ul>
          )}
          {shown.length > limit && (
            <div className="flex justify-center">
              <Button onClick={() => setLimit(limit + step)}>{t('dirs.more', Math.min(step, shown.length - limit), shown.length - limit)}</Button>
            </div>
          )}
          {fromCatalog > 0 && <p className="text-[13px] text-pretty text-faint">{t('dirs.source', fromCatalog)}</p>}
          <OwnFile onImported={entries.reload} />
        </div>
        <aside className="order-1 space-y-4 lg:sticky lg:top-4 lg:order-2">
          <AutoSend settings={s} onSettings={onSettings} />
          <Card>
            <ProfilePanel />
          </Card>
        </aside>
      </div>
      {editing && (
        <DirectoryDialog
          entry={editing === 'new' ? undefined : editing}
          onClose={() => setEditing(undefined)}
          onSaved={async () => {
            await entries.reload()
            setEditing(undefined)
          }}
        />
      )}
    </>
  )
}

/** The person lets the app agree to the terms of a place and send its form for them. */
function AutoSend({ settings: s, onSettings }: { settings: settings.Settings; onSettings: (s: settings.Settings) => void }) {
  const { t } = useI18n()
  const save = useSaveSettings(onSettings)
  return (
    <Card>
      <Checkbox label={t('auto.label')} hint={t('auto.hint')} checked={s.autoSend} disabled={save.busy} onChange={(e) => void save.run({ ...s, autoSend: e.target.checked })} />
      <FaultNotice fault={save.error} />
    </Card>
  )
}

/** Lower case without accents, so that "trang vang" finds "Trang Vàng". */
export function plain(text: string): string {
  return text.normalize('NFD').replace(/\p{M}/gu, '').replace(/đ/gi, 'd').toLowerCase().trim()
}

function OwnFile({ onImported }: { onImported: () => Promise<void> }) {
  const { t } = useI18n()
  const text = useFaultText()
  const [imported, setImported] = useState<directory.Imported>()
  const [saved, setSaved] = useState('')
  const load = useAction(async () => {
    setSaved('')
    // Go returns null when the person closes the file dialog.
    const result = (await api.directories.Import(t('dirs.import_title'))) as directory.Imported | null
    setImported(result ?? undefined)
    await onImported()
  })
  const store = useAction(async () => {
    setImported(undefined)
    setSaved(await api.directories.Export(t('dirs.export_title')))
  })
  return (
    <div className="space-y-3">
      <div className="flex flex-wrap items-center gap-2">
        <Button small icon={Upload} busy={load.busy} title={t('dirs.csv_hint')} onClick={() => void load.run()}>
          {t('dirs.import')}
        </Button>
        <Button small icon={Download} busy={store.busy} onClick={() => void store.run()}>
          {t('dirs.export')}
        </Button>
      </div>
      <FaultNotice fault={load.error ?? store.error} />
      {saved && <Notice tone="good">{t('dirs.exported', saved)}</Notice>}
      {imported && (
        <Notice tone={imported.skipped.length ? 'warn' : 'good'}>
          {t('dirs.imported', imported.added, imported.known, imported.skipped.length)}
          {imported.skipped.length > 0 && (
            <ul className="mt-1 max-h-40 list-disc overflow-y-auto pl-5">
              {imported.skipped.map((s) => (
                <li key={s.line}>{t('dirs.skipped_line', s.line, text(s.problem))}</li>
              ))}
            </ul>
          )}
        </Notice>
      )}
    </div>
  )
}
