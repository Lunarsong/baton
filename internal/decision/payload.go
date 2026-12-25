package decision

import (
	"baton/internal/template"
	"encoding/json"
	"strings"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/store"
	"baton/internal/ticket"
)

// The payloads of the decision events (appendix A10; slice 2b plan,
// section 2). Each event's object is the decision by its id (object_type
// "decision", object_id "d_…") and its ticket_ids name the tickets it
// concerns; the payload carries the decision's key. Together the payloads
// rebuild every decision row (check.go), and decision.answered,
// decision.recorded and decision.defaulted carry the answer's words byte
// for byte, which the feed shows as the event's data and the audit
// compares with the answer row (appendix A9, E7).

// raisedPayload is decision.raised (and the request part of
// decision.recorded): the request as stored.
type raisedPayload struct {
	Key                  string                      `json:"key"`
	Number               int64                       `json:"number"`
	Kind                 string                      `json:"kind"`
	Question             string                      `json:"question"`
	Context              string                      `json:"context,omitempty"`
	Options              []api.DecisionOption        `json:"options"`
	Recommendation       *api.DecisionRecommendation `json:"recommendation,omitempty"`
	Default              *api.DecisionDefault        `json:"default,omitempty"`
	OnDeadlineSent       string                      `json:"on_deadline_sent,omitempty"`
	Addressee            string                      `json:"addressee"`
	Addressees           []string                    `json:"addressees,omitempty"` // everyone it asks (R406); an older event's addressee alone
	Urgency              string                      `json:"urgency"`
	Evidence             []api.EvidenceRef           `json:"evidence"`
	RequiresRatification bool                        `json:"requires_ratification,omitempty"`
	Supersedes           string                      `json:"supersedes,omitempty"`
	SupersedesVersion    int64                       `json:"supersedes_version,omitempty"`
	// SupersedesAnswer is the superseded decision's effective answer as at
	// the raise: the answer is refused if it changed since (appendix A6).
	SupersedesAnswer string   `json:"supersedes_answer,omitempty"`
	UnrelatedTo      []string `json:"unrelated_to,omitempty"`
	// UnrelatedToAll says unrelated_to_all named the decisions in force on
	// its tickets, which unrelated_to lists (R197).
	UnrelatedToAll bool `json:"unrelated_to_all,omitempty"`
	// Blocks names the tickets it blocks, as keys; the waits record each.
	Blocks []string `json:"blocks,omitempty"`
	// WeighsIn names whom the kind's weighs_in asked to weigh in (R407).
	WeighsIn []string `json:"weighs_in,omitempty"`
	// About names the tickets it concerns, with no wait, as keys; Looks
	// are what to look at before answering (R105, R127).
	About   []string           `json:"about,omitempty"`
	Looks   []api.DecisionLook `json:"looks,omitempty"`
	Changed []api.RaiseChange  `json:"changed,omitempty"`
	// Reclassifies names the decision a reclassification raised this one
	// to replace.
	Reclassifies string `json:"reclassifies,omitempty"`
	Source       string `json:"source,omitempty"`
	// Ref names the template version it was raised from (slice 4 plan,
	// section 2).
	template.Ref
}

