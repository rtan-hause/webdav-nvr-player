// Types and fetchers for the Go API (internal/httpapi).

import { filenameFrom } from './download'

export type Camera = { id: number; name: string; channel: string }

export type Clip = {
  id: number
  camera_id: number
  start: number // Unix ms
  end: number
  codec: string // display name, e.g. "HEVC"
  width: number
  height: number
  size: number
  file: string
  thumb: boolean
  thumb_kind?: 'snapshot' | 'frame'
}

/** A camera snapshot not attached to any clip (shown as a dot on the timeline). */
export type Snapshot = { id: number; camera_id: number; ts: number }

export type SourceStatus = {
  configured: boolean
  url?: string
  username?: string
  profile?: string
  time_zone?: string
  ok: boolean
  error?: string
  folders?: string[]
  files: number
}

export type IndexStatus = {
  index: {
    clips: Record<string, number>
    thumbs: Record<string, number>
    snapshots: Record<string, number>
    paired_snapshots: number
    cameras: number
    latest_clip_ms: number
    earliest_clip_ms: number
  }
  ingest: {
    scanning?: string
    last_full_scan: string
    last_recent_scan: string
    last_scan_error?: string
    last_scan_added: number
    working: number
  }
  database: string
  time_zone: string
  webhook: boolean
}

export class HttpError extends Error {
  status: number
  code?: string // e.g. "verify": prove who you are first
  constructor(status: number, message: string, code?: string) {
    super(message)
    this.status = status
    this.code = code
  }
}

export type AuthStatus = {
  mode: 'password' | 'oidc' | 'none'
  signed_in: boolean
  user?: string
  provider?: string // OIDC button label
  // App lock: only for a user with passkeys, on a server where the lock is on.
  lock_enabled?: boolean
  locked?: boolean
  lock_minutes?: number // missing or 0: only when signing in
}

/** Fired when the server says the session is gone; the app shows the sign-in page. */
export const SIGNED_OUT = 'nvr:signed-out'
/** Fired when the server says the app is locked; the app shows the Unlock screen. */
export const LOCKED = 'nvr:locked'
/** Fire after changing something /api/auth reports (passkeys, lock time), so the app reloads it. */
export const AUTH_CHANGED = 'nvr:auth-changed'

async function check(r: Response): Promise<Response> {
  if (!r.ok) {
    let msg = `HTTP ${r.status}`
    let code: string | undefined
    try {
      const body = (await r.json()) as { error?: string; code?: string }
      if (body.error) msg = body.error
      code = body.code
    } catch {
      // not JSON
    }
    if (r.status === 401) window.dispatchEvent(new Event(code === 'locked' ? LOCKED : SIGNED_OUT))
    throw new HttpError(r.status, msg, code)
  }
  return r
}

async function getJSON<T>(url: string, signal?: AbortSignal): Promise<T> {
  const r = await check(await fetch(url, { signal }))
  return r.json() as Promise<T>
}

/** POST/PUT a JSON body; resolves to the parsed reply, or null for an empty one. */
async function sendJSON<T = unknown>(method: 'POST' | 'PUT' | 'DELETE', url: string, body?: unknown): Promise<T | null> {
  const r = await check(await fetch(url, { method, headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body ?? {}) }))
  if (r.status === 204) return null
  return r.json() as Promise<T>
}

export const isAbort = (e: unknown) => e instanceof DOMException && e.name === 'AbortError'

// ---------- recordings ----------

export const streamURL = (id: number) => `/api/clips/${id}/stream`
export const thumbURL = (id: number) => `/api/clips/${id}/thumb`

/** Download a clip, or just the section [start, end] (seconds into it): the file and the name the server gave it. */
export async function fetchDownload(id: number, section?: { start: number; end: number }, signal?: AbortSignal): Promise<{ blob: Blob; name: string }> {
  const q = section ? `?start=${section.start.toFixed(3)}&end=${section.end.toFixed(3)}` : ''
  const r = await check(await fetch(`/api/clips/${id}/download${q}`, { signal }))
  return { blob: await r.blob(), name: filenameFrom(r.headers.get('Content-Disposition')) ?? `clip-${id}.mp4` }
}

export const fetchCameras = (signal?: AbortSignal) => getJSON<Camera[]>('/api/cameras', signal)

export const fetchClips = (from: number, to: number, signal?: AbortSignal) =>
  getJSON<{ clips: Clip[]; snapshots: Snapshot[] }>(`/api/clips?from=${from}&to=${to}`, signal)

