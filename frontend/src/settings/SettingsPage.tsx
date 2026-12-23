import { FolderOpen } from 'lucide-react'
import { api, type settings } from '../api'
import { useAction, useLoad } from '../hooks'
import { useI18n } from '../i18n'
import { AccountsCard } from '../publish/AccountsCard'
import { PageHead } from '../shell'
import { Button, Card, CopyButton, FaultNotice, Segments } from '../ui/basics'
import { UpdateCard } from '../update/Update'
import { SeoaioCard } from './SeoaioCard'

export function SettingsPage({ settings: s, onChange }: { settings: settings.Settings; onChange: (s: settings.Settings) => void }) {
  const { t } = useI18n()
  const info = useLoad(api.app.Info)
  const save = useAction(async (next: settings.Settings) => {
    await api.app.SaveSettings(next)
    onChange(next)
  })
  const open = useAction(api.app.OpenDataDir)
  return (
    <>
      <PageHead label={t('nav.settings')} heading={t('settings.heading')} />
      <div className="max-w-2xl space-y-6">
        <Card>
          <div className="grid gap-6 sm:grid-cols-2">
            <div>
              <h2 className="mb-2 font-semibold">{t('settings.language')}</h2>
              <Segments
                label={t('settings.language')}
                value={s.language}
                onChange={(language) => void save.run({ ...s, language })}
                options={[
                  { value: 'vi', label: 'Tiếng Việt' },
                  { value: 'en', label: 'English' },
                ]}
              />
            </div>
            <div>
              <h2 className="mb-2 font-semibold">{t('settings.theme')}</h2>
              <Segments
                label={t('settings.theme')}
                value={s.theme}
                onChange={(theme) => void save.run({ ...s, theme })}
                options={(['system', 'light', 'dark'] as const).map((value) => ({ value, label: t(`settings.theme.${value}`) }))}
              />
            </div>
          </div>
          <FaultNotice fault={save.error} />
        </Card>
        <SeoaioCard />
        <AccountsCard />
        <Card title={t('settings.data')} hint={t('settings.data_text')}>
          <FaultNotice fault={info.error ?? open.error} />
          {info.data && (
            <div className="flex flex-wrap items-center gap-2">
              <code className="min-w-0 flex-1 basis-60 rounded-md border border-line bg-plane px-3 py-1.5 font-mono text-[13px] break-all">{info.data.dataDir}</code>
              <CopyButton small={false} text={info.data.dataDir} />
              <Button icon={FolderOpen} onClick={() => void open.run()}>
                {t('settings.open_folder')}
              </Button>
            </div>
          )}
        </Card>
        <Card title={t('settings.network')}>
          <ul className="list-disc space-y-1.5 pl-5 text-soft marker:text-faint">
            <li>{t('settings.network_1')}</li>
            <li>{t('settings.network_2')}</li>
            <li>{t('settings.network_seoaio')}</li>
            <li>{t('settings.network_github')}</li>
            <li>{t('settings.network_3')}</li>
          </ul>
        </Card>
        <UpdateCard version={info.data?.version} />
      </div>
    </>
  )
}
