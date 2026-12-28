import { EditorContent } from '@tiptap/react'
import { Maximize2, Minimize2, Sparkles } from 'lucide-react'
import { useEffect, useState, type ReactNode } from 'react'
import { ToolLogo } from '../assist/ToolLogo'
import { toolIds, toolNames } from '../assist/tools'
import { useI18n } from '../i18n'
import { Button, IconButton, Notice, Segments } from '../ui/basics'
import { countWords, keeps } from './markdown'
import { useRich } from './Rich'
import { Toolbar } from './Toolbar'

type Mode = 'rich' | 'markdown'

/** What the conversation beside the text needs from the editor. */
export interface Beside {
  shown: boolean
  selected: string
  onUnselect: () => void
  onClose: () => void
}

interface Props {
  title: string
  body: string
  onTitle: (title: string) => void
  onBody: (body: string) => void
  /** The button that saves, shown when the editor fills the window. */
  save: ReactNode
  chat: (rest: Beside) => ReactNode
}

/** The title and the text of a post in one large sheet, which can fill the window, with a conversation beside it. */
export function PostWriter({ title, body, onTitle, onBody, save, chat }: Props) {
  const { t, language } = useI18n()
  const [mode, setMode] = useState<Mode>(() => (keeps(body) ? 'rich' : 'markdown'))
  const [refused, setRefused] = useState(mode === 'markdown')
  const [full, setFull] = useState(false)
  const [talking, setTalking] = useState(false)
  const [met, setMet] = useState(false) // the conversation goes on while it is out of sight
  const [selected, setSelected] = useState('')
  const talk = () => {
    setMet(true)
    setTalking(true)
    setFull(true)
  }
  // The text the open editor last had or gave; any other comes from outside.
  const [known, setKnown] = useState(body)
  if (body !== known) {
    setKnown(body)
    const lost = !keeps(body)
    if (mode === 'rich' && lost) setMode('markdown')
    setRefused(lost && (refused || mode === 'rich'))
  }
  const typed = (next: string) => {
    setKnown(next)
    if (refused) setRefused(!keeps(next))
    onBody(next)
  }

  useEffect(() => {
    if (!full) return
    const onKey = (e: KeyboardEvent) => e.key === 'Escape' && !e.defaultPrevented && setFull(false)
    addEventListener('keydown', onKey)
    return () => removeEventListener('keydown', onKey)
  }, [full])

  const choose = (next: Mode) => {
    const lost = next === 'rich' && !keeps(body)
    setRefused(lost)
    if (!lost) setMode(next)
  }
  const controls = (
    <div className="ml-auto flex items-center gap-1.5">
      <Segments
        label={t('editor.mode')}
        value={mode}
        onChange={choose}
        options={(['rich', 'markdown'] as const).map((value) => ({ value, label: t(`editor.mode_${value}`) }))}
      />
      {full && !talking && (
        <Button small icon={Sparkles} title={t('chat.open_hint')} onClick={talk}>
          {t('chat.open')}
        </Button>
      )}
      {full && save}
      <IconButton label={t(full ? 'editor.full_exit' : 'editor.full')} icon={full ? Minimize2 : Maximize2} onClick={() => setFull(!full)} />
    </div>
  )
  const heading = (
    <input
      type="text"
      aria-label={t('posts.title')}
      placeholder={t('posts.title_hint')}
      spellCheck
      value={title}
      onChange={(e) => onTitle(e.target.value)}
      // Enter goes on to the text; it does not save.
      onKeyDown={(e) => e.key === 'Enter' && e.preventDefault()}
      className="mb-4 w-full border-b border-line bg-transparent pb-3 text-2xl font-semibold tracking-tight outline-none placeholder:text-faint"
    />
  )
  const parts = { controls, heading, full, body, onBody: typed, onSelect: setSelected }
  return (
    <>
      {!full && (
        <div className="flex flex-wrap items-center gap-3 rounded-lg border border-dashed border-line px-5 py-3">
          <Button icon={Sparkles} onClick={talk}>
            {t('chat.open')}
          </Button>
          <span className="flex-1 text-[13px] text-soft">{t('chat.open_hint')}</span>
          <span className="flex items-center gap-2">
            {toolIds.map((id) => (
              <span key={id} title={toolNames[id]}>
                <ToolLogo id={id} />
              </span>
            ))}
          </span>
        </div>
      )}
      <section aria-label={t('posts.body')} className={full ? 'fixed inset-0 z-40 m-0! flex bg-page' : 'rounded-xl border border-line bg-page transition focus-within:border-line-strong'}>
        <div className={full ? 'flex min-w-0 flex-1 flex-col' : ''}>
          {mode === 'rich' ? <RichSheet {...parts} /> : <MarkdownSheet {...parts} refused={refused} />}
          <footer className="flex shrink-0 items-center justify-end border-t border-line px-5 py-2 font-mono text-xs text-faint">
            {t('editor.words', countWords(body).toLocaleString(language), [...body].length.toLocaleString(language))}
          </footer>
        </div>
        {met && chat({ shown: full && talking, selected, onUnselect: () => setSelected(''), onClose: () => setTalking(false) })}
      </section>
    </>
  )
}

interface SheetProps {
  controls: ReactNode
  heading: ReactNode
  full: boolean
  body: string
  onBody: (body: string) => void
  onSelect: (text: string) => void
}

function Sheet({ tools, controls, heading, full, children }: Pick<SheetProps, 'controls' | 'heading' | 'full'> & { tools?: ReactNode; children: ReactNode }) {
  return (
    <>
      <div className={`z-10 flex shrink-0 flex-wrap items-center gap-x-2 gap-y-1 border-b border-line bg-page px-3 py-2 ${full ? '' : 'sticky top-0 rounded-t-xl'}`}>
        {tools}
        {controls}
      </div>
      <div className={full ? 'min-h-0 flex-1 overflow-y-auto' : ''}>
        <div className={`mx-auto flex w-full max-w-[860px] flex-col px-8 py-6 ${full ? 'min-h-full' : ''}`}>
          {heading}
          {children}
        </div>
      </div>
    </>
  )
}

function RichSheet({ body, onBody, onSelect, ...sheet }: SheetProps) {
  const { t } = useI18n()
  const editor = useRich({ value: body, label: t('posts.body'), placeholder: t('posts.body_hint'), className: 'min-h-[60vh] flex-1', onChange: onBody, onSelect })
  return (
    <Sheet {...sheet} tools={<Toolbar editor={editor} />}>
      <EditorContent editor={editor} className="flex flex-1 flex-col" />
    </Sheet>
  )
}

function MarkdownSheet({ body, onBody, onSelect, refused, ...sheet }: SheetProps & { refused: boolean }) {
  const { t } = useI18n()
  return (
    <Sheet {...sheet}>
      {refused && (
        <div className="mb-4">
          <Notice>{t('editor.keeps_not')}</Notice>
        </div>
      )}
      <textarea
        aria-label={t('posts.body')}
        placeholder={t('posts.body_hint')}
        value={body}
        onChange={(e) => onBody(e.target.value)}
        onSelect={(e) => onSelect(body.slice(e.currentTarget.selectionStart, e.currentTarget.selectionEnd).trim())}
        className="min-h-[60vh] w-full flex-1 resize-none bg-transparent font-mono text-[13px] leading-relaxed outline-none placeholder:text-faint"
      />
    </Sheet>
  )
}
