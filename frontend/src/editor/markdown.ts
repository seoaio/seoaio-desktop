import { Editor } from '@tiptap/core'
import { Image } from '@tiptap/extension-image'
import { TaskItem, TaskList } from '@tiptap/extension-list'
import { Paragraph } from '@tiptap/extension-paragraph'
import { Placeholder } from '@tiptap/extension-placeholder'
import { TableCell, TableHeader, TableKit } from '@tiptap/extension-table'
import { Markdown } from '@tiptap/markdown'
import { StarterKit } from '@tiptap/starter-kit'

/** A paragraph that starts like a heading, a list or a line stays a paragraph. */
const Text = Paragraph.extend({
  renderMarkdown: (node, helpers) =>
    helpers.renderChildren(node.content ?? []).replace(/^([#+=-]|\d+(?=[.)](?:\s|$)))/gm, (start) => (/\d/.test(start) ? `${start}\\` : `\\${start}`)),
})

/**
 * What the editor knows is what Markdown can keep. A line break in the text is a line break in
 * the post, as internal/markup renders it.
 */
export const extensions = (placeholder = '') => [
  StarterKit.configure({ paragraph: false, underline: false, link: { openOnClick: false, autolink: true, defaultProtocol: 'https' } }),
  Text,
  TaskList,
  TaskItem.configure({ nested: true }),
  Image,
  TableKit.configure({ table: { resizable: false }, tableCell: false, tableHeader: false }),
  // Markdown has room for lines in a cell, not for lists and headings.
  TableCell.extend({ content: 'paragraph+' }),
  TableHeader.extend({ content: 'paragraph+' }),
  Placeholder.configure({ placeholder }),
  Markdown.configure({ markedOptions: { gfm: true, breaks: true } }),
]

const code = /(^```[\s\S]*?^```[^\S\n]*$|(`+)(?!`)[^\n]*?[^`\n]\2(?!`))/m
const bare = (text: string) => text.replace(/\\([^\p{L}\p{N}\s])/gu, '$1')

/** Undoes what the library writes more carefully than needed; code stays as it is. */
function tidy(text: string): string {
  return (
    text
      // Empty lines the person left at places are no text.
      .replace(/^(?:&nbsp;|\u00a0)$/gm, '')
      // An address or an email alone needs no words around it.
      .replace(/(?<!!)\[((?:\\.|[^\]\\\n])+)\]\((mailto:)?([^)\s]+)\)/g, (all, words: string, mail: string | undefined, href: string) =>
        bare(words) === href && (mail ?? /^https?:/.test(href)) ? href : all,
      )
      .replace(/&amp;(?!#?\w+;)/g, '&')
      .replace(/&lt;(?=[\s\d=])/g, '<')
      .replace(/(\S[^\S\n]*)&gt;/g, '$1>')
      // Tables without the spaces that line up the columns: places count characters.
      .replace(/^\|.*\|$/gm, (row) => row.replace(/ {2,}/g, ' ').replace(/-{4,}/g, '---'))
      .replace(/\n{3,}/g, '\n\n')
  )
}

/** The text of the editor as Markdown. */
export function toMarkdown(editor: Editor): string {
  let out = ''
  let rest = editor.getMarkdown()
  for (let m = code.exec(rest); m; m = code.exec(rest)) {
    out += tidy(rest.slice(0, m.index)) + m[0]
    rest = rest.slice(m.index + m[0].length)
  }
  return (out + tidy(rest)).trim()
}

/** The letters and digits of a text, without the numbers of lists, which may be counted anew. */
const letters = (markdown: string) =>
  markdown
    .replace(/^[\s>]*\d+[.)]\s/gm, '')
    .replace(/<br\s*\/?>/gi, '')
    .replace(/&(?:nbsp|amp|lt|gt|quot);/g, '')
    .replace(/[^\p{L}\p{N}]+/gu, '')

/**
 * Whether the editor can show a text and give it back whole. HTML of the person's own, notes and
 * the like would be lost: such a text is edited as Markdown.
 */
export function keeps(markdown: string): boolean {
  if (!markdown.trim()) return true
  if (/&(?!(?:nbsp|amp|lt|gt|quot);)#?\w+;/.test(markdown)) return false
  const editor = new Editor({ element: null, extensions: extensions(), content: markdown, contentType: 'markdown' })
  try {
    return letters(toMarkdown(editor)) === letters(markdown)
  } finally {
    editor.destroy()
  }
}

export const countWords = (text: string) => text.split(/\s+/).filter((x) => /[\p{L}\p{N}]/u.test(x)).length

/** Whether plain text from the clipboard was written as Markdown, as AI tools give it. */
export const looksLikeMarkdown = (text: string) => /^(?:#{1,6}\s|\s*[-*+]\s|\s*\d+\.\s|>\s|```|\|.*\|\s*$)|\*\*[^*\n]+\*\*|\]\(https?:/m.test(text)
