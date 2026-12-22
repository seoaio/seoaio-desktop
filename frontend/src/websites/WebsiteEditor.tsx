import { FolderOpen, PlugZap, Save, Trash2 } from 'lucide-react'
import { useState } from 'react'
import { api, type website } from '../api'
import { useAction } from '../hooks'
import { useI18n } from '../i18n'
import { useUnsaved } from '../shell'
import { Button, Card, Checkbox, FaultNotice, Notice, Select, TextArea, TextField, useFlash } from '../ui/basics'
import { Ask } from '../ui/dialogs'

const access = (w?: website.Website): website.Input => ({
  id: w?.id ?? '',
  name: w?.name ?? '',
  url: w?.url ?? '',
  kind: w?.kind ?? 'wordpress',
  username: w?.username ?? '',
  password: '',
  postUrl: w?.postUrl ?? '',
  allowLocal: w?.allowLocal ?? false,
})

const emptyProfile: website.Profile = { short: '', long: '', category: '', email: '', phone: '', address: '', logoPath: '' }

export function WebsiteEditor({
  website: w,
  onSaved,
  onDeleted,
}: {
  website: website.Website | undefined
  onSaved: (id: string) => Promise<void>
  onDeleted: () => Promise<void>
}) {
  const { t } = useI18n()
  const [asking, setAsking] = useState(false)
  // Each half says whether it holds unsaved changes.
  const [unsaved, setUnsaved] = useState({ access: false, profile: false })
  useUnsaved(unsaved.access || unsaved.profile)
  return (
    <div className="space-y-6">
      <Connection website={w} onSaved={onSaved} onUnsaved={(access) => setUnsaved((u) => ({ ...u, access }))} />
      {w && <ProfileCard website={w} onSaved={onSaved} onUnsaved={(profile) => setUnsaved((u) => ({ ...u, profile }))} />}
      {w && (
        <Button kind="danger" icon={Trash2} onClick={() => setAsking(true)}>
          {t('sites.delete')}
        </Button>
      )}
      {asking && w && (
        <Ask
          title={t('sites.delete_title')}
          text={t('sites.delete_text', w.name)}
          yes={t('do.delete')}
          onNo={() => setAsking(false)}
          onYes={async () => {
            await api.websites.Delete(w.id)
            await onDeleted()
          }}
        />
      )}
    </div>
  )
}

interface HalfProps {
  onSaved: (id: string) => Promise<void>
  onUnsaved: (unsaved: boolean) => void
}

