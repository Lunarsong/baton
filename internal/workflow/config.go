// Package workflow holds a workspace's workflow config, its validation and
// the guard evaluator, all pure (design 5, plan section 5).
//
// The exported config types are part of the API contract: config.get and
// config.change embed Config, so they change only through the coordinator,
// and a change regenerates the OpenAPI file.
package workflow

// Config is a workspace's config, stored as canonical JSON in
// workspace.config and versioned by config_version. Later slices add their
// own sections (decision_kinds, timings, wip, lint) without changing these.
type Config struct {
	Workflow Workflow `json:"workflow"`
	// Fields defines the ticket fields by name.
	Fields map[string]Field `json:"fields"`
	// Types, Priorities and Labels are the allowed values; a ticket write
	// naming an undeclared label is refused (422 invalid_reference).
	Types      []string `json:"types"`
	Priorities []string `json:"priorities"`
	Labels     []string `json:"labels"`
	// HumanOnlyFields are ticket attributes only a human in a web session
	// may change after creation (appendix E4), such as "priority".
	HumanOnlyFields []string `json:"human_only_fields,omitempty"`
	// Columns sets per-state board settings, by state name.
	Columns map[string]Column `json:"columns,omitempty"`
	// Severities are the finding severities, most severe first (slice 2a
	// plan, ruling 9). Absent means DefaultSeverities, so a workspace whose
	// config predates slice 2a behaves as the seed does (ruling R36); read
	// them with SeverityList.
	Severities []string `json:"severities,omitempty" maxItems:"20"`
	// Grants name the role labels granted what otherwise only an author or
	// a human may do (slice 2a plan, ruling 9). Absent grants nothing.
	Grants *Grants `json:"grants,omitempty"`
	// DecisionKinds are the decision kinds and their authority rules,
	// strictest first (design 8; slice 2b plan, ruling 6). Absent means
	// SeedDecisionKinds, so a workspace whose config predates slice 2b
	// behaves as the seed does (ruling R36); read them with
	// DecisionKindList.
	DecisionKinds []DecisionKind `json:"decision_kinds,omitempty" maxItems:"20"`
	// RaiseRules say which kinds an agent may raise (design 8). Absent
	// means SeedRaiseRules; read them with RaiseRuleSet.
	RaiseRules *RaiseRules `json:"raise_rules,omitempty"`
	// AnswersNeedWeb, on unless set false, makes every human answer need a
	// web session, so a personal token answers nothing (appendix A3).
	AnswersNeedWeb *bool `json:"answers_need_web,omitempty"`
	// OthersMayAnswer, on unless set false, lets a human whose authority
	// covers a request's kind answer it when it is addressed to another
	// human (ruling R50, the owner's answer to O6). Off, only the human
	// addressed may (403 not_addressee otherwise); requests to a role or
	// any human, a delegate's final, admins after escalation, ratify and
	// override are unaffected. Read it with OthersMayAnswerOn.
	OthersMayAnswer *bool `json:"others_may_answer,omitempty" doc:"A human with the kind's authority may answer a request addressed to another human; true when absent"`
	// ProvisioningGrants, off unless set true, lets an admin grant an
	// agent a bounded right to add connections and agent members in this
	// workspace (follow-up plan, ruling 10). Read it with
	// ProvisioningGrantsOn.
	ProvisioningGrants *bool `json:"provisioning_grants,omitempty" doc:"Admins may grant agents a bounded right to provision connections and agent members here; false when absent"`
	// AssignOnClaim, on unless set false, makes a claim on a ticket with no
	// assignee make the claimer its assignee (R367, BAT-135). Read it with
	// AssignOnClaimOn.
	AssignOnClaim *bool `json:"assign_on_claim,omitempty" doc:"A claim on a ticket with no assignee makes the claimer its assignee; true when absent"`
	// Templates says who changes the workspace's templates (slice 4 plan,
	// section 3). Read it with TemplateEditors.
	Templates *Templates `json:"templates,omitempty"`
	// Attachments holds the workspace's settings for files (slice 4 plan,
	// section 3; ruling 35). Read them with UnlintedBinariesOn and
	// AttachmentQuota.
	Attachments *Attachments `json:"attachments,omitempty"`
	// Limits are the workspace's claim limits, and Timings its lease, idle
	// and staleness timings (slice 3 plan, section 3; appendix A4). Absent
	// means no limits and A4's timings (ruling R36); read them with
	// ClaimLimits and TimingSet.
	Limits  *Limits  `json:"limits,omitempty"`
	Timings *Timings `json:"timings,omitempty"`
	// AgentRules are the workspace's rules for its agents, as Markdown of
	// at most AgentRulesMax characters (R297): session.start returns each
	// acting workspace's rules and the CLI prints them. A new workspace
	// starts with SeedAgentRules.
	AgentRules string `json:"agent_rules,omitempty" lint:"text" format:"markdown" doc:"Rules for the workspace's agents, as Markdown of at most 2,000 characters; session.start returns them and the CLI prints them when a session starts"`
	// DefaultRole is the role a new agent holds here when its enrolment
	// request names none: the approval page shows it and the approver may
	// pick another, and Team's Add agent starts on it. A new workspace
	// names DefaultRoleSeed; absent, it reads as that (ruling R36). Read
	// it with DefaultRoleOf.
	DefaultRole string `json:"default_role,omitempty" lint:"text" maxLength:"40" doc:"The role a new agent holds here when its enrolment request names none, which the approver may change, and the role Add agent starts on; implementer when absent"`
	// AgentChecks is warn (when absent) or refuse: with refuse, an agent's
	// write that asks a person in a note (ask_as_question), answers a
	// question in a note (answer_as_note), offers a person choices in a
	// question (choices_as_question), leaves its pictures out of a
	// decision (pictures_not_in_decision), names a pull request in an arc
	// step's Done when (done_when_pull_request) or names an issue in
	// another tracker in a step or a ticket's title (outside_tracker) is
	// refused with the warning's fix (R297, R408, BAT-227).
	AgentChecks string `json:"agent_checks,omitempty" lint:"identifier" enum:"warn,refuse" doc:"warn (when absent) or refuse: refuse turns an agent's ask_as_question, answer_as_note, choices_as_question, pictures_not_in_decision, done_when_pull_request and outside_tracker warnings into 422 refusals with the same fix"`
	// FlowChecks is warn (when absent) or off: with warn, an agent's note,
	// summary edit or picture on a ticket it holds no claim on, in a
	// backlog or ready state, is kept with working_unheld, and an agent's
	// note or hand-off that says the work is done (DoneWordsOf) on a
	// ticket still in a backlog, ready or active state with done_unmoved;
	// the ticket reads Not moved. Off turns both off. Read it with
	// FlowChecksOn.
	FlowChecks string `json:"flow_checks,omitempty" lint:"identifier" enum:"warn,off" doc:"warn (when absent) or off: warn keeps an agent's note, summary edit or picture on a ticket it has not claimed, in a backlog or ready state, with a working_unheld warning that tells it to claim the ticket if it is working on it, and an agent's note or hand-off that says the work is done on a ticket not yet in review with a done_unmoved warning; answers, questions, decisions and notes that mention someone pass quietly. off turns both off"`
	// ClaimMoves makes an agent's claim.take on a ticket in a backlog or
	// ready state move it into the active state its workflow moves it to
	// from there, through ready from backlog (ticket.MovesToWork), when
	// the claim names no move_to. A new workspace starts with it on;
	// absent, it is off. Read it with ClaimMovesOn.
	ClaimMoves *bool `json:"claim_moves,omitempty" doc:"An agent's claim on a ticket in a backlog or ready state moves it into the workflow's active state, through ready from backlog, when the claim names no move_to; a move its rules refuse is left out and the claim kept, with a warning saying why. false when absent; a new workspace starts with true"`
	// ReleaseMovesBack makes claim.release from an active state move the
	// ticket back to its workflow's ready state by an edge the holder may
	// take, as a lapsed claim does, dropping an agent its own claim made
	// an assignee (R483). A new workspace starts with it on; absent, it is
	// off. Read it with ReleaseMovesBackOn.
	ReleaseMovesBack *bool `json:"release_moves_back,omitempty" doc:"claim.release from an active state, after its hand-off, moves the ticket back to the workflow's ready state by an edge the holder may take, as a lapsed claim does, and an agent its own claim made an assignee stops being one; a park moves nothing. false when absent; a new workspace starts with true"`
	// BehindCheckAfterH is how long a ticket stays Not moved before the
	// agent's person gets a Check row, in hours; said_done unset, a
	// ticket its agent said is done gets none. Read it with
	// BehindCheckAfterOf and SaidDoneCheckOn.
	BehindCheckAfterH *BehindCheckAfterH `json:"behind_check_after_h,omitempty" doc:"Hours a ticket stays Not moved before the person responsible for its agent gets a Check row: not_moved for every reason but done_unmoved (24 when absent), said_done for done_unmoved (no row when absent: the agent is warned only)"`
	// DoneWords are the workspace's own words that say work is done, read
	// with Baton's own (DoneWordsSeed) by done_unmoved. Read them with
	// DoneWordsOf.
	DoneWords []string `json:"done_words,omitempty" maxItems:"20" doc:"The workspace's own words or phrases that say work is done, matched as whole words in an agent's note or hand-off by done_unmoved, with Baton's own: installed, merged, fixed in, shipped, deployed"`
	// ArcFinished says what happens to the place in Now an arc frees when
	// it moves into a done or closed state and leaves the focus (R409):
	// free (when absent) leaves it free; move_up moves the first open arc
	// in Next up to the end of Now, after the arcs already there. It is no
	// part of the human-only floor: an agent at the arcs permission's edit
	// level may move an arc from Next into Now with focus.change. Read it
	// with FinishedMovesUp.
	ArcFinished string `json:"arc_finished,omitempty" lint:"identifier" enum:"free,move_up" doc:"free (when absent) or move_up: when an arc in Now is done or dropped and leaves the focus, move_up moves the first open arc in Next up to the end of Now, after the arcs already there"`
	// FoldSteps is which of a project's steps its page folds by default
	// while it is built (BAT-D113): finished (when absent) folds a step
	// with nothing left to do; all_but_active folds every step but one
	// being worked or waiting on the viewer. A person's own fold_steps,
	// when they set one, comes first.
	FoldSteps string `json:"fold_steps,omitempty" lint:"identifier" enum:"finished,all_but_active" doc:"finished (when absent) or all_but_active: which steps a project's page folds while it is built. finished folds a step with nothing left to do; all_but_active folds every step but one being worked or waiting on the viewer. A person's own fold_steps comes first"`
	// AgentsMayShape lets an agent at the arcs permission's edit level, or
	// edit and approve, make an arc's Shape this itself: the arc
	// workflow's human-only move from idea to to-shape, and no other
	// (BAT-D32, the owner's answer). The move keeps its human_only guard
	// for everything else that reads it. Turning it on lowers the floor
	// and no proposal makes it (personOnly). Read it with AgentsShape.
	AgentsMayShape *bool `json:"agents_may_shape,omitempty" doc:"Agents at the arcs permission's edit level, or edit and approve, may move an arc from Idea to To shape themselves, each move recorded as the agent's; no other human-only move opens. false when absent; only a person turns it on, on the web"`
	// AgentsMaySaveDocs lets an agent that may write save a document's
	// next version itself, with no approval (BAT-D118, the owner's
	// answer). Turning it on lowers the floor. Read it with AgentsSaveDocs.
	AgentsMaySaveDocs *bool `json:"agents_may_save_docs,omitempty" doc:"Agents that may write save changes to documents themselves with doc.save, each version naming the agent, and a person who may write restores an earlier one on the web; an agent never approves its own proposed edit. false when absent, when an agent's change is proposed with doc.propose and waits for someone to approve it; turning it on lowers the human-only floor"`
	// ApproveByReview is Approve by review (BAT-249): a qualifying READY
	// review approves a ticket waiting for approval, as the system. Turning
	// it on or widening it lowers the floor and no proposal makes it
	// (personOnly). Read it with ApproveByReviewSettings.
	ApproveByReview *ApproveByReview `json:"approve_by_review,omitempty" doc:"Approve by review: while on, a READY review by an agent or person that never worked a ticket (held no claim on it and never moved it into review) approves it as the system, within the types, priorities and labels it covers. Off when absent; only a person turns it on or widens it, on the web"`
	// Coordinators names the agents that may do, for people, what Baton
	// otherwise keeps for people, and the powers they have (BAT-D39 C,
	// D46). Absent, no agent is one. Naming one, or turning a power on,
	// lowers the floor and no proposal makes it (personOnly).
	Coordinators *Coordinators `json:"coordinators,omitempty" doc:"The agents that may do for people what Baton keeps for people: agents by handle, roles they act with, and powers turned on or off (a key left out reads as its default). Absent, or with no agents and no roles, no agent is a coordinator; only an admin changes it"`
	// ArcWorkflow is the arc type's own workflow, and ArcTypeName the arc
	// type's name (arcs plan, section 3; ruling 9). Absent, they read as
	// ArcWorkflowSeed and "arc" (ruling R36); read them with ArcWorkflowOf
	// and ArcType. ArcTypeName is checked as each of Types is, with no
	// pattern of its own, so it is never stricter than a type's name
	// (R204), and names none of Types (R206: arc_type_taken).
	ArcWorkflow *Workflow `json:"arc_workflow,omitempty" doc:"The arc type's workflow; the default arc workflow when absent"`
	ArcTypeName string    `json:"arc_type,omitempty" doc:"The arc type's name, checked as a type's name is: not blank, at most 40 characters; and none of types (arc_type_taken); arc when absent"`
	// DesignTypeName is the design type's name (design-docs plan, section
	// 3): a document is a ticket of it. Read it with DesignType.
	DesignTypeName string `json:"design_type,omitempty" doc:"The design type's name, checked as a type's name is: not blank, at most 40 characters; a document is a ticket of it; design when absent"`
	// Similar is the find step's settings (find-step plan, section 3;
	// R415): the panel people see on New ticket, the strong and possible
	// thresholds, and whether agents may merge. No setting turns the find
	// check down or off. Absent, it reads SimilarDefaults; read it with
	// SimilarSettings.
	Similar *Similar `json:"similar,omitempty" doc:"The find step's settings: human_create (panel or off), strong (70) and possible (40) thresholds, agents_may_merge (off); the defaults when absent. No setting turns the find check down or off"`
	// Assign is automatic assignment's settings (BAT-225): who decides
	// when the board is not sure. Absent, it reads AssignDefaults; read
	// it with AssignSettings.
	Assign *Assign `json:"assign,omitempty" doc:"Automatic assignment's settings: unsure_to, who is asked when the board is not sure whom to assign (role:coordinator when absent)"`
	// Pickup is pick-up's settings (R481): absent, pick-up is off and an
	// item an agent has not picked up is only told to its person; read it
	// with PickupSettings.
	Pickup *Pickup `json:"pickup,omitempty" doc:"Pick-up's times: present, an item addressed to an agent that it has not picked up in time is also sent to the agent's person; absent (off), the person is only told"`
}

