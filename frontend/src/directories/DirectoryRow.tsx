import { ExternalLink, KeyRound, LogIn, Pencil, Send, Sparkles, Trash2, TriangleAlert, UserPlus } from 'lucide-react'
import { useState } from 'react'
import { api, type directory, type register } from '../api'
import { useAction } from '../hooks'
import { useI18n } from '../i18n'
import { Arrow, Button, FaultNotice, IconButton, Notice, shortAddress } from '../ui/basics'
import { Ask } from '../ui/dialogs'
import { PublishDialog } from '../publish/PublishDialog'
import { AccountsDialog } from './AccountsDialog'
import { DraftDialog } from './DraftDialog'
import { PlaceLogo } from './PlaceLogo'
import { openedText, useRegisterWords } from './words'

export type MarkState = directory.Mark['state']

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

/** One place: its logo and name, how far the website is there, and what the app does for it. */
export function DirectoryRow({ entry: d, api: byApi, auto, onChanged, onEdit }: { entry: directory.Entry; api: boolean; auto: boolean; onChanged: () => Promise<void>; onEdit: () => void }) {
  const { t, date } = useI18n()
  const words = useRegisterWords()
  const [deleting, setDeleting] = useState(false)
  const [drafting, setDrafting] = useState(false)
  const [publishing, setPublishing] = useState(false)
  const [accounts, setAccounts] = useState(false)
  const [opened, setOpened] = useState<{ signIn: boolean; result: register.Result }>()
  const open = useAction(() => api.app.Open(d.url))
  const mark = useAction(async (state: MarkState) => {
    // The first step away from "to do" happened today.
    await api.directories.SaveMark(d.id, { state, day: state === 'to_do' ? '' : d.mark.day || today() })
    await onChanged()
  })
  const signUp = useAction(async () => {
    setOpened(undefined)
    const result = await api.directories.Register(d.id, '', signIn, words(signIn))
    setOpened({ signIn, result })
    if (result.created) await onChanged()
  })
  // An account whose sign-up form did not go out yet is not at the place.
  const signIn = d.joined > 0
  const go = signIn ? t('register.sign_in') : t('register.sign_up')
  const meta = [shortAddress(d.url).split('/')[0], t(`dirs.kind.${d.kind}`), ...(d.price === 'paid' ? [t('dirs.price.paid')] : []), ...(d.own ? [t('dirs.own')] : [])].join(' · ')
  return (
    <li className="flex flex-wrap items-center gap-x-3 gap-y-2 px-4 py-2.5">
      <PlaceLogo place={d} />
      <div className="min-w-0 flex-1 basis-40">
        <h3 className="flex items-center gap-1.5 font-semibold">
          <span className="truncate" title={d.rules || d.name}>
            {d.name}
          </span>
          {d.unverified && (
            <span title={t('dirs.unverified_hint')} className="shrink-0 text-warn-text">
              <TriangleAlert aria-label={t('dirs.unverified')} className="size-3.5" />
            </span>
          )}
        </h3>
        <p className="truncate text-xs text-faint" title={d.url}>
          {meta}
        </p>
      </div>
      <div className="flex items-center gap-1">
        <Arrow>
          <select
            aria-label={t('dirs.mark_for', d.name)}
            title={d.mark.day ? t('dirs.since', date(d.mark.day)) : undefined}
            value={d.mark.state}
            onChange={(e) => void mark.run(e.target.value as MarkState)}
            className={`h-7 appearance-none rounded-sm border bg-page px-1.5 pr-7 text-[13px] font-medium transition hover:border-line-strong disabled:opacity-60 ${colors[d.mark.state]}`}
          >
            {states.map((s) => (
              <option key={s} value={s}>
                {t(`dirs.state.${s}`)}
              </option>
            ))}
          </select>
        </Arrow>
        <IconButton label={`${t('draft.open')}: ${d.name}`} icon={Sparkles} onClick={() => setDrafting(true)} />
        {byApi && <IconButton label={`${t('publish.open')}: ${d.name}`} icon={Send} onClick={() => setPublishing(true)} />}
        <button
          type="button"
          aria-label={`${t('accounts.open')}: ${d.name}`}
          title={t('accounts.open')}
          onClick={() => setAccounts(true)}
          className="inline-flex h-7 min-w-7 shrink-0 items-center justify-center gap-0.5 rounded-sm px-1 text-[13px] text-soft transition hover:bg-plane hover:text-text"
        >
          <KeyRound aria-hidden className="size-4" />
          {d.accounts > 0 && <span>{d.accounts}</span>}
        </button>
        <IconButton label={`${t('dirs.open')}: ${d.name}`} icon={ExternalLink} onClick={() => void open.run()} />
        {d.own && (
          <>
            <IconButton label={`${t('do.edit')}: ${d.name}`} icon={Pencil} onClick={onEdit} />
            <IconButton label={`${t('do.delete')}: ${d.name}`} icon={Trash2} onClick={() => setDeleting(true)} />
          </>
        )}
        <Button small kind="primary" icon={signIn ? LogIn : UserPlus} busy={signUp.busy} aria-label={`${go}: ${d.name}`} onClick={() => void signUp.run()} className="ml-1">
          {go}
        </Button>
      </div>
      {(opened || mark.error || open.error || signUp.error) && (
        <div className="basis-full space-y-2">
          {opened && (
            <Notice tone="good">
              {t(openedText(opened.signIn, auto), opened.result.browser, opened.result.account.login)}
              {opened.result.created && ` ${t('register.created')}`}
            </Notice>
          )}
          <FaultNotice fault={signUp.error ?? mark.error ?? open.error} />
        </div>
      )}
      {drafting && <DraftDialog place={d} onClose={() => setDrafting(false)} />}
      {accounts && <AccountsDialog place={d} auto={auto} onClose={() => setAccounts(false)} onChanged={onChanged} />}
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
