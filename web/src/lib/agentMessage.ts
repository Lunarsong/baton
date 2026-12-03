// What a person gives an agent to connect it: the server's page for agents
// (GET /agents, which the server writes with its own address and its CLI
// builds), the enrol command with its code, and when the code expires.

/** The server an enrol command names with --server, or the page's own origin. */
export function enrolServer(command: string, origin: string): string {
  const m = /--server\s+(\S+)/.exec(command)
  return (m ? m[1] : origin).replace(/\/+$/, '')
}

/** The address of the server's page for agents. */
export function agentsURL(server: string): string {
  return `${server.replace(/\/+$/, '')}/agents`
}

/** A time in UTC, to the minute, as an agent anywhere reads it. */
export function utcMinute(ms: number): string {
  return `${new Date(ms).toISOString().slice(0, 16).replace('T', ' ')} UTC`
}

/** The one message for the agent: where to start, the command with the code, and the code's expiry. */
export function agentMessage(command: string, expiresAt: number, origin: string): string {
  const server = enrolServer(command, origin)
  return [
    `Connect to the Baton server at ${server}. ${agentsURL(server)} says how to get the baton CLI and start.`,
    `Enrol with: ${command}`,
    `The code works once and expires at ${utcMinute(expiresAt)}.`,
  ].join('\n')
}