// answerPayload is an answer as decision.answered, decision.recorded and
// decision.defaulted carry it: its id, kind and option, its words byte for
// byte, its answerer's standing, and what it changed.
type answerPayload struct {
	Key       string            `json:"key"`
	Answer    string            `json:"answer"`
	Kind      string            `json:"kind"`
	Option    string            `json:"option,omitempty"`
	Text      string            `json:"text,omitempty"`
	Comment   string            `json:"comment,omitempty"`
	Reasoning string            `json:"reasoning,omitempty"`
	Evidence  []api.EvidenceRef `json:"evidence,omitempty"`
	// Images are the answer's pictures, byte for byte (ruling 22).
	Images               []api.DecisionImage `json:"images,omitempty"`
	DelegateTo           string              `json:"delegate_to,omitempty"`
	RequestsRatification bool                `json:"requests_ratification,omitempty"`
	HumanBacked          bool                `json:"human_backed,omitempty"`
	ViaToken             bool                `json:"via_token,omitempty"`
	ConfigVersion        int64               `json:"config_version"`
	Addressee            string              `json:"addressee,omitempty"`
	Source               string              `json:"source,omitempty"`
	Client               string              `json:"client,omitempty"`
	ClientHint           string              `json:"client_hint,omitempty"`
	Batch                string              `json:"batch,omitempty"`
	// State and Ratification are the decision's after the answer.
	State        string `json:"state"`
	Ratification string `json:"ratification,omitempty"`
	RatifiedBy   string `json:"ratified_by,omitempty"`
	// RatificationDue is when a non-blocking ratification stands.
	RatificationDue int64 `json:"ratification_due,omitempty"`
	// Effective says whether this answer became the effective one.
	Effective bool `json:"effective,omitempty"`
	// Leanings are those asked to weigh in had when it was answered,
	// closed by it (R406 part 4).
	Leanings []api.DecisionLeaning `json:"leanings,omitempty"`
	// Unblocked lists the tickets whose waits it satisfied, as keys.
	Unblocked []string `json:"unblocked"`
	// AsCoordinator marks an answer a coordinator gave for people (design
	// section 2).
	AsCoordinator bool `json:"as_coordinator,omitempty"`
	// Superseded is the decision it superseded; Overridden the answers it
	// overrode.
	Superseded string   `json:"superseded,omitempty"`
	Overridden []string `json:"overridden,omitempty"`
	// Entries are the decision entries it wrote.
	Entries []api.EntryCreated `json:"entries,omitempty"`
	// Deadline is the deadline a default applied at, and AppliedAt when
	// (a deadline passed during downtime applies at the first tick).
	Deadline  int64 `json:"deadline,omitempty"`
	AppliedAt int64 `json:"applied_at,omitempty"`
}

// recordedPayload is decision.recorded: the decision taken elsewhere and
// its answer, in the recorder's words.
type recordedPayload struct {
	raisedPayload
	Answer answerPayload `json:"answer"`
}

// amendedPayload is decision.amended: the fields that changed, each as it
// now stands, and the tickets its waits now block.
type amendedPayload struct {
	Key                  string                      `json:"key"`
	Kind                 string                      `json:"kind,omitempty"`
	Question             *string                     `json:"question,omitempty"`
	Context              *string                     `json:"context,omitempty"`
	Options              []api.DecisionOption        `json:"options,omitempty"`
	Recommendation       *api.DecisionRecommendation `json:"recommendation,omitempty"`
	Default              *api.DecisionDefault        `json:"default,omitempty"`
	OnDeadlineSent       *string                     `json:"on_deadline_sent,omitempty"`
	Addressee            string                      `json:"addressee,omitempty"`
	Addressees           []string                    `json:"addressees,omitempty"` // the list whom it asks changed to (R406)
	Urgency              string                      `json:"urgency,omitempty"`
	Evidence             *[]api.EvidenceRef          `json:"evidence,omitempty"`
	RequiresRatification *bool                       `json:"requires_ratification,omitempty"`
	UnrelatedTo          *[]string                   `json:"unrelated_to,omitempty"`
	UnrelatedToAll       bool                        `json:"unrelated_to_all,omitempty"`
	Blocks               *[]string                   `json:"blocks,omitempty"`
	About                *[]string                   `json:"about,omitempty"`
	Looks                *[]api.DecisionLook         `json:"looks,omitempty"`
	// Unescalated says the amendment's new default cleared an escalation,
	// so its deadline applies afresh.
	Unescalated bool `json:"unescalated,omitempty"`
	// WeighsIn names whom the new kind's weighs_in asked to weigh in (R407).
	WeighsIn []string `json:"weighs_in,omitempty"`
}

// withdrawnPayload is decision.withdrawn: the reason, the tickets it no
// longer blocks, and the decision a reclassification's successor restores.
type withdrawnPayload struct {
	Key       string   `json:"key"`
	Reason    string   `json:"reason"`
	Cancelled []string `json:"cancelled"`
	Restored  string   `json:"restored,omitempty"`
}

// reopenedPayload is decision.reopened: the tickets it blocks again, the
// new deadline and the reason.
type reopenedPayload struct {
	Key      string   `json:"key"`
	Blocks   []string `json:"blocks"`
	Deadline int64    `json:"deadline,omitempty"`
	Reason   string   `json:"reason,omitempty"`
}

// reclassifiedPayload is decision.reclassified: the kind before and after,
// and for an answered decision its successor (the marker); for an open
// one, everyone it asks when the new kind's goes_to added to them (R407).
type reclassifiedPayload struct {
	Key            string   `json:"key"`
	From           string   `json:"from"`
	To             string   `json:"to"`
	ReclassifiedTo string   `json:"reclassified_to,omitempty"`
	OnDeadline     string   `json:"on_deadline,omitempty"`
	OnDeadlineSent string   `json:"on_deadline_sent,omitempty"`
	Addressees     []string `json:"addressees,omitempty"`
	WeighsIn       []string `json:"weighs_in,omitempty"` // whom the new kind's weighs_in asked to weigh in (R407)
}

