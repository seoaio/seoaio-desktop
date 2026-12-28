import { Editor, type JSONContent } from '@tiptap/core'
import { expect, test } from 'vitest'
import { countWords, extensions, keeps, looksLikeMarkdown, toMarkdown } from './markdown'

const read = (markdown: string) => new Editor({ element: null, extensions: extensions(), content: markdown, contentType: 'markdown' })
const again = (markdown: string) => toMarkdown(read(markdown))

test('Markdown comes back from the editor as it was', () => {
  for (const text of [
    '## Tiêu đề phụ\n\n### Ba\n\n# Lớn\n\nchữ',
    '***cả hai*** **đậm** *nghiêng* ~~bỏ~~ `a &amp; b` [chữ](https://a.vn/x?a=1&b=2 "tựa")',
    '1. **Đun nước.** Cân 15 g\n2. Hai\n   - con\n   - con 2\n\n- a\n- b\n\n  đoạn hai trong b',
    '- [ ] việc một\n- [x] việc hai',
    '| Loại | Giá |\n| :--- | ---: |\n| A **đậm** | 1.000 |\n| B a\\|b | [x](https://a.vn) |',
    '> trích\n\n---\n\n```js\nif (a < b && c) {\n\n\n\n  | a    | b |\n}\n```\n\n![ảnh](https://a.vn/a.png)',
    'Xem https://b.vn/abc_def-ghi hoặc lan@a.vn, 3 < 5 > 2 và Tom & Jerry',
  ]) {
    expect(again(text)).toBe(text)
    expect(keeps(text)).toBe(true)
  }
  expect(again('Dòng một\ndòng hai')).toBe('Dòng một  \ndòng hai') // still a line of its own
  expect(again('một<br>hai')).toBe('một  \nhai')
  expect(again('| a |\n| --- |\n| x<br>y |')).toBe('| a |\n| --- |\n| x<br>y |')
  expect(again('a\n\n\n\nb')).toBe('a\n\nb')
})

test('typed signs stay signs, not formatting', () => {
  for (const text of ['# abc', '- abc', '+ abc', '1. abc', '2026) abc', '> abc', '---', '`x`', '<b>x</b>', 'a\\b [x](y)', '```', '*a*', '&copy;']) {
    const doc: JSONContent = { type: 'doc', content: [{ type: 'paragraph', content: [{ type: 'text', text }] }] }
    const editor = new Editor({ element: null, extensions: extensions(), content: doc })
    expect(read(toMarkdown(editor)).getJSON().content?.[0]).toMatchObject({ type: 'paragraph', content: [{ type: 'text', text }] })
  }
})

test('a text the editor would damage is recognised', () => {
  for (const text of ['Có <iframe src="https://x.vn/1"></iframe>', '<div class="box">\nxin chào\n</div>', '&copy; 2026', 'Xem [đây][1]\n\n[1]: https://a.vn/x']) {
    expect(keeps(text), text).toBe(false)
  }
  expect(keeps('')).toBe(true)
})

test('Markdown on the clipboard, and words', () => {
  expect(['## a\nb', 'x **y** z', '- a\n- b', '[a](https://b.vn)'].every(looksLikeMarkdown)).toBe(true)
  expect(['Xin chào', 'https://a.vn', '3 * 4 * 5', 'a - b'].some(looksLikeMarkdown)).toBe(false)
  expect(countWords('## Pha V60\n\n| a | b |\n|---|---|')).toBe(4)
})
