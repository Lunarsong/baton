// Playwright test p08 (the polish batch, round 0; audit F11, critique C-11
// and C-22): an error on the signed-out pages looks like one, the kit's
// danger Alert with both sign-in fields marked; a link refused as dead
// replaces its form with the message and a way on; an approval link opened
// while signed out says what waits; and every notice on the approval pages
// is the kit's Alert, not a page-local callout.
import { want } from './support/api'
import { expect, test } from './support/fixtures'

test('a wrong sign-in is a danger Alert, and both fields are marked', async ({ page, lead }) => {
  void lead
  await page.goto('/login')
  await page.getByLabel('Handle').fill('lead')
  await page.getByLabel('Password').fill('not the password at all')
  await page.getByRole('button', { name: 'Sign in' }).click()
  const error = page.getByTestId('login-error')
  await expect(error).toHaveText('Wrong handle or password.')
  await expect(error).toHaveAttribute('role', 'alert')
  await expect(error).toHaveAttribute('data-tone', 'danger')
  await expect(error.locator('svg')).toHaveCount(1)
  await expect(page.getByLabel('Handle')).toHaveAttribute('aria-invalid', 'true')
  await expect(page.getByLabel('Password')).toHaveAttribute('aria-invalid', 'true')
})

test('a spent invitation link shows its message in place of the form, with a way on', async ({ page, lead }) => {
  // A real invitation, accepted once, then opened again: refused as no longer valid (401), as in 18-accounts.
  const created = want(await lead.web.call('POST', '/v1/people', { handle: 'dev-9' }), 201, 'person.create')
  const link = '/invite#' + String(created.invitation_link).split('#')[1]
  const accept = async () => {
    await page.goto(link)
    await page.getByLabel('New password', { exact: true }).fill('a long enough password 1')
    await page.getByLabel('New password again').fill('a long enough password 1')
    await page.getByRole('button', { name: 'Set password and sign in' }).click()
  }
  await accept()
  await expect(page).toHaveURL(/\/$/)
  // Opened again signed out: signed in, the sign-in page sends the person
  // on to their page.
  await page.context().clearCookies()
  await accept()
  const dead = page.getByTestId('link-dead')
  await expect(dead).toContainText('This link is no longer valid.')
  await expect(dead).toContainText('Ask an operator for a new link.')
  await expect(dead).toHaveAttribute('role', 'alert')
  await expect(page.getByRole('button', { name: 'Set password and sign in' })).toHaveCount(0)
  await expect(page.getByLabel('New password', { exact: true })).toHaveCount(0)
  await page.getByRole('link', { name: 'Sign in' }).click()
  await expect(page).toHaveURL(/\/login/)
})

test('an approval link opened while signed out says what waits (C-22)', async ({ page, lead }) => {
  void lead
  await page.goto('/approve?code=BCDF-GHJK')
  await expect(page).toHaveURL(/\/login\?next=/)
  await expect(page.getByTestId('login-next')).toHaveText('Sign in to approve the connection waiting with code BCDF-GHJK. A request lasts 10 minutes.')
  await expect(page.getByTestId('login-ended')).toHaveCount(0)
})

test('the code page’s notice and a refusal use the kit Alert @desktop', async ({ leadPage: page }) => {
  await page.goto('/approve')
  await page.getByTestId('approve-code').fill('BCDF-GHJK')
  await page.getByTestId('approve-code-go').click()
  const unknown = page.getByTestId('code-unknown')
  await expect(unknown).toContainText('No request you can approve has the code BCDF-GHJK.')
  await expect(unknown).toHaveAttribute('data-tone', 'neutral')
  await expect(unknown.locator('svg')).toHaveCount(1)
  // A refusal (ProblemNotice) is the danger Alert, with its code kept for reports.
  const board = (u: URL) => u.pathname === '/v1/workspaces/PA/board'
  await page.route(board, (route) =>
    route.fulfill({ status: 503, contentType: 'application/problem+json', body: JSON.stringify({ type: 'about:blank', title: 'Unavailable', status: 503, code: 'unavailable', detail: 'The server could not answer just now.', fix: 'Try again in a moment.', retryable: true }) }),
  )
  await page.goto('/w/PA/board')
  const refusal = page.getByTestId('error-state').getByRole('alert')
  await expect(refusal).toHaveAttribute('data-tone', 'danger')
  await expect(refusal).toHaveAttribute('data-code', 'unavailable')
  await expect(refusal).toContainText('The server could not answer just now.')
  await page.unroute(board)
})
