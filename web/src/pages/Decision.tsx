// A decision's own page (/d/:key; slice 2b plan, section 6): the card when
// the viewer may answer, ratify or override it; every answer with the
// answerer's full identity (a delegate's final shown as a resolved
// delegation); the chain of decisions it supersedes or that supersede it;
// the tickets it blocks; and Ratify, Override, Reclassify, Withdraw, Amend,
// Reopen and "Raise a later decision", each offered only to those allowed.
// It stays live: another's change marks the card and reads it again.
import { agentsOwn, OWN_ENDS, ownConfirms, ownDecision, ownLead } from '../lib/ownRecords'
import { Fragment, useCallback, useEffect, useRef, useState } from 'react'
import { Link, useLocation, useNavigate, useParams, useSearchParams } from 'react-router'
import { decisionKeys, useConfig, useDecision, useDecisionList, useMembers } from '../api/queries'
import type { DecisionView, FeedEvent } from '../api/types'
import { invalidate } from '../api/useApi'
import { KeyText } from '../components/KeyText'
import { LookFirst } from '../components/LookFirst'
import { Markdown } from '../components/Markdown'
import { linksNotIn, addresseeText, cutText, decisionActions, defaultNote, defaultText, delegationText, draftSummary, draftUntouched, humanOnlyKind, kindsOf, liveMark, newDraft, nextWaiting, purposeOf, sendingWhat, whenText, whoAnswersText, wsOfDecision, type Purpose } from '../lib/decisions'
import { actorLine, actorShort, dateTime } from '../lib/format'
import { useNow, usePhone } from '../lib/hooks'
import { useShortcuts } from '../lib/shortcuts'
import { Page } from '../components/Page'
import { Star } from '../icons'
import { useSession } from '../session'
import { Badge } from '../ui/Badge'
import { Alert } from '../ui/Alert'
import { Button, ButtonLink } from '../ui/Button'
import { ErrorState } from '../ui/ErrorState'
import { useToast } from '../ui/Toast'
import { AnswerQuote, optionText, StateBadge } from './decide/Answer'
import { ChoiceLine, contextOpener, DecisionCard, LeanBar, useLeaning } from './decide/DecisionCard'
import { AmendDialog, ReclassifyDialog, ReopenDialog, WithdrawDialog } from './decide/DecisionDialogs'
import { SendBar } from './decide/SendBar'
import { SharePanel } from './decide/SharePanel'
import { decisionWeighIn, mayShareDecision, shareChoices } from '../lib/share'
import { api, call } from '../api/client'
import { cardKey, keptMode, useSingleCard } from './decide/useCard'
import { useDecisionFeed, useDelegates, useViewer } from './decide/live'
import { DecisionEvidence } from './decide/Evidence'
import s from './decide/Decide.module.css'
import { Fold } from '../ui/Fold'
import { Key } from '../ui/Key'
import { NextStep } from '../ui/NextStep'
import { plainTable } from '../ui/Table'
import { useDecisionPictures } from './decide/Pictures'
import { PictureStrip } from '../ui/PictureStrip'
import { decisionsHref } from '../lib/dashboard'
import { leaveThen } from '../lib/drafts'

export function DecisionPage() {
  const { key = '' } = useParams()
  return <DecisionPageFor key={key} decisionKey={key} />
}

type Dialog = 'reclassify' | 'withdraw' | 'amend' | 'reopen' | undefined

