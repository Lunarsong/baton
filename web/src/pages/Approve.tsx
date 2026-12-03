// /approve (slice 2b follow-up plan, section 6; ruling R53): where a human
// lets a new connection in, as a TV is signed in to an account (RFC 8628).
// The device shows a code and a link; the approver opens /approve, types
// the code (8 letters, case and hyphen ignored), and reads the request's
// card: every field it asked for, the server's facts, a tick for each
// warning, and the controls that narrow what is granted. Approve and Deny
// go through 2b's Send bar with its 10-second undo. Then the page waits
// for the device to pick its token up: "Waiting for box-k… collected
// 10:41:07".
//
// Opened from the device's link (verification_uri_complete), the code is
// kept through signing in (RequireSession's ?next=), and needs a tick
// that the device shows it rather than retyping (ruling 4). /approve/:id,
// from the Approve tab on /decide, asks for the code on the card.
import { useEffect, useState, type FormEvent } from 'react'
import { Link, useNavigate, useParams, useSearchParams } from 'react-router'
import { ApiError } from '../api/client'
import { Page } from '../components/Page'
import type { EnrolmentRequestView } from '../api/types'
import { ProblemNotice } from '../components/ProblemNotice'
import { codeProblem, normalizeCode, requestState } from '../lib/approvals'
import { useNow } from '../lib/hooks'
import { useSubmit } from '../lib/useSubmit'
import { Alert } from '../ui/Alert'
import { Button } from '../ui/Button'
import { ErrorState } from '../ui/ErrorState'
import { Loading } from '../ui/Spinner'
import { TextField } from '../ui/TextField'
import { firstRequestDraft, requestDone, RequestFlow, useApprover, type After } from './approve/Flow'
import { ApproveNext } from './approve/Next'
import { requestTitle, type CodeFrom, type RequestDraft } from './approve/RequestCard'
import { findByCode, getRequest } from './approve/requests'
import s from './approve/Approve.module.css'
import d from './decide/Decide.module.css'
import { setTitle } from '../lib/title'
import { decisionsHref } from '../lib/dashboard'