// supersededPayload is decision.superseded, on the older decision: the
// decision whose answer superseded it.
type supersededPayload struct {
	Key string `json:"key"`
	By  string `json:"by"`
}

// overriddenPayload is decision.overridden: the answers overridden and the
// override.
type overriddenPayload struct {
	Key        string   `json:"key"`
	Overridden []string `json:"overridden"`
	By         string   `json:"by"`
}

// takenPayload is decision.taken: who is answering it, until when.
type takenPayload struct {
	Key        string `json:"key"`
	TakenBy    string `json:"taken_by"`
	TakenUntil int64  `json:"taken_until"`
}

// escalatedPayload is decision.escalated: the deadline that passed, when
// the job applied it, and why it escalated rather than defaulted.
type escalatedPayload struct {
	Key       string `json:"key"`
	Deadline  int64  `json:"deadline"`
	AppliedAt int64  `json:"applied_at"`
	Sent      string `json:"on_deadline"`
	Why       string `json:"why"`
}

// mootPayload is decision.moot: the tickets whose closing left it nothing
// to block.
type mootPayload struct {
	Key     string   `json:"key"`
	Tickets []string `json:"tickets"`
}

// stoodPayload is ratification.stood: the answer that stood, not ratified.
type stoodPayload struct {
	Key    string `json:"key"`
	Answer string `json:"answer"`
	Due    int64  `json:"due"`
}

// emit appends a decision event in command c and raises the updated_seq of
// every ticket it names, as an entry's event does, so a changed_since_seq
// scan finds them.
func emit(c *core.Cmd, d *row, typ string, version int64, ticketIDs []string, payload any) (int64, error) {
	if p, ok := payload.(answerPayload); ok && typ == EventAnswered {
		p.AsCoordinator = c.ActedForPeople()
		payload = p
	}
	ids := uniq(ticketIDs)
	aud, err := audienceOf(c, d)
	if err != nil {
		return 0, err
	}
	seq, err := c.Emit(core.EventIn{Type: typ, ObjectType: ObjectType, ObjectID: d.ID, VersionAfter: version, TicketIDs: ids, Payload: payload,
		Audience: aud})
	if err != nil {
		return 0, err
	}
	for _, id := range ids {
		if err := ticket.Touch(c, id, seq, false); err != nil {
			return 0, err
		}
	}
	return seq, nil
}

// actingRole reads a session's acting role in workspace ws from its
// acting_roles column ({"<workspace id>": "<role>"}).
func actingRole(acting string, ws int64) string {
	var m map[string]string
	if json.Unmarshal([]byte(acting), &m) != nil {
		return ""
	}
	for k, v := range m {
		if k == itoa(ws) {
			return v
		}
	}
	return ""
}

func itoa(n int64) string {
	b, _ := json.Marshal(n)
	return string(b)
}

// raiserOf addresses an event to the decision's raiser alone.
func raiserOf(d *row) []string {
	if d.RaisedBy == "" {
		return nil
	}
	return []string{core.AudienceActor + d.RaisedBy}
}

// audienceOf addresses a decision's event (appendix A9; R93): to its
// raiser, so the answers, overrides, supersessions and applied defaults of
// what it asked reach it, and to whom it is addressed, delegated and
// ratified by, each an actor, a role or any_human; the tickets it names
// add their assignees through the ticket package.
func audienceOf(c *core.Cmd, d *row) ([]string, error) {
	out := raiserOf(d)
	for _, party := range append(append(append([]string{}, d.to()...), d.DelegatedTo, d.RatifiedBy), d.weighsIn()...) {
		switch {
		case party == "":
		case party == anyHuman, strings.HasPrefix(party, rolePrefix):
			out = append(out, party)
		default:
			var id string
			err := c.Q.QueryRowContext(c.Ctx, `SELECT p.id FROM membership m JOIN actor p ON p.id = m.actor_id WHERE m.workspace_id = ? AND p.handle = ?`,
				c.WS, party).Scan(&id)
			if err != nil && !store.IsNoRows(err) {
				return nil, err
			}
			if id != "" {
				out = append(out, core.AudienceActor+id)
			}
		}
	}
	return out, nil
}
