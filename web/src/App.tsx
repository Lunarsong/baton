import { BrowserRouter, Navigate, Route, Routes, useLocation, useParams } from 'react-router'
import { Layout, ShellLoading } from './components/Layout'
import { LeaveGuard } from './components/LeaveGuard'
import { afterSignIn } from './lib/links'
import { AdminConfigPage } from './pages/AdminConfig'
import { WorkflowEditorPage } from './pages/WorkflowEditor'
import { AdminGrantsPage } from './pages/AdminGrants'
import { AdminLintPage } from './pages/AdminLint'
import { TemplateEditPage } from './pages/TemplateEdit'
import { TemplatePage, TemplatesPage } from './pages/Templates'
import { ApprovePage } from './pages/Approve'
import { ArcsPage } from './pages/Arcs'
import { FocusChangePage } from './pages/arcs/FocusChange'
import { NewArcPage } from './pages/arcs/NewArc'
import { ProgressPage } from './pages/Progress'
import { ProposalPage } from './pages/Proposal'
import { BoardPage } from './pages/Board'
import { DashboardPage, DecideRedirect } from './pages/Dashboard'
import { DecisionPage } from './pages/Decision'
import { DocHistoryPage } from './pages/docs/DocHistory'
import { DocOrProposal } from './pages/docs/DocProposal'
import { DocsPage } from './pages/docs/Docs'
import { NewDocPage } from './pages/docs/NewDoc'
import { WholeTextPage } from './pages/docs/WholeText'
import { LinkAcceptPage } from './pages/LinkAccept'
import { LoginPage } from './pages/Login'
import { MePage } from './pages/Me'
import { MeTokensPage } from './pages/MeTokens'
import { NewTicketPage } from './pages/NewTicket'
import { NotFoundPage } from './pages/NotFound'
import { OwedPage, RolePage } from './pages/Owed'
import { RaiseDecisionPage } from './pages/RaiseDecision'
import { ServerAdminPage } from './pages/ServerAdmin'
import { SetupPage } from './pages/Setup'
import { TeamPage } from './pages/Team'
import { TicketPage } from './pages/Ticket'
import { WorkspacesPage } from './pages/Workspaces'
import { SessionProvider, useSession } from './session'
import { ToastProvider } from './ui/Toast'

export function App() {
  return (
    <BrowserRouter>
      <ToastProvider>
        <SessionProvider>
          {/* Nothing typed is lost by leaving the page (R361). */}
          <LeaveGuard />
          <Routes>
            <Route path="/setup" element={<SetupPage />} />
            <Route path="/login" element={<LoginPage />} />
            <Route path="/invite" element={<LinkAcceptPage kind="invitation" />} />
            <Route path="/reset" element={<LinkAcceptPage kind="reset" />} />
            <Route element={<RequireSession />}>
              {/* The Dashboard is home (BAT-244, D115 A), its views by ?view=; the member's workspace list is /workspaces. */}
              <Route index element={<DashboardPage />} />
              <Route path="/workspaces" element={<WorkspacesPage />} />
              <Route path="/owed" element={<OwedPage />} />
              <Route path="/w/:ws/role/:label" element={<RolePage />} />
              <Route path="/w/:ws/board" element={<BoardPage />} />
              <Route path="/w/:ws/progress" element={<ProgressPage />} />
              <Route path="/w/:ws/arcs" element={<ArcsPage />} />
              <Route path="/w/:ws/arcs/focus" element={<FocusChangePage />} />
              <Route path="/w/:ws/arcs/new" element={<NewArcPage />} />
              <Route path="/w/:ws/docs" element={<DocsPage />} />
              <Route path="/w/:ws/docs/:key" element={<DocOrProposal />} />
              <Route path="/w/:ws/docs/:key/history" element={<DocHistoryPage />} />
              <Route path="/w/:ws/docs/:key/edit" element={<WholeTextPage />} />
              <Route path="/w/:ws/docs/new" element={<NewDocPage />} />
              <Route path="/w/:ws/docs/new/whole" element={<WholeTextPage />} />
              <Route path="/w/:ws/new" element={<NewTicketPage />} />
              <Route path="/w/:ws/decide/new" element={<RaiseDecisionPage />} />
              {/* Decide is the Dashboard's Decisions view; every old address keeps its filters. */}
              <Route path="/decide" element={<DecideRedirect />} />
              <Route path="/d/:key" element={<DecisionPage />} />
              <Route path="/approve" element={<ApprovePage />} />
              <Route path="/approve/:id" element={<ApprovePage key="by-id" />} />
              <Route path="/p/:key" element={<ProposalPage />} />
              <Route path="/w/:ws/admin/config" element={<AdminConfigPage />} />
              <Route path="/w/:ws/admin/workflow" element={<WorkflowEditorPage />} />
              {/* Team (ruling R102): a workspace's members are Team scoped to it. */}
              <Route path="/team" element={<TeamPage />} />
              <Route path="/w/:ws/admin/members" element={<ToTeam />} />
              <Route path="/w/:ws/admin/grants" element={<AdminGrantsPage />} />
              <Route path="/w/:ws/admin/lint" element={<AdminLintPage />} />
              <Route path="/w/:ws/templates" element={<TemplatesPage />} />
              <Route path="/w/:ws/templates/new" element={<TemplateEditPage />} />
              <Route path="/w/:ws/templates/:key" element={<TemplatePage />} />
              <Route path="/w/:ws/templates/:key/edit" element={<TemplateEditPage />} />
              <Route path="/t/:key" element={<TicketPage />} />
              <Route path="/me" element={<MePage />} />
              <Route path="/me/tokens" element={<MeTokensPage />} />
              <Route path="/admin" element={<ServerAdminPage />} />
              <Route path="/admin/workspaces" element={<Navigate to="/admin#workspaces" replace />} />
              <Route path="*" element={<NotFoundPage />} />
            </Route>
          </Routes>
        </SessionProvider>
      </ToastProvider>
    </BrowserRouter>
  )
}

/** A workspace's members: Team scoped to the workspace. */
function ToTeam() {
  const { ws = '' } = useParams()
  return <Navigate to={`/team?${new URLSearchParams({ ws })}`} replace />
}

/** The signed-in pages: the sign-in page first when there is no session. */
function RequireSession() {
  const { status, signedOut } = useSession()
  const location = useLocation()
  if (status === 'loading') return <ShellLoading />
  if (status === 'out') {
    // After a sign-out, sign-in starts afresh rather than returning here.
    const next = location.pathname === '/' || signedOut ? '' : `?next=${encodeURIComponent(afterSignIn(location))}`
    return <Navigate to={`/login${next}`} replace />
  }
  return <Layout />
}