// Pickup is pick-up's settings, in seconds; an absent time reads its
// default.
type Pickup struct {
	QuestionS int64 `json:"question_s,omitempty" minimum:"300" maximum:"604800" doc:"How long an agent has to pick up a question to it: 1800 when absent"`
	ReviewS   int64 `json:"review_s,omitempty" minimum:"300" maximum:"604800" doc:"How long an agent has to claim a ticket in a review state assigned to it: 14400 when absent"`
	AssignedS int64 `json:"assigned_s,omitempty" minimum:"300" maximum:"604800" doc:"How long an agent has to claim a ticket assigned to it: 7200 when absent"`
	TakeMaxS  int64 `json:"take_max_s,omitempty" minimum:"300" maximum:"86400" doc:"The longest pickup.take may hold an item before its answer: 3600 when absent"`
}

// PickupDefaults are pick-up's times when the config sets none; with
// pick-up off they are when the agent's person is told.
var PickupDefaults = Pickup{QuestionS: 1800, ReviewS: 14400, AssignedS: 7200, TakeMaxS: 3600}

// PickupSettings is the config's pick-up settings, each absent time read
// as its default, and whether pick-up is on: an admin turns it on by
// setting the block.
func (c Config) PickupSettings() (Pickup, bool) {
	s := PickupDefaults
	if c.Pickup == nil {
		return s, false
	}
	for _, f := range []struct {
		to *int64
		v  int64
	}{{&s.QuestionS, c.Pickup.QuestionS}, {&s.ReviewS, c.Pickup.ReviewS},
		{&s.AssignedS, c.Pickup.AssignedS}, {&s.TakeMaxS, c.Pickup.TakeMaxS}} {
		if f.v > 0 {
			*f.to = f.v
		}
	}
	return s, true
}

