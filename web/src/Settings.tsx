import { useCallback, useEffect, useId, useState, type FormEvent, type ReactNode } from 'react'
import {
  AUTH_CHANGED,
  beginCheck,
  beginPasskey,
  changePassword,
  fetchPasskeys,
  fetchSessionDays,
  finishCheck,
  finishPasskey,
  HttpError,
  isAbort,
  LOCK_CHOICES,
  lockNow,
  logout,
  logoutOthers,
  reauthURL,
  removePasskey,
  saveSessionDays,
  setLockMinutes,
  verifyPassword,
  type AuthStatus,
  type Passkeys,
} from './lib/api'
import { relock } from './app/lock'
import { usePrepared } from './lib/usePrepared'
import { createPasskey, deviceName, getPasskey, passkeyError, supported } from './lib/webauthn'

// Settings (#/settings): how long sessions last, the app lock's passkeys, the
// admin password, signing out, and a link to the server and index status page.

const SESSION_CHOICES = [1, 7, 14, 30, 90, 365]
const MIN_PASSWORD = 10 // matches the server (auth.MinPasswordLength)

const days = (n: number) => (n === 1 ? '1 day' : n === 365 ? '1 year' : `${n} days`)
const errorText = (e: unknown) => (e instanceof HttpError ? e.message : 'Couldn’t reach the server.')

export function Settings({ auth, onSignOut }: { auth: AuthStatus; onSignOut: () => void }) {
  const signIn = auth.mode !== 'none'
  return (
    <div className="flex min-h-full flex-col">
      <header className="flex items-center gap-2 border-b border-line bg-ink-1 px-4 py-3">
        <span aria-hidden className="size-2 rounded-full bg-rec shadow-[0_0_0_3px_rgba(229,72,77,.18)]" />
        <span className="font-display text-base font-semibold tracking-[0.12em] uppercase">NVR</span>
        <a href="#" className="ml-auto rounded-full bg-sodium px-4 py-1.5 text-sm font-semibold text-sodium-ink hover:brightness-110 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-sodium">
          Back to the player
        </a>
      </header>
      <main className="mx-auto grid w-full max-w-2xl gap-6 px-4 py-10">
        <h1 className="font-display text-3xl font-semibold">Settings</h1>

        {signIn ? (
          <>
            <Account auth={auth} onSignOut={onSignOut} />
            <SessionLength />
            <AppLock auth={auth} />
            {auth.mode === 'password' && <Password user={auth.user ?? 'admin'} />}
          </>
        ) : (
          <Section title="Sign-in">
            <p className="text-muted">
              Sign-in is off (<code className="font-mono text-text">AUTH=none</code>), so anyone who can reach this server can watch the cameras. Use this only behind a proxy that signs people in.
            </p>
          </Section>
        )}

        <Section title="Server and index">
          <p className="text-muted">Whether the app can reach your WebDAV server, and what it has indexed.</p>
          <a href="#/status" className="justify-self-start rounded-full border border-line bg-ink-2 px-4 py-1.5 text-sm font-medium hover:border-faint focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-sodium">
            Open status page
          </a>
        </Section>
      </main>
    </div>
  )
}

function Section({ title, children }: { title: string; children: ReactNode }) {
  const id = useId()
  return (
    <section aria-labelledby={id} className="grid gap-3 rounded-xl border border-line bg-ink-1 p-4">
      <h2 id={id} className="font-display text-lg font-semibold tracking-wide uppercase">
        {title}
      </h2>
      {children}
    </section>
  )
}

function Note({ tone, children }: { tone: 'good' | 'bad'; children: ReactNode }) {
  return (
    <p role={tone === 'bad' ? 'alert' : 'status'} className={`text-sm ${tone === 'good' ? 'text-clip-hi' : 'text-rec'}`}>
      {children}
    </p>
  )
}

const button = 'rounded-full border border-line bg-ink-2 px-4 py-1.5 text-sm font-medium hover:border-faint focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-sodium disabled:opacity-50'

