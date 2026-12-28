import { useEditorState, type Editor } from '@tiptap/react'
import { Bold, Heading2, Heading3, Italic, Link2, List, ListOrdered, Minus, Quote, Redo2, Strikethrough, Table2, Undo2, type LucideIcon } from 'lucide-react'
import { useState } from 'react'
import { useI18n } from '../i18n'
import { Button, IconButton } from '../ui/basics'

function Tool({ icon, label, active, disabled, onClick }: { icon: LucideIcon; label: string; active?: boolean; disabled?: boolean; onClick: () => void }) {
  return (
    <IconButton
      label={label}
      icon={icon}
      aria-pressed={active}
      disabled={disabled}
      onMouseDown={(e) => e.preventDefault()} // the selection stays
      onClick={onClick}
      className="aria-pressed:bg-plane aria-pressed:text-accent"
    />
  )
}

const Gap = () => <span aria-hidden className="mx-0.5 h-5 w-px bg-line" />

/** What can be done with the text. In a table a second row changes the table. */
export function Toolbar({ editor }: { editor: Editor }) {
  const { t } = useI18n()
  const [address, setAddress] = useState<string>() // set while the person types a link
  const on = useEditorState({
    editor,
    selector: ({ editor: e }) => ({
      undo: e.can().undo(),
      redo: e.can().redo(),
      h2: e.isActive('heading', { level: 2 }),
      h3: e.isActive('heading', { level: 3 }),
      bold: e.isActive('bold'),
      italic: e.isActive('italic'),
      strike: e.isActive('strike'),
      link: e.isActive('link'),
      bullets: e.isActive('bulletList'),
      numbers: e.isActive('orderedList'),
      quote: e.isActive('blockquote'),
      table: e.isActive('table'),
    }),
  })
  const chain = () => editor.chain().focus()
  const setLink = (typed: string) => {
    const href = typed.trim()
    const whole = /^(https?:|mailto:|tel:)/i.test(href) ? href : `https://${href}`
    if (!href) chain().extendMarkRange('link').unsetLink().run()
    else if (editor.state.selection.empty && !on.link) chain().insertContent({ type: 'text', text: href, marks: [{ type: 'link', attrs: { href: whole } }] }).run()
    else chain().extendMarkRange('link').setLink({ href: whole }).run()
    setAddress(undefined)
  }
  return (
    <>
      <div role="group" aria-label={t('editor.toolbar')} className="flex flex-wrap items-center gap-0.5">
        <Tool icon={Undo2} label={t('editor.undo')} disabled={!on.undo} onClick={() => chain().undo().run()} />
        <Tool icon={Redo2} label={t('editor.redo')} disabled={!on.redo} onClick={() => chain().redo().run()} />
        <Gap />
        <Tool icon={Heading2} label={t('editor.h2')} active={on.h2} disabled={on.table} onClick={() => chain().toggleHeading({ level: 2 }).run()} />
        <Tool icon={Heading3} label={t('editor.h3')} active={on.h3} disabled={on.table} onClick={() => chain().toggleHeading({ level: 3 }).run()} />
        <Gap />
        <Tool icon={Bold} label={t('editor.bold')} active={on.bold} onClick={() => chain().toggleBold().run()} />
        <Tool icon={Italic} label={t('editor.italic')} active={on.italic} onClick={() => chain().toggleItalic().run()} />
        <Tool icon={Strikethrough} label={t('editor.strike')} active={on.strike} onClick={() => chain().toggleStrike().run()} />
        <Tool
          icon={Link2}
          label={t('editor.link')}
          active={on.link}
          onClick={() => setAddress(address === undefined ? ((editor.getAttributes('link').href as string | undefined) ?? '') : undefined)}
        />
        <Gap />
        <Tool icon={List} label={t('editor.bullets')} active={on.bullets} disabled={on.table} onClick={() => chain().toggleBulletList().run()} />
        <Tool icon={ListOrdered} label={t('editor.numbers')} active={on.numbers} disabled={on.table} onClick={() => chain().toggleOrderedList().run()} />
        <Tool icon={Quote} label={t('editor.quote')} active={on.quote} disabled={on.table} onClick={() => chain().toggleBlockquote().run()} />
        <Tool icon={Table2} label={t('editor.table')} active={on.table} disabled={on.table} onClick={() => chain().insertTable({ rows: 3, cols: 3, withHeaderRow: true }).run()} />
        <Tool icon={Minus} label={t('editor.rule')} disabled={on.table} onClick={() => chain().setHorizontalRule().run()} />
      </div>
      {address !== undefined && (
        // Not a form of its own: it is inside the form of the post.
        <div className="order-last flex w-full items-center gap-2 py-1">
          <input
            autoFocus
            type="text"
            inputMode="url"
            aria-label={t('editor.link_address')}
            placeholder="https://"
            value={address}
            onChange={(e) => setAddress(e.target.value)}
            onKeyDown={(e) => {
              if (e.key !== 'Enter' && e.key !== 'Escape') return
              e.preventDefault()
              e.stopPropagation()
              if (e.key === 'Enter') setLink(address)
              else setAddress(undefined)
            }}
            className="h-8 min-w-0 flex-1 rounded-md border border-line bg-page px-3 hover:border-line-strong"
          />
          <Button small onClick={() => setLink(address)} disabled={!address.trim()}>
            {t('editor.link_apply')}
          </Button>
          {on.link && (
            <Button small onClick={() => setLink('')}>
              {t('editor.link_remove')}
            </Button>
          )}
        </div>
      )}
      {on.table && (
        <div role="group" aria-label={t('editor.table_tools')} className="order-last flex w-full flex-wrap gap-1.5 py-1">
          <Button small onClick={() => chain().addRowAfter().run()}>
            {t('editor.row_add')}
          </Button>
          <Button small onClick={() => chain().addColumnAfter().run()}>
            {t('editor.column_add')}
          </Button>
          <Button small onClick={() => chain().deleteRow().run()}>
            {t('editor.row_delete')}
          </Button>
          <Button small onClick={() => chain().deleteColumn().run()}>
            {t('editor.column_delete')}
          </Button>
          <Button small onClick={() => chain().deleteTable().run()}>
            {t('editor.table_delete')}
          </Button>
        </div>
      )}
    </>
  )
}