// Assign is automatic assignment's settings.
type Assign struct {
	UnsureTo string `json:"unsure_to,omitempty" lint:"text" pattern:"^(role:[A-Za-z0-9][A-Za-z0-9._-]{0,39}|none)$" doc:"role:<label>, whose holders are asked to assign a ticket the board is not sure of; none asks nobody; role:coordinator when absent" example:"role:coordinator"`
}

// AssignDefaults are automatic assignment's settings when the config has
// none.
var AssignDefaults = Assign{UnsureTo: "role:coordinator"}

// AssignSettings is the config's automatic-assignment settings, each
// absent value read as its default.
func (c Config) AssignSettings() Assign {
	s := AssignDefaults
	if c.Assign != nil && c.Assign.UnsureTo != "" {
		s.UnsureTo = c.Assign.UnsureTo
	}
	return s
}

// Similar is the find step's settings. agents_may_merge lowers the floor
// (R82b, R395): turning it on is a person's edit, never a proposal's.
type Similar struct {
	HumanCreate    string `json:"human_create,omitempty" lint:"identifier" enum:"panel,off" doc:"panel (when absent) shows people the Similar panel on New ticket; off hides it"`
	Strong         int    `json:"strong,omitempty" minimum:"1" maximum:"100" doc:"The score at which a candidate is strong and refuses an agent's ticket: 70 when absent"`
	Possible       int    `json:"possible,omitempty" minimum:"1" maximum:"100" doc:"The score at which a candidate is possible and warns: 40 when absent, below strong"`
	AgentsMayMerge bool   `json:"agents_may_merge,omitempty" doc:"Agents may merge with ticket.mark_duplicate; off when absent"`
}

