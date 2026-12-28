import { FileText, Plus } from 'lucide-react'
import { useState } from 'react'
import { api, type post } from '../api'
import { useLoad } from '../hooks'
import { useI18n } from '../i18n'
import { PageHead, useShell } from '../shell'
import { Button, FaultNotice, Loading } from '../ui/basics'
import { PostEditor } from './PostEditor'

export function PostsPage() {
  const { t, dateTime } = useI18n()
  const { leave } = useShell()
  const posts = useLoad(api.posts.List)
  const websites = useLoad(api.websites.List)
  // The number gives every opened post an editor of its own. Saving keeps it: a new post that
  // gets its id stays in the same editor, with its conversation.
  const [open, setOpen] = useState<{ id?: string; fresh: number }>({ fresh: 0 })

  const error = posts.error ?? websites.error
  if (error) return <FaultNotice fault={error} retry={() => void Promise.all([posts.reload(), websites.reload()])} />
  if (!posts.data || !websites.data) return <Loading />
  const list = posts.data
  const current = list.find((p) => p.id === open.id)
  const startNew = () => setOpen((o) => ({ fresh: o.fresh + 1 }))
  const saved = async (p: post.Post) => {
    await posts.reload()
    setOpen((o) => ({ ...o, id: p.id }))
  }

  return (
    <>
      <PageHead number="01" label={t('nav.posts')} heading={t('posts.heading')} intro={t('posts.intro')} />
      <div className="grid gap-6 lg:grid-cols-[230px_minmax(0,1fr)]">
        <aside>
          <div className="mb-2 flex items-center justify-between">
            <h2 className="label-mono text-faint">{t('posts.list')}</h2>
            <Button small icon={Plus} onClick={() => leave(startNew)}>
              {t('posts.new')}
            </Button>
          </div>
          {list.length === 0 ? (
            <p className="rounded-lg border border-dashed border-line p-4 text-soft">
              <FileText aria-hidden className="mb-2 size-5 text-faint" />
              {t('posts.empty')}
            </p>
          ) : (
            <ul className="space-y-1">
              {list.map((p) => (
                <li key={p.id}>
                  <button
                    type="button"
                    aria-current={p.id === open.id || undefined}
                    onClick={() => p.id !== open.id && leave(() => setOpen((o) => ({ id: p.id, fresh: o.fresh + 1 })))}
                    className="w-full rounded-md border border-transparent px-3 py-2 text-left transition hover:bg-plane aria-[current]:border-line aria-[current]:bg-plane"
                  >
                    <span className="line-clamp-2 font-medium">{p.title}</span>
                    <span className="mt-0.5 block font-mono text-xs text-faint">{dateTime(p.updatedAt)}</span>
                  </button>
                </li>
              ))}
            </ul>
          )}
        </aside>
        <PostEditor
          key={open.fresh}
          post={current}
          websites={websites.data}
          onSaved={saved}
          onChanged={posts.reload}
          onDeleted={async () => {
            await posts.reload()
            startNew()
          }}
        />
      </div>
    </>
  )
}
