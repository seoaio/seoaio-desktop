import { expect, test } from 'vitest'
import { toFault } from './api'

test('a Go error keeps its code on the way through Wails', () => {
  // The runtime of Wails rejects with new Error(text), where the text is what Go wrote.
  expect(toFault(new Error('{"code":"register.no_email","args":[]}'))).toEqual({ code: 'register.no_email', args: [] })
  expect(toFault(new Error('{"code":"seoaio.refused","args":["402","Không đủ credit."]}'))).toEqual({ code: 'seoaio.refused', args: ['402', 'Không đủ credit.'] })
  expect(toFault('{"code":"store.newer","args":[]}')).toEqual({ code: 'store.newer', args: [] })
  expect(toFault({ code: 'update.unreachable', args: [] })).toEqual({ code: 'update.unreachable', args: [] })
})

test('anything else is a mistake of the app', () => {
  const unexpected = { code: 'app.unexpected', args: [] }
  // What an object becomes when Wails puts it in an Error.
  expect(toFault(new Error('[object Object]'))).toEqual(unexpected)
  expect(toFault(new TypeError("Cannot read properties of undefined (reading 'id')"))).toEqual(unexpected)
  expect(toFault(new Error('{"code":42}'))).toEqual(unexpected)
  expect(toFault(new Error('null'))).toEqual(unexpected)
  expect(toFault(undefined)).toEqual(unexpected)
})
