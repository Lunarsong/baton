// The message a person copies for an agent from the enrolment code's dialog.
import { describe, expect, it } from 'vitest'
import { agentMessage, agentsURL, enrolServer, utcMinute } from './agentMessage'

describe('agentMessage', () => {
  const cmd = 'baton enroll --server https://baton.example.org --code bt_e_abc --host-label box-a'
  const at = Date.UTC(2026, 10, 11, 14, 32, 59)

  it('names the page for agents, the command with its code, and the expiry in UTC', () => {
    expect(agentMessage(cmd, at, 'http://localhost:8080')).toBe(
      'Connect to the Baton server at https://baton.example.org. https://baton.example.org/agents says how to get the baton CLI and start.\n' +
        `Enrol with: ${cmd}\n` +
        'The code works once and expires at 2026-11-11 14:32 UTC.',
    )
  })

  it('takes the server from the command, else the page', () => {
    expect(enrolServer(cmd, 'http://localhost:8080')).toBe('https://baton.example.org')
    expect(enrolServer('baton enroll --code x', 'http://localhost:8080/')).toBe('http://localhost:8080')
    expect(agentsURL('http://localhost:8080/')).toBe('http://localhost:8080/agents')
    expect(utcMinute(Date.UTC(2026, 0, 2, 3, 4))).toBe('2026-01-02 03:04 UTC')
  })
})
