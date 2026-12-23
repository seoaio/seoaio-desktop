import { ExternalLink, KeyRound, Pencil, Send, Sparkles, Trash2 } from 'lucide-react'
import { useState } from 'react'
import { api, type directory } from '../api'
import { useAction } from '../hooks'
import { useI18n, type MessageKey } from '../i18n'
import { Arrow, Badge, Button, FaultNotice, IconButton, shortAddress } from '../ui/basics'
import { Ask } from '../ui/dialogs'
import { PublishDialog } from '../publish/PublishDialog'
import { AccountsDialog } from './AccountsDialog'
import { DraftDialog } from './DraftDialog'

export type MarkState = directory.Mark['state']
// The rules of most places are in English, a few in Vietnamese; screen readers read each in its own voice.
const vietnamese = /[ăâđêôơư]/i

/** The source of the places taken from the backlink-launchpad list of Wriai. */
export const FromCatalog = 'backlink-launchpad'
export const states: MarkState[] = ['to_do', 'sent', 'approved', 'rejected']

const colors: Record<MarkState, string> = {
  to_do: 'border-line',
  sent: 'border-warn/50 bg-warn/8 text-warn-text',
  approved: 'border-good/50 bg-good/8 text-good-text',
  rejected: 'border-bad/50 bg-bad/8 text-bad-text',
}

// The person's day, not the day in Greenwich.
const today = () => new Intl.DateTimeFormat('sv').format(new Date())

export function DirectoryRow({ entry: d, api: byApi, onChanged, onEdit }: { entry: directory.Entry; api: boolean; onChanged: () => Promise<void>; onEdit: () => void }) {
  const { t, country, languageName, date, language } = useI18n()
  const [note, setNote] = useState(d.mark.note)
  // A post through an API notes its address: the field follows what was saved.
  const [saved, setSaved] = useState(d.mark.note)
  if (saved !== d.mark.note) {
    setSaved(d.mark.note)
    setNote(d.mark.note)
  }
  const [deleting, setDeleting] = useState(false)
  const [drafting, setDrafting] = useState(false)
  const [publishing, setPublishing] = useState(false)
  const [accounts, setAccounts] = useState(false)
  const open = useAction(() => api.app.Open(d.url))
  const mark = useAction(async (part: Partial<directory.Mark>) => {
    await api.directories.SaveMark(d.id, { ...d.mark, note, ...part })
    await onChanged()
  })
  const field = 'h-7 rounded-sm border bg-page px-1.5 text-[13px] transition hover:border-line-strong disabled:opacity-60'
  // Opened by SEOAIO, only reached by the automatic check, or neither.
  const seen = d.checked ? t('dirs.checked', date(d.checked)) : d.source !== FromCatalog ? '' : d.reached ? t('dirs.reached', date(d.reached)) : t('dirs.from_catalog')
  return (
    <li className="space-y-2.5 px-4 py-3">
      <div className="flex items-start gap-3">
        <div className="min-w-0 flex-1">
          <h3 className="flex flex-wrap items-center gap-x-1.5 gap-y-1 font-semibold">
            <span>{d.name}</span>
            <Badge>{t(`dirs.kind.${d.kind}`)}</Badge>
            {d.own && <Badge>{t('dirs.own')}</Badge>}
            {byApi && <Badge tone="good">{t('publish.badge')}</Badge>}
            {d.unverified && (
              <span title={t('dirs.unverified_hint')}>
                <Badge tone="warn">{t('dirs.unverified')}</Badge>
              </span>
            )}
          </h3>
          <p className="truncate font-mono text-xs text-faint" title={seen ? `${d.url}\n${seen}` : d.url}>
            {shortAddress(d.url)}
          </p>
          <p className="mt-1 text-[13px] text-soft">
            {[
              t(`dirs.category.${d.category}` as MessageKey),
              country(d.country),
              languageName(d.language),
              t(`dirs.price.${d.price}`),
              ...(d.format === 'plain' ? [] : [t(`dirs.format.${d.format}`)]),
              ...(d.maxLength > 0 ? [t('dirs.max_length', d.maxLength.toLocaleString(language))] : []),
            ].join(' · ')}
          </p>
          {d.rules && (
            <p lang={vietnamese.test(d.rules) ? 'vi' : 'en'} className="mt-1 text-[13px] text-pretty text-soft">
              {d.rules}
            </p>
          )}
          {d.note && <p className="mt-1 text-[13px] text-soft">{d.note}</p>}
        </div>
        {d.own && (
          <>
            <IconButton label={`${t('do.edit')}: ${d.name}`} icon={Pencil} onClick={onEdit} />
            <IconButton label={`${t('do.delete')}: ${d.name}`} icon={Trash2} onClick={() => setDeleting(true)} />
          </>
        )}
        <Button small icon={Sparkles} aria-label={`${t('draft.open')}: ${d.name}`} onClick={() => setDrafting(true)}>
          {t('draft.open')}
        </Button>
        {byApi && (
          <Button small icon={Send} aria-label={`${t('publish.open')}: ${d.name}`} onClick={() => setPublishing(true)}>
            {t('publish.open')}
          </Button>
        )}
        <Button small icon={ExternalLink} aria-label={`${t('dirs.open')}: ${d.name}`} onClick={() => void open.run()}>
          {t('dirs.open')}
        </Button>
      </div>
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
        <Button small icon={KeyRound} aria-label={`${t('accounts.open')}: ${d.name}`} onClick={() => setAccounts(true)}>
          {d.accounts > 0 ? t('accounts.open_count', d.accounts) : t('accounts.open')}
        </Button>
      </div>
      <FaultNotice fault={mark.error ?? open.error} />
      {drafting && <DraftDialog place={d} onClose={() => setDrafting(false)} />}
      {accounts && <AccountsDialog place={d} onClose={() => setAccounts(false)} onChanged={onChanged} />}
      {publishing && (
        <PublishDialog
          place={d}
          onClose={() => setPublishing(false)}
          onSent={onChanged}
          onWrite={() => {
            setPublishing(false)
            setDrafting(true)
          }}
        />
      )}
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
