import { useCallback, useEffect, useRef, useState } from 'react'
import { toFault, type Fault } from './api'

export interface Loaded<T> {
  data: T | undefined
  error: Fault | undefined
  reload: () => Promise<void>
}

/** Loads data now and whenever key changes. The last request wins. Data for an old key is not shown. */
export function useLoad<T>(load: () => Promise<T>, key: unknown = null): Loaded<T> {
  const [state, setState] = useState<{ key: unknown; data?: T; error?: Fault }>({ key })
  const latest = useRef(0)
  const loader = useRef(load)
  useEffect(() => {
    loader.current = load
  })
  const reload = useCallback(async () => {
    const mine = ++latest.current
    try {
      const data = await loader.current()
      if (mine === latest.current) setState({ key, data })
    } catch (e) {
      if (mine === latest.current) setState({ key, error: toFault(e) })
    }
  }, [key])
  useEffect(() => {
    void reload()
    return () => {
      latest.current++
    }
  }, [reload])
  const fresh = Object.is(state.key, key)
  return { data: fresh ? state.data : undefined, error: fresh ? state.error : undefined, reload }
}

export interface Action<A extends unknown[]> {
  run: (...args: A) => Promise<void>
  busy: boolean
  error: Fault | undefined
  clear: () => void
}

/** Runs something the person asked for, once at a time, and keeps its error for display. */
export function useAction<A extends unknown[]>(work: (...args: A) => Promise<unknown>): Action<A> {
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<Fault>()
  const running = useRef(false)
  const run = async (...args: A) => {
    if (running.current) return
    running.current = true
    setBusy(true)
    setError(undefined)
    try {
      await work(...args)
    } catch (e) {
      setError(toFault(e))
    } finally {
      running.current = false
      setBusy(false)
    }
  }
  return { run, busy, error, clear: () => setError(undefined) }
}