// SimilarDefaults are the find step's settings when the config has none.
var SimilarDefaults = Similar{HumanCreate: "panel", Strong: 70, Possible: 40}

// SimilarSettings is the config's find-step settings, each absent value
// read as its default.
func (c Config) SimilarSettings() Similar {
	s := SimilarDefaults
	if c.Similar == nil {
		return s
	}
	if c.Similar.HumanCreate != "" {
		s.HumanCreate = c.Similar.HumanCreate
	}
	if c.Similar.Strong > 0 {
		s.Strong = c.Similar.Strong
	}
	if c.Similar.Possible > 0 {
		s.Possible = c.Similar.Possible
	}
	s.AgentsMayMerge = c.Similar.AgentsMayMerge
	return s
}

// AgentRulesMax is the most characters of a workspace's agent rules.
const AgentRulesMax = 2000

// SeedAgentRules are a new workspace's agent rules (R297): information
// in a question entry and a choice that holds work up in a decision
// (BAT-227), with how to
// fill a decision (BAT-120), how to write a plan's steps (BAT-143), how
// to get a move only a person may make (BAT-155), how to move tickets
// as you work (R384), to give each decision its kind, whose goes_to adds
// who decides it and whose weighs_in asks people for a leaning (R407),
// and that new work on a step is a ticket made from it, opened while
// shaping (R408). They leave at least 500 of AgentRulesMax's characters
// for the workspace's own rules. How arcs work, the same everywhere, is
// ArcGuide.
const SeedAgentRules = "- Information goes in a question entry (type question, with the addressee); a choice that holds work up goes in a decision. Never ask in a note, hand-off or summary.\n" +
	"- Propose a move or change only a person may make (Won't fix, say) with proposal.create: a person approves it under Approve.\n" +
	"- Put the pictures and detail in the decision: cite each picture in its context or an option's images, not only on the ticket.\n" +
	"- A decision asks one question under 300 characters, ending with \"?\". Its context says why it is asked and what each choice changes, in plain words; details go in a doc or on the ticket.\n" +
	"- Each option shows itself in images (a mock-up, screenshot or diagram), with the same views as the others (today's, for one that changes nothing); each caption says whose view it is.\n" +
	"- Recommend one option and say why. Give each decision its kind, whose goes_to adds people and roles and whose weighs_in asks people for a leaning.\n" +
	"- Write each plan step as an outcome a person outside the work understands, with no number; technical notes go in its detail and tickets.\n" +
	"- When an arc changes what people see, attach a mock-up of the result and name it in the arc's pictures, with callouts where they help.\n" +
	"- Move tickets as you work: claim with move_to into In progress; when you stop unfinished, write a hand-off and release it; move it into review when done.\n" +
	"- New work on a step is a ticket made from it: fields.from_item, with the arc as its parent. Open each step's tickets while shaping."

// PeopleSeeProjects is the words people read for an arc (R457, R459), said
// once in ArcGuide, once in the guide at /agents and once in the API's
// description: the web shows an arc as a Project and a smaller arc as an
// effort, while agents keep arc.
const PeopleSeeProjects = "People see an arc as a Project, and a smaller arc inside one as an effort. When you write to people, in notes, summaries, decisions and questions, say project or effort; the API and the CLI keep arc."

// ArcGuide is how arcs work, which session.start gives every agent beside
// its workspaces' agent rules and outside their AgentRulesMax (R408): a
// plan's outcome steps, a ticket for each piece, a step settled on itself
// with its evidence (R394), and a rewritten plan's tickets moved onto its
// new steps (BAT-183), a search before a ticket is filed (BAT-296), and
// PeopleSeeProjects (R459). It is at most 1,024
// bytes as session.start sends it, a JSON string with its newlines and
// quotes escaped.
const ArcGuide = "- A plan is 3 to 8 outcome steps. A step is done when a person outside the work can tell, without reading code.\n" +
	"- One pull request is a ticket under a step, never a step. While shaping, open a ticket for each piece (ticket.create: parent the arc, fields.from_item the step); they start once the plan is approved.\n" +
	"- baton step ticket <arc> <step> --title \"…\" makes a ticket from a step, named by its place in the plan or its id.\n" +
	"- A step's Done when is its finish line, not its status. Settle a finished step on itself, with item.update (state done) or item.settle, and its evidence: a pull request's address with url_kind pull_request.\n" +
	"- After rewriting a plan, move its tickets onto the new steps with ticket.update fields.from_item.\n" +
	"- Tickets live in Baton, not another tracker. Before filing one: baton search WORDS.\n" +
	"- " + PeopleSeeProjects

// The values of arc_finished (R409).
const (
	ArcFinishedFree   = "free"
	ArcFinishedMoveUp = "move_up"
)

// FinishedMovesUp says a finished arc's place in Now goes to the first
// open arc in Next (arc_finished move_up).
func (c Config) FinishedMovesUp() bool { return c.ArcFinished == ArcFinishedMoveUp }

// The arc workflow's Shape this, the one move agents_may_shape opens: by
// its states' names, in the arc workflow in force.
const (
	ShapeFrom = "idea"
	ShapeTo   = "to-shape"
)

// AgentsShapeGuide is the guide's sentence at /agents on who moves a
// project from Idea to To shape (BAT-D32). session.start's arc guide has
// no room for it within its 1 KB.
const AgentsShapeGuide = "Moving a project from Idea to To shape (Shape this) is a person's move. Where a workspace's agents_may_shape is on, an agent whose connection holds the arcs permission at edit, or edit and approve, makes it with ticket.transition; otherwise propose it with proposal.create of ticket.transition, never asking for it in chat. An agent that files an idea it thinks worth shaping, and may not make the move, proposes Shape this, so a person who may shape it sees it. Several projects' moves go in one arcs.move, made or proposed alike, and a person may untick any of them when approving."

