import { Globe, Plus } from 'lucide-react'
import { useState } from 'react'
import { api } from '../api'
import { useLoad } from '../hooks'
import { useI18n } from '../i18n'
import { PageHead, useShell } from '../shell'
import { Button, Empty, FaultNotice, Loading, shortAddress } from '../ui/basics'
import { WebsiteEditor } from './WebsiteEditor'

export function WebsitesPage() {
  const { t } = useI18n()
  const { leave } = useShell()
  const websites = useLoad(api.websites.List)
  const [open, setOpen] = useState<string>() // an id, or "new"

  if (websites.error) return <FaultNotice fault={websites.error} retry={() => void websites.reload()} />
  if (!websites.data) return <Loading />
  const list = websites.data
  const current = open === 'new' ? undefined : (list.find((w) => w.id === open) ?? list[0])

  return (
    <>
      <PageHead label={t('nav.websites')} heading={t('sites.heading')} intro={t('sites.intro')} />
      {list.length === 0 && open !== 'new' ? (
        <Empty
          icon={Globe}
          action={
            <Button kind="primary" icon={Plus} onClick={() => setOpen('new')}>
              {t('sites.add')}
            </Button>
          }
        >
          {t('sites.empty')}
        </Empty>
      ) : (
        <div className="grid gap-6 lg:grid-cols-[230px_minmax(0,1fr)]">
          <aside>
            <Button className="mb-3 w-full" icon={Plus} onClick={() => leave(() => setOpen('new'))}>
              {t('sites.add')}
            </Button>
            <ul className="space-y-1">
              {list.map((w) => (
                <li key={w.id}>
                  <button
                    type="button"
                    aria-current={w.id === current?.id || undefined}
                    onClick={() => w.id !== current?.id && leave(() => setOpen(w.id))}
                    className="w-full rounded-md border border-transparent px-3 py-2 text-left transition hover:bg-plane aria-[current]:border-line aria-[current]:bg-plane"
                  >
                    <span className="block truncate font-medium">{w.name}</span>
                    <span className="block truncate font-mono text-xs text-faint">{shortAddress(w.url)}</span>
                  </button>
                </li>
              ))}
            </ul>
          </aside>
          <WebsiteEditor
            key={current?.id ?? 'new'}
            website={current}
            onSaved={async (id) => {
              await websites.reload()
              setOpen(id)
            }}
            onDeleted={async () => {
              setOpen(undefined)
              await websites.reload()
            }}
          />
        </div>
      )}
    </>
  )
}
