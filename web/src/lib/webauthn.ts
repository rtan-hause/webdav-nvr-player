// Passkeys in the browser: turns the server's WebAuthn options (JSON with
// base64url strings, from go-webauthn) into what navigator.credentials wants,
// and the resulting credential back into JSON for the server.
//
// Safari only lets create() and get() run straight from a tap, so callers
// fetch the options before the tap (see usePrepared in Settings) and call
// these from the click handler without awaiting anything else first.

type CreationJSON = { publicKey: Record<string, unknown> & { challenge: string; user: { id: string }; excludeCredentials?: { id: string }[] } }
type RequestJSON = { publicKey: Record<string, unknown> & { challenge: string; allowCredentials?: { id: string }[] } }

/** How long the server keeps a WebAuthn challenge (auth.ceremonyFor). */
export const CHALLENGE_MS = 120_000

/**
 * The options with the browser's timeout cut to what's left of a challenge
 * requested at `requestedAt`, so the prompt closes before the server stops
 * accepting the answer.
 */
export function withDeadline<T extends { publicKey: Record<string, unknown> }>(options: T, requestedAt: number, now = Date.now()): T {
  const left = Math.max(1_000, CHALLENGE_MS - (now - requestedAt) - 5_000)
  const sent = options.publicKey.timeout
  return { ...options, publicKey: { ...options.publicKey, timeout: typeof sent === 'number' ? Math.min(sent, left) : left } }
}

export const supported = () => typeof window !== 'undefined' && 'PublicKeyCredential' in window && !!navigator.credentials

export function fromB64url(s: string): Uint8Array<ArrayBuffer> {
  const b64 = s.replace(/-/g, '+').replace(/_/g, '/') + '='.repeat((4 - (s.length % 4)) % 4)
  const bin = atob(b64)
  const out = new Uint8Array(bin.length)
  for (let i = 0; i < bin.length; i++) out[i] = bin.charCodeAt(i)
  return out
}

export function toB64url(buf: ArrayBuffer | ArrayBufferView): string {
  const bytes = buf instanceof ArrayBuffer ? new Uint8Array(buf) : new Uint8Array(buf.buffer, buf.byteOffset, buf.byteLength)
  let bin = ''
  for (const b of bytes) bin += String.fromCharCode(b)
  return btoa(bin).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '')
}

const withIDs = (list: { id: string }[] | undefined) => list?.map((c) => ({ ...c, id: fromB64url(c.id) }))

/** Adds a passkey; resolves to the credential as JSON for /api/passkeys/finish. */
export async function createPasskey(options: CreationJSON): Promise<unknown> {
  const pk = options.publicKey
  const publicKey = {
    ...pk,
    challenge: fromB64url(pk.challenge),
    user: { ...pk.user, id: fromB64url(pk.user.id) },
    excludeCredentials: withIDs(pk.excludeCredentials),
  } as unknown as PublicKeyCredentialCreationOptions
  const cred = (await navigator.credentials.create({ publicKey })) as PublicKeyCredential | null
  if (!cred) throw new DOMException('No passkey was made.', 'NotAllowedError')
  return credentialJSON(cred)
}

/** Checks a passkey; resolves to the answer as JSON for /api/unlock/finish. */
export async function getPasskey(options: RequestJSON): Promise<unknown> {
  const pk = options.publicKey
  const publicKey = { ...pk, challenge: fromB64url(pk.challenge), allowCredentials: withIDs(pk.allowCredentials) } as unknown as PublicKeyCredentialRequestOptions
  const cred = (await navigator.credentials.get({ publicKey })) as PublicKeyCredential | null
  if (!cred) throw new DOMException('No passkey was used.', 'NotAllowedError')
  return credentialJSON(cred)
}

function credentialJSON(cred: PublicKeyCredential): unknown {
  if (typeof cred.toJSON === 'function') return cred.toJSON()
  // Browsers from before toJSON (Safari before 18.4).
  const r = cred.response
  const response: Record<string, unknown> = { clientDataJSON: toB64url(r.clientDataJSON) }
  if (r instanceof AuthenticatorAttestationResponse) {
    response.attestationObject = toB64url(r.attestationObject)
    response.transports = r.getTransports?.() ?? []
  } else if (r instanceof AuthenticatorAssertionResponse) {
    response.authenticatorData = toB64url(r.authenticatorData)
    response.signature = toB64url(r.signature)
    if (r.userHandle) response.userHandle = toB64url(r.userHandle)
  }
  return {
    id: cred.id,
    rawId: toB64url(cred.rawId),
    type: cred.type,
    authenticatorAttachment: cred.authenticatorAttachment ?? undefined,
    clientExtensionResults: cred.getClientExtensionResults(),
    response,
  }
}

/** A short message for a failed create() or get(), or null when the person just cancelled. */
export function passkeyError(e: unknown): string | null {
  if (e instanceof DOMException) {
    if (e.name === 'NotAllowedError' || e.name === 'AbortError') return null
    if (e.name === 'InvalidStateError') return 'This device already has a passkey for this account.'
    if (e.name === 'SecurityError') return 'Passkeys only work at the app’s own address (PUBLIC_URL).'
  }
  return e instanceof Error ? e.message : 'The passkey didn’t work.'
}

/** A name for a passkey made on this device. */
export function deviceName(ua = navigator.userAgent): string {
  if (/iPhone/.test(ua)) return 'iPhone'
  if (/iPad/.test(ua)) return 'iPad'
  if (/Android/.test(ua)) return 'Android phone'
  if (/Macintosh/.test(ua)) return 'Mac'
  if (/Windows/.test(ua)) return 'Windows PC'
  if (/CrOS/.test(ua)) return 'Chromebook'
  if (/Linux/.test(ua)) return 'Linux PC'
  return 'This device'
}
