import * as App from '../wailsjs/go/bridge/App'
import * as Assistants from '../wailsjs/go/bridge/Assistants'
import * as Directories from '../wailsjs/go/bridge/Directories'
import * as Links from '../wailsjs/go/bridge/Links'
import * as Posts from '../wailsjs/go/bridge/Posts'
import * as Publish from '../wailsjs/go/bridge/Publish'
import * as SEOAIO from '../wailsjs/go/bridge/SEOAIO'
import * as Websites from '../wailsjs/go/bridge/Websites'
import type { assistant } from '../wailsjs/go/models'
import { ClipboardSetText, EventsOn } from '../wailsjs/runtime/runtime'

// The Go side of the app. All rules live there; in particular, posts.Send, publish.Send and
// seoaio.SendLinks refuse to work without the token that their review handed out for the same
// content.
export const api = {
  app: App,
  assistants: Assistants,
  directories: Directories,
  links: Links,
  posts: Posts,
  publish: Publish,
  seoaio: SEOAIO,
  websites: Websites,
}

export type { adopt, assistant, bridge, directory, fault, link, post, publish, register, seoaio, settings, update, website, wordpress } from '../wailsjs/go/models'

export const copyText = (text: string) => ClipboardSetText(text)

export const onProgress = (listener: (p: { done: number; total: number }) => void): (() => void) => EventsOn('links:progress', listener)

/** Go marks a place as sent when the person sends its form in the browser of SEOAIO. */
export const onPlacesChanged = (listener: () => void): (() => void) => EventsOn('directories:changed', listener)

/** How far the answer of an AI tool is, while it writes. */
export const onWriting = (listener: (w: assistant.Writing) => void): (() => void) => EventsOn('assistant:writing', listener)

export interface Fault {
  code: string
  args: unknown[]
}

const read = (text: string): unknown => {
  try {
    return JSON.parse(text)
  } catch {
    return undefined
  }
}

// Go sends its errors as the JSON text of { code, args }, and the runtime of Wails hands that
// text over inside an Error. Everything else is a mistake in the app itself.
export function toFault(e: unknown): Fault {
  const v = e instanceof Error ? read(e.message) : typeof e === 'string' ? read(e) : e
  if (typeof v === 'object' && v !== null && 'code' in v && typeof v.code === 'string') {
    return { code: v.code, args: 'args' in v && Array.isArray(v.args) ? v.args : [] }
  }
  return { code: 'app.unexpected', args: [] }
}
