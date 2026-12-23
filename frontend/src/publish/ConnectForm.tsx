import { ExternalLink, KeyRound, Link2 } from 'lucide-react'
import { useState, type FormEvent } from 'react'
import { api, type directory, type publish } from '../api'
import { useAction } from '../hooks'
import { useI18n } from '../i18n'
import { Button, FaultNotice, TextArea, TextField } from '../ui/basics'

const blank: publish.Credentials = { username: '', secret: '', appKey: '', appSecret: '' }

/**
 * Connects the account that posts at a place. What the person types goes once to the place to
 * be checked; the key that comes back stays in the keychain of this computer, never at SEOAIO.
 */
export function ConnectForm({ place, where, onConnected }: { place: directory.Directory; where: publish.Place; onConnected: () => Promise<void> }) {
  const { t } = useI18n()
  const [typed, setTyped] = useState(blank)
  const [asked, setAsked] = useState(false)
  const spec = where.spec
  const set = (part: Partial<publish.Credentials>) => setTyped((x) => ({ ...x, ...part }))
  const connect = useAction(async () => {
    await api.publish.Connect(place.id, typed)
    setTyped(blank)
    await onConnected()
  })
  const ask = useAction(async () => {
    await api.publish.Ask(place.id)
    setAsked(true)
  })
  const help = useAction(() => api.app.Open(where.help))
  // The key is made on the site of the help page, which is not always the server of the API.
  const site = where.help ? new URL(where.help).host.replace(/^www\./, '') : where.host
  const submit = (e: FormEvent) => {
    e.preventDefault()
    void connect.run()
  }
  const helpButton = where.help && (
    <Button small icon={ExternalLink} onClick={() => void help.run()}>
      {t(spec.sign === 'app_password' ? 'publish.get_app_password' : spec.sign === 'app' ? 'publish.get_app' : 'publish.get_key', site)}
    </Button>
  )
  const secret = (label: string, value: string, change: (v: string) => void, hint?: string) => (
    <TextField label={label} hint={hint} type="password" autoComplete="off" value={value} onChange={(e) => change(e.target.value)} />
  )

  let fields
  let ready = false
  switch (spec.sign) {
    case 'key':
      ready = typed.secret.trim() !== ''
      fields = secret(t('publish.key'), typed.secret, (secret) => set({ secret }), t('publish.key_hint'))
      break
    case 'password':
      ready = typed.username.trim() !== '' && typed.secret !== ''
      fields = (
        <>
          <TextField label={t('publish.username')} autoComplete="username" value={typed.username} onChange={(e) => set({ username: e.target.value })} />
          {secret(t('publish.password'), typed.secret, (secret) => set({ secret }), t('publish.password_hint'))}
        </>
      )
      break
    case 'app_password':
      ready = typed.username.trim() !== '' && typed.secret !== ''
      fields = (
        <>
          <TextField label={t('publish.handle')} placeholder={t('publish.handle_example')} value={typed.username} onChange={(e) => set({ username: e.target.value })} />
          {secret(t('publish.app_password'), typed.secret, (secret) => set({ secret }), t('publish.app_password_hint'))}
        </>
      )
      break
    case 'app':
      ready = [typed.appKey, typed.appSecret, typed.username, typed.secret].every((x) => x.trim() !== '')
      fields = (
        <>
          <p className="text-[13px] text-soft">{t('publish.app_hint', site)}</p>
          <div className="grid gap-3 sm:grid-cols-2">
            <TextField label={t('publish.consumer_key')} value={typed.appKey} onChange={(e) => set({ appKey: e.target.value })} />
            {secret(t('publish.consumer_secret'), typed.appSecret, (appSecret) => set({ appSecret }))}
            <TextField label={t('publish.token')} value={typed.username} onChange={(e) => set({ username: e.target.value })} />
            {secret(t('publish.token_secret'), typed.secret, (secret) => set({ secret }))}
          </div>
        </>
      )
      break
    case 'create':
      ready = typed.username.trim() !== ''
      fields = (
        <TextField
          label={t('publish.author')}
          hint={t('publish.author_hint', spec.name)}
          maxLength={128}
          value={typed.username}
          onChange={(e) => set({ username: e.target.value })}
        />
      )
      break
    case 'browser':
      ready = asked && typed.secret.trim() !== ''
      fields = (
        <>
          <ol className="list-decimal space-y-1 pl-5 text-[13px] text-soft">
            <li>{t('publish.ask_step1', where.host)}</li>
            <li>{t('publish.ask_step2')}</li>
          </ol>
          <Button icon={Link2} busy={ask.busy} onClick={() => void ask.run()}>
            {t(asked ? 'publish.ask_again' : 'publish.ask')}
          </Button>
          <FaultNotice fault={ask.error} />
          {asked && <TextArea label={t('publish.paste')} rows={3} spellCheck={false} value={typed.secret} onChange={(e) => set({ secret: e.target.value })} />}
        </>
      )
      break
    default:
      return null
  }

  return (
    <form onSubmit={submit} className="space-y-3 rounded-md border border-line p-3" aria-label={t('publish.connect_title', spec.name)}>
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h3 className="font-semibold">{t('publish.connect_title', spec.name)}</h3>
        {helpButton}
      </div>
      {fields}
      <FaultNotice fault={connect.error ?? help.error} />
      {(spec.sign !== 'browser' || asked) && (
        <Button type="submit" kind="primary" icon={KeyRound} busy={connect.busy} disabled={!ready}>
          {t('publish.connect')}
        </Button>
      )}
    </form>
  )
}