export function ApprovePage() {
  const { id } = useParams()
  const [params] = useSearchParams()
  const linkCode = params.get('code') ?? ''
  const navigate = useNavigate()
  const who = useApprover()
  const now = useNow(1_000)
  const [typed, setTyped] = useState(linkCode ? normalizeCode(linkCode) || linkCode : '')
  const [view, setView] = useState<EnrolmentRequestView>()
  const [draft, setDraft] = useState<RequestDraft>()
  const [after, setAfter] = useState<After>()

  useEffect(() => {
    setTitle('Approve a connection · Baton')
  }, [])

  const show = (v: EnrolmentRequestView, code: string, from: CodeFrom) => {
    setView(v)
    setDraft(firstRequestDraft(v, who, code, from))
    setAfter(undefined)
  }

  // A code typed on the page, or come with the link.
  const lookup = useSubmit(async (code: string, from: CodeFrom) => {
    const norm = normalizeCode(code)
    if (!norm) return
    const v = await findByCode(norm)
    if (!v) throw new ApiError({ type: 'urn:baton:problem:not_found', title: 'Not found', status: 404, code: 'not_found', detail: '', fix: '', retryable: false })
    show(v, norm, from)
  })

  // /approve/:id: the request by its id; the code is typed on the card.
  const byId = useSubmit(async (rid: string) => {
    show(await getRequest(rid), '', 'card')
  })

  useEffect(() => {
    if (id) void byId.run(id)
    else if (linkCode && normalizeCode(linkCode)) void lookup.run(linkCode, 'link')
    // Once per page: the link's code, or the id.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [id])

  const onCode = (e: FormEvent) => {
    e.preventDefault()
    void lookup.run(typed, 'entry')
  }

  const reset = () => {
    setView(undefined)
    setDraft(undefined)
    setAfter(undefined)
    setTyped('')
    lookup.setError(undefined)
    if (id || linkCode) navigate('/approve', { replace: true })
  }

  if (id && !view) {
    return (
      <Page testid="approve-page" title="Approve a connection" width={1000}>
        {byId.error ? (
          <ErrorState
            error={byId.error}
            what="This connection request"
            title="The request could not be read."
            onRetry={() => byId.run(id)}
            links={<Link to={decisionsHref('?tab=approve')}>The Approve tab</Link>}
            notHereText="It may have expired (a request lasts 10 minutes), been approved or denied already, or ask for a workspace you don’t administer."
          />
        ) : (
          <Loading what="Loading the request" />
        )}
      </Page>
    )
  }

  if (!view || !draft) {
    const problem = typed ? codeProblem(typed) : ''
    const err = lookup.error instanceof ApiError ? lookup.error.problem : undefined
    return (
      <Page testid="approve-page" data={{ phase: 'code' }} title="Approve a connection" width={1000}>
        <p className={s.lead}>An agent asking to connect shows a code of 8 letters. Type it as the device shows it: this page then shows everything it asks for, and nothing is granted until you approve.</p>
        <form className={s.codeForm} onSubmit={onCode} noValidate>
          <TextField
            label="Code shown on the device"
            className={s.codeField}
            value={typed}
            onChange={(e) => {
              setTyped(e.target.value)
              lookup.setError(undefined)
            }}
            autoComplete="off"
            autoCapitalize="characters"
            spellCheck={false}
            autoFocus={!linkCode}
            placeholder="XXXX-XXXX"
            error={typed.replace(/[\s-]/g, '').length >= 8 ? problem || undefined : undefined}
            hint="Letters only; case and hyphens do not matter."
            data-testid="approve-code"
          />
          <Button type="submit" variant="primary" busy={lookup.busy} disabled={!normalizeCode(typed)} data-testid="approve-code-go">
            Continue
          </Button>
        </form>
        {err?.status === 404 ? (
          // True whether the code is unknown or names a request this person
          // may not see, and it reveals neither (the server hides which).
          <Alert tone="neutral" role="alert" testid="code-unknown">
            No request you can approve has the code <span className={s.code}>{normalizeCode(typed) || typed}</span>. It may have expired (a code lasts 10 minutes and is used once), or it asks for a workspace you don’t administer: check the device, or ask an admin of that workspace.
          </Alert>
        ) : err?.code === 'rate_limited' ? (
          <Alert tone="warning" role="alert" testid="code-throttled">
            Too many codes that matched nothing. Try again in {Math.max(1, Math.ceil((err.retry_after_ms ?? 1000) / 1000))} s.
          </Alert>
        ) : (
          <ProblemNotice error={lookup.error} />
        )}
      </Page>
    )
  }

  const state = requestState(view, now)

  return (
    <Page
      testid="approve-page"
      // decision.html's frame, 1,000 pixels, as Decide's.
      width={1000}
      data={{ phase: after ? after.kind : state }}
      crumbs={[{ label: 'Dashboard', to: decisionsHref() }, { label: 'Approve', to: decisionsHref('?tab=approve') }, { label: view.host_label }]}
      crumbsTestid="approve-crumbs"
      // The request itself is the page's h1, in the row's words (R1-10, R1-43),
      // in a decision's question's role (decision.html's .d-head h1); on a
      // phone its actions go under it, as an item page's (R3-05).
      title={requestTitle(view, state)}
      titleClassName={d.pageTitle}
      item
      docTitle="Approve a connection"
    >
      <RequestFlow key={view.id} view={view} setView={setView} draft={draft} setDraft={setDraft} after={after} setAfter={setAfter} now={now} />
      {/* Once done: the next item waiting, or back to Decide, and, after a
          collection, the new agent on Team (round 2, R2-78). */}
      {requestDone(view, after, now) && <ApproveNext current={view.id} now={now} />}
      {view.collected_at && (view.workspaces ?? [])[0] && (
        <p className={s.after}>
          <Link to={`/team?ws=${encodeURIComponent((view.workspaces ?? [])[0].workspace)}`} data-testid="approve-team-link">
            {view.agent} on Team
          </Link>
        </p>
      )}
      <p className={s.after}>
        <Button variant="ghost" onClick={reset} data-testid="approve-another">
          {after || state !== 'pending' ? 'Approve another connection' : draft.codeFrom === 'card' ? 'Type a code instead' : 'Use another code'}
        </Button>
      </p>
    </Page>
  )
}