function DecisionPageFor({ decisionKey: key }: { decisionKey: string }) {
  const ws = wsOfDecision(key)
  const got = useDecision(key)
  const config = useConfig(ws)
  const kinds = kindsOf(config.data?.config)
  const viewer = useViewer(ws)
  const delegates = useDelegates(ws)
  const now = useNow(15_000)
  const toast = useToast()
  const navigate = useNavigate()
  const { me } = useSession()
  const [dialog, setDialog] = useState<Dialog>()
  const [overriding, setOverriding] = useState(() => keptMode(key) === 'override')
  // The Share panel (R406 part 4), and a weigh-in's leaning as sent.
  const [sharing, setSharing] = useState(false)
  // Decide's query, when the page was opened from its list (R3-23).
  const from = (useLocation().state as { from?: string } | null)?.from || undefined
  const d = got.data?.decision
  const lastBlock = useRef<string | undefined>(undefined)
  if (d && (d.blocks ?? []).length) lastBlock.current = (d.blocks ?? [])[0]
  const actions = d ? decisionActions(d, viewer, kinds) : undefined
  const purpose = cardPurpose(d, viewer.handle, viewer.roles, actions?.ratify ?? false)
  // An agent decided it without asking (BAT-185): confirmed or changed, and
  // nothing waits on it.
  const own = !!d && ownDecision(d)
  // Asked only to weigh in: the card is a leaning (pair-2-weigh).
  const weighIn = d ? decisionWeighIn(d, viewer) : undefined
  const shareMembers = useMembers(d && mayShareDecision(d, viewer) ? wsOfDecision(d.key) : undefined)
  const wantCard = !!d && !!actions && (overriding || !!weighIn || (purpose === 'ratify' ? actions.ratify : purpose === 'final' ? true : actions.answer))
  const card = useSingleCard(d, overriding ? 'answer' : purpose, () => setOverriding(false))
  // A weigh-in's leaning (R406 part 4; BAT-209): the saved one shown with
  // Change, Send waiting for a change; Cmd or Ctrl+Enter in the card sends
  // it, never an answer. An option with its line, or Other's words alone (R422).
  const lean = useLeaning(d, card, viewer.handle, weighIn?.by ?? '', () => reread(), !!weighIn)
  // The viewer's own request to someone else: it leads with who it waits
  // on, and answering it oneself is a choice (round 1, R1-48).
  const [answerSelf, setAnswerSelf] = useState(() => keptMode(key) !== undefined)
  const addressedToViewer = !!d && (d.addressee === viewer.handle || d.addressee === 'any_human' || (d.addressee.startsWith('role:') && viewer.roles.includes(d.addressee.slice(5))))
  const ownAsk = !!d && d.raised.by.handle === viewer.handle && (d.state === 'open' || d.state === 'delegated') && !addressedToViewer && !overriding
  // After a Send the card stays, saying what became of it, though the
  // decision it answered is no longer the viewer's to answer; so does a
  // card the feed marked, until it is read again.
  const showCard = (wantCard && (!ownAsk || answerSelf)) || card.state.ack !== undefined || card.state.outcome !== undefined || card.state.mark !== undefined
  // Sent: the card says what was done, with no Send bar under it.
  const cardSent = card.state.ack !== undefined && card.state.outcome === undefined
  // The queue, for the next decision after a send: the app bar's own read.
  const queue = useDecisionList({ waiting_on: 'me', limit: 50 })
  // News the feed brought while the card held no draft (round 1, R1-49).
  const [news, setNews] = useState('')
  // ?act=reclassify opens Change kind… once the decision is read and the
  // viewer may change it (the Dashboard's Check: an agent's answer, Reclassify…).
  const [params, setParams] = useSearchParams()
  const act = params.get('act')
  useEffect(() => {
    if (act !== 'reclassify' || !actions) return
    if (actions.reclassify) setDialog('reclassify')
    setParams(
      (ps) => {
        ps.delete('act')
        return ps
      },
      { replace: true },
    )
  }, [act, actions, setParams])

  // Override puts the card into override mode.
  useEffect(() => {
    if (overriding && d && card.state.draft.mode !== 'override') card.setState({ draft: { ...newDraft(d), mode: 'override' } })
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [overriding])

  const onEvents = useCallback(
    (_: string, es: FeedEvent[]) => {
      const mine = es.filter((e) => e.object === key)
      if (mine.length === 0) return
      const marked = mine.find((e) => liveMark(e, key, me?.sessionId))
      const mark = marked ? liveMark(marked, key, me?.sessionId) : undefined
      // A Send still in its undo window is stopped: it would answer what the
      // user has not read. A draft is marked, to be read again before it is
      // sent; with no draft, the card is read again in place and the news
      // said quietly: an agent answering as asked is no conflict (R1-49).
      if (mark && marked && !card.state.ack) {
        if (card.waiting || !draftUntouched(card.state.draft)) {
          if (card.waiting) card.undo()
          card.setState({ ...card.state, mark })
        } else {
          const who = actorShort(marked.actor)
          setNews(mark === 'answered' ? `${who} answered just now.` : mark === 'amended' ? `${who} changed it just now; this is the new version.` : `It was closed just now.`)
        }
      }
      void got.reload()
    },
    [key, me?.sessionId, card, got],
  )
  useDecisionFeed(ws ? [ws] : [], onEvents, got.data?.as_of_seq)

  useShortcuts((a) => {
    if (!d || !showCard) return false
    return cardKey(a, card, d.options ?? [], overriding ? 'answer' : purpose, !!actions?.delegate, !!weighIn)
  }, showCard)

  // Failed or loading, the page keeps the loaded page's frame and crumbs (round 2, R2-08).
  if (got.error && !d) return <ErrorState page={key} frame={{ width: 1000, titleClassName: s.pageTitle, crumbs: [{ label: 'Dashboard', to: decisionsHref() }, { label: key }] }} error={got.error} what={key} onRetry={() => got.reload()} />
  if (!d || !actions) return <Page title={key} titleClassName={s.pageTitle} width={1000} crumbs={[{ label: 'Dashboard', to: decisionsHref() }, { label: key }]} loading={`Loading ${key}`} />

  const reread = async () => {
    invalidate(decisionKeys.of(key))
    await got.reload()
    card.clearResult()
  }
  const done = (what: string) => {
    setDialog(undefined)
    toast(what, 'success')
    invalidate(decisionKeys.of(key))
    invalidate((k) => k.startsWith('decision.list:'))
  }

  // The decision's state and markers, in the page's meta row under its
  // question in every state (round 1, R1-10): one success badge for a
  // settled answer, the rest quiet (R1-14, R1-72).
  const stateBadges = (
    <>
      <Key>{d.key}</Key>
      {/* An answer still waiting for its ratification is not drawn as done
          (round 2, R2-36): "answered · waiting for ratification". */}
      <StateBadge state={d.state} testid="decision-state" pending={d.ratification === 'pending'} own={agentsOwn(d)} />
      {d.in_force && (
        <Badge outline title={own ? (d.own_record?.stands_at ? `It applies now and stands unless changed by ${whenText(d.own_record.stands_at, now)}.` : 'It applies now.') : d.ratification === 'pending' && d.ratification_due ? `It applies now and stands unless overridden by ${whenText(d.ratification_due, now)}.` : 'It applies now.'}>
          in force
        </Badge>
      )}
      {/* The ratify card's own "to ratify" already says it is pending. */}
      {d.ratification && d.ratification !== 'pending' && <Badge tone="neutral">{agentsOwn(d) ? (OWN_ENDS[d.ratification] ?? d.ratification) : `ratification ${d.ratification}`}</Badge>}
      {d.reclassified_to && <Badge tone="warning">reclassified to {d.reclassified_to}</Badge>}
      {d.superseded_by && <Badge>superseded by {d.superseded_by}</Badge>}
    </>
  )

  // The ticket it blocked stays in the crumbs once it is answered, so the
  // way back to the ticket that can now move is kept (round 2, R2-38).
  const crumbTicket = (d.blocks ?? [])[0] ?? lastBlock.current
  // What comes after a send: the next decision waiting on the viewer, in
  // the queue's order, or back to Decide (round 1, R1-09).
  // From Decide's list, the next of that list and the way back to it, its
  // tab and filters kept (round 3, R3-23).
  const next = nextWaiting(queue.data?.decisions ?? [], key, now, from)
  const after = next ? (
    <NextStep to={`/d/${next.key}`} state={{ from }} lead="Next: " label={`${next.key} · ${cutText(next.question, next.truncated)}`} testid="next-decision" />
  ) : (
    <ButtonLink to={decisionsHref(from ?? '')} data-testid="back-to-decide">
      Back to Decisions
    </ButtonLink>
  )

  // Override sits beside Ratify in the Send bar when the card ratifies
  // (round 2, R2-37); elsewhere it is one of the page's actions.
  const overrideInBar = showCard && purpose === 'ratify'
  const overrideButton = overriding ? (
    <Button key="override" variant="ghost" onClick={() => setOverriding(false)}>
      {own ? 'Cancel the change' : 'Cancel the override'}
    </Button>
  ) : actions.override ? (
    <Button key="override" onClick={() => setOverriding(true)} data-testid="action-override">
      {own ? 'Change…' : 'Override…'}
    </Button>
  ) : null
  // A button that opens a dialog asking for more ends in "…" (ui/Button's
  // rule). Withdraw is last; on a phone the actions take a row of their own
  // under the question (decision.html at 390).
  const pageActions = [
    mayShareDecision(d, viewer) ? (
      <Button key="share" aria-pressed={sharing} onClick={() => setSharing(!sharing)} data-testid="action-share">
        Share…
      </Button>
    ) : null,
    actions.ratify && purpose !== 'ratify' ? (
      <Button key="ratify" onClick={() => leaveThen(() => navigate(decisionsHref('?tab=ratify')))} data-testid="action-ratify">
        {own ? 'Confirm' : 'Ratify'}
      </Button>
    ) : null,
    !overrideInBar ? overrideButton : null,
    actions.reclassify ? (
      <Button key="reclassify" onClick={() => setDialog('reclassify')} data-testid="action-reclassify">
        Change kind…
      </Button>
    ) : null,
    actions.amend ? (
      <Button key="amend" onClick={() => setDialog('amend')} data-testid="action-amend">
        Amend…
      </Button>
    ) : null,
    actions.reopen ? (
      <Button key="reopen" onClick={() => setDialog('reopen')} data-testid="action-reopen">
        Reopen…
      </Button>
    ) : null,
    actions.raiseLater && ws ? (
      <ButtonLink key="raise" to={`/w/${ws}/decide/new?supersedes=${d.key}`} data-testid="action-raise-later">
        {agentsOwn(d) ? 'Ask instead (replaces this)…' : 'Ask again (replaces this)…'}
      </ButtonLink>
    ) : null,
    actions.withdraw ? (
      <Button key="withdraw" variant="danger" onClick={() => setDialog('withdraw')} data-testid="action-withdraw">
        Withdraw…
      </Button>
    ) : null,
  ].filter(Boolean)

  return (
    <Page
      testid="decision-page"
      data={{ key: d.key, state: d.state }}
      docTitle={`${d.key} ${d.question.slice(0, 60)}`}
      // One way back in every state (audit F23): Decide, the workspace, the
      // ticket it blocks (the one its asker came from; round 1, R1-48), the decision.
      crumbs={[{ label: 'Dashboard', to: decisionsHref() }, ...(ws ? [{ label: ws, to: `/w/${ws}/board` }] : []), ...(crumbTicket ? [{ label: crumbTicket, to: `/t/${crumbTicket}` }] : []), { label: d.key }]}
      crumbsTestid="decision-crumbs"
      title={<span data-testid="decision-question"><KeyText text={d.question} /></span>}
      // The question at decision.html's 24 / 30, in a frame of 1,000 pixels.
      titleClassName={s.pageTitle}
      width={1000}
      // The page's own actions in the header's slot, as every page's are,
      // the same place in every state, Withdraw last (round 2, R2-58); on a
      // phone under the question, which keeps the full width (R3-05).
      actions={pageActions.length ? pageActions : undefined}
      item
    >
      {/* The key and the state under the question and the page's actions
          (decision.html's .d-head .sub), on a phone after the actions. */}
      <div className={s.sub} data-testid="decision-sub">
        {stateBadges}
      </div>
      {/* What you choose between, and who recommends which (R466). */}
      {showCard && d.state === 'open' && (overriding || purpose !== 'ratify') && <ChoiceLine d={d} weighIn={!!weighIn} />}
      {own && !cardSent && (
        <p className={s.newsLine} data-testid="own-lead">
          {ownLead(d, !!actions.ratify, showCard)}
        </p>
      )}
      {viewer.access === 'viewer' && <p className={s.muted} data-testid="viewer-line">You can view {ws}. Viewers can’t move, edit or answer.</p>}
      {d.state === 'moot' && (
        // Why it stopped, and that nobody owes an answer now (audit F20).
        <Alert tone="neutral" role="none" testid="decision-moot" title="Moot: no answer is needed now.">
          <p>Every ticket it blocked was closed, so it stopped waiting. {actions.reopen ? 'Reopen it to ask again; it blocks its open tickets once more.' : 'Its raiser or a human can reopen it to ask again.'}</p>
        </Alert>
      )}
      {/* An agent's answer that arrived while the page was open, with no
          draft to lose: said quietly, the card read again in place (R1-49). */}
      {news && !card.state.mark && (
        <p className={s.newsLine} role="status" data-testid="decision-news">
          {news}
          {purpose === 'ratify' && actions.ratify ? ' It waits for your ratification.' : ''}
        </p>
      )}
      {/* The viewer's own request to someone else leads with who it waits
          on; answering it oneself is a choice behind a secondary (R1-48). */}
      {ownAsk && !answerSelf && (
        <Alert
          tone="neutral"
          role="none"
          testid="decision-own"
          title={`You asked ${addresseeText(d.addressee)} · waiting on ${addresseeText(d.addressee)}`}
          action={
            <Button onClick={() => setAnswerSelf(true)} data-testid="answer-yourself">
              Answer it yourself…
            </Button>
          }
        >
          <p>Amend it to change the question, or withdraw it if it is no longer needed.</p>
        </Alert>
      )}

      {showCard && (
        <DecisionCard
          d={d}
          purpose={overriding ? 'answer' : purpose}
          state={card.state}
          onState={card.setState}
          actions={actions}
          delegates={delegates}
          locked={card.waiting || card.busy || (!!weighIn && (lean.locked || lean.busy))}
          now={now}
          level={2}
          detail
          alone
          docked={!cardSent}
          // The header's state says "waiting for ratification" (round 3, R3-56).
          hideRatifyBadge
          kinds={kinds}
          onReread={() => void reread()}
          weighIn={weighIn ? { by: weighIn.by, onSend: () => void lean.send() } : undefined}
          sharePanel={
            sharing ? (
              <SharePanel
                title={`Share ${d.key}`}
                choices={shareChoices(shareMembers.data?.members ?? [], [d.raised.by.handle ?? '', ...(d.addressees ?? [d.addressee])])}
                levels={[
                  { value: 'weigh_in', name: 'Weigh in', words: 'each leans on an option with a line; you decide' },
                  { value: 'decide', name: 'Decide', words: 'any of them may answer it' },
                ]}
                confirmLevel={viewer.human ? 'decide' : undefined}
                onCancel={() => setSharing(false)}
                onShare={async (to, level, confirm) => {
                  const r = await call(() =>
                    api.POST('/v1/decisions/{key}/share', { params: { path: { key: d.key } }, body: { expected_version: d.version, to, level: level as 'decide' | 'weigh_in', confirm: confirm || undefined, idempotency_key: `share:${d.key}:${d.version}:${level}:${to.join(',')}` } }),
                  )
                  setSharing(false)
                  toast(r.added?.length ? `Shared ${d.key} with ${r.added.join(', ')}.` : 'Everyone named is asked already.', 'success')
                  void reread()
                }}
              />
            ) : undefined
          }
          onSendKey={card.send}
          onOverride={() => setOverriding(true)}
          after={after}
        />
      )}
      {/* The Send bar docked under the card, until it is sent. */}
      {/* A weigh-in's bar: the leaning, not an answer (pair-2-weigh). */}
      {showCard && weighIn && <LeanBar lean={lean} />}
      {showCard && !cardSent && !weighIn && (
        <SendBar
          docked
          summary={own && card.state.draft.mode === 'ratify' ? `Confirm what ${d.raised.by.handle ?? 'the agent'} decided.` : draftSummary(card.state.draft, d.options ?? [])}
          sending={sendingWhat(card.state.draft, d.options ?? [])}
          problem={card.problem}
          canSend={card.canSend}
          waiting={card.waiting}
          msLeft={card.msLeft}
          busy={card.busy}
          label={overriding ? (own ? 'Send the change' : 'Override') : purpose === 'ratify' ? (own ? 'Confirm' : 'Ratify') : 'Send'}
          secondary={overrideInBar ? overrideButton : undefined}
          onSend={card.send}
          onUndo={card.undo}
          onSendNow={card.sendNow}
        />
      )}

      {/* No answer yet, or the card already quotes the one answer: no
          section that says nothing or says it twice (round 2, R2-59). */}
      {!((d.answers ?? []).length === 0 && (d.state === 'open' || d.state === 'delegated')) && !(showCard && purpose === 'ratify' && (d.answers ?? []).length <= 1) && <Answers d={d} mayOverride={!!actions?.override} />}
      {!showCard && !agentsOwn(d) && <Request d={d} now={now} />}
      <Chain d={d} />
      <Facts d={d} now={now} kinds={kinds} />

      {dialog === 'reclassify' && <ReclassifyDialog d={d} kinds={kinds} viewer={viewer} onClose={() => setDialog(undefined)} onDone={done} />}
      {dialog === 'withdraw' && <WithdrawDialog d={d} onClose={() => setDialog(undefined)} onDone={done} />}
      {dialog === 'amend' && <AmendDialog d={d} kinds={kinds} onClose={() => setDialog(undefined)} onDone={done} />}
      {dialog === 'reopen' && <ReopenDialog d={d} now={now} onClose={() => setDialog(undefined)} onDone={done} />}
    </Page>
  )
}

/** What the viewer's card is for: a ratification, a delegate's final, or an answer. */
export function cardPurpose(d: DecisionView | undefined, handle: string, roles: string[], ratifies: boolean): Purpose {
  if (!d) return 'answer'
  if (d.ratification === 'pending' && ratifies && d.state !== 'open' && d.state !== 'delegated') return 'ratify'
  if (d.state === 'delegated' && d.delegated_to && (d.delegated_to === handle || (d.delegated_to.startsWith('role:') && roles.includes(d.delegated_to.slice(5))))) return 'final'
  return purposeOf({ state: d.state })
}

/** The answers; a coordinator's answer in force says the viewer may still override it, only to a viewer who may (the page's override action). */
function Answers({ d, mayOverride }: { d: DecisionView; mayOverride: boolean }) {
  const answers = d.answers ?? []
  return (
    <section className={s.section} data-testid="decision-answers">
      <h2 className={s.sectionTitle}>
        {agentsOwn(d) ? 'What was decided' : 'Answers'}
      </h2>
      {answers.length === 0 ? (
        <p className={s.muted}>{d.state === 'moot' ? 'Not answered; it became moot.' : 'No answer yet.'}</p>
      ) : (
        answers.map((a) => (
          <div key={a.id} data-answer={a.id} data-effective={d.effective_answer?.id === a.id ? '' : undefined}>
            {/* The header's badge says it is in force; only its end is said here (R1-72). */}
            {d.effective_answer?.id === a.id && !d.in_force && <p className={s.partLabel}>No longer in force</p>}
            <AnswerQuote a={a} options={d.options} testid="answer" refs={d.refs} record={agentsOwn(d)} />
            {a.coordinator && mayOverride && d.effective_answer?.id === a.id && d.in_force && (
              <p className={s.muted} data-testid="answer-coord-line">
                A coordinator answered in your place. You can still override it, with a reason.
              </p>
            )}
          </div>
        ))
      )}
      {/* The leanings the answer closed (R406 part 4), by name, in the
          decision's history with the answer that closed them. */}
      {answers.length > 0 && (d.leanings ?? []).length > 0 && (
        <div data-testid="answer-leanings">
          <p className={s.partLabel}>Weighed in before the answer</p>
          <ul className={s.leanedList}>
            {(d.leanings ?? []).map((l) => (
              <li key={l.by}>
                <strong>{l.by}</strong> {l.other ? 'suggested something else:' : `leaned ${l.option}`}
                {/* Other's words whole, line breaks kept, folding past four lines behind Show all (R427). */}
                {l.other ? (
                  <Fold what={`${l.by}’s words`} lines={4} className={s.leanerWords} testid="answer-leaning-words">
                    {l.other}
                  </Fold>
                ) : l.line ? (
                  `: “${l.line}”`
                ) : (
                  ''
                )}
              </li>
            ))}
          </ul>
        </div>
      )}
    </section>
  )
}

function Request({ d, now }: { d: DecisionView; now: number }) {
  const opts = d.options ?? []
  // An Explanation column only when an option has one (audit F24).
  const explained = opts.some((o) => o.explanation)
  const phone = usePhone()
  // The options' and looks' pictures stay with the request (R133).
  const pics = useDecisionPictures(d, { answering: false })
  const strip = (key: string) => {
    const ps = pics.pictures.filter((x) => x.place === 'option' && x.option === key)
    return ps.length > 0 ? <PictureStrip pictures={ps} size="sm" label={`Option ${key}’s pictures`} onOpen={(i) => pics.open(`option-${key}-${i}`)} testId="request-pictures" /> : null
  }
  return (
    <section className={s.section} data-testid="decision-request">
      <h2 className={s.sectionTitle}>
        The request
      </h2>
      {/* The context above the options, the Links below them, as the card
          and the picture viewer order them (R416, R467). Each link says
          where it opens (R127 #6), and the evidence its kind, host and
          path's end (#9). */}
      {d.context && (
        <div className={s.requestContext}>
          <Markdown text={d.context} where refs={d.refs} pictureChips pictureSet={d.key} onPicture={contextOpener(pics)} />
        </div>
      )}
      {pics.ui}
      {phone ? (
        // A phone: the options stacked as the card draws them, key and
        // label, the explanation, the muted trade-off, not three columns of
        // 100 pixels each (round 3, R3-71).
        <ol className={s.requestOptions} aria-label="The request's options">
          {opts.map((o) => (
            <li key={o.key}>
              <p className={s.requestOptionHead}>
                <strong>{o.key}</strong> <KeyText text={o.label} />{' '}
                {d.recommendation?.option === o.key && (
                  <Badge outline>
                    <Star size={12} />
                    Recommended
                  </Badge>
                )}
              </p>
              {o.explanation && <p><KeyText text={o.explanation} /></p>}
              {o.trade_off && <p className={s.muted}><KeyText text={o.trade_off} /></p>}
              {strip(o.key)}
            </li>
          ))}
        </ol>
      ) : (
      <div className={s.tableScroll} tabIndex={0} role="region" aria-label="The request's options">
        <table className={`${s.optionsTable} ${plainTable}`}>
          <thead>
            <tr>
              <th scope="col">Option</th>
              {explained && <th scope="col">Explanation</th>}
              <th scope="col">Trade-off</th>
            </tr>
          </thead>
          <tbody>
            {opts.map((o) => (
              <tr key={o.key}>
                <td>
                  <strong>{o.key}</strong> <KeyText text={o.label} /> {d.recommendation?.option === o.key && (
                    <Badge outline>
                      <Star size={12} />
                      Recommended
                    </Badge>
                  )}
                </td>
                {explained && <td>{o.explanation && <KeyText text={o.explanation} />}</td>}
                <td>
                  {o.trade_off && <KeyText text={o.trade_off} />}
                  {strip(o.key)}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      )}
      {/* The Links stay once it is answered (R127), each once (R467). */}
      <LookFirst looks={d.looks} items={linksNotIn(d.looks, d.context ?? '')} decisionKey={d.key} onPage level={3} pictures={(d.looks ?? []).map((_, i) => pics.pictures.find((x) => x.key === `look-${i}`))} onPicture={(i) => pics.open(`look-${i}`)} />
      {d.recommendation?.reason && (
        <p>
          <strong>Why {d.recommendation.option}:</strong> <KeyText text={d.recommendation.reason} />
        </p>
      )}
      {d.default && (d.state === 'open' || d.state === 'delegated') && (
        <p>
          <strong>Default:</strong> {defaultText(optionText(d.default.option, opts), d.default.deadline, d.default.on_deadline, now)}{' '}
          {defaultNote(optionText(d.default.option, opts), d.default.on_deadline, d.on_deadline_sent ?? undefined) && <span className={s.muted}>{defaultNote(optionText(d.default.option, opts), d.default.on_deadline, d.on_deadline_sent ?? undefined)}</span>}
        </p>
      )}
      <DecisionEvidence refs={d.evidence ?? []} files={d.refs} />
    </section>
  )
}

function Chain({ d }: { d: DecisionView }) {
  const items: { key: string; what: string; also?: string[] }[] = []
  if (d.supersedes) items.push({ key: d.supersedes, what: 'supersedes' })
  if (d.superseded_by) items.push({ key: d.superseded_by, what: 'superseded by' })
  if (d.reclassified_to) items.push({ key: d.reclassified_to, what: 'reclassified to' })
  // An agent's record says no more than that it is not about them, which a
  // person who was asked one may check: one line however many, since an
  // agent that decides often names each on its ticket.
  const [first, ...also] = d.unrelated_to ?? []
  if (first && agentsOwn(d)) items.push({ key: first, what: `${d.raised.by.handle ?? 'Its agent'} says it is not about`, also })
  else for (const u of d.unrelated_to ?? []) items.push({ key: u, what: 'leaves in force' })
  // Only when another decision is related; what it blocks is the card's
  // (round 2, R2-59; audit F23).
  if (items.length === 0) return null
  const title = items.every((x) => x.what === 'supersedes') ? 'Replaces' : items.every((x) => x.what === 'superseded by') ? 'Replaced by' : 'Related decisions'
  return (
    <section className={s.section} data-testid="decision-chain">
      <h2 className={s.sectionTitle}>
        {title}
      </h2>
      <ul className={s.chain}>
        {items.map((x) => (
          <li key={x.what + x.key} className={x.also?.length ? s.chainMany : undefined}>
            {x.what === 'supersedes' ? 'replaces' : x.what === 'superseded by' ? 'replaced by' : x.what} <Link to={`/d/${x.key}`}>{x.key}</Link>
            {x.also?.map((k) => (
              <Fragment key={k}>
                , <Link to={`/d/${k}`}>{k}</Link>
              </Fragment>
            ))}
          </li>
        ))}
      </ul>
    </section>
  )
}

function Facts({ d, now, kinds }: { d: DecisionView; now: number; kinds: ReturnType<typeof kindsOf> }) {
  const k = kinds.find((x) => x.name === d.kind)
  const own = agentsOwn(d)
  return (
    <section className={s.section} data-testid="decision-facts">
      <h2 className={s.sectionTitle}>
        Facts
      </h2>
      <dl className={s.facts}>
        <div>
          <dt>{own ? 'Decided' : 'Asked'}</dt>
          {/* The session id only in the title (audit F23). */}
          <dd data-testid="decision-raiser" title={actorLine(d.raised.by)}>
            {actorLine(d.raised.by, false)}, <span className={s.nowrap}>{dateTime(d.raised.at)}</span>
          </dd>
        </div>
        {!own && (
          <div>
            <dt>Addressed to</dt>
            <dd>{addresseeText(d.addressee)}</dd>
          </div>
        )}
        <div>
          <dt>Kind</dt>
          <dd>
            {/* An agent's record was addressed to nobody: whether agents may decide its kind is what counts. */}
            {d.kind}: {own && k && !humanOnlyKind(k) ? 'agents may decide it' : whoAnswersText(k, !own && d.human_only && !humanOnlyKind(k) ? d.addressee : false)}.
          </dd>
        </div>
        <div>
          <dt>Urgency</dt>
          <dd>{d.urgency}</dd>
        </div>
        {/* The tickets it concerns, with no wait (R105). */}
        {(d.about ?? []).length > 0 && (
          <div>
            <dt>About</dt>
            <dd data-testid="decision-about">
              {(d.about ?? []).map((k, i) => (
                <span key={k}>
                  {i > 0 ? ', ' : ''}
                  <Link to={`/t/${k}`}>{k}</Link>
                </span>
              ))}
            </dd>
          </div>
        )}
        {d.delegated_to && (
          <div>
            <dt>Handed to</dt>
            <dd data-testid="decision-delegated">{delegationText(d)}</dd>
          </div>
        )}
        {d.ratified_by && (
          <div>
            <dt>{own ? 'Who confirms it' : 'Ratifier'}</dt>
            <dd>
              {own ? ownConfirms(d, (at) => whenText(at, now)) : `${addresseeText(d.ratified_by)}.`}
              {!own && d.ratification_due && d.ratification === 'pending' ? ` If not ratified by ${whenText(d.ratification_due, now)}, the answer stands.` : ''}
            </dd>
          </div>
        )}
        {d.escalated_at ? (
          <div>
            <dt>Escalated</dt>
            <dd>{dateTime(d.escalated_at)}: the role’s humans and the admins may answer it</dd>
          </div>
        ) : null}
        {d.source && (
          <div>
            <dt>{own ? 'Source' : 'Decided elsewhere'}</dt>
            <dd>{d.source}</dd>
          </div>
        )}
        <div>
          <dt>Last change</dt>
          <dd title={actorLine(d.changed.by)}>
            {actorLine(d.changed.by, false)}, <span className={s.nowrap}>{dateTime(d.changed.at)}</span> · version {d.version}
          </dd>
        </div>
      </dl>
    </section>
  )
}