function Account({ auth, onSignOut }: { auth: AuthStatus; onSignOut: () => void }) {
  const [note, setNote] = useState<{ tone: 'good' | 'bad'; text: string } | null>(null)
  const signOut = async () => {
    try {
      await logout()
    } finally {
      onSignOut()
    }
  }
  const signOutOthers = async () => {
    try {
      const n = await logoutOthers()
      setNote({ tone: 'good', text: n === 0 ? 'No other devices were signed in.' : `Signed out ${n} other device${n === 1 ? '' : 's'}.` })
    } catch (e) {
      setNote({ tone: 'bad', text: errorText(e) })
    }
  }
  return (
    <Section title="Account">
      <p className="text-muted">
        Signed in as <b className="text-text">{auth.user}</b>
        {auth.mode === 'oidc' && auth.provider ? ` through ${auth.provider}` : ''}.
      </p>
      <div className="flex flex-wrap gap-2">
        <button type="button" className={button} onClick={signOut}>
          Sign out
        </button>
        <button type="button" className={button} onClick={signOutOthers}>
          Sign out other devices
        </button>
      </div>
      {note && <Note tone={note.tone}>{note.text}</Note>}
    </Section>
  )
}

function SessionLength() {
  const [value, setValue] = useState<number | null>(null)
  const [note, setNote] = useState<{ tone: 'good' | 'bad'; text: string } | null>(null)

  useEffect(() => {
    const ctrl = new AbortController()
    fetchSessionDays(ctrl.signal)
      .then(setValue)
      .catch((e: unknown) => {
        if (!isAbort(e)) setNote({ tone: 'bad', text: errorText(e) })
      })
    return () => ctrl.abort()
  }, [])

  const save = async (n: number) => {
    setValue(n)
    setNote(null)
    try {
      await saveSessionDays(n)
      setNote({ tone: 'good', text: `Saved. A device you don’t use for ${days(n)} is signed out.` })
    } catch (e) {
      setNote({ tone: 'bad', text: errorText(e) })
    }
  }

  const choices = value !== null && !SESSION_CHOICES.includes(value) ? [...SESSION_CHOICES, value].sort((a, b) => a - b) : SESSION_CHOICES
  return (
    <Section title="Stay signed in">
      <p className="max-w-[60ch] text-muted">How long a device stays signed in without being used. Each visit starts the count again.</p>
      <label className="flex flex-wrap items-center gap-3 text-sm">
        <span className="text-muted">Sign out after</span>
        <select
          id="session-days"
          disabled={value === null}
          value={value ?? ''}
          onChange={(e) => save(Number(e.target.value))}
          className="rounded-lg border border-line bg-ink-2 px-3 py-1.5 text-text [color-scheme:dark] focus-visible:border-sodium focus-visible:outline-none"
        >
          {choices.map((n) => (
            <option key={n} value={n}>
              {days(n)} unused
            </option>
          ))}
        </select>
      </label>
      {note && <Note tone={note.tone}>{note.text}</Note>}
    </Section>
  )
}

function Password({ user }: { user: string }) {
  const [current, setCurrent] = useState('')
  const [next, setNext] = useState('')
  const [again, setAgain] = useState('')
  const [busy, setBusy] = useState(false)
  const [note, setNote] = useState<{ tone: 'good' | 'bad'; text: string } | null>(null)

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    if (next.length < MIN_PASSWORD) return setNote({ tone: 'bad', text: `Use at least ${MIN_PASSWORD} characters.` })
    if (next !== again) return setNote({ tone: 'bad', text: 'The new passwords don’t match.' })
    setBusy(true)
    setNote(null)
    try {
      await changePassword(current, next)
      setCurrent('')
      setNext('')
      setAgain('')
      setNote({ tone: 'good', text: 'Password changed. Other devices were signed out.' })
    } catch (err) {
      setNote({ tone: 'bad', text: errorText(err) })
    } finally {
      setBusy(false)
    }
  }

  const field = 'w-full max-w-sm rounded-lg border border-line bg-ink-2 px-3 py-2 text-text focus-visible:border-sodium focus-visible:outline-none'
  return (
    <Section title="Password">
      <form onSubmit={submit} className="grid gap-3">
        {/* Lets password managers file the new password under the right account. */}
        <input type="text" name="username" autoComplete="username" value={user} readOnly hidden />
        <label className="grid gap-1.5 text-sm">
          <span className="text-muted">Current password</span>
          <input id="pw-current" className={field} type="password" autoComplete="current-password" value={current} onChange={(e) => setCurrent(e.target.value)} required />
        </label>
        <label className="grid gap-1.5 text-sm">
          <span className="text-muted">New password (at least {MIN_PASSWORD} characters)</span>
          <input id="pw-new" className={field} type="password" autoComplete="new-password" value={next} onChange={(e) => setNext(e.target.value)} required />
        </label>
        <label className="grid gap-1.5 text-sm">
          <span className="text-muted">New password again</span>
          <input id="pw-again" className={field} type="password" autoComplete="new-password" value={again} onChange={(e) => setAgain(e.target.value)} required />
        </label>
        <button type="submit" disabled={busy} className={`${button} justify-self-start`}>
          {busy ? 'Changing…' : 'Change password'}
        </button>
        {note && <Note tone={note.tone}>{note.text}</Note>}
      </form>
    </Section>
  )
}

