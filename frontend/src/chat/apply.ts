import type { assistant } from '../api'

/** The part of a post that an AI tool changes. */
export interface Draftable {
  title: string
  body: string
  tags: string
}

export const same = (a: Draftable, b: Draftable) => a.title === b.title && a.body === b.body && a.tags === b.tags

/**
 * Puts an answer into the post as it is now: the person may have typed on while the tool wrote.
 * Every passage is looked up in that one text; one that is gone, or no longer there only once,
 * is counted and left alone.
 */
export function apply(post: Draftable, answer: assistant.Answer): { post: Draftable; missed: number } {
  const next = { ...post }
  let missed = answer.missed
  if (answer.title) next.title = answer.title
  if (answer.tags.length > 0) next.tags = answer.tags.join(', ')
  if (answer.body) {
    next.body = answer.body
    return { post: next, missed }
  }
  const places = answer.changes
    .map((c) => ({ ...c, at: c.old && post.body.split(c.old).length === 2 ? post.body.indexOf(c.old) : -1 }))
    .sort((a, b) => b.at - a.at)
  let end = Infinity // from the last place to the first, so that the others stay where they are
  for (const c of places) {
    if (c.at < 0 || c.at + c.old.length > end) {
      missed++
      continue
    }
    end = c.at
    const after = next.body.slice(c.at + c.old.length)
    next.body = next.body.slice(0, c.at) + c.new + (c.new ? after : after.replace(/^\n+/, ''))
  }
  next.body = next.body.trim()
  return { post: next, missed }
}
