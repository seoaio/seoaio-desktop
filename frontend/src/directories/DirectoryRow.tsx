import { ExternalLink, Pencil, Trash2 } from 'lucide-react'
import { useState } from 'react'
import { api, type directory } from '../api'
import { useAction } from '../hooks'
import { useI18n, type MessageKey } from '../i18n'
import { Arrow, Badge, Button, FaultNotice, IconButton, shortAddress } from '../ui/basics'
import { Ask } from '../ui/dialogs'

export type MarkState = directory.Mark['state']
export const states: MarkState[] = ['to_do', 'sent', 'approved', 'rejected']

const colors: Record<MarkState, string> = {
  to_do: 'border-line',
  sent: 'border-warn/50 bg-warn/8 text-warn-text',
  approved: 'border-good/50 bg-good/8 text-good-text',
  rejected: 'border-bad/50 bg-bad/8 text-bad-text',
}

// The person's day, not the day in Greenwich.
const today = () => new Intl.DateTimeFormat('sv').format(new Date())

export function DirectoryRow({ entry: d, websiteId, onChanged, onEdit }: { entry: directory.Entry; websiteId: string; onChanged: () => Promise<void>; onEdit: () => void }) {
  const { t, country, languageName, date } = useI18n()
  const [note, setNote] = useState(d.mark.note)
  const [deleting, setDeleting] = useState(false)
  const open = useAction(() => api.app.Open(d.url))
  const mark = useAction(async (part: Partial<directory.Mark>) => {
    await api.directories.SaveMark(websiteId, d.id, { ...d.mark, note, ...part })
    await onChanged()
  })
  const field = 'h-7 rounded-sm border bg-page px-1.5 text-[13px] transition hover:border-line-strong disabled:opacity-60'
  return (
    <li className="space-y-2.5 px-4 py-3">
      <div className="flex items-start gap-3">
        <div className="min-w-0 flex-1">
          <h3 className="font-semibold">
            {d.name} {d.own && <Badge>{t('dirs.own')}</Badge>}
          </h3>
          <p className="truncate font-mono text-xs text-faint" title={d.checked ? `${d.url}\n${t('dirs.checked', date(d.checked))}` : d.url}>
            {shortAddress(d.url)}
          </p>
          <p className="mt-1 text-[13px] text-soft">
            {[t(`dirs.category.${d.category}` as MessageKey), country(d.country), languageName(d.language), t(`dirs.price.${d.price}`)].join(' · ')}
          </p>
          {d.note && <p className="mt-1 text-[13px] text-soft">{d.note}</p>}
        </div>
        {d.own && (
          <>
            <IconButton label={`${t('do.edit')}: ${d.name}`} icon={Pencil} onClick={onEdit} />
            <IconButton label={`${t('do.delete')}: ${d.name}`} icon={Trash2} onClick={() => setDeleting(true)} />
          </>
        )}
        <Button small icon={ExternalLink} aria-label={`${t('dirs.open')}: ${d.name}`} onClick={() => void open.run()}>
          {t('dirs.open')}
        </Button>
      </div>
      {websiteId && (
        <div className="flex flex-wrap items-center gap-2">
          <Arrow>
            <select
              aria-label={t('dirs.mark_for', d.name)}
              value={d.mark.state}
              onChange={(e) => {
                const state = e.target.value as MarkState
                // The first step away from "to do" happened today, unless a day was noted.
                void mark.run({ state, day: state === 'to_do' ? '' : d.mark.day || today() })
              }}
              className={`${field} appearance-none pr-7 font-medium ${colors[d.mark.state]}`}
            >
              {states.map((s) => (
                <option key={s} value={s}>
                  {t(`dirs.state.${s}`)}
                </option>
              ))}
            </select>
          </Arrow>
          {/* Safari's engine shows today in an empty date field, which looks like a real date. */}
          {d.mark.state !== 'to_do' && (
            <input
              type="date"
              aria-label={t('dirs.day_for', d.name)}
              value={d.mark.day}
              onChange={(e) => void mark.run({ day: e.target.value })}
              className={`${field} border-line`}
            />
          )}
          <input
            aria-label={t('dirs.note_for', d.name)}
            placeholder={t('dirs.note')}
            value={note}
            onChange={(e) => setNote(e.target.value)}
            onBlur={() => note !== d.mark.note && void mark.run({})}
            onKeyDown={(e) => e.key === 'Enter' && e.currentTarget.blur()}
            className={`${field} min-w-32 flex-1 border-line`}
          />
        </div>
      )}
      <FaultNotice fault={mark.error ?? open.error} />
      {deleting && (
        <Ask
          title={t('dirs.delete_title')}
          text={t('dirs.delete_text', d.name)}
          yes={t('do.delete')}
          onNo={() => setDeleting(false)}
          onYes={async () => {
            await api.directories.Delete(d.id)
            await onChanged()
          }}
        />
      )}
    </li>
  )
}
