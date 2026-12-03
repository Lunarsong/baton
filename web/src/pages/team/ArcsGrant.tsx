// team-arcs-permission.html's .grant (:211): what the arcs permission
// decides and who gives it (BAT-D40, BAT-D41, BAT-D44), and, in one
// workspace, its admins by handle, as "here, lead" draws them. member.list
// names every member's access to anyone in the workspace, so every viewer
// of one workspace's Team reads them. Under All workspaces no one
// workspace's admins are meant, so none are named.
import { Shield } from '../../icons'
import { andList } from '../../lib/grid'
import s from './ArcsGrant.module.css'

export function ArcsGrant({ where, admins }: { where: string; admins?: readonly string[] }) {
  return (
    <p className={s.grant} data-testid="team-arcs-grant">
      <Shield size={14} className={s.grantIcon} />
      <span>
        <b>The projects permission</b> decides who may change the focus and move a project forward. A person holds it at none,
        propose only or edit; an agent may also hold edit and approve, which approves plans and accepts outcomes. It is
        apart from access. An admin of {where} gives it or takes it away, and holds it at edit
        {admins?.length ? (
          <>
            : here, <span data-testid="team-arcs-admins">{andList(admins)}</span>
          </>
        ) : null}
        .
      </span>
    </p>
  )
}
