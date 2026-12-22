import { Pencil } from 'lucide-react'
import type { website } from '../api'
import { useI18n, type MessageKey } from '../i18n'
import { useShell } from '../shell'
import { Button, CopyIcon, Select } from '../ui/basics'

/** Everything a directory asks for, one copy button each. The person pastes it themselves. */
export function ProfilePanel({ websites, website: w, onChoose }: { websites: website.Website[]; website: website.Website; onChoose: (id: string) => void }) {
  const { t } = useI18n()
  const { go } = useShell()
  const p = w.profile
  const all: [MessageKey, string][] = [
    ['profile.name', w.name],
    ['profile.url', w.url],
    ['profile.short', p.short],
    ['profile.long', p.long],
    ['profile.category', p.category],
    ['profile.email', p.email],
    ['profile.phone', p.phone],
    ['profile.address', p.address],
    ['profile.logo', p.logoPath],
  ]
  const missing = all.filter(([, value]) => !value)
  return (
    <div className="space-y-4">
      <Select label={t('dirs.website')} value={w.id} onChange={(e) => onChoose(e.target.value)}>
        {websites.map((x) => (
          <option key={x.id} value={x.id}>
            {x.name}
          </option>
        ))}
      </Select>
      <div>
        <h2 className="label-mono mb-1 text-faint">{t('dirs.profile')}</h2>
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
        {missing.length > 0 && <p className="mt-2 text-[13px] text-faint">{t('dirs.profile_missing', missing.map(([key]) => t(key).toLocaleLowerCase()).join(', '))}</p>}
      </div>
      <Button small icon={Pencil} onClick={() => go('websites')}>
        {t('dirs.profile_edit')}
      </Button>
    </div>
  )
}
