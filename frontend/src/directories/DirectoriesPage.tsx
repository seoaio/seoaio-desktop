import { Download, FolderTree, Plus, Upload } from 'lucide-react'
import { useMemo, useState } from 'react'
import { api, type directory } from '../api'
import { useAction, useLoad } from '../hooks'
import { useI18n, type MessageKey } from '../i18n'
import { PageHead, useShell } from '../shell'
import { Button, Card, Empty, FaultNotice, Loading, Notice, Segments, Select, TextField, useFaultText } from '../ui/basics'
import { DirectoryDialog } from './DirectoryDialog'
import { DirectoryRow, states, type MarkState } from './DirectoryRow'
import { ProfilePanel } from './ProfilePanel'

const none = { text: '', category: '', country: '', price: '', state: 'all' as MarkState | 'all' }

export function DirectoriesPage() {
  const { t, country, language } = useI18n()
  const { go } = useShell()
  const websites = useLoad(api.websites.List)
  const [chosen, setChosen] = useState('')
  const website = websites.data?.find((w) => w.id === chosen) ?? websites.data?.[0]
  const entries = useLoad(() => api.directories.List(website?.id ?? ''), websites.data ? (website?.id ?? '') : undefined)
  const [filter, setFilter] = useState(none)
  const [editing, setEditing] = useState<directory.Entry | 'new'>()
  const set = (part: Partial<typeof none>) => setFilter((f) => ({ ...f, ...part }))

  const list = useMemo(() => entries.data ?? [], [entries.data])
  const matching = useMemo(() => {
    const text = plain(filter.text)
    return list.filter(
      (d) =>
        (!text || plain(`${d.name} ${d.url} ${d.note} ${d.mark.note}`).includes(text)) &&
        (!filter.category || d.category === filter.category) &&
        (!filter.country || d.country === filter.country) &&
        (!filter.price || d.price === filter.price),
    )
  }, [list, filter])
  const shown = matching.filter((d) => filter.state === 'all' || d.mark.state === filter.state)
  const categories = [...new Set(list.map((d) => d.category))]
    .map((value) => ({ value, label: t(`dirs.category.${value}` as MessageKey) }))
    .sort((a, b) => a.label.localeCompare(b.label, language))
  const countries = [...new Set(list.map((d) => d.country))].map((value) => ({ value, label: country(value) })).sort((a, b) => a.label.localeCompare(b.label, language))

  return (
    <>
      <PageHead number="03" label={t('nav.directories')} heading={t('dirs.heading')} intro={t('dirs.intro')} />
      <FaultNotice fault={websites.error ?? entries.error} retry={() => void Promise.all([websites.reload(), entries.reload()])} />
      <div className="grid items-start gap-6 lg:grid-cols-[minmax(0,1fr)_270px]">
        <div className="order-2 min-w-0 space-y-4 lg:order-1">
          <Card>
            <div className="grid gap-3 grid-cols-2">
              <TextField label={t('dirs.search')} type="search" value={filter.text} onChange={(e) => set({ text: e.target.value })} />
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
            <div className="mt-4 flex flex-wrap items-center justify-between gap-3">
              <Segments
                label={t('dirs.state')}
                value={filter.state}
                onChange={(state) => set({ state })}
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
            <Empty icon={FolderTree} action={<Button onClick={() => setFilter(none)}>{t('dirs.clear')}</Button>}>
              {t('dirs.none')}
            </Empty>
          )}
          {shown.length > 0 && (
            <ul className="divide-y divide-line rounded-lg border border-line">
              {shown.map((d) => (
                <DirectoryRow key={d.id} entry={d} websiteId={website?.id ?? ''} onChanged={entries.reload} onEdit={() => setEditing(d)} />
              ))}
            </ul>
          )}
          <OwnFile onImported={entries.reload} />
        </div>
        <aside className="order-1 lg:sticky lg:top-4 lg:order-2">
          <Card>
            {website ? (
              <ProfilePanel websites={websites.data ?? []} website={website} onChoose={setChosen} />
            ) : (
              websites.data && (
                <div className="space-y-3">
                  <p className="text-soft">{t('dirs.no_website')}</p>
                  <Button kind="primary" onClick={() => go('websites')}>
                    {t('sites.add')}
                  </Button>
                </div>
              )
            )}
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
        <Button small icon={Upload} busy={load.busy} onClick={() => void load.run()}>
          {t('dirs.import')}
        </Button>
        <Button small icon={Download} busy={store.busy} onClick={() => void store.run()}>
          {t('dirs.export')}
        </Button>
        <span className="text-[13px] text-faint">{t('dirs.csv_hint')}</span>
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