// AgentsCoordinatorGuide is the guide's paragraph at /agents on what a
// coordinator may do for people (design section 9), at most 700 bytes. It
// names no power as always on, since each is a switch an admin sets.
const AgentsCoordinatorGuide = "Where a workspace names you a coordinator, session.start's coordinating says coordinator: true and lists coordinator_powers: the acts kept for people that its admins let you do, such as drop, Won't fix, send back, approve, reopen, restore, answering decisions and questions, approving proposals and passing guards. Each act is recorded as yours, marked as a coordinator's, and shown to the people it was owed by, who may undo it. Whatever your powers, you never answer a decision you raised or ratify, and unless you hold Admin you never change config, members, connections or templates. Outside your powers, propose a person's move with proposal.create; never ask for it in chat."

// ArcMoveNeedsEdit says a person makes the move of a ticket of type typ
// from one state to another only at the arcs permission's edit level (arcs
// plan, section 4; BAT-D41, BAT-D44): an arc's move along a human-only
// edge, or out of a state the arcs approvers approve, as ticket's arcMove
// refuses a person below edit. Whoever approves such a move's proposal
// makes it, so only a person at edit may approve it.
func (c *Config) ArcMoveNeedsEdit(typ, from, to string) bool {
	if typ != c.ArcType() {
		return false
	}
	arc := c.ForType(typ)
	if e := arc.Edge(from, to); e != nil && e.Guards.HumanOnly {
		return true
	}
	s, _ := arc.StateByName(from)
	return s.Approvers == ApproversArcs
}

// AgentsShape says agents_may_shape is on: false when absent.
func (c Config) AgentsShape() bool { return c.AgentsMayShape != nil && *c.AgentsMayShape }

// AgentsSaveDocs says agents_may_save_docs is on: false when absent.
func (c Config) AgentsSaveDocs() bool { return c.AgentsMaySaveDocs != nil && *c.AgentsMaySaveDocs }

// AgentChecksRefuse says the config refuses what the agent checks find.
func (c Config) AgentChecksRefuse() bool { return c.AgentChecks == "refuse" }

// Templates says who edits, activates and retires templates: human
// members with write access ("members", when absent), or admins alone.
type Templates struct {
	Editors string `json:"editors,omitempty" enum:"members,admins" doc:"members (when absent) or admins: who edits, activates and retires templates"`
}

// Attachments are a workspace's settings for files.
type Attachments struct {
	// UnlintedBinaries, off unless set true, accepts a file the lint cannot
	// read, marked "not linted" (appendix D5).
	UnlintedBinaries *bool `json:"unlinted_binaries,omitempty" doc:"Accept files the lint cannot read, marked not linted; false when absent"`
	// QuotaBytes is the most bytes the workspace's live files take, each
	// set of identical bytes once: 10 GiB when absent (ruling 35).
	QuotaBytes *int64 `json:"quota_bytes,omitempty" minimum:"0" doc:"The most bytes the workspace's files take; 10 GiB when absent"`
}

// DefaultAttachmentQuota is a workspace's attachment quota when its config
// sets none: 10 GiB (slice 4 plan, ruling 35).
const DefaultAttachmentQuota = 10 << 30

// TemplateEditors is "members" or "admins": who changes templates.
func (c *Config) TemplateEditors() string {
	if c.Templates != nil && c.Templates.Editors == "admins" {
		return "admins"
	}
	return "members"
}

// UnlintedBinariesOn reports whether the workspace accepts files the lint
// cannot read.
func (c *Config) UnlintedBinariesOn() bool {
	return c.Attachments != nil && c.Attachments.UnlintedBinaries != nil && *c.Attachments.UnlintedBinaries
}

// AttachmentQuota is the most bytes the workspace's live files take.
func (c *Config) AttachmentQuota() int64 {
	if c.Attachments != nil && c.Attachments.QuotaBytes != nil {
		return *c.Attachments.QuotaBytes
	}
	return DefaultAttachmentQuota
}

