import { useEffect, useState } from 'react'
import { beginCheck, finishCheck, HttpError, logout, reauthURL, type AuthStatus } from './lib/api'
import { usePrepared } from './lib/usePrepared'
import { getPasskey, passkeyError, supported } from './lib/webauthn'

// The app lock's screens: the Unlock screen and the cover drawn while the
// app is hidden. The logic is in app/lock.ts.

/** Drawn over everything while the app is hidden, so the app switcher shows as little as possible. */
export function Cover() {
  return <div aria-hidden data-lock-cover className="fixed inset-0 z-[1000] bg-ink-0" />
}

/** The only thing a locked session shows. */
export function Unlock({ auth }: { auth: AuthStatus }) {
  // iOS only starts WebAuthn from a tap, so the challenge is fetched first and the button uses it.
  const take = usePrepared(supported(), beginCheck)
  const [busy, setBusy] = useState(false)
  const [note, setNote] = useState<string | null>(null)

  useEffect(() => {
    document.title = 'NVR (locked)'
    return () => {
      document.title = 'NVR'
    }
  }, [])

  const unlock = async () => {
    setBusy(true)
    setNote(null)
    try {
      await finishCheck(await getPasskey(await take()))
      location.reload()
    } catch (e) {
      setNote(e instanceof HttpError ? e.message : passkeyError(e))
      setBusy(false)
    }
  }

  // Signs this session out, then signs in again from scratch: the provider
  // must ask for its password or passkey even if it has a session.
  const signInAgain = async () => {
    const back = location.pathname + location.search + location.hash
    setBusy(true)
    try {
      await logout()
    } catch {
      // signing in again replaces the session anyway
    }
    if (auth.mode === 'oidc') location.assign(reauthURL(back))
    else location.reload()
  }

  return (
    <main className="grid h-full place-content-center justify-items-center gap-5 p-6 text-center">
      <div className="flex items-center gap-2">
        <span aria-hidden className="size-2 rounded-full bg-rec shadow-[0_0_0_3px_rgba(229,72,77,.18)]" />
        <span className="font-display text-base font-semibold tracking-[0.12em] uppercase">NVR</span>
      </div>
      <h1 className="font-display text-3xl font-semibold">Locked</h1>
      <p className="max-w-[36ch] text-muted">
        {supported() ? 'Unlock with your fingerprint or face.' : 'This browser can’t use passkeys. Sign in again to continue.'}
      </p>
      {supported() && (
        <button
          type="button"
          onClick={unlock}
          disabled={busy}
          className="rounded-full bg-sodium px-8 py-2.5 text-base font-semibold text-sodium-ink hover:brightness-110 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-sodium disabled:opacity-50"
        >
          {busy ? 'Unlocking…' : 'Unlock'}
        </button>
      )}
      {note && (
        <p role="alert" className="max-w-[40ch] text-sm text-rec">
          {note}
        </p>
      )}
      <button type="button" onClick={signInAgain} disabled={busy} className="text-sm text-muted underline underline-offset-4 hover:text-text disabled:opacity-50">
        Sign in again
      </button>
    </main>
  )
}
