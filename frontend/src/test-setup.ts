import { cleanup, configure } from '@testing-library/react'
import { afterEach, beforeEach } from 'vitest'
import { forgetChats } from './chat/ChatPanel'
import { install } from './mock/install'

// The stand-in waits 150 ms on every call, and the app makes a few in a row before the first
// page: settings, the account, the workspace. With all files running at once that can pass the
// usual second.
configure({ asyncUtilTimeout: 3000 })

beforeEach(() => {
  install({ empty: true })
})
afterEach(() => {
  cleanup()
  forgetChats()
})

// jsdom knows none of these.
globalThis.matchMedia ??= (query: string) => ({ matches: false, media: query, addEventListener: () => {}, removeEventListener: () => {} }) as unknown as MediaQueryList
Element.prototype.scrollTo ??= () => {}
HTMLDialogElement.prototype.showModal ??= function (this: HTMLDialogElement) {
  this.open = true
}
HTMLDialogElement.prototype.close ??= function (this: HTMLDialogElement) {
  this.open = false
}

// The editor asks where its text is on the screen; here nothing has a place.
const nowhere = () => new DOMRect()
Range.prototype.getBoundingClientRect ??= nowhere
Range.prototype.getClientRects ??= () => [] as unknown as DOMRectList
document.elementFromPoint ??= () => null
