import { Link } from 'react-router'
import { Page } from '../components/Page'
import { NotHere } from '../ui/ErrorState'

/**
 * An unknown route: the overview's empty state under the title row, at the
 * same width as a missing ticket or decision (audit F12; round 2, R2-56):
 * what is missing in its strong line, then Your workspaces, the way on
 * (the written layouts, "Not found").
 */
export function NotFoundPage() {
  return (
    <Page title="Not found">
      <NotHere title="There is no page here, or you can’t see it." links={<Link to="/workspaces">Your workspaces</Link>} />
    </Page>
  )
}
