import { expect, test, type Page } from '@playwright/test'

// The app lock's passkeys, with Chromium's virtual authenticator standing in
// for a phone's fingerprint reader. Needs PUBLIC_URL=http://localhost:<port>
// (compose.yaml) and a localhost baseURL.

const password = process.env.NVR_PASSWORD ?? ''

test.describe.configure({ mode: 'serial' })

/** A platform authenticator that always passes the fingerprint check. */
async function fingerprint(page: Page) {
  const cdp = await page.context().newCDPSession(page)
  await cdp.send('WebAuthn.enable')
  const { authenticatorId } = await cdp.send('WebAuthn.addVirtualAuthenticator', {
    options: { protocol: 'ctap2', transport: 'internal', hasResidentKey: true, hasUserVerification: true, isUserVerified: true, automaticPresenceSimulation: true },
  })
  return { cdp, authenticatorId }
}

async function signIn(page: Page) {
  await page.goto('/')
  await page.locator('#signin-password').fill(password)
  await page.getByRole('button', { name: 'Sign in' }).click()
  await expect(page.getByRole('group', { name: 'Camera' })).toBeVisible()
}

test('adds and removes a passkey in Settings', async ({ page }) => {
  expect(password, 'NVR_PASSWORD from the server log').not.toBe('')
  const { cdp, authenticatorId } = await fingerprint(page)
  await signIn(page)
  await page.goto('/#/settings')

  const lock = page.getByRole('region', { name: 'App lock' })
  // Signing in with the password is proof for five minutes, so no "confirm it's you" yet.
  await lock.locator('#passkey-name').fill('Test phone')
  await lock.getByRole('button', { name: 'Set up fingerprint unlock' }).click()
  await expect(lock.getByRole('status')).toContainText('Passkey added')
  const keys = lock.getByRole('list', { name: 'Passkeys' })
  await expect(keys.getByRole('listitem')).toHaveCount(1)
  await expect(keys).toContainText('Test phone')
  expect((await cdp.send('WebAuthn.getCredentials', { authenticatorId })).credentials).toHaveLength(1)

  page.once('dialog', (d) => void d.accept())
  await keys.getByRole('button', { name: 'Remove Test phone' }).click()
  await expect(lock.getByRole('status')).toContainText('Removed')
  await expect(keys).toHaveCount(0)
})

/** Pretends the app went off screen (or came back), as switching apps on a phone does. */
async function setVisibility(page: Page, state: 'hidden' | 'visible') {
  await page.evaluate((s) => {
    Object.defineProperty(document, 'visibilityState', { configurable: true, get: () => s })
    document.dispatchEvent(new Event('visibilitychange'))
  }, state)
}

test('locks, drops the player, and unlocks back to the same place', async ({ page }) => {
  await fingerprint(page)
  await signIn(page)

  // A place in the timeline: Front Door's clip. The URL keeps it (synced every 2 s).
  const cams = page.getByRole('group', { name: 'Camera' })
  await cams.getByRole('button', { name: 'Front Door' }).click()
  await expect(cams.getByRole('button', { name: 'Front Door' })).toHaveAttribute('aria-pressed', 'true')
  await expect.poll(() => new URL(page.url()).searchParams.get('t'), { timeout: 5_000 }).not.toBeNull()
  const place = new URL(page.url()).searchParams

  // Settings: a passkey, then a 1 minute lock time.
  await page.evaluate(() => (location.hash = '#/settings'))
  const lock = page.getByRole('region', { name: 'App lock' })
  await lock.getByRole('button', { name: 'Set up fingerprint unlock' }).click()
  await expect(lock.getByRole('status')).toContainText('Passkey added')
  await lock.locator('#lock-minutes').selectOption('1')
  await expect(lock.getByRole('status')).toContainText('1 minute')
  // Start from what the server says (lock on, 1 minute), as the next visit would.
  await page.reload()
  await expect(lock.getByRole('button', { name: 'Lock now' })).toBeVisible()
  await expect(lock.locator('#lock-minutes')).toHaveValue('1')

  // Hidden for a moment: covered at once, uncovered straight away on return.
  await setVisibility(page, 'hidden')
  await expect(page.locator('[data-lock-cover]')).toBeVisible()
  await setVisibility(page, 'visible')
  await expect(page.locator('[data-lock-cover]')).toHaveCount(0)

  // Lock now: only the Unlock screen, no player, and the API refuses everything.
  await lock.getByRole('button', { name: 'Lock now' }).click()
  await expect(page.getByRole('heading', { name: 'Locked' })).toBeVisible()
  await expect(page.locator('video')).toHaveCount(0)
  await expect(page.locator('img')).toHaveCount(0)
  const res = await page.evaluate(async () => {
    const r = await fetch('/api/cameras')
    return { status: r.status, body: await r.json() }
  })
  expect(res).toEqual({ status: 401, body: { code: 'locked', error: 'Unlock to continue.' } })

  // The fingerprint unlocks, and the player is back where it was.
  await page.getByRole('button', { name: 'Unlock' }).click()
  await expect(page.getByRole('heading', { name: 'Settings' })).toBeVisible()
  await page.getByRole('link', { name: 'Back to the player' }).click()
  await expect(cams.getByRole('button', { name: 'Front Door' })).toHaveAttribute('aria-pressed', 'true')
  const after = new URL(page.url()).searchParams
  expect([after.get('cam'), after.get('t')]).toEqual([place.get('cam'), place.get('t')])

  // Leave the account without passkeys for the other tests (unlocking was proof).
  await page.evaluate(() => (location.hash = '#/settings'))
  page.once('dialog', (d) => void d.accept())
  await lock.getByRole('list', { name: 'Passkeys' }).getByRole('button', { name: /^Remove/ }).click()
  await expect(lock.getByRole('status')).toContainText('Removed')
})
