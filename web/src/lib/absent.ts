// What each key absent from a config reads as: one table for the settings
// page, where writing a default out is no change, and for the reviews, which
// say what holds once a value is taken away (BAT-298).
import { DEFAULT_ROLE, DEFAULT_SEVERITIES } from './configCards'
import { POWERS } from './coordinators'
import { SEED_RAISE_RULES } from './decisions'
import { DEFAULT_QUIET_HOURS } from './limits'

/** What a key absent from the config reads as, so writing it out is no change. */
export const ABSENT: Readonly<Record<string, unknown>> = {
  severities: DEFAULT_SEVERITIES,
  raise_rules: SEED_RAISE_RULES,
  others_may_answer: true,
  answers_need_web: true,
  assign_on_claim: true,
  agents_may_shape: false,
  agents_may_save_docs: false,
  agent_checks: 'warn',
  flow_checks: 'warn',
  claim_moves: false,
  release_moves_back: false,
  'behind_check_after_h.not_moved': 24,
  'timings.quiet_hours': DEFAULT_QUIET_HOURS,
  done_words: [],
  agent_rules: '',
  default_role: DEFAULT_ROLE,
  arc_finished: 'free',
  fold_steps: 'finished',
  provisioning_grants: false,
  'approve_by_review.on': false,
  'attachments.unlinted_binaries': false,
  'similar.agents_may_merge': false,
  'templates.editors': 'members',
  ...Object.fromEntries(POWERS.map((p) => [`coordinators.powers.${p.key}`, p.def])),
}
