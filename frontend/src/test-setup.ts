import { cleanup } from '@testing-library/react'
import { afterEach, beforeEach } from 'vitest'
import { install } from './mock/install'

beforeEach(() => {
  install({ empty: true })
})
afterEach(() => {
  cleanup()
})

// jsdom knows neither of these.
globalThis.matchMedia ??= (query: string) => ({ matches: false, media: query, addEventListener: () => {}, removeEventListener: () => {} }) as unknown as MediaQueryList
Element.prototype.scrollTo ??= () => {}
HTMLDialogElement.prototype.showModal ??= function (this: HTMLDialogElement) {
  this.open = true
}
HTMLDialogElement.prototype.close ??= function (this: HTMLDialogElement) {
  this.open = false
}