// ---------- app lock: passkeys ----------

const lockText = (m: number) => (m === 0 ? 'Only when signing in' : m < 60 ? `After ${m} minute${m === 1 ? '' : 's'} away` : `After ${m / 60} hour${m === 60 ? '' : 's'} away`)
const authChanged = () => window.dispatchEvent(new Event(AUTH_CHANGED))

const dateText = (ms: number) => new Date(ms).toLocaleDateString(undefined, { day: 'numeric', month: 'short', year: 'numeric' })

function AppLock({ auth }: { auth: AuthStatus }) {
  const [list, setList] = useState<Passkeys | null>(null)
  const [now, setNow] = useState(() => Date.now())
  const [busy, setBusy] = useState(false)
  const [name, setName] = useState(() => deviceName())
  const [password, setPassword] = useState('')
  const [note, setNote] = useState<{ tone: 'good' | 'bad'; text: string } | null>(null)

  const show = useCallback((l: Passkeys) => {
    setList(l)
    setNow(Date.now())
  }, [])
  const failed = useCallback((e: unknown) => {
    if (!isAbort(e)) setNote({ tone: 'bad', text: errorText(e) })
  }, [])
  const reload = () => fetchPasskeys().then(show, failed)
  useEffect(() => {
    const ctrl = new AbortController()
    fetchPasskeys(ctrl.signal).then(show, failed)
    return () => ctrl.abort()
  }, [show, failed])

  // Proof of who's signed in lasts a few minutes; redraw when it runs out.
  const verified = !!list && list.verified_until > now
  useEffect(() => {
    if (!list || !verified) return
    const t = window.setTimeout(() => setNow(Date.now()), list.verified_until - Date.now() + 50)
    return () => clearTimeout(t)
  }, [list, verified])

  const usable = !!list?.available && supported()
  const takeCreation = usePrepared(usable && verified && !busy, beginPasskey)
  const takeCheck = usePrepared(usable && !verified && !busy && (list?.passkeys.length ?? 0) > 0, beginCheck)

  // Runs one step; a "verify" answer means the proof ran out, so ask again.
  const run = async (step: () => Promise<string | null>) => {
    setBusy(true)
    setNote(null)
    try {
      const done = await step()
      if (done) setNote({ tone: 'good', text: done })
    } catch (e) {
      if (e instanceof HttpError && e.code === 'verify') setNote({ tone: 'bad', text: 'Confirm it’s you again.' })
      else if (e instanceof HttpError) setNote({ tone: 'bad', text: e.message })
      else {
        const msg = passkeyError(e)
        if (msg) setNote({ tone: 'bad', text: msg })
      }
    } finally {
      setBusy(false)
      await reload()
    }
  }

  const add = () =>
    run(async () => {
      const credential = await createPasskey(await takeCreation())
      await finishPasskey(name, credential)
      authChanged()
      return 'Passkey added. This device can now unlock the app with your fingerprint or face.'
    })
  const remove = (id: number, label: string) => {
    if (!window.confirm(`Remove the passkey “${label}”? That device won’t be able to unlock the app with it any more.`)) return
    void run(async () => {
      await removePasskey(id)
      authChanged()
      return `Removed “${label}”.`
    })
  }
  const changeLockTime = (minutes: number) =>
    run(async () => {
      await setLockMinutes(minutes)
      authChanged()
      return minutes === 0 ? 'Saved. This device locks only when signing in, or with Lock now.' : `Saved. This device locks after ${lockText(minutes).slice(6)}.`
    })
  const lockThisDevice = async () => {
    setBusy(true)
    try {
      await lockNow()
      relock()
    } catch (e) {
      setNote({ tone: 'bad', text: errorText(e) })
      setBusy(false)
    }
  }
  const confirmWithPasskey = () =>
    run(async () => {
      await finishCheck(await getPasskey(await takeCheck()))
      return null
    })
  const confirmWithPassword = (e: FormEvent) => {
    e.preventDefault()
    void run(async () => {
      await verifyPassword(password)
      setPassword('')
      return null
    })
  }

  return (
    <Section title="App lock">
      {!list ? (
        note ? (
          <div className="grid justify-items-start gap-2">
            <Note tone={note.tone}>{note.text}</Note>
            <button
              type="button"
              className={button}
              onClick={() => {
                setNote(null)
                void reload()
              }}
            >
              Try again
            </button>
          </div>
        ) : (
          <p className="text-muted">Loading…</p>
        )
      ) : !list.available ? (
        <p className="max-w-[60ch] text-muted">{list.reason}</p>
      ) : (
        <>
          <p className="max-w-[60ch] text-muted">
            Once you add a passkey, the app locks on every device you’re signed in on after it’s been out of sight for a while, and opens again with your fingerprint or face. Another device can
            unlock with a passkey of its own, your phone, or by signing in again.
          </p>
          {list.passkeys.length > 0 && (
            <ul className="grid gap-2" aria-label="Passkeys">
              {list.passkeys.map((p) => (
                <li key={p.id} className="flex flex-wrap items-center gap-x-3 gap-y-1 rounded-lg border border-line bg-ink-2 px-3 py-2 text-sm">
                  <b className="font-medium">{p.name}</b>
                  <span className="text-muted">
                    Added {dateText(p.created_ms)} · {p.last_used_ms ? `last used ${dateText(p.last_used_ms)}` : 'not used yet'}
                  </span>
                  <button type="button" className={`${button} ml-auto`} disabled={busy || !verified} onClick={() => remove(p.id, p.name)} aria-label={`Remove ${p.name}`}>
                    Remove
                  </button>
                </li>
              ))}
            </ul>
          )}
          {auth.lock_enabled && (
            <div className="flex flex-wrap items-center gap-3 text-sm">
              <label className="flex flex-wrap items-center gap-3">
                <span className="text-muted">Lock this device</span>
                <select
                  id="lock-minutes"
                  value={auth.lock_minutes ?? 0}
                  disabled={busy}
                  onChange={(e) => void changeLockTime(Number(e.target.value))}
                  className="rounded-lg border border-line bg-ink-2 px-3 py-1.5 text-text [color-scheme:dark] focus-visible:border-sodium focus-visible:outline-none"
                >
                  {LOCK_CHOICES.map((m) => (
                    <option key={m} value={m}>
                      {lockText(m)}
                    </option>
                  ))}
                </select>
              </label>
              <button type="button" className={button} disabled={busy} onClick={lockThisDevice}>
                Lock now
              </button>
            </div>
          )}
          {verified && !supported() ? (
            <p className="text-muted">This browser can’t use passkeys, so it can’t add one.</p>
          ) : verified ? (
            <div className="flex flex-wrap items-center gap-2">
              <label className="sr-only" htmlFor="passkey-name">
                Name for this device’s passkey
              </label>
              <input
                id="passkey-name"
                value={name}
                onChange={(e) => setName(e.target.value)}
                maxLength={60}
                className="w-44 rounded-lg border border-line bg-ink-2 px-3 py-1.5 text-sm text-text focus-visible:border-sodium focus-visible:outline-none"
              />
              <button type="button" className={button} disabled={busy} onClick={add}>
                {list.passkeys.length ? 'Add a passkey on this device' : 'Set up fingerprint unlock'}
              </button>
            </div>
          ) : (
            <div className="grid gap-2">
              <p className="text-sm text-muted">To add or remove a passkey, confirm it’s you first.</p>
              <div className="flex flex-wrap items-center gap-2">
                {auth.mode === 'password' && (
                  <form onSubmit={confirmWithPassword} className="flex flex-wrap items-center gap-2">
                    <input type="text" name="username" autoComplete="username" value={auth.user ?? 'admin'} readOnly hidden />
                    <label className="sr-only" htmlFor="verify-password">
                      Password
                    </label>
                    <input
                      id="verify-password"
                      type="password"
                      autoComplete="current-password"
                      placeholder="Password"
                      value={password}
                      onChange={(e) => setPassword(e.target.value)}
                      required
                      className="w-44 rounded-lg border border-line bg-ink-2 px-3 py-1.5 text-sm text-text focus-visible:border-sodium focus-visible:outline-none"
                    />
                    <button type="submit" className={button} disabled={busy}>
                      Confirm
                    </button>
                  </form>
                )}
                {auth.mode === 'oidc' && (
                  <a href={reauthURL('/#/settings')} className={button}>
                    Sign in again{auth.provider ? ` with ${auth.provider}` : ''}
                  </a>
                )}
                {list.passkeys.length > 0 && supported() && (
                  <button type="button" className={button} disabled={busy} onClick={confirmWithPasskey}>
                    Use a passkey
                  </button>
                )}
              </div>
            </div>
          )}
          {note && <Note tone={note.tone}>{note.text}</Note>}
        </>
      )}
    </Section>
  )
}
