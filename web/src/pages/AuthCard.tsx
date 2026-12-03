import { useEffect, type ReactNode } from 'react'
import { Logo } from '../icons'
import s from './AuthCard.module.css'
import { setTitle } from '../lib/title'

/**
 * The panel the sign-in, setup and link pages share: the blend's dialog
 * (`.dialog`, the overview's "The Approve confirmation"), centred on the
 * page's ground with no app bar and no scrim. Its head holds the brand's
 * square and "Baton" as the app bar draws them, then the page's name in a
 * dialog title's role; its body the page's notice, fields and one primary.
 * Under it, in the meta role, a link the page offers and its footer line
 * (the written layouts, "Setup, sign in, an invitation, a password reset").
 */
export function AuthCard({ title, children, footer }: { title: string; children: ReactNode; footer?: ReactNode }) {
  useEffect(() => {
    setTitle(`${title} · Baton`)
  }, [title])
  return (
    <main className={s.wrap}>
      <section className={s.card} aria-labelledby="auth-title" data-testid="auth-panel">
        <div className={s.head}>
          <div className={s.brand}>
            <span className={s.mark} aria-hidden="true">
              <Logo size={16} />
            </span>
            <span>Baton</span>
          </div>
          <h1 id="auth-title" className={s.title}>
            {title}
          </h1>
        </div>
        <div className={s.body}>{children}</div>
      </section>
      {footer && (
        <div className={s.footer} data-testid="auth-footer">
          {footer}
        </div>
      )}
    </main>
  )
}
