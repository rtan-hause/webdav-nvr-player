import { useEffect, useState } from 'react'
import { present, type AuthStatus } from '../lib/api'
import { app } from './state'
import { syncURL } from './url'

// The app lock on the client. The server decides when a session is locked
// (internal/auth/lock.go); this side hides the app when it leaves the screen,
// keeps the server told while it's on screen, and relocks the page. The
// Unlock screen and the cover are in AppLock.tsx.

const PRESENT_EVERY = 30_000

/**
 * Locks the page: saves the place in the timeline to the URL, then reloads,
 * which drops the player, clips, thumbnails and video from memory. The
 * reloaded page finds the session locked and shows only the Unlock screen;
 * unlocking reloads again into the same place.
 */
export function relock() {
  syncURL()
  location.reload()
}

/**
 * For a user with the lock on: covers the app as soon as it's hidden (and
 * pauses it), uncovers it on return unless the lock time has passed, and
 * sends present pings while it's on screen. Returns whether to draw the cover.
 */
export function useAppLock(auth: AuthStatus): boolean {
  const [covered, setCovered] = useState(false)
  const enabled = !!auth.lock_enabled
  const minutes = auth.lock_minutes ?? 0

  useEffect(() => {
    if (!enabled) return
    let hiddenAt = 0
    // A "locked" answer fires LOCKED (lib/api), which relocks.
    const ping = (keepalive = false) => present(keepalive).catch(() => {})
    const onVisibility = () => {
      if (document.visibilityState === 'hidden') {
        hiddenAt = Date.now()
        app.set({ playing: false })
        for (const v of document.querySelectorAll('video')) v.pause()
        syncURL()
        setCovered(true)
        // The time away counts from now, not from the last ping.
        void ping(true)
        return
      }
      if (minutes > 0 && hiddenAt && Date.now() - hiddenAt >= minutes * 60_000) return relock()
      setCovered(false)
      void ping()
    }
    document.addEventListener('visibilitychange', onVisibility)
    void ping()
    const timer = window.setInterval(() => {
      if (document.visibilityState === 'visible') void ping()
    }, PRESENT_EVERY)
    return () => {
      document.removeEventListener('visibilitychange', onVisibility)
      clearInterval(timer)
    }
  }, [enabled, minutes])

  return covered
}