function Connection({ website: w, onSaved, onUnsaved }: HalfProps & { website: website.Website | undefined }) {
  const { t } = useI18n()
  const [form, setForm] = useState(() => access(w))
  const [account, setAccount] = useState<website.Account>()
  const [saved, flash] = useFlash()
  const changed = JSON.stringify(form) !== JSON.stringify(access(w))
  const set = (part: Partial<website.Input>) => {
    const next = { ...form, ...part }
    setForm(next)
    setAccount(undefined)
    onUnsaved(JSON.stringify(next) !== JSON.stringify(access(w)))
  }
  const save = useAction(async () => {
    const now = await api.websites.Save(form)
    setForm(access(now)) // also takes the password out of the page
    onUnsaved(false)
    flash()
    await onSaved(now.id)
  })
  const test = useAction(async () => {
    if (w) setAccount(await api.websites.Test(w.id))
  })
  return (
    <Card title={t('sites.connection')}>
      <form
        className="space-y-4"
        onSubmit={(e) => {
          e.preventDefault()
          void save.run()
        }}
      >
        <div className="grid gap-4 md:grid-cols-2">
          <TextField label={t('sites.url')} inputMode="url" placeholder="https://" value={form.url} onChange={(e) => set({ url: e.target.value })} />
          <TextField label={t('sites.name')} optional value={form.name} onChange={(e) => set({ name: e.target.value })} />
        </div>
        <Select label={t('sites.kind')} value={form.kind} onChange={(e) => set({ kind: e.target.value as website.Input['kind'] })}>
          <option value="wordpress">{t('sites.kind.wordpress')}</option>
          <option value="other">{t('sites.kind.other')}</option>
        </Select>
        {form.kind === 'wordpress' ? (
          <div className="grid gap-4 md:grid-cols-2">
            <TextField label={t('sites.username')} autoComplete="off" value={form.username} onChange={(e) => set({ username: e.target.value })} />
            <TextField
              label={t('sites.password')}
              type="password"
              autoComplete="new-password"
              hint={w?.passwordSet ? t('sites.password_kept') : t('sites.password_hint')}
              placeholder={w?.passwordSet ? '••••••••' : 'xxxx xxxx xxxx xxxx xxxx xxxx'}
              value={form.password}
              onChange={(e) => set({ password: e.target.value })}
            />
          </div>
        ) : (
          <TextField
            label={t('sites.post_url')}
            optional
            hint={t('sites.post_url_hint')}
            inputMode="url"
            placeholder="https://"
            value={form.postUrl}
            onChange={(e) => set({ postUrl: e.target.value })}
          />
        )}
        <Checkbox label={t('sites.local')} hint={t('sites.local_hint')} checked={form.allowLocal} onChange={(e) => set({ allowLocal: e.target.checked })} />
        <FaultNotice fault={save.error ?? test.error} />
        {account && <Notice tone="good">{t(account.canPublish ? 'sites.test_ok' : 'sites.test_draft', account.name)}</Notice>}
        <div className="flex flex-wrap items-center gap-3">
          <Button type="submit" kind="primary" icon={Save} busy={save.busy} disabled={!changed}>
            {t('do.save')}
          </Button>
          {w?.kind === 'wordpress' && (
            <Button icon={PlugZap} busy={test.busy} disabled={changed} onClick={() => void test.run()}>
              {test.busy ? t('sites.testing') : t('sites.test')}
            </Button>
          )}
          <span role="status" className="text-soft">
            {changed ? w && t('do.unsaved') : saved && t('do.saved')}
          </span>
        </div>
      </form>
    </Card>
  )
}

function ProfileCard({ website: w, onSaved, onUnsaved }: HalfProps & { website: website.Website }) {
  const { t } = useI18n()
  const [form, setForm] = useState<website.Profile>({ ...emptyProfile, ...w.profile })
  const [saved, flash] = useFlash()
  const same = (p: website.Profile) => (Object.keys(emptyProfile) as (keyof website.Profile)[]).every((k) => p[k] === w.profile[k])
  const changed = !same(form)
  const set = (part: Partial<website.Profile>) => {
    const next = { ...form, ...part }
    setForm(next)
    onUnsaved(!same(next))
  }
  const save = useAction(async () => {
    await api.websites.SaveProfile(w.id, form)
    onUnsaved(false)
    flash()
    await onSaved(w.id)
  })
  const pick = useAction(async () => {
    const path = await api.websites.PickLogo(t('sites.logo_title'))
    if (path) set({ logoPath: path })
  })
  return (
    <Card title={t('sites.profile')} hint={t('sites.profile_hint')}>
      <form
        className="space-y-4"
        onSubmit={(e) => {
          e.preventDefault()
          void save.run()
        }}
      >
        <TextArea label={t('profile.short')} rows={2} maxLength={500} value={form.short} onChange={(e) => set({ short: e.target.value })} />
        <TextArea label={t('profile.long')} rows={5} value={form.long} onChange={(e) => set({ long: e.target.value })} />
        <div className="grid gap-4 md:grid-cols-2">
          <TextField label={t('profile.category')} value={form.category} onChange={(e) => set({ category: e.target.value })} />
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
        <div className="flex items-center gap-3">
          <Button type="submit" kind="primary" icon={Save} busy={save.busy} disabled={!changed}>
            {t('do.save')}
          </Button>
          <span role="status" className="text-soft">
            {changed ? t('do.unsaved') : saved && t('do.saved')}
          </span>
        </div>
      </form>
    </Card>
  )
}