/** Days (YYYY-MM-DD, oldest first) in [from, to] with footage from any camera. */
export const fetchDays = async (from: string, to: string, signal?: AbortSignal) =>
  (await getJSON<{ days: string[] }>(`/api/days?from=${from}&to=${to}`, signal)).days

// ---------- server status ----------

export const fetchStatus = (signal?: AbortSignal) => getJSON<IndexStatus>('/api/status', signal)
export const fetchSource = (signal?: AbortSignal) => getJSON<SourceStatus>('/api/source', signal)
export const fetchVersion = async (signal?: AbortSignal) => (await getJSON<{ version: string }>('/api/version', signal)).version

// ---------- accounts ----------

export const fetchAuth = (signal?: AbortSignal) => getJSON<AuthStatus>('/api/auth', signal)
export const login = (username: string, password: string) => sendJSON<AuthStatus>('POST', '/api/login', { username, password })
export const logout = () => sendJSON('POST', '/api/logout')

/** Ends every session but this one; resolves to how many were ended. */
export const logoutOthers = async () => (await sendJSON<{ signed_out: number }>('POST', '/api/sessions/sign-out-others'))?.signed_out ?? 0

export const changePassword = (current: string, next: string) => sendJSON('POST', '/api/password', { current, new: next })

/** Days an unused session lasts before it's signed out. */
export const fetchSessionDays = async (signal?: AbortSignal) => (await getJSON<{ session_days: number }>('/api/settings', signal)).session_days
export const saveSessionDays = (days: number) => sendJSON('PUT', '/api/settings', { session_days: days })

// ---------- passkeys (app lock) ----------

export type Passkey = { id: number; name: string; created_ms: number; last_used_ms: number }
export type Passkeys = {
  available: boolean
  reason?: string // why the app lock can't be used on this server
  verified_until: number // Unix ms: passkeys can be added and removed until then
  passkeys: Passkey[]
}
// WebAuthn options as the server sends them (see lib/webauthn.ts).
export type CreationOptions = Parameters<typeof import('./webauthn').createPasskey>[0]
export type RequestOptions = Parameters<typeof import('./webauthn').getPasskey>[0]

export const fetchPasskeys = (signal?: AbortSignal) => getJSON<Passkeys>('/api/passkeys', signal)
export const beginPasskey = async () => (await sendJSON<CreationOptions>('POST', '/api/passkeys/begin'))!
export const finishPasskey = async (name: string, credential: unknown) => (await sendJSON<Passkey>('POST', '/api/passkeys/finish', { name, credential }))!
export const removePasskey = (id: number) => sendJSON('DELETE', `/api/passkeys/${id}`)
/** A passkey check of the signed-in user (proof for adding and removing passkeys). */
export const beginCheck = async () => (await sendJSON<RequestOptions>('POST', '/api/unlock/begin'))!
export const finishCheck = (answer: unknown) => sendJSON<{ verified_until: number }>('POST', '/api/unlock/finish', answer)
/** Password mode: the password again, as proof. */
export const verifyPassword = (password: string) => sendJSON<{ verified_until: number }>('POST', '/api/verify', { password })
/** The app is on screen: keeps it unlocked for another lock time. keepalive lets it go out as the page is hidden. */
export const present = async (keepalive = false) => {
  await check(await fetch('/api/present', { method: 'POST', keepalive }))
}
export const LOCK_CHOICES = [1, 5, 15, 60, 480, 0]
export const setLockMinutes = (minutes: number) => sendJSON('PUT', '/api/lock', { minutes })
export const lockNow = () => sendJSON('POST', '/api/lock/now')

/** OIDC: sign in again at the provider, which must ask for the password or passkey even if it has a session. */
export const reauthURL = (next: string) => `/auth/oidc/login?reauth=1&next=${encodeURIComponent(next)}`

// Can this browser decode the codec? Checked once per codec.
const playable = new Map<string, boolean>()
export function canPlay(codec: string): boolean {
  let ok = playable.get(codec)
  if (ok === undefined) {
    const v = document.createElement('video')
    const types: Record<string, string[]> = {
      HEVC: ['video/mp4; codecs="hvc1.1.6.L153.B0"', 'video/mp4; codecs="hev1.1.6.L153.B0"'],
      'H.264': ['video/mp4; codecs="avc1.640033"'],
      AV1: ['video/mp4; codecs="av01.0.12M.08"'],
    }
    ok = (types[codec] ?? []).some((t) => v.canPlayType(t) !== '') || !(codec in types)
    playable.set(codec, ok)
  }
  return ok
}
