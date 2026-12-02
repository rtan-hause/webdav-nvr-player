import { useCallback, useEffect, useRef } from 'react'

const PREPARE_EVERY = 90_000 // the server keeps a WebAuthn challenge for 2 minutes

/**
 * Fetches WebAuthn options ahead of the tap that uses them, because Safari
 * only allows create() and get() straight from a tap. take() hands them over
 * once (fetching them then if none are ready, which is fine in Chrome).
 */
export function usePrepared<T>(enabled: boolean, fetcher: () => Promise<T>) {
  const ready = useRef<{ value: T; at: number } | null>(null)
  useEffect(() => {
    ready.current = null
    if (!enabled) return
    let live = true
    const load = () =>
      fetcher()
        .then((value) => {
          if (live) ready.current = { value, at: Date.now() }
        })
        .catch(() => {})
    void load()
    const timer = window.setInterval(load, PREPARE_EVERY)
    return () => {
      live = false
      clearInterval(timer)
    }
  }, [enabled, fetcher])
  return useCallback(() => {
    const r = ready.current
    ready.current = null
    return r && Date.now() - r.at < PREPARE_EVERY + 15_000 ? Promise.resolve(r.value) : fetcher()
  }, [fetcher])
}