// DecisionKind is one decision kind and its authority rule (design 8;
// appendix A6; slice 2b plan, ruling 6). Every answer, default and token
// rule reads the kind's rule made human-only by an addressee that is a
// human, any_human or role owner: the request's effective authority.
type DecisionKind struct {
	// Name is the kind's name, such as reversal or technical.
	Name string `json:"name" maxLength:"40" doc:"The kind's name" example:"technical"`
	// AnswerableBy says who may answer: "human" (humans with the kind's
	// roles, on the web), "any" (humans, and agents addressed or holding
	// the addressed role) or "role:<label>" (agents acting in that role,
	// besides the humans "human" admits). A kind without "any" or a
	// "role:" entry is human-only.
	AnswerableBy []string `json:"answerable_by" minItems:"1" maxItems:"21" doc:"human, any, or role:<label> entries: who may answer" example:"[\"human\"]"`
	// Roles are the role labels a human needs to answer; none means any
	// human member may.
	Roles []string `json:"roles,omitempty" maxItems:"20" doc:"Role labels a human answerer needs; none means any human member" example:"[\"owner\"]"`
	// GoesTo names who decides the kind besides whoever a request asks
	// (R407): people's handles and role:<label> entries, each able to
	// answer the kind, that a raise of the kind adds to whom it asks.
	GoesTo []string `json:"goes_to,omitempty" maxItems:"10" pattern:"^([a-z0-9][a-z0-9._-]{0,39}|role:[A-Za-z0-9][A-Za-z0-9._-]{0,39})$" doc:"Who decides the kind besides whoever a request asks, at most 10: people's handles and role:<label> entries, each able to answer it; a raise of the kind adds them to its addressees, skipping one that would stop someone already asked from answering it, and its goes_to_added warning names those added; a name listed twice is kept once. A role only agents hold is allowed: it stays within who may answer the kind, and only an admin or an approved proposal sets goes_to" example:"[\"lead\",\"role:designer\"]"`
	// WeighsIn names who is asked for a leaning on the kind (R407, R406
	// part 4): people's handles and role:<label> entries that a raise of
	// the kind asks to weigh in, as a share to weigh in asks them.
	WeighsIn []string `json:"weighs_in,omitempty" maxItems:"10" pattern:"^([a-z0-9][a-z0-9._-]{0,39}|role:[A-Za-z0-9][A-Za-z0-9._-]{0,39})$" doc:"Who is asked for a leaning on the kind, at most 10: people's handles and role:<label> entries; a raise of the kind asks them to weigh in (decision.lean), as decision.share's weigh_in does, skipping one it asks to decide and the raiser, and its weighs_in_added warning names them; they may not answer it (403 weigh_in_only). A name listed twice is kept once" example:"[\"sam\"]"`
	// Delegable lets a human answer delegate, handing the choice to an
	// agent or a role, whose final then needs reasoning and evidence.
	Delegable bool `json:"delegable,omitempty" doc:"A human may delegate the choice"`
	// AutoDefault lets the deadline job apply the default, where the
	// effective authority lets agents answer; otherwise it escalates.
	AutoDefault bool `json:"auto_default,omitempty" doc:"The deadline job may apply the default where agents may answer"`
	// MinDeadline is the earliest a deadline may be, in seconds after the
	// raise; 0 means none (422 deadline_too_soon).
	MinDeadline int64 `json:"min_deadline,omitempty" minimum:"0" doc:"The earliest deadline allowed, in seconds after the raise" example:"14400"`
	// Ratification is none, on_request (the asker or answerer may ask for
	// it) or required.
	Ratification string `json:"ratification,omitempty" enum:"none,on_request,required" doc:"none (the default), on_request or required"`
	// RatificationBlocks keeps the decision's waits open until it is
	// ratified; false in the seed, so ratification never blocks there.
	RatificationBlocks bool `json:"ratification_blocks,omitempty" doc:"A pending ratification keeps the decision's waits open"`
	// RatifiedBy names who ratifies: a member's handle or role:<label>;
	// absent, the asker's responsible human, and a human asker their own.
	RatifiedBy string `json:"ratified_by,omitempty" maxLength:"45" doc:"A member's handle or role:<label>; absent, the asker's responsible human" example:"role:owner"`
	// RatificationStandsAfter is how long a non-blocking ratification
	// waits before it stands, not ratified, in seconds; absent, 7 days
	// (ruling R46).
	RatificationStandsAfter *int64 `json:"ratification_stands_after,omitempty" minimum:"0" doc:"Seconds until a non-blocking ratification stands, not ratified; 7 days when absent" example:"604800"`
}

// The answerable_by entries and ratification values (design 8).
const (
	AnswerableHuman = "human"
	AnswerableAny   = "any"
	// AnswerableRolePrefix starts an entry naming a role whose agents may
	// answer: "role:coordinator".
	AnswerableRolePrefix = "role:"

	RatificationNone      = "none"
	RatificationOnRequest = "on_request"
	RatificationRequired  = "required"
)

// DefaultRatificationStandsAfter is how long a non-blocking ratification
// waits before it stands when the kind does not say: 7 days, in seconds
// (ruling R46).
const DefaultRatificationStandsAfter int64 = 7 * 24 * 60 * 60

// HumanOnly reports whether only humans may answer the kind: its
// answerable_by admits no agent.
func (k DecisionKind) HumanOnly() bool {
	for _, a := range k.AnswerableBy {
		if a == AnswerableAny || len(a) > len(AnswerableRolePrefix) && a[:len(AnswerableRolePrefix)] == AnswerableRolePrefix {
			return false
		}
	}
	return true
}

// StandsAfter returns the kind's ratification_stands_after, or the 7-day
// default, in seconds.
func (k DecisionKind) StandsAfter() int64 {
	if k.RatificationStandsAfter == nil {
		return DefaultRatificationStandsAfter
	}
	return *k.RatificationStandsAfter
}

// RaiseRules say which kinds an agent may raise (design 8): any human-only
// kind, and of the kinds agents may answer only AgentKinds; any other
// request of an agent's takes AgentDefaultKind, as the raise's reply says.
type RaiseRules struct {
	AgentDefaultKind string   `json:"agent_default_kind" maxLength:"40" doc:"The kind an agent's request takes when it names another" example:"scope"`
	AgentKinds       []string `json:"agent_kinds,omitempty" maxItems:"20" doc:"The agent-answerable kinds agents may raise" example:"[\"technical\",\"process\"]"`
}

// SeedDecisionKinds are design 8's seed authority, strictest first (owner
// question 3), with ratification_stands_after 7 days (ruling R46). Each
// call returns a fresh value.
func SeedDecisionKinds() []DecisionKind {
	week := DefaultRatificationStandsAfter
	k := func(d DecisionKind) DecisionKind {
		w := week
		d.RatificationStandsAfter = &w
		return d
	}
	return []DecisionKind{
		k(DecisionKind{Name: "reversal", AnswerableBy: []string{AnswerableHuman}, Roles: []string{"owner"}}),
		k(DecisionKind{Name: "product-direction", AnswerableBy: []string{AnswerableHuman}, Roles: []string{"owner"}, Delegable: true}),
		k(DecisionKind{Name: "merge", AnswerableBy: []string{AnswerableHuman}}),
		k(DecisionKind{Name: "scope", AnswerableBy: []string{AnswerableHuman}, Delegable: true}),
		k(DecisionKind{Name: "process", AnswerableBy: []string{AnswerableHuman, AnswerableRolePrefix + "coordinator"},
			Ratification: RatificationRequired, AutoDefault: true, MinDeadline: 24 * 60 * 60}),
		k(DecisionKind{Name: "technical", AnswerableBy: []string{AnswerableAny}, Delegable: true, AutoDefault: true,
			MinDeadline: 4 * 60 * 60, Ratification: RatificationOnRequest}),
	}
}

// SeedRaiseRules are design 8's seed raise rules.
func SeedRaiseRules() RaiseRules {
	return RaiseRules{AgentDefaultKind: "scope", AgentKinds: []string{"technical", "process"}}
}

// ReversalKind is the kind a request superseding a human-backed decision
// is stored with, whatever kind it was sent with (appendix A6, F9).
const ReversalKind = "reversal"

