// A route handler that fetches a server answer and rewrites it (BAT-115).
// The Dashboard refreshes itself, so a request can still be in flight when a
// test moves on and its page or context closes. Its answer is then gone:
// closing a context ends a fetch in flight ("Request context disposed")
// and disposes the answers fetched for it ("Response has been disposed"),
// a test's end ends one too ("Test ended"), and a closed page takes no
// answer. The handler then lets
// the route go instead of failing the test. Any other error still fails
// it, an expect in the edit among them.
import type { APIResponse, Route } from '@playwright/test'

/** A server answer's JSON, as response.json() reads it. */
type Answer = any

const GONE = ['Response has been disposed', 'Request context disposed', 'Target page, context or browser has been closed', 'Test ended']

/** Whether err says the answer, or the page it was for, is gone. */
export function answerGone(err: unknown): boolean {
  const message = err instanceof Error ? err.message : String(err)
  return GONE.some((g) => message.includes(g))
}

/**
 * Fetches route's answer, hands its JSON to edit, and fulfils the route with
 * what edit returns or, when it returns nothing, the JSON as edit left it.
 * An answer gone before it is read lets the route go to the next handler
 * (route.fallback); one gone as it is fulfilled ends the handler.
 */
export async function rewrite(route: Route, edit: (json: Answer, response: APIResponse) => unknown, options?: Parameters<Route['fetch']>[0]): Promise<void> {
  let response: APIResponse
  let json: Answer
  try {
    response = await route.fetch(options)
    json = await response.json()
  } catch (err) {
    if (!answerGone(err)) throw err
    return route.fallback().catch((e: unknown) => {
      if (!answerGone(e)) throw e
    })
  }
  const out = (await edit(json, response)) ?? json
  try {
    await route.fulfill({ response, json: out })
  } catch (err) {
    if (!answerGone(err)) throw err
  }
}
