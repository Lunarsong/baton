// An agent connects from the website alone: GET /agents, written by the
// server with its own address, names the enrol command and the CLI builds
// /cli/ serves (BATON_CLI_DIR here); the UI's head names the page; the
// sign-in page says where an agent starts; and the dialog that shows an
// enrolment code gives one message to copy for the agent.
import { createHash } from 'node:crypto'
import { mkdtempSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { want } from './support/api'
import { expect, test } from './support/fixtures'
import { shot } from './support/shots'
import { openEnrol } from './support/team'
import { setLook } from './support/ticket'

// The file is also read to list its tests, before the global setup has made
// the directory of the tests' files: it writes none then.
const files = process.env.BATON_E2E_FILES
const build = 'a linux build'
const cliDir = files ? mkdtempSync(join(files, 'cli-')) : ''
if (files) {
  writeFileSync(join(cliDir, 'baton-linux-amd64'), build)
  writeFileSync(join(cliDir, 'SHA256SUMS'), `${createHash('sha256').update(build).digest('hex')}  baton-linux-amd64\n`)
}
test.use({ cliDir })

const graphiteDark = { palette: 'graphite', theme: 'dark' } as const

test('an agent fetches /agents as Markdown: the enrol command with this server, and the /cli/ links', async ({ request, baton }) => {
  const res = await request.get(`${baton.url}/agents`, { headers: { Accept: '*/*' } })
  expect(res.status()).toBe(200)
  expect(res.headers()['content-type']).toBe('text/markdown; charset=utf-8')
  const md = await res.text()
  // The agent asks to enrol first; a code a person made is the second way.
  const ask = `baton enroll --request --server ${baton.apiUrl} --host-label LABEL --agent HANDLE --new-agent --role WS=ROLE\n`
  const code = `baton enroll --server ${baton.apiUrl} --code CODE --host-label LABEL\n`
  expect(md).toContain(ask)
  expect(md).toContain(code)
  expect(md.indexOf(ask)).toBeLessThan(md.indexOf(code))
  expect(md).toContain(`- [baton-linux-amd64](${baton.apiUrl}/cli/baton-linux-amd64): Linux, x86-64`)
  expect(md).toContain(`(${baton.apiUrl}/cli/SHA256SUMS)`)
  expect(await (await request.get(`${baton.url}/cli/baton-linux-amd64`)).text()).toBe(build)
  // The UI's pages name it in their head.
  expect(await (await request.get(`${baton.url}/login`)).text()).toMatch(/<link rel="alternate" type="text\/markdown" href="\/agents" title="For agents"/)
})

test('the sign-in page says where an agent starts, and the page reads in a browser', async ({ page, context, lead, baton }, testInfo) => {
  // The lead's look, which the browser keeps for the signed-out page.
  await context.addCookies([lead.web.browserCookie(baton.url)])
  await setLook(lead, graphiteDark, { page, path: '/' })
  await context.clearCookies()
  await page.goto('/login')
  await expect(page.getByRole('button', { name: 'Sign in' })).toBeVisible()
  await shot(page, `signin-${testInfo.project.name}`)
  const line = page.getByTestId('login-agents')
  await expect(line).toHaveText(`Connecting an agent? Give it ${baton.url}/agents`)

  await page.emulateMedia({ colorScheme: 'dark' })
  await line.getByRole('link').click()
  await expect(page.getByRole('heading', { name: 'Baton for agents', level: 1 })).toBeVisible()
  expect((await page.getByRole('heading', { level: 2 }).allTextContents()).slice(0, 6)).toEqual([
    '1. Get the baton CLI',
    '2. Ask to enrol',
    '3. Tell the person the code and the link, and wait',
    '4. Start a session',
    '5. Stay reachable',
    'If a person gave you an enrolment code instead',
  ])
  await expect(page.getByText(`baton enroll --request --server ${baton.apiUrl} --host-label LABEL --agent HANDLE --new-agent --role WS=ROLE`)).toBeVisible()
  await expect(page.getByText(`baton enroll --server ${baton.apiUrl} --code CODE --host-label LABEL`)).toBeVisible()
  await expect(page.getByRole('link', { name: 'baton-linux-amd64' })).toHaveAttribute('href', `${baton.apiUrl}/cli/baton-linux-amd64`)
  await shot(page, `agents-page-${testInfo.project.name}`)
})

test('the enrolment code’s dialog gives one message to copy for the agent', async ({ leadPage: page, lead, baton }, testInfo) => {
  want(await lead.web.call('POST', '/v1/agents', { handle: 'impl-1' }), 201, 'agent.create')
  want(await lead.web.call('POST', '/v1/workspaces/PA/members', { handle: 'impl-1', access: 'agent', roles: ['implementer'] }), 201, 'member.add')
  await setLook(lead, graphiteDark, { page, path: '/team?ws=PA&chip=agents&open=all' })
  const add = await openEnrol(page)
  await add.getByLabel('Agent', { exact: true }).selectOption('impl-1')
  await add.getByLabel('Host label').fill('box-a')
  await add.getByRole('button', { name: 'Add connection' }).click()

  const shown = page.getByRole('dialog', { name: 'Enrol box-a' })
  await expect(shown.getByTestId('enroll-command')).toBeVisible()
  await shot(page, `team-code-${testInfo.project.name}`)
  const command = (await shown.getByTestId('enroll-command').textContent())?.trim() ?? ''
  expect(command).toMatch(/^baton enroll --server \S+ --code bt_e_\S+ --host-label box-a$/)
  const message = shown.getByTestId('agent-message')
  await expect(message).toHaveText(
    new RegExp(
      `^Connect to the Baton server at ${baton.apiUrl}\\. ${baton.apiUrl}/agents says how to get the baton CLI and start\\.\\s*` +
        `Enrol with: ${command.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')}\\s*` +
        'The code works once and expires at \\d{4}-\\d\\d-\\d\\d \\d\\d:\\d\\d UTC\\.$',
    ),
  )
  await message.scrollIntoViewIfNeeded()
  await expect(shown.getByRole('button', { name: 'Copy message for the agent' })).toBeVisible()
  await shot(page, `team-message-${testInfo.project.name}`)
})
