import { FolderOpen, Pencil, Save } from 'lucide-react'
import { useState } from 'react'
import { useAccount } from '../account/Account'
import { api, type directory } from '../api'
import { useAction, useLoad } from '../hooks'
import { useI18n, type MessageKey } from '../i18n'
import { Button, CopyIcon, FaultNotice, Loading, TextArea, TextField } from '../ui/basics'
import { Dialog } from '../ui/dialogs'

const empty: directory.Profile = { short: '', long: '', category: '', email: '', phone: '', address: '', logoPath: '', contact: '' }

/**
 * Everything a directory asks for about the website the app works for, one copy button each.
 * The person pastes it themselves.
 */
export function ProfilePanel() {
  const { t } = useI18n()
  const { site } = useAccount()
  const profile = useLoad(api.directories.Profile)
  const [editing, setEditing] = useState(false)
  const p = profile.data ?? empty
  const all: [MessageKey, string][] = [
    ['profile.name', site.name],
    ['profile.url', site.url || `https://${site.domain}`],
    ['profile.short', p.short],
    ['profile.long', p.long],
    ['profile.category', p.category],
    ['profile.contact', p.contact],
    ['profile.email', p.email],
    ['profile.phone', p.phone],
    ['profile.address', p.address],
    ['profile.logo', p.logoPath],
  ]
  const missing = all.filter(([, value]) => !value)
  return (
    <div className="space-y-4">
      <div>
        <h2 className="label-mono mb-1 text-faint">{t('dirs.profile')}</h2>
        <FaultNotice fault={profile.error} retry={() => void profile.reload()} />
        {!profile.data && !profile.error && <Loading />}
        <dl className="divide-y divide-line">
          {all
            .filter(([, value]) => value)
            .map(([key, value]) => (
              <div key={key} className="grid grid-cols-[minmax(0,1fr)_auto] items-start gap-x-2 py-2">
                <dt className="text-[13px] text-soft">{t(key)}</dt>
                <dd className="col-start-1 line-clamp-2 break-words" title={value}>
                  {value}
                </dd>
                <dd className="col-start-2 row-span-2 row-start-1 self-center">
                  <CopyIcon text={value} label={t('do.copy_what', t(key).toLocaleLowerCase())} />
                </dd>
              </div>
            ))}
        </dl>
        {profile.data && missing.length > 0 && (
          <p className="mt-2 text-[13px] text-faint">{t('dirs.profile_missing', missing.map(([key]) => t(key).toLocaleLowerCase()).join(', '))}</p>
        )}
      </div>
      <Button small icon={Pencil} disabled={!profile.data} onClick={() => setEditing(true)}>
        {t('dirs.profile_edit')}
      </Button>
      {editing && profile.data && (
        <ProfileDialog
          profile={profile.data}
          onClose={() => setEditing(false)}
          onSaved={async () => {
            await profile.reload()
            setEditing(false)
          }}
        />
      )}
    </div>
  )
}

function ProfileDialog({ profile, onClose, onSaved }: { profile: directory.Profile; onClose: () => void; onSaved: () => Promise<void> }) {
  const { t } = useI18n()
  const { site } = useAccount()
  const [form, setForm] = useState<directory.Profile>({ ...empty, ...profile })
  const set = (part: Partial<directory.Profile>) => setForm((f) => ({ ...f, ...part }))
  const save = useAction(async () => {
    await api.directories.SaveProfile(form)
    await onSaved()
  })
  const pick = useAction(async () => {
    const path = await api.directories.PickLogo(t('sites.logo_title'))
    if (path) set({ logoPath: path })
  })
  return (
    <Dialog
      wide
      title={t('dirs.profile_title', site.name || site.domain)}
      onClose={onClose}
      footer={
        <>
          <Button onClick={onClose}>{t('do.cancel')}</Button>
          <Button type="submit" form="profile-form" kind="primary" icon={Save} busy={save.busy}>
            {t('do.save')}
          </Button>
        </>
      }
    >
      <form
        id="profile-form"
        className="space-y-4"
        onSubmit={(e) => {
          e.preventDefault()
          void save.run()
        }}
      >
        <p className="text-soft">{t('sites.profile_hint')}</p>
        <TextArea data-first label={t('profile.short')} rows={2} maxLength={500} value={form.short} onChange={(e) => set({ short: e.target.value })} />
        <TextArea label={t('profile.long')} rows={5} value={form.long} onChange={(e) => set({ long: e.target.value })} />
        <div className="grid gap-4 md:grid-cols-2">
          <TextField label={t('profile.category')} value={form.category} onChange={(e) => set({ category: e.target.value })} />
          <TextField label={t('profile.contact')} hint={t('profile.contact_hint')} value={form.contact} onChange={(e) => set({ contact: e.target.value })} />
          <TextField label={t('profile.email')} type="email" value={form.email} onChange={(e) => set({ email: e.target.value })} />
          <TextField label={t('profile.phone')} type="tel" value={form.phone} onChange={(e) => set({ phone: e.target.value })} />
          <TextField label={t('profile.address')} value={form.address} onChange={(e) => set({ address: e.target.value })} />
        </div>
        <div className="flex items-end gap-2">
          <TextField label={t('profile.logo')} className="flex-1" value={form.logoPath} onChange={(e) => set({ logoPath: e.target.value })} />
          <Button icon={FolderOpen} busy={pick.busy} onClick={() => void pick.run()}>
            {t('sites.pick_logo')}
          </Button>
        </div>
        <FaultNotice fault={save.error ?? pick.error} />
      </form>
    </Dialog>
  )
}