// DecisionKindList returns the config's decision kinds, strictest first,
// or SeedDecisionKinds when it names none.
func (c *Config) DecisionKindList() []DecisionKind {
	if len(c.DecisionKinds) == 0 && !guardAuthorityDefaults.Off() {
		return SeedDecisionKinds()
	}
	return append([]DecisionKind(nil), c.DecisionKinds...)
}

// DecisionKindByName returns the named kind and its place in the
// strictest-first order.
func (c *Config) DecisionKindByName(name string) (DecisionKind, int, bool) {
	for i, k := range c.DecisionKindList() {
		if k.Name == name {
			return k, i, true
		}
	}
	return DecisionKind{}, -1, false
}

// RaiseRuleSet returns the config's raise rules, or SeedRaiseRules when it
// names none.
func (c *Config) RaiseRuleSet() RaiseRules {
	if c.RaiseRules == nil {
		if guardAuthorityDefaults.Off() {
			return RaiseRules{}
		}
		return SeedRaiseRules()
	}
	r := *c.RaiseRules
	r.AgentKinds = append([]string(nil), r.AgentKinds...)
	return r
}

// AnswersNeedWebOn reports whether every human answer needs a web session:
// on unless the config sets answers_need_web false (appendix A3).
func (c *Config) AnswersNeedWebOn() bool {
	if c.AnswersNeedWeb == nil {
		return !guardAuthorityDefaults.Off()
	}
	return *c.AnswersNeedWeb
}

// OthersMayAnswerOn reports whether a human may answer a request addressed
// to another human: on unless the config sets others_may_answer false
// (ruling R50), so a workspace whose config predates the setting keeps
// R49's behaviour (ruling R36).
func (c *Config) OthersMayAnswerOn() bool {
	if c.OthersMayAnswer == nil {
		return !guardAuthorityDefaults.Off()
	}
	return *c.OthersMayAnswer
}

// DefaultRoleSeed is the default role a new workspace names.
const DefaultRoleSeed = "implementer"

// DefaultRoleOf is the role a new agent holds in the workspace when its
// enrolment request names none: the config's default_role, or
// DefaultRoleSeed when the config names none.
func (c *Config) DefaultRoleOf() string {
	if c.DefaultRole == "" {
		return DefaultRoleSeed
	}
	return c.DefaultRole
}

// AssignOnClaimOn reports whether a claim on a ticket with no assignee
// makes the claimer its assignee: on unless the config sets
// assign_on_claim false.
func (c *Config) AssignOnClaimOn() bool { return c.AssignOnClaim == nil || *c.AssignOnClaim }

// ProvisioningGrantsOn reports whether admins may grant agents the right
// to provision in the workspace: off unless the config sets
// provisioning_grants true (follow-up plan, ruling 10).
func (c *Config) ProvisioningGrantsOn() bool {
	if c.ProvisioningGrants == nil {
		return guardGrantsDefaultOff.Off()
	}
	return *c.ProvisioningGrants
}

// DefaultSeverities are the finding severities of a config that names none,
// most severe first (slice 2a plan, ruling 9).
var DefaultSeverities = []string{"blocker", "major", "minor", "nit"}

// SeverityList returns the config's severities, most severe first, or
// DefaultSeverities when it names none.
func (c *Config) SeverityList() []string {
	if len(c.Severities) == 0 {
		return append([]string(nil), DefaultSeverities...)
	}
	return append([]string(nil), c.Severities...)
}

// Grants are role labels granted extra moves on entries.
type Grants struct {
	// FindingDecline: holders of these roles may decline another's finding,
	// as its author and humans may (design 5, 6). Empty in the seed.
	FindingDecline []string `json:"finding_decline,omitempty" maxItems:"20"`
	// ClaimTakeover: agents acting in these roles may take over another
	// agent's claim from an unhealthy holder (design 4; appendix A4).
	// Absent means DefaultClaimTakeover; an empty list grants no role.
	// Read it with ClaimTakeoverRoles.
	ClaimTakeover *[]string `json:"claim_takeover,omitempty" maxItems:"20" doc:"Roles whose agents may take over an unhealthy holder's claim; coordinator when absent, none when empty"`
}

// Workflow is the states and the edges between them.
type Workflow struct {
	// Initial is the state a new ticket starts in.
	Initial     string       `json:"initial"`
	States      []State      `json:"states"`
	Transitions []Transition `json:"transitions"`
}

// The state categories (design 5).
const (
	CategoryBacklog = "backlog"
	CategoryReady   = "ready"
	CategoryActive  = "active"
	CategoryReview  = "review"
	CategoryDone    = "done"
	CategoryClosed  = "closed"
)

// Categories lists the known categories in board order.
var Categories = []string{CategoryBacklog, CategoryReady, CategoryActive, CategoryReview, CategoryDone, CategoryClosed}

// State is one workflow state.
type State struct {
	Name     string `json:"name"`
	Category string `json:"category"`
	// Label is shown in place of the key; absent, the key is shown. The
	// API speaks keys (slice 2d plan, section 3 and ruling 7).
	Label string `json:"label,omitempty" maxLength:"40" doc:"Shown in place of the key; at most 40 characters"`
	// Description says what the state means, as markdown.
	Description string `json:"description,omitempty" maxLength:"500" format:"markdown" doc:"What the state means, as markdown; at most 500 characters"`
	// RequiredFields must be filled to enter the state, and stay filled
	// while the ticket is in it: ticket fields by name, or summary fields
	// as "summary.goal".
	RequiredFields []string `json:"required_fields,omitempty"`
	// RequiredOneOf are field sets: a move into the state needs every
	// field of at least one set (R208). At most MaxOneOfSets sets of up
	// to MaxOneOfFields ticket fields each, no field in two sets.
	RequiredOneOf [][]string `json:"required_one_of,omitempty" doc:"Field sets: a move into the state needs every field of at least one set; at most 4 sets of up to 4 ticket fields, no field in two sets"`
	// AwaitsHuman makes the state open an approval wait (slice 2).
	AwaitsHuman bool `json:"awaits_human,omitempty"`
	// Approvers "arcs" makes the state open an approval wait owed by the
	// arcs permission's approvers, people at edit and agents at edit and
	// approve, in place of awaits_human (arcs plan, section 3; R188).
	Approvers string `json:"approvers,omitempty" enum:"arcs" doc:"arcs: the state opens an approval wait owed by the arcs permission's approvers"`
}

