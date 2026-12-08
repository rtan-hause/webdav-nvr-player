import { useCallback, useEffect, useRef } from 'react'
import { withDeadline } from './webauthn'

const PREPARE_EVERY = 90_000 // the server keeps a WebAuthn challenge for 2 minutes

/**
 * Fetches WebAuthn options ahead of the tap that uses them, because Safari
 * only allows create() and get() straight from a tap. take() hands them over
 * once (fetching them then if none are ready, which is fine in Chrome), with
 * the browser's timeout cut to what's left of the challenge.
 */
export function usePrepared<T extends { publicKey: Record<string, unknown> }>(enabled: boolean, fetcher: () => Promise<T>) {
  const ready = useRef<{ value: T; at: number } | null>(null)
  useEffect(() => {
    ready.current = null
    if (!enabled) return
    let live = true
    const load = () => {
      const at = Date.now() // before the server starts the challenge's clock
      return fetcher()
        .then((value) => {
          if (live) ready.current = { value, at }
        })
        .catch(() => {})
    }
    void load()
    const timer = window.setInterval(load, PREPARE_EVERY)
    return () => {
      live = false
      clearInterval(timer)
    }
  }, [enabled, fetcher])
  return useCallback(async () => {
    const r = ready.current
    ready.current = null
    if (r && Date.now() - r.at < PREPARE_EVERY + 15_000) return withDeadline(r.value, r.at)
    const at = Date.now()
    return withDeadline(await fetcher(), at)
  }, [fetcher])
}
