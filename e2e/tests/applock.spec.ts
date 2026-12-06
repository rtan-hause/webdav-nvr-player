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
