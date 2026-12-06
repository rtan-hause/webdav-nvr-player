import { describe, expect, it } from 'vitest'
import { CHALLENGE_MS, withDeadline } from './webauthn'

const opts = (timeout?: number) => ({ publicKey: { challenge: 'abc', ...(timeout === undefined ? {} : { timeout }) } })

describe('withDeadline', () => {
  it('cuts the browser timeout to what is left of the challenge', () => {
    // Fetched 90 s ago: 30 s left, less a 5 s margin.
    expect(withDeadline(opts(CHALLENGE_MS), 0, 90_000).publicKey.timeout).toBe(25_000)
  })

  it('keeps a shorter timeout from the server', () => {
    expect(withDeadline(opts(10_000), 0, 1_000).publicKey.timeout).toBe(10_000)
  })

  it('sets one when the server sent none', () => {
    expect(withDeadline(opts(), 0, 0).publicKey.timeout).toBe(CHALLENGE_MS - 5_000)
  })

  it('never goes below a second, and leaves the rest alone', () => {
    const o = opts(CHALLENGE_MS)
    const out = withDeadline(o, 0, 10 * CHALLENGE_MS)
    expect(out.publicKey.timeout).toBe(1_000)
    expect(out.publicKey.challenge).toBe('abc')
    expect(o.publicKey.timeout).toBe(CHALLENGE_MS)
  })
})