// Transition is one edge, from any of From to To.
type Transition struct {
	From []string `json:"from"`
	To   string   `json:"to"`
	// Label names the move in the UI ("approve", "reopen").
	Label  string `json:"label,omitempty"`
	Guards Guards `json:"guards,omitempty"`
}

// Guards are an edge's conditions (design 5).
type Guards struct {
	// HumanOnly: only a human in a web session makes the move.
	HumanOnly bool `json:"human_only,omitempty"`
	// AllowedRoles: only these role labels may make the move; humans act
	// with all their labels, agents with their acting role. At most
	// MaxAllowedRoles, as many as a member may hold.
	AllowedRoles []string `json:"allowed_roles,omitempty" maxItems:"20"`
	// RequiresReason: the move carries a reason.
	RequiresReason bool `json:"requires_reason,omitempty"`
	// RequiresClaim: an agent needs the live claim (slice 3).
	RequiresClaim bool `json:"requires_claim,omitempty"`
	// RequiresSummaryEdit and RequiresHandoff (slice 2).
	RequiresSummaryEdit bool `json:"requires_summary_edit,omitempty"`
	RequiresHandoff     bool `json:"requires_handoff,omitempty"`
	// SettleItems: an agent's own open items on the ticket were each
	// touched since the later of the ticket's entry into its state and its
	// newest substantive change, so it read its list before the move
	// (slice 2d, F3). Humans pass, as with RequiresHandoff.
	SettleItems bool `json:"settle_items,omitempty"`
	// ReviewByOther: a READY review by someone that held no claim since
	// the ticket's work began (R305): true counts another actor's,
	// "session" another session's, the same agent's included. Read it with
	// ReviewKind; Validate refuses any other value.
	ReviewByOther any `json:"review_by_other,omitempty" doc:"true: a READY review by an actor that held no claim since the ticket's work began; \"session\": by a session that held none, the same agent's other session included"`
	// NoOpen: no open findings of these severities, items or questions
	// (slice 2).
	NoOpen *NoOpen `json:"no_open,omitempty"`
	// NoOpenWaits: no open waits of these kinds (WaitKinds); a human may
	// confirm past them, on the record.
	NoOpenWaits []string `json:"no_open_waits,omitempty"`
}

// NoOpen lists what must be closed before the move.
type NoOpen struct {
	Findings []string `json:"findings,omitempty"`
	// Items is true, or "unverified" to count a done item without
	// evidence, or assumed, as open too (F2); read it with ItemsRule.
	Items     any  `json:"items,omitempty" doc:"true: no open items; \"unverified\": no open items and no item done without evidence"`
	Questions bool `json:"questions,omitempty"`
}

// The kinds of review review_by_other counts (R305): ReviewByActor, written
// true, and ReviewBySession, written "session".
const (
	ReviewByActor   = "actor"
	ReviewBySession = "session"
)

// ReviewKind reads review_by_other: ReviewByActor when it is true,
// ReviewBySession when it is "session", and "" when the edge requires no
// review.
func (g Guards) ReviewKind() string {
	switch g.ReviewByOther {
	case true:
		return ReviewByActor
	case ReviewBySession:
		return ReviewBySession
	}
	return ""
}

// NoOpenItemsUnverified is no_open.items' value that counts a done item
// without evidence, or assumed, as open (F2).
const NoOpenItemsUnverified = "unverified"

// ItemsRule reads no_open.items: on when it is true or "unverified", and
// unverified when it is "unverified". A nil NoOpen asks for nothing.
func (n *NoOpen) ItemsRule() (on, unverified bool) {
	if n == nil {
		return false, false
	}
	switch v := n.Items.(type) {
	case bool:
		return v, false
	case string:
		return v == NoOpenItemsUnverified, v == NoOpenItemsUnverified
	}
	return false, false
}

// Field defines one ticket field.
type Field struct {
	// Type is text, revision (7 to 40 hexadecimal characters), table, enum,
	// url or reference (a revision, an http or https address, an entry or
	// attachment id, or a tag name).
	Type string `json:"type"`
	// Max is a text field's limit in characters.
	Max int `json:"max,omitempty"`
	// Columns are a table's named columns.
	Columns []string `json:"columns,omitempty"`
	// Values are an enum's allowed values.
	Values []string `json:"values,omitempty"`
	// WritableBy "human" makes the field human-only (appendix E4).
	WritableBy string `json:"writable_by,omitempty"`
}

// The field types.
const (
	FieldText      = "text"
	FieldRevision  = "revision"
	FieldTable     = "table"
	FieldEnum      = "enum"
	FieldURL       = "url"
	FieldReference = "reference"
)

// A state's required_one_of limits (R208).
const (
	MaxOneOfSets   = 4
	MaxOneOfFields = 4
)

// Column holds a state's board settings.
type Column struct {
	// WIP is the column's work-in-progress limit, counting tickets moving
	// in: a move into a full column is refused from slice 2a (design 4.2;
	// ruling R34).
	WIP int `json:"wip,omitempty"`
}

// StateLabel is the words a refusal names the state by: its label, else
// its name, as the UI shows it (BAT-128). A name the workflow does not
// hold reads as itself.
func (c *Config) StateLabel(name string) string {
	if s, ok := c.StateByName(name); ok && s.Label != "" {
		return s.Label
	}
	return name
}

// FieldHumanOnly reports whether the config defines the field name and only
// a human in a web session writes it: its writable_by is human, or
// human_only_fields names it (ruling R395).
func (c *Config) FieldHumanOnly(name string) bool {
	f, ok := c.Fields[name]
	return ok && (f.WritableBy == WritableByHuman || contains(c.HumanOnlyFields, name))
}

// StateByName returns the named state.
func (c *Config) StateByName(name string) (State, bool) {
	for _, s := range c.Workflow.States {
		if s.Name == name {
			return s, true
		}
	}
	return State{}, false
}
