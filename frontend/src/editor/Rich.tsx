import { EditorContent, useEditor, type Editor } from '@tiptap/react'
import { useEffect, useMemo, useRef, useState } from 'react'
import { extensions, keeps, looksLikeMarkdown, toMarkdown } from './markdown'

/**
 * The text as it will look, edited in place. It takes and gives Markdown, and gives nothing
 * before the person changes something: opening a post does not change it.
 */
export function useRich({ value, label, placeholder, className, onChange, onSelect }: {
  value: string
  label: string
  placeholder: string
  className: string
  onChange: (markdown: string) => void
  onSelect: (text: string) => void
}) {
  const [given] = useState(value)
  // What the text was given as, and how the editor would write the same.
  const base = useRef({ raw: value, own: '' })
  const last = useRef({ out: value, own: '' })
  const self = useRef<Editor>(null)
  const editor = useEditor({
    extensions: extensions(placeholder),
    content: given,
    contentType: 'markdown',
    editorProps: {
      attributes: { class: `post-text outline-none ${className}`, role: 'textbox', 'aria-multiline': 'true', 'aria-label': label, 'data-gramm': 'false' },
      handlePaste: (_, event) => {
        const text = event.clipboardData?.getData('text/plain') ?? ''
        if (event.clipboardData?.getData('text/html') || self.current?.isActive('codeBlock') || !looksLikeMarkdown(text) || !keeps(text)) return false
        return self.current?.commands.insertContent(text, { contentType: 'markdown' }) ?? false
      },
    },
    onCreate: ({ editor: e }) => {
      const own = toMarkdown(e)
      base.current.own = own
      last.current.own = own
    },
    onSelectionUpdate: ({ editor: e }) => {
      const { from, to } = e.state.selection
      onSelect(e.state.doc.textBetween(from, to, '\n').trim())
    },
    onUpdate: ({ editor: e }) => {
      const own = toMarkdown(e)
      if (own === last.current.own) return
      const out = own === base.current.own ? base.current.raw : own
      last.current = { out, own }
      onChange(out)
    },
  })
  useEffect(() => {
    self.current = editor
  }, [editor])
  // A text from elsewhere: an AI tool, or taking that back. Saving only trims it.
  useEffect(() => {
    if (value.trim() === last.current.out.trim()) return
    editor.commands.setContent(value, { contentType: 'markdown', emitUpdate: false })
    const own = toMarkdown(editor)
    base.current = { raw: value, own }
    last.current = { out: value, own }
  }, [editor, value])
  return editor
}

/** Markdown as a reader sees it. What the editor does not know shows as it was written. */
export function RichView({ markdown, label }: { markdown: string; label: string }) {
  const whole = useMemo(() => keeps(markdown), [markdown])
  return whole ? <Shown key={markdown} markdown={markdown} label={label} /> : <pre className="font-sans leading-relaxed break-words whitespace-pre-wrap">{markdown}</pre>
}

function Shown({ markdown, label }: { markdown: string; label: string }) {
  const editor = useEditor({
    extensions: extensions(),
    content: markdown,
    contentType: 'markdown',
    editable: false,
    editorProps: { attributes: { class: 'post-text', role: 'document', 'aria-label': label } },
  })
  return <EditorContent editor={editor} />
}
