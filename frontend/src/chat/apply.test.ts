import { expect, test } from 'vitest'
import type { assistant } from '../api'
import { apply } from './apply'

const post = { title: 'Cũ', body: 'Mở bài.\n\nMột hai ba.\n\n- a\n- b', tags: 'x' }
const answer = (part: Partial<assistant.Answer>): assistant.Answer => ({ reply: '', body: '', changes: [], title: '', tags: [], missed: 0, ...part })

test('passages change where they stand, and the rest stays to the letter', () => {
  const got = apply(post, answer({ changes: [{ old: 'hai', new: 'ba' }, { old: '- b', new: '- b\n- c' }, { old: 'Mở bài.', new: '' }] }))
  expect(got).toEqual({ post: { ...post, body: 'Một ba ba.\n\n- a\n- b\n- c' }, missed: 0 })
})

test('a passage that is gone, there twice, or inside another is left alone and counted', () => {
  const got = apply(post, answer({ missed: 1, changes: [{ old: 'bốn', new: 'x' }, { old: 'a', new: 'x' }, { old: 'hai ba.', new: 'y' }, { old: 'Một hai', new: 'z' }] }))
  expect(got.post.body).toBe('Mở bài.\n\nMột y\n\n- a\n- b')
  expect(got.missed).toBe(4)
})

test('a whole text, a title and tags take the place of what is there', () => {
  expect(apply(post, answer({ body: 'Mới', title: 'T', tags: ['a', 'b'] })).post).toEqual({ title: 'T', body: 'Mới', tags: 'a, b' })
  expect(apply(post, answer({ title: 'T' })).post).toEqual({ ...post, title: 'T' })
  expect(apply(post, answer({ reply: 'Chỉ nói' })).post).toEqual(post)
})
