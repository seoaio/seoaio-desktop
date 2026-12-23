import { useState } from 'react'
import { api, type directory } from '../api'
import { useAction } from '../hooks'
import { useI18n } from '../i18n'
import { Button, FaultNotice, Select, TextArea, TextField } from '../ui/basics'
import { Dialog } from '../ui/dialogs'

export const categories = [
  'general',
  'startup',
  'software',
  'ai',
  'tech',
  'marketing',
  'open_source',
  'local',
  'b2b',
  'registry',
  'reviews',
  'design',
  'blog',
  'classifieds',
  'industry',
] as const
export const kinds = ['directory', 'launch', 'blog', 'community', 'forum', 'qa'] as const
// The usual ones. A CSV file may hold every other two-letter code.
const countries = ['INT', 'VN', 'US', 'GB', 'AU', 'CA', 'SG', 'JP', 'KR', 'TH', 'IN', 'DE', 'FR']
const languages = ['vi', 'en', 'ja', 'ko', 'zh', 'th', 'de', 'fr', 'es']

const withCurrent = (list: string[], value: string) => (list.includes(value) ? list : [...list, value])

export function DirectoryDialog({ entry, onClose, onSaved }: { entry: directory.Entry | undefined; onClose: () => void; onSaved: () => Promise<void> }) {
  const { t, country, languageName } = useI18n()
  const [form, setForm] = useState<directory.Input>({
    id: entry?.id ?? '',
    name: entry?.name ?? '',
    url: entry?.url ?? '',
    kind: entry?.kind ?? 'directory',
    category: entry?.category ?? 'general',
    country: entry?.country ?? 'VN',
    language: entry?.language ?? 'vi',
    price: entry?.price ?? 'unknown',
    note: entry?.note ?? '',
  })
  const set = (part: Partial<directory.Input>) => setForm((f) => ({ ...f, ...part }))
  const save = useAction(async () => {
    await api.directories.Save(form)
    await onSaved()
  })
  return (
    <Dialog title={entry ? t('dirs.edit_own') : t('dirs.add')} onClose={onClose}>
      <form
        className="space-y-4"
        onSubmit={(e) => {
          e.preventDefault()
          void save.run()
        }}
      >
        <TextField data-first label={t('dirs.url')} inputMode="url" placeholder="https://" value={form.url} onChange={(e) => set({ url: e.target.value })} />
        <TextField label={t('dirs.name')} optional value={form.name} onChange={(e) => set({ name: e.target.value })} />
        <div className="grid gap-4 sm:grid-cols-2">
          <Select label={t('dirs.kind')} value={form.kind} onChange={(e) => set({ kind: e.target.value as directory.Input['kind'] })}>
            {kinds.map((k) => (
              <option key={k} value={k}>
                {t(`dirs.kind.${k}`)}
              </option>
            ))}
          </Select>
          <Select label={t('dirs.category')} value={form.category} onChange={(e) => set({ category: e.target.value })}>
            {categories.map((c) => (
              <option key={c} value={c}>
                {t(`dirs.category.${c}`)}
              </option>
            ))}
          </Select>
          <Select label={t('dirs.price')} value={form.price} onChange={(e) => set({ price: e.target.value as directory.Input['price'] })}>
            {(['unknown', 'free', 'both', 'paid'] as const).map((p) => (
              <option key={p} value={p}>
                {t(`dirs.price.${p}`)}
              </option>
            ))}
          </Select>
          <Select label={t('dirs.country')} value={form.country} onChange={(e) => set({ country: e.target.value })}>
            {withCurrent(countries, form.country).map((c) => (
              <option key={c} value={c}>
                {country(c)}
              </option>
            ))}
          </Select>
          <Select label={t('dirs.language')} value={form.language} onChange={(e) => set({ language: e.target.value })}>
            {withCurrent(languages, form.language).map((c) => (
              <option key={c} value={c}>
                {languageName(c)}
              </option>
            ))}
          </Select>
        </div>
        <TextArea label={t('dirs.note')} optional rows={2} value={form.note} onChange={(e) => set({ note: e.target.value })} />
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
